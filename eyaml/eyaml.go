// Package eyaml implements hiera-eyaml compatible PKCS7 encryption natively in
// Go, so neither the eyaml binary nor a Ruby installation is needed.
//
// The produced values are identical in structure to those of
// "eyaml encrypt": the plain text is encrypted with AES-256-CBC into a PKCS7
// (CMS) EnvelopedData structure, the content key is encrypted for the
// recipient with RSA PKCS#1 v1.5, and the DER encoding is wrapped as
// ENC[PKCS7,<base64>].
package eyaml

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/smallstep/pkcs7"
)

// OutputType selects how an encrypted value is rendered.
type OutputType int

const (
	// Block renders the value as a folded YAML block of 60 character lines.
	Block OutputType = iota
	// String renders the value as a single line.
	String
)

const (
	// blockWidth and blockIndent match the output of "eyaml encrypt -o block".
	blockWidth  = 60
	blockIndent = "  "
)

func init() {
	// Same algorithms as hiera-eyaml's PKCS7 encryptor:
	// OpenSSL::PKCS7.encrypt(cert, data, Cipher.new('aes-256-cbc'), BINARY).
	// These are package globals of the pkcs7 library, set once here and never
	// changed afterwards, so concurrent use is safe.
	pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC
	pkcs7.KeyEncryptionAlgorithm = pkcs7.OIDEncryptionAlgorithmRSA
}

func (ot OutputType) String() string {
	switch ot {
	case Block:
		return "block"
	case String:
		return "string"
	default:
		return fmt.Sprintf("OutputType(%d)", int(ot))
	}
}

// ParseOutputType converts "block" or "string" into an OutputType.
func ParseOutputType(s string) (OutputType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "block":
		return Block, nil
	case "string":
		return String, nil
	default:
		return Block, fmt.Errorf("illegal output format %q, expected block or string", s)
	}
}

// Encryptor encrypts values for one PKCS7 public key (an X.509 certificate).
type Encryptor struct {
	cert *x509.Certificate
}

// NewEncryptor creates an Encryptor for the given certificate, which must
// contain an RSA public key.
func NewEncryptor(cert *x509.Certificate) (*Encryptor, error) {
	if cert == nil {
		return nil, errors.New("no certificate given")
	}
	if _, ok := cert.PublicKey.(*rsa.PublicKey); !ok {
		return nil, fmt.Errorf("unsupported public key type %T, eyaml PKCS7 needs an RSA key", cert.PublicKey)
	}
	return &Encryptor{cert: cert}, nil
}

// LoadPublicKey reads a PEM encoded certificate such as eyaml's
// public_key.pkcs7.pem and returns an Encryptor for it.
func LoadPublicKey(path string) (*Encryptor, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParsePublicKey(data)
}

// ParsePublicKey parses the first PEM CERTIFICATE block in data.
func ParsePublicKey(data []byte) (*Encryptor, error) {
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return nil, errors.New("no PEM encoded CERTIFICATE found")
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse certificate: %w", err)
		}
		return NewEncryptor(cert)
	}
}

// Encrypt encrypts plaintext and returns the eyaml token ENC[PKCS7,...].
func (e *Encryptor) Encrypt(plaintext string) (string, error) {
	der, err := pkcs7.Encrypt([]byte(plaintext), []*x509.Certificate{e.cert})
	if err != nil {
		return "", fmt.Errorf("pkcs7 encrypt: %w", err)
	}
	return "ENC[PKCS7," + base64.StdEncoding.EncodeToString(der) + "]", nil
}

// Format renders an encrypted token like "eyaml encrypt --label=<label>
// --output=<output>" does (without the trailing newline). An empty label
// returns the token alone.
func Format(label string, token string, output OutputType) string {
	if output == String {
		if label == "" {
			return token
		}
		return label + ": " + token
	}
	body := blockIndent + strings.Join(chunk(token, blockWidth), "\n"+blockIndent)
	if label == "" {
		return body
	}
	return label + ": >\n" + body
}

// IsEncrypted reports whether s already holds an eyaml ENC[...] token.
func IsEncrypted(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "ENC[") && strings.HasSuffix(s, "]")
}

func chunk(s string, size int) []string {
	parts := make([]string, 0, len(s)/size+1)
	for len(s) > size {
		parts = append(parts, s[:size])
		s = s[size:]
	}
	return append(parts, s)
}

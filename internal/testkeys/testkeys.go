// Package testkeys creates throw-away eyaml key pairs and decrypts
// ENC[PKCS7,...] tokens for tests.
package testkeys

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/smallstep/pkcs7"
)

// KeyPair is a self-signed certificate with its private key, like the
// public_key.pkcs7.pem / private_key.pkcs7.pem pair created by eyaml createkeys.
type KeyPair struct {
	Cert    *x509.Certificate
	Key     *rsa.PrivateKey
	CertPEM []byte
	KeyPEM  []byte
}

// New creates a 2048 bit RSA key pair.
func New(t testing.TB) *KeyPair {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "eyas test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &KeyPair{
		Cert:    cert,
		Key:     key,
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
	}
}

// WriteKeyDir writes the key pair as dir/name/public_key.pkcs7.pem and
// dir/name/private_key.pkcs7.pem and returns the directory of the key.
func (k *KeyPair) WriteKeyDir(t testing.TB, dir, name string) string {
	t.Helper()
	keyDir := filepath.Join(dir, name)
	if err := os.MkdirAll(keyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keyDir, "public_key.pkcs7.pem"), k.CertPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keyDir, "private_key.pkcs7.pem"), k.KeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return keyDir
}

var tokenRE = regexp.MustCompile(`ENC\[PKCS7,([A-Za-z0-9+/=\s]+)\]`)

// Tokens returns all ENC[PKCS7,...] tokens in text, with whitespace removed.
func Tokens(text string) []string {
	var tokens []string
	for _, m := range tokenRE.FindAllStringSubmatch(text, -1) {
		tokens = append(tokens, "ENC[PKCS7,"+strings.Join(strings.Fields(m[1]), "")+"]")
	}
	return tokens
}

// Decrypt decrypts a single ENC[PKCS7,...] token (whitespace is ignored, as
// eyaml does for block values).
func (k *KeyPair) Decrypt(t testing.TB, token string) string {
	t.Helper()
	m := tokenRE.FindStringSubmatch(token)
	if m == nil {
		t.Fatalf("not an eyaml token: %q", token)
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(m[1]), ""))
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	p7, err := pkcs7.Parse(der)
	if err != nil {
		t.Fatalf("parse pkcs7: %v", err)
	}
	plain, err := p7.Decrypt(k.Cert, k.Key)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	return string(plain)
}

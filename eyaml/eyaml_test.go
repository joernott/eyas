package eyaml

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joernott/eyas/internal/testkeys"
)

// oidAES256CBC is the DER encoding of 2.16.840.1.101.3.4.1.42 (aes-256-cbc).
var oidAES256CBC = []byte{0x06, 0x09, 0x60, 0x86, 0x48, 0x01, 0x65, 0x03, 0x04, 0x01, 0x2a}

func newEncryptor(t *testing.T) (*Encryptor, *testkeys.KeyPair) {
	t.Helper()
	kp := testkeys.New(t)
	enc, err := ParsePublicKey(kp.CertPEM)
	if err != nil {
		t.Fatal(err)
	}
	return enc, kp
}

func TestEncryptRoundTrip(t *testing.T) {
	enc, kp := newEncryptor(t)
	for _, plain := range []string{"secret", "", "ümläüts & spécial \"chars\" ENC[x]", "multi\nline\nvalue\n", strings.Repeat("x", 5000)} {
		token, err := enc.Encrypt(plain)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(token, "ENC[PKCS7,") || !strings.HasSuffix(token, "]") {
			t.Fatalf("unexpected token format %q", token)
		}
		if got := kp.Decrypt(t, token); got != plain {
			t.Errorf("round trip: got %q, want %q", got, plain)
		}
	}
}

func TestEncryptUsesAES256CBC(t *testing.T) {
	enc, _ := newEncryptor(t)
	token, err := enc.Encrypt("secret")
	if err != nil {
		t.Fatal(err)
	}
	der, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(token, "ENC[PKCS7,"), "]"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(der, oidAES256CBC) {
		t.Error("content is not encrypted with aes-256-cbc like hiera-eyaml does")
	}
}

func TestEncryptIsRandomized(t *testing.T) {
	enc, _ := newEncryptor(t)
	a, _ := enc.Encrypt("secret")
	b, _ := enc.Encrypt("secret")
	if a == b {
		t.Error("two encryptions of the same value must differ")
	}
}

func TestEncryptConcurrent(t *testing.T) {
	enc, kp := newEncryptor(t)
	var wg sync.WaitGroup
	tokens := make([]string, 20)
	for i := range tokens {
		wg.Go(func() {
			token, err := enc.Encrypt("secret")
			if err != nil {
				t.Error(err)
			}
			tokens[i] = token
		})
	}
	wg.Wait()
	for _, token := range tokens {
		if got := kp.Decrypt(t, token); got != "secret" {
			t.Errorf("got %q", got)
		}
	}
}

func TestLoadPublicKey(t *testing.T) {
	kp := testkeys.New(t)
	dir := kp.WriteKeyDir(t, t.TempDir(), "test")
	enc, err := LoadPublicKey(filepath.Join(dir, "public_key.pkcs7.pem"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := enc.Encrypt("from file")
	if err != nil {
		t.Fatal(err)
	}
	if got := kp.Decrypt(t, token); got != "from file" {
		t.Errorf("got %q", got)
	}
	if _, err := LoadPublicKey(filepath.Join(dir, "missing.pem")); !os.IsNotExist(err) {
		t.Errorf("expected not exist error, got %v", err)
	}
}

func TestParsePublicKeySkipsOtherBlocks(t *testing.T) {
	kp := testkeys.New(t)
	data := append([]byte("some text\n"), kp.KeyPEM...)
	data = append(data, kp.CertPEM...)
	if _, err := ParsePublicKey(data); err != nil {
		t.Fatal(err)
	}
}

func TestParsePublicKeyErrors(t *testing.T) {
	kp := testkeys.New(t)
	cases := map[string][]byte{
		"empty":       nil,
		"no pem":      []byte("not a key"),
		"only key":    kp.KeyPEM,
		"broken cert": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte{1, 2, 3}}),
		"ec key":      ecCertPEM(t),
	}
	for name, data := range cases {
		if _, err := ParsePublicKey(data); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := NewEncryptor(nil); err == nil {
		t.Error("nil certificate: expected error")
	}
}

func ecCertPEM(t *testing.T) []byte {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "ec"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestParseOutputType(t *testing.T) {
	for in, want := range map[string]OutputType{"block": Block, "string": String, " String ": String, "BLOCK": Block} {
		got, err := ParseOutputType(in)
		if err != nil || got != want {
			t.Errorf("ParseOutputType(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "examples", "blocks"} {
		if _, err := ParseOutputType(in); err == nil {
			t.Errorf("ParseOutputType(%q): expected error", in)
		}
	}
	if Block.String() != "block" || String.String() != "string" || OutputType(7).String() != "OutputType(7)" {
		t.Error("unexpected OutputType.String()")
	}
}

func TestFormat(t *testing.T) {
	token := "ENC[PKCS7," + strings.Repeat("A", 100) + "]"
	tests := []struct {
		label  string
		output OutputType
		want   string
	}{
		{"my::key", String, "my::key: " + token},
		{"", String, token},
		{"my::key", Block, "my::key: >\n  " + token[:60] + "\n  " + token[60:]},
		{"", Block, "  " + token[:60] + "\n  " + token[60:]},
	}
	for _, tt := range tests {
		if got := Format(tt.label, token, tt.output); got != tt.want {
			t.Errorf("Format(%q, %v) =\n%s\nwant\n%s", tt.label, tt.output, got, tt.want)
		}
	}
}

func TestFormatBlockLineWidth(t *testing.T) {
	enc, kp := newEncryptor(t)
	token, _ := enc.Encrypt("secret")
	out := Format("key", token, Block)
	lines := strings.Split(out, "\n")
	if lines[0] != "key: >" {
		t.Errorf("first line %q", lines[0])
	}
	for i, l := range lines[1:] {
		if !strings.HasPrefix(l, "  ") || len(l) > 62 {
			t.Errorf("line %d has wrong layout: %q", i+1, l)
		}
		if i < len(lines)-2 && len(l) != 62 {
			t.Errorf("line %d is not 60 characters wide: %q", i+1, l)
		}
	}
	if got := kp.Decrypt(t, out); got != "secret" {
		t.Errorf("got %q", got)
	}
}

func TestIsEncrypted(t *testing.T) {
	for in, want := range map[string]bool{
		"ENC[PKCS7,abc]":    true,
		" ENC[PKCS7,a b] ":  true,
		"ENC[GPG,abc]":      true,
		"ENC[":              false,
		"secret":            false,
		"my ENC[PKCS7,abc]": false,
	} {
		if got := IsEncrypted(in); got != want {
			t.Errorf("IsEncrypted(%q) = %v", in, got)
		}
	}
}

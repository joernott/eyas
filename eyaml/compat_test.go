package eyaml

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/joernott/eyas/internal/testkeys"
)

// These tests decrypt eyas output with the original hiera-eyaml CLI. They run
// only if "eyaml" is installed (gem install hiera-eyaml), as in CI; set
// EYAS_REQUIRE_EYAML=1 to fail instead of skipping when it is missing.

func eyamlDecrypt(t *testing.T, kp *testkeys.KeyPair, content string) []string {
	t.Helper()
	bin, err := exec.LookPath("eyaml")
	if err != nil {
		if os.Getenv("EYAS_REQUIRE_EYAML") != "" {
			t.Fatal("eyaml not found in PATH")
		}
		t.Skip("eyaml not installed, skipping hiera-eyaml compatibility test")
	}
	dir := t.TempDir()
	keyDir := kp.WriteKeyDir(t, dir, "keys")
	file := filepath.Join(dir, "input.eyaml")
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "decrypt", "--eyaml", file,
		"--pkcs7-private-key", filepath.Join(keyDir, "private_key.pkcs7.pem"),
		"--pkcs7-public-key", filepath.Join(keyDir, "public_key.pkcs7.pem"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("eyaml decrypt failed: %v\n%s\ninput:\n%s", err, out, content)
	}
	var plain []string
	for _, m := range regexp.MustCompile(`(?s)DEC(?:\(\d+\))?::PKCS7\[(.*?)\]!`).FindAllStringSubmatch(string(out), -1) {
		plain = append(plain, m[1])
	}
	return plain
}

func TestCompatSingle(t *testing.T) {
	enc, kp := newEncryptor(t)
	token, err := enc.Encrypt("s3cret äöü")
	if err != nil {
		t.Fatal(err)
	}
	content := Format("a::block", token, Block) + "\n" + Format("a::string", token, String) + "\n"
	if got := eyamlDecrypt(t, kp, content); !reflect.DeepEqual(got, []string{"s3cret äöü", "s3cret äöü"}) {
		t.Errorf("eyaml decrypted %q", got)
	}
}

func TestCompatYAML(t *testing.T) {
	input := `---
lookup_options:
  a::users:
    merge: deep
a::password: secret # comment
a::port: 5432
a::users:
  admin: admin pass
  list:
    - first
  nested:
    - name: x
      password: y
a::flow: {k: v}
a::multiline: |
  line1
  line2
`
	want := []string{"secret", "5432", "admin pass", "first", "x", "y", "v", "line1\nline2\n"}
	for _, output := range []OutputType{Block, String} {
		t.Run(output.String(), func(t *testing.T) {
			enc, kp := newEncryptor(t)
			out, _, err := EncryptYAML(input, enc, output)
			if err != nil {
				t.Fatal(err)
			}
			if got := eyamlDecrypt(t, kp, out); !reflect.DeepEqual(got, want) {
				t.Errorf("eyaml decrypted %q, want %q\n%s", got, want, out)
			}
		})
	}
}

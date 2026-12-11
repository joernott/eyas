package eyaml

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/joernott/eyas/internal/testkeys"
	"go.yaml.in/yaml/v3"
)

const hieraInput = `---
# header comment
lookup_options:
  mymodule::users:
    merge: deep
mymodule::db_password: secret # inline comment
mymodule::port: 5432
mymodule::enabled: true
mymodule::empty:
mymodule::already: ENC[PKCS7,MIIBAAAA]
mymodule::users:
  admin: "admin pass"
  list:
    - first
    - second
  nested:
    - name: x
      password: y
mymodule::flow: {a: b, c: [d, e]}
mymodule::multiline: |
  line1
  line2
mymodule::anchor: &anc anchored
mymodule::alias: *anc
`

// expected is hieraInput after decrypting all values.
var expected = map[string]any{
	"lookup_options":        map[string]any{"mymodule::users": map[string]any{"merge": "deep"}},
	"mymodule::db_password": "secret",
	"mymodule::port":        "5432",
	"mymodule::enabled":     true,
	"mymodule::empty":       nil,
	"mymodule::already":     "ENC[PKCS7,MIIBAAAA]",
	"mymodule::users": map[string]any{
		"admin":  "admin pass",
		"list":   []any{"first", "second"},
		"nested": []any{map[string]any{"name": "x", "password": "y"}},
	},
	"mymodule::flow":      map[string]any{"a": "b", "c": []any{"d", "e"}},
	"mymodule::multiline": "line1\nline2\n",
	"mymodule::anchor":    "anchored",
	"mymodule::alias":     "anchored",
}

// decryptTree replaces every encrypted string in v with its plain text.
func decryptTree(t *testing.T, kp *testkeys.KeyPair, v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			x[k] = decryptTree(t, kp, val)
		}
	case []any:
		for i, val := range x {
			x[i] = decryptTree(t, kp, val)
		}
	case string:
		if x != "ENC[PKCS7,MIIBAAAA]" && IsEncrypted(x) {
			return kp.Decrypt(t, x)
		}
	}
	return v
}

func encryptAndDecrypt(t *testing.T, input string, output OutputType) (string, map[string]any, YAMLStats) {
	t.Helper()
	enc, kp := newEncryptor(t)
	out, stats, err := EncryptYAML(input, enc, output)
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]any
	if err := yaml.Unmarshal([]byte(out), &tree); err != nil {
		t.Fatalf("output is not valid yaml: %v\n%s", err, out)
	}
	return out, decryptTree(t, kp, tree).(map[string]any), stats
}

func TestEncryptYAML(t *testing.T) {
	for _, output := range []OutputType{Block, String} {
		t.Run(output.String(), func(t *testing.T) {
			out, tree, stats := encryptAndDecrypt(t, hieraInput, output)
			if !reflect.DeepEqual(tree, expected) {
				t.Errorf("decrypted output differs:\ngot  %#v\nwant %#v\n%s", tree, expected, out)
			}
			if stats.Encrypted != 12 || stats.Skipped != 4 {
				t.Errorf("stats = %+v, want 12 encrypted, 4 skipped", stats)
			}
			for _, want := range []string{"---\n", "# header comment", "# inline comment", "merge: deep", "mymodule::enabled: true"} {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			// key order is preserved
			if strings.Index(out, "\nmymodule::db_password") > strings.Index(out, "\nmymodule::users:") {
				t.Errorf("key order changed:\n%s", out)
			}
			if strings.Contains(out, "eyas") && strings.Contains(out, "block0") {
				t.Errorf("placeholder left in output:\n%s", out)
			}
		})
	}
}

// eyamlBlockRE is the regex hiera-eyaml uses to find block values.
var eyamlBlockRE = regexp.MustCompile(`>\n(\s*)ENC\[(\w+,)?([a-zA-Z0-9+/=\s]+?)\]`)

func TestEncryptYAMLBlockLayout(t *testing.T) {
	out, _, _ := encryptAndDecrypt(t, hieraInput, Block)
	// all values outside flow collections are blocks
	if n := len(eyamlBlockRE.FindAllString(out, -1)); n != 9 {
		t.Errorf("found %d eyaml blocks, want 9:\n%s", n, out)
	}
	for _, line := range strings.Split(out, "\n") {
		content := strings.TrimLeft(line, " -")
		if !strings.ContainsAny(content, ":#{") && len(content) > blockWidth {
			t.Errorf("block line longer than %d characters: %q", blockWidth, line)
		}
	}
	if !strings.Contains(out, "# inline comment\nmymodule::db_password: >\n  ENC[PKCS7,") {
		t.Errorf("unexpected block layout:\n%s", out)
	}
}

func TestEncryptYAMLStringLayout(t *testing.T) {
	out, _, _ := encryptAndDecrypt(t, hieraInput, String)
	if !regexp.MustCompile(`(?m)^mymodule::db_password: ENC\[PKCS7,[A-Za-z0-9+/=]+\] # inline comment$`).MatchString(out) {
		t.Errorf("unexpected string layout:\n%s", out)
	}
}

func TestEncryptYAMLMultipleDocuments(t *testing.T) {
	enc, kp := newEncryptor(t)
	out, stats, err := EncryptYAML("a: one\n---\nb: two\n", enc, Block)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Encrypted != 2 || strings.HasPrefix(out, "---") || !strings.Contains(out, "\n---\n") {
		t.Errorf("stats %+v, output:\n%s", stats, out)
	}
	tokens := testkeys.Tokens(out)
	if len(tokens) != 2 || kp.Decrypt(t, tokens[0]) != "one" || kp.Decrypt(t, tokens[1]) != "two" {
		t.Errorf("unexpected tokens in\n%s", out)
	}
}

func TestEncryptYAMLRootScalarAndSequence(t *testing.T) {
	enc, kp := newEncryptor(t)
	for input, want := range map[string][]string{
		"just a secret\n":    {"just a secret"},
		"- one\n- - two\n":   {"one", "two"},
		"[one, {a: two}]\n":  {"one", "two"},
		"key: \"\"\n":        {""},
		"key: 'it''s'\n":     {"it's"},
		"key: !!str 0x1F\n":  {"0x1F"},
		"key: 2001-12-14\n":  {"2001-12-14"},
		"key: 1.5e3 # num\n": {"1.5e3"},
	} {
		out, _, err := EncryptYAML(input, enc, Block)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		var v any
		if err := yaml.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("%q: invalid output %v\n%s", input, err, out)
		}
		tokens := testkeys.Tokens(out)
		if len(tokens) != len(want) {
			t.Fatalf("%q: got %d tokens, want %d\n%s", input, len(tokens), len(want), out)
		}
		for i, token := range tokens {
			if got := kp.Decrypt(t, token); got != want[i] {
				t.Errorf("%q: value %d = %q, want %q", input, i, got, want[i])
			}
		}
	}
}

func TestEncryptYAMLErrors(t *testing.T) {
	enc, _ := newEncryptor(t)
	for _, input := range []string{"", "   \n", "# only a comment\n", "key: [unclosed", "a: b\n c: d\n\t- x"} {
		_, _, err := EncryptYAML(input, enc, Block)
		var inputErr *InputError
		if !errors.As(err, &inputErr) {
			t.Errorf("%q: expected InputError, got %v", input, err)
		}
		if ValidateYAML(input) == nil {
			t.Errorf("%q: ValidateYAML accepted invalid input", input)
		}
	}
	if err := ValidateYAML("a: b\n"); err != nil {
		t.Errorf("ValidateYAML: %v", err)
	}
}

type failingEncrypter struct{}

func (failingEncrypter) Encrypt(string) (string, error) { return "", errors.New("boom") }

func TestEncryptYAMLEncryptionError(t *testing.T) {
	if _, _, err := EncryptYAML("a: b\n", failingEncrypter{}, Block); err == nil || err.Error() != "boom" {
		t.Errorf("expected encryption error, got %v", err)
	}
}

func TestContentIndent(t *testing.T) {
	for prefix, want := range map[string]int{
		"key: ":         2,
		"  key: ":       4,
		"- ":            4,
		"  - ":          6,
		"- - ":          6,
		"  - name: ":    6,
		"key: &anchor ": 2,
	} {
		if got := contentIndent(prefix); got != want {
			t.Errorf("contentIndent(%q) = %d, want %d", prefix, got, want)
		}
	}
}

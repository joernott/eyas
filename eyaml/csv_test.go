package eyaml

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/joernott/eyas/internal/testkeys"
	"go.yaml.in/yaml/v3"
)

func TestParseSeparator(t *testing.T) {
	for in, want := range map[string]rune{",": ',', ";": ';', `\t`: '\t', "tab": '\t', "TAB": '\t', "\t": '\t', "|": '|', "§": '§'} {
		got, err := ParseSeparator(in)
		if err != nil || got != want {
			t.Errorf("ParseSeparator(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", ",,", `"`, "\n", "\r"} {
		if _, err := ParseSeparator(in); err == nil {
			t.Errorf("ParseSeparator(%q): expected error", in)
		}
	}
}

func TestParseCSV(t *testing.T) {
	tests := []struct {
		name  string
		input string
		opts  CSVOptions
		want  []Entry
	}{
		{"simple", "a::b,secret\nc::d,other\n", CSVOptions{0, 1, ',', false},
			[]Entry{{"a::b", "secret"}, {"c::d", "other"}}},
		{"crlf and empty lines", "a,1\r\n\r\nb,2\r\n\r\n", CSVOptions{0, 1, ',', false},
			[]Entry{{"a", "1"}, {"b", "2"}}},
		{"quoted", "\"a\",\"pass, with \"\"quotes\"\"\"\nb,\"multi\nline\"\n", CSVOptions{0, 1, ',', false},
			[]Entry{{"a", `pass, with "quotes"`}, {"b", "multi\nline"}}},
		{"columns and header", "user;title;key\nx;y;k1\n", CSVOptions{2, 0, ';', true},
			[]Entry{{"k1", "x"}}},
		{"tab", "k\tv w\n", CSVOptions{0, 1, '\t', false}, []Entry{{"k", "v w"}}},
		{"default separator, trimmed key", " k ,v \n", CSVOptions{0, 1, 0, false}, []Entry{{"k", "v "}}},
		{"varying columns", "k,v\nk2,v2,extra\n", CSVOptions{0, 1, ',', false}, []Entry{{"k", "v"}, {"k2", "v2"}}},
	}
	for _, tt := range tests {
		got, err := ParseCSV(tt.input, tt.opts)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v, want %#v", tt.name, got, tt.want)
		}
	}
}

func TestParseCSVErrors(t *testing.T) {
	tests := map[string]struct {
		input string
		opts  CSVOptions
		msg   string
	}{
		"empty":       {"", CSVOptions{0, 1, ',', false}, "no csv data"},
		"only header": {"a,b\n", CSVOptions{0, 1, ',', true}, "no csv data"},
		"key column":  {"a,b\nc\n", CSVOptions{0, 1, ',', false}, "line 2: password column 1 out of bounds"},
		"pass column": {"a,b\n", CSVOptions{2, 1, ',', false}, "line 1: key column 2 out of bounds"},
		"empty key":   {"a,b\n ,c\n", CSVOptions{0, 1, ',', false}, "line 2: empty key"},
		"negative":    {"a,b\n", CSVOptions{-1, 1, ',', false}, ">= 0"},
		"bare quote":  {"a,b\"c\"d\n", CSVOptions{0, 1, '"', false}, "delimiter"},
	}
	for name, tt := range tests {
		_, err := ParseCSV(tt.input, tt.opts)
		var inputErr *InputError
		if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%s: got %v, want InputError containing %q", name, err, tt.msg)
		}
	}
}

func TestEncryptEntries(t *testing.T) {
	enc, kp := newEncryptor(t)
	entries := []Entry{{"a::b", "secret"}, {"c::d", "multi\nline"}}
	for _, output := range []OutputType{Block, String} {
		out, err := EncryptEntries(entries, enc, output)
		if err != nil {
			t.Fatal(err)
		}
		var tree map[string]string
		if err := yaml.Unmarshal([]byte(out), &tree); err != nil {
			t.Fatalf("%v: output is not valid yaml: %v\n%s", output, err, out)
		}
		for _, e := range entries {
			if got := kp.Decrypt(t, tree[e.Key]); got != e.Value {
				t.Errorf("%v: %s = %q, want %q", output, e.Key, got, e.Value)
			}
		}
		if len(testkeys.Tokens(out)) != 2 {
			t.Errorf("%v: expected 2 tokens in\n%s", output, out)
		}
	}
	if _, err := EncryptEntries(entries, failingEncrypter{}, Block); err == nil {
		t.Error("expected encryption error")
	}
}

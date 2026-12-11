package eyaml

import (
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// Entry is a key/value pair to be encrypted.
type Entry struct {
	Key   string
	Value string
}

// CSVOptions describes the layout of CSV input.
type CSVOptions struct {
	KeyColumn      int  // zero based column holding the hiera key
	PasswordColumn int  // zero based column holding the value to encrypt
	Separator      rune // field separator, e.g. ',' ';' or '\t'
	SkipHeader     bool // ignore the first record
}

// ParseSeparator converts the separator given by the user into a rune. Besides
// a single character, "\t" and "tab" are accepted for tab separated input.
func ParseSeparator(s string) (rune, error) {
	switch strings.ToLower(s) {
	case `\t`, "tab":
		return '\t', nil
	}
	if utf8.RuneCountInString(s) != 1 {
		return 0, inputErrorf("separator must be a single character, got %q", s)
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == '"' || r == '\r' || r == '\n' || r == utf8.RuneError {
		return 0, inputErrorf("illegal separator %q", s)
	}
	return r, nil
}

// ParseCSV extracts key/value entries from CSV input. Quoted fields (also
// containing separators or line breaks) are supported, empty lines are ignored.
func ParseCSV(input string, opts CSVOptions) ([]Entry, error) {
	if opts.KeyColumn < 0 || opts.PasswordColumn < 0 {
		return nil, inputErrorf("column numbers must be >= 0")
	}
	if opts.Separator == 0 {
		opts.Separator = ','
	}
	r := csv.NewReader(strings.NewReader(input))
	r.Comma = opts.Separator
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	var entries []Entry
	for first := true; ; first = false {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &InputError{Err: err}
		}
		if first && opts.SkipHeader {
			continue
		}
		line, _ := r.FieldPos(0)
		if opts.KeyColumn >= len(record) {
			return nil, inputErrorf("line %d: key column %d out of bounds (%d columns)", line, opts.KeyColumn, len(record))
		}
		if opts.PasswordColumn >= len(record) {
			return nil, inputErrorf("line %d: password column %d out of bounds (%d columns)", line, opts.PasswordColumn, len(record))
		}
		key := strings.TrimSpace(record[opts.KeyColumn])
		if key == "" {
			return nil, inputErrorf("line %d: empty key", line)
		}
		entries = append(entries, Entry{Key: key, Value: record[opts.PasswordColumn]})
	}
	if len(entries) == 0 {
		return nil, inputErrorf("no csv data provided")
	}
	return entries, nil
}

// EncryptEntries encrypts all entries and renders them as hiera YAML lines.
func EncryptEntries(entries []Entry, enc ValueEncrypter, output OutputType) (string, error) {
	var b strings.Builder
	for _, e := range entries {
		token, err := enc.Encrypt(e.Value)
		if err != nil {
			return "", err
		}
		b.WriteString(Format(e.Key, token, output))
		b.WriteByte('\n')
	}
	return b.String(), nil
}

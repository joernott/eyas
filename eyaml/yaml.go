package eyaml

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ValueEncrypter encrypts a single plain text value into an ENC[...] token.
// *Encryptor implements it.
type ValueEncrypter interface {
	Encrypt(plaintext string) (string, error)
}

// InputError marks errors caused by invalid user input (as opposed to
// encryption or server side failures).
type InputError struct {
	Err error
}

func (e *InputError) Error() string { return e.Err.Error() }
func (e *InputError) Unwrap() error { return e.Err }

func inputErrorf(format string, args ...any) error {
	return &InputError{Err: fmt.Errorf(format, args...)}
}

// YAMLStats reports what EncryptYAML did.
type YAMLStats struct {
	Encrypted int // values that were encrypted
	Skipped   int // values left untouched (booleans, nulls, already encrypted, lookup_options)
}

// encryptableTags are the scalar types whose values get encrypted. Booleans
// and nulls are configuration, not secrets, and encrypting them would turn
// them into strings.
var encryptableTags = map[string]bool{
	"!!str":       true,
	"!!int":       true,
	"!!float":     true,
	"!!timestamp": true,
}

// EncryptYAML encrypts every string or number value in a (hiera) YAML
// document and returns the resulting document. Structure, key order and
// comments are preserved; mapping keys are never encrypted. Values that are
// already encrypted, booleans, nulls and the hiera "lookup_options" section
// are left as they are. Multiple documents separated by "---" are supported.
func EncryptYAML(input string, enc ValueEncrypter, output OutputType) (string, YAMLStats, error) {
	var stats YAMLStats
	docs, err := parseYAML(input)
	if err != nil {
		return "", stats, err
	}

	w := &yamlWalker{enc: enc, output: output, blocks: map[string]string{}, stats: &stats}
	w.prefix, err = randomHex(8)
	if err != nil {
		return "", stats, err
	}
	for _, doc := range docs {
		if err := w.walk(doc, true, false); err != nil {
			return "", stats, err
		}
	}

	var buf bytes.Buffer
	if strings.HasPrefix(strings.TrimLeft(input, " \t\r\n"), "---") {
		buf.WriteString("---\n")
	}
	e := yaml.NewEncoder(&buf)
	e.SetIndent(2)
	for _, doc := range docs {
		if err := e.Encode(doc); err != nil {
			return "", stats, fmt.Errorf("encode yaml: %w", err)
		}
	}
	if err := e.Close(); err != nil {
		return "", stats, fmt.Errorf("encode yaml: %w", err)
	}
	return w.expandBlocks(buf.String()), stats, nil
}

// ValidateYAML checks that input is parseable YAML with at least one document.
func ValidateYAML(input string) error {
	_, err := parseYAML(input)
	return err
}

func parseYAML(input string) ([]*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(input))
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &InputError{Err: err}
		}
		if doc.Kind == 0 || (doc.Kind == yaml.DocumentNode && len(doc.Content) == 0) {
			continue // e.g. a document consisting of comments only
		}
		docs = append(docs, &doc)
	}
	if len(docs) == 0 {
		return nil, inputErrorf("no yaml data provided")
	}
	return docs, nil
}

type yamlWalker struct {
	enc    ValueEncrypter
	output OutputType
	prefix string
	blocks map[string]string // placeholder -> ENC token
	stats  *YAMLStats
}

// walk visits node. top is true for the root mapping of a document, flow is
// true inside flow collections ({...} or [...]) where block scalars are not
// allowed.
func (w *yamlWalker) walk(node *yaml.Node, top bool, flow bool) error {
	switch node.Kind {
	case yaml.DocumentNode:
		for _, c := range node.Content {
			if err := w.walk(c, true, flow); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		flow = flow || node.Style&yaml.FlowStyle != 0
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if top && key.Value == "lookup_options" {
				w.stats.Skipped++
				continue
			}
			if err := w.walk(value, false, flow); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		flow = flow || node.Style&yaml.FlowStyle != 0
		for _, c := range node.Content {
			if err := w.walk(c, false, flow); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		return w.encryptScalar(node, flow)
	}
	// Alias nodes point to an anchored node that is encrypted where it is defined.
	return nil
}

func (w *yamlWalker) encryptScalar(node *yaml.Node, flow bool) error {
	if !encryptableTags[node.ShortTag()] || IsEncrypted(node.Value) {
		w.stats.Skipped++
		return nil
	}
	token, err := w.enc.Encrypt(node.Value)
	if err != nil {
		return err
	}
	w.stats.Encrypted++
	node.Tag = "!!str"
	node.Style = 0
	if w.output == String || flow {
		node.Value = token
		return nil
	}
	// The YAML encoder cannot produce eyaml's folded 60 column layout, so a
	// unique plain placeholder is written and replaced afterwards.
	placeholder := fmt.Sprintf("eyas%sblock%06d", w.prefix, len(w.blocks))
	w.blocks[placeholder] = token
	node.Value = placeholder
	return nil
}

// expandBlocks replaces the placeholders with folded block scalars in the
// eyaml block layout:
//
//	key: >
//	  ENC[PKCS7,MIIBiQYJKoZIhvcNAQcDoIIBejCCAXYCAQAxggEhMIIBHQIBADAFMAACAQEw
//	  ...]
func (w *yamlWalker) expandBlocks(doc string) string {
	if len(w.blocks) == 0 {
		return doc
	}
	lines := strings.Split(doc, "\n")
	for i, line := range lines {
		pos := strings.Index(line, "eyas"+w.prefix+"block")
		if pos < 0 {
			continue
		}
		placeholder := line[pos : pos+len("eyas"+w.prefix+"block")+6]
		token, ok := w.blocks[placeholder]
		if !ok {
			continue
		}
		indent := strings.Repeat(" ", contentIndent(line[:pos]))
		body := indent + strings.Join(chunk(token, blockWidth), "\n"+indent)
		// eyaml's block regex needs ">" directly followed by a line break,
		// so a trailing comment is moved onto its own line above the entry.
		comment := ""
		if rest := strings.TrimSpace(line[pos+len(placeholder):]); rest != "" {
			comment = line[:len(line)-len(strings.TrimLeft(line, " "))] + rest + "\n"
		}
		lines[i] = comment + line[:pos] + ">\n" + body
	}
	return strings.Join(lines, "\n")
}

// contentIndent returns the indentation a block scalar needs when its
// indicator follows prefix, e.g. "  key: " or "- - ". It has to be deeper than
// the column of the innermost collection the value belongs to.
func contentIndent(prefix string) int {
	col := len(prefix) - len(strings.TrimLeft(prefix, " "))
	rest := prefix[col:]
	for strings.HasPrefix(rest, "- ") {
		col += 2
		rest = rest[2:]
	}
	return col + len(blockIndent)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

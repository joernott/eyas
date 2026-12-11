package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/joernott/eyas/eyaml"
	"github.com/rs/zerolog/log"
)

// PublicKeyFile is the name of the public key file eyaml uses and eyas
// expects in every key directory.
const PublicKeyFile = "public_key.pkcs7.pem"

// ErrUnknownKey is returned for key names that do not exist in the key dir.
var ErrUnknownKey = errors.New("unknown PKCS7 key")

// KeyStore gives access to the PKCS7 public keys below a directory. Every
// sub directory containing a public_key.pkcs7.pem is one key, named after the
// directory. The directory is read on every call, so keys can be added or
// removed without restarting eyas.
type KeyStore struct {
	Dir string
}

// List returns the sorted names of all usable keys.
func (k KeyStore) List() ([]string, error) {
	entries, err := os.ReadDir(k.Dir)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(k.Dir, e.Name(), PublicKeyFile)
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
			log.Warn().Str("id", "WRN00010").Str("path", filepath.Join(k.Dir, e.Name())).
				Msg("Ignoring key directory without a readable " + PublicKeyFile)
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// Encryptor loads the key with the given name. Names are checked so they can
// only refer to a direct sub directory of the key dir.
func (k KeyStore) Encryptor(name string) (*eyaml.Encryptor, error) {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return nil, fmt.Errorf("%w %q", ErrUnknownKey, name)
	}
	enc, err := eyaml.LoadPublicKey(filepath.Join(k.Dir, name, PublicKeyFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w %q", ErrUnknownKey, name)
	}
	if err != nil {
		return nil, fmt.Errorf("key %q: %w", name, err)
	}
	return enc, nil
}

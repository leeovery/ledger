// Package keys keeps a person's private keys, a file each in a keys folder.
package keys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"filippo.io/age"
)

// Folder is the path of a keys folder: one person's private keys, a file
// each, named for its key.
type Folder string

// Key is one of a person's private keys, an age post-quantum key, and the
// name it goes by.
type Key struct {
	name     string
	identity *age.HybridIdentity
}

// Name is the name the key goes by: its file's name, or empty for a key
// given beside the folder.
func (k Key) Name() string { return k.name }

// Identity is the key, as age opens a file with it.
func (k Key) Identity() *age.HybridIdentity { return k.identity }

// Recipient is the key's public half, to give out.
func (k Key) Recipient() string { return k.identity.Recipient().String() }

// Read is every key the folder holds, by name, then extra, the text of one
// more key given beside the folder, as LEDGER_KEY gives it, unless it is
// empty. A folder that doesn't exist holds no keys, and a file whose name
// starts with a dot, as .DS_Store does, is no key.
func (f Folder) Read(extra string) ([]Key, error) {
	entries, err := os.ReadDir(string(f))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the keys folder: %w", err)
	}
	var held []Key
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		k, err := f.read(e.Name())
		if err != nil {
			return nil, err
		}
		held = append(held, k)
	}
	if strings.TrimSpace(extra) == "" {
		return held, nil
	}
	identity, err := parse(extra)
	if err != nil {
		return nil, fmt.Errorf("read the key given beside the keys folder: %w", err)
	}
	return append(held, Key{identity: identity}), nil
}

func (f Folder) read(name string) (Key, error) {
	path := filepath.Join(string(f), name)
	text, err := os.ReadFile(path)
	if err != nil {
		return Key{}, fmt.Errorf("read a key: %w", err)
	}
	identity, err := parse(string(text))
	if err != nil {
		return Key{}, fmt.Errorf("read the key %s: %w", path, err)
	}
	return Key{name: name, identity: identity}, nil
}

// parse reads the text of one key, comment lines and all. Its errors never
// quote the text, which is secret.
func parse(text string) (*age.HybridIdentity, error) {
	ids, err := age.ParseIdentities(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	if len(ids) != 1 {
		return nil, fmt.Errorf("it holds %d keys, where a key file holds one", len(ids))
	}
	identity, ok := ids[0].(*age.HybridIdentity)
	if !ok {
		return nil, errors.New("it isn't an age post-quantum key, which starts AGE-SECRET-KEY-PQ-1")
	}
	return identity, nil
}

// names are those a key can take: each becomes a file's name.
var names = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// New makes a key named name in the folder, readable by its owner alone, and
// makes the folder where there is none. It refuses a name a key in the folder
// already has.
func (f Folder) New(name string) (Key, error) {
	if !names.MatchString(name) {
		return Key{}, fmt.Errorf("a key can't be named %q: a name is letters, digits, dots, hyphens and underscores, starting with a letter or digit", name)
	}
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		return Key{}, fmt.Errorf("make the key %s: %w", name, err)
	}
	if err := os.MkdirAll(string(f), 0o700); err != nil {
		return Key{}, fmt.Errorf("make the key %s: %w", name, err)
	}
	if err := writeNew(filepath.Join(string(f), name), []byte(identity.String()+"\n")); err != nil {
		return Key{}, fmt.Errorf("make the key %s: %w", name, err)
	}
	return Key{name: name, identity: identity}, nil
}

// writeNew writes data to a file at path that mustn't exist yet, readable by
// its owner alone. A write that fails leaves no file.
func writeNew(path string, data []byte) (err error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(path))
		}
	}()
	_, err = file.Write(data)
	return errors.Join(err, file.Sync(), file.Close())
}

// Package keys keeps a person's private keys, a file each in a keys folder.
package keys

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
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

// Held is what a machine holds: its keys, and the files in its keys folder
// that hold no key it can use, each with why.
type Held struct {
	Keys    []Key
	Skipped []Skipped
}

// Identities are the keys held, as age opens a file with them.
func (h Held) Identities() []age.Identity {
	ids := make([]age.Identity, len(h.Keys))
	for i, k := range h.Keys {
		ids[i] = k.identity
	}
	return ids
}

// Skipped is a file in the keys folder that holds no key Ledger can use, as a
// README or an editor's backup doesn't.
type Skipped struct {
	Name string // the file's name
	Err  error  // why; it never quotes the file, which may be secret
}

// GivenError is a key given beside the keys folder that isn't one
// post-quantum key.
type GivenError struct {
	Why error // it never quotes the key
}

func (e *GivenError) Error() string {
	return "the key given beside the keys folder isn't one Ledger can use: " + e.Why.Error()
}

func (e *GivenError) Unwrap() error { return e.Why }

// Given is the text of one more key, given beside the keys folder, as
// LEDGER_KEY gives it. However it is printed or logged, it shows nothing of
// the key.
type Given string

// String names the key given, never showing it.
func (Given) String() string { return "the key given beside the keys folder" }

// Format prints the key given as String names it, whatever the verb.
func (g Given) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, g.String()) }

// LogValue keeps the key given out of a log line.
func (g Given) LogValue() slog.Value { return slog.StringValue(g.String()) }

// Made reports whether the folder is there: a machine with no key yet has
// none until its first key is made, or it is made by hand to bring one in.
func (f Folder) Made() bool {
	info, err := os.Stat(string(f))
	return err == nil && info.IsDir()
}

// Read is every key the folder holds, by name, then extra, one more key
// given beside the folder, unless it is blank. A file that isn't one
// post-quantum key is skipped, and Held says why, so the folder's other
// keys still work. Folders, and files whose names start with a dot, as
// .DS_Store does, are passed over without a word. A folder that doesn't
// exist holds no keys. An extra key that isn't one is refused: the error is
// a *GivenError.
func (f Folder) Read(extra Given) (Held, error) {
	entries, err := os.ReadDir(string(f))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Held{}, fmt.Errorf("read the keys folder: %w", err)
	}
	var held Held
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		identity, err := f.read(e.Name())
		if err != nil {
			held.Skipped = append(held.Skipped, Skipped{Name: e.Name(), Err: err})
			continue
		}
		held.Keys = append(held.Keys, Key{name: e.Name(), identity: identity})
	}
	text := strings.TrimSpace(string(extra))
	if text == "" {
		return held, nil
	}
	identity, err := parse(text)
	if err != nil {
		return Held{}, &GivenError{Why: err}
	}
	held.Keys = append(held.Keys, Key{identity: identity})
	return held, nil
}

// read is the key in the folder's file called name.
func (f Folder) read(name string) (*age.HybridIdentity, error) {
	text, err := os.ReadFile(filepath.Join(string(f), name))
	if err != nil {
		return nil, err
	}
	return parse(string(text))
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

// names are those a key can take: each becomes a file's name, in a keys
// folder and among a project's access files.
var names = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckName refuses a name a key can't take.
func CheckName(name string) error {
	if !names.MatchString(name) {
		return fmt.Errorf("a key can't be named %q: a name is letters, digits, dots, hyphens and underscores, starting with a letter or digit", name)
	}
	return nil
}

// New makes a key named name in the folder, readable by its owner alone, and
// makes the folder where there is none. It refuses a name CheckName refuses,
// or one a key in the folder already has.
func (f Folder) New(name string) (Key, error) {
	if err := CheckName(name); err != nil {
		return Key{}, err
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

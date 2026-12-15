// Package atomicfile replaces files whole, and removes them, together.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// File is a file's new text, and the permissions it takes; or, where Remove
// is set, a file to remove.
type File struct {
	Path   string
	Data   []byte
	Perm   os.FileMode
	Remove bool
}

// PermOf is the permissions of the file at path, for a text that replaces
// it, or the usual ones for a new file where there is none.
func PermOf(path string) os.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return 0o644
}

// Write replaces path with data. A reader sees the old file or the new one,
// never part of either.
func Write(path string, data []byte, perm os.FileMode) error {
	return WriteAll([]File{{Path: path, Data: data, Perm: perm}})
}

// WriteAll replaces each file whole, or removes it, in order. It writes
// every new text beside its file, synced, before it puts any in place or
// removes any, so a failure while writing them changes nothing, and says
// so. A failure while putting them in place leaves those before it changed,
// and names them.
func WriteAll(files []File) error {
	staged := make([]string, len(files)) // where each text was written; "" for a file to remove
	for i, f := range files {
		if f.Remove {
			continue
		}
		tmp, err := stage(f)
		if err != nil {
			return fmt.Errorf("replace %s: %w; nothing was changed", f.Path, errors.Join(err, discard(staged)))
		}
		staged[i] = tmp
	}
	for i, f := range files {
		if err := place(f, staged[i]); err != nil {
			return fmt.Errorf("%s %s: %w; %s", f.verb(), f.Path, errors.Join(err, discard(staged[i:])), changed(files[:i]))
		}
	}
	return nil
}

// place puts f's text, staged at tmp, in place, or removes f.
func place(f File, tmp string) error {
	if f.Remove {
		return os.Remove(f.Path)
	}
	return os.Rename(tmp, f.Path)
}

// verb is what WriteAll does to f.
func (f File) verb() string {
	if f.Remove {
		return "remove"
	}
	return "replace"
}

// stage writes f's text beside it, synced, and gives where.
func stage(f File) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(f.Path), "."+filepath.Base(f.Path)+".*")
	if err != nil {
		return "", err
	}
	if err := fill(tmp, f.Data, f.Perm); err != nil {
		return "", errors.Join(err, os.Remove(tmp.Name()))
	}
	return tmp.Name(), nil
}

func fill(f *os.File, data []byte, perm os.FileMode) error {
	_, err := f.Write(data)
	return errors.Join(err, f.Chmod(perm), f.Sync(), f.Close())
}

func discard(staged []string) error {
	var errs []error
	for _, tmp := range staged {
		if tmp != "" {
			errs = append(errs, os.Remove(tmp))
		}
	}
	return errors.Join(errs...)
}

// changed words the files already put in place or removed.
func changed(files []File) string {
	if len(files) == 0 {
		return "nothing was changed"
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return "changed before it, and nothing after: " + strings.Join(paths, ", ")
}

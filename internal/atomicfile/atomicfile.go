// Package atomicfile replaces files whole.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// File is a file's new text, and the permissions it takes.
type File struct {
	Path string
	Data []byte
	Perm os.FileMode
}

// Write replaces path with data. A reader sees the old file or the new one,
// never part of either.
func Write(path string, data []byte, perm os.FileMode) error {
	return WriteAll([]File{{Path: path, Data: data, Perm: perm}})
}

// WriteAll replaces each file whole, in order. It writes every file's new
// text beside it, synced, before it puts any in place, so a failure while
// writing them changes nothing, and says so. A failure while putting them in
// place leaves those before it replaced, and names them.
func WriteAll(files []File) error {
	staged := make([]string, 0, len(files))
	for _, f := range files {
		tmp, err := stage(f)
		if err != nil {
			return fmt.Errorf("replace %s: %w; nothing was changed", f.Path, errors.Join(err, discard(staged)))
		}
		staged = append(staged, tmp)
	}
	for i, f := range files {
		if err := os.Rename(staged[i], f.Path); err != nil {
			return fmt.Errorf("replace %s: %w; %s", f.Path, errors.Join(err, discard(staged[i:])), replaced(files[:i]))
		}
	}
	return nil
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
		errs = append(errs, os.Remove(tmp))
	}
	return errors.Join(errs...)
}

// replaced words the files already put in place.
func replaced(files []File) string {
	if len(files) == 0 {
		return "nothing was changed"
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return "replaced before it, and nothing after: " + strings.Join(paths, ", ")
}

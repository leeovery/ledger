package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Exclude keeps the file at path, from the repository's root, out of what
// git adds, by a rule in the repository's own exclude file, info/exclude,
// which no commit holds: added once, where it isn't there already. path
// holds nothing a rule reads as a pattern.
func (r Repo) Exclude(ctx context.Context, path string) error {
	file, text, err := r.excludes(ctx)
	if err != nil {
		return err
	}
	rule := "/" + path
	if slices.Contains(strings.Fields(string(text)), rule) {
		return nil
	}
	if len(text) > 0 && text[len(text)-1] != '\n' {
		text = append(text, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, append(text, rule+"\n"...), 0o644)
}

// Unexclude takes out the rule Exclude added for path, every other line of
// the exclude file kept as it was; nothing where the rule isn't there.
func (r Repo) Unexclude(ctx context.Context, path string) error {
	file, text, err := r.excludes(ctx)
	if err != nil || len(text) == 0 {
		return err
	}
	rule := "/" + path
	kept := strings.Join(slices.DeleteFunc(strings.SplitAfter(string(text), "\n"), func(line string) bool { return strings.TrimSpace(line) == rule }), "")
	if kept == string(text) {
		return nil
	}
	return os.WriteFile(file, []byte(kept), 0o644)
}

// excludes is the repository's own exclude file, info/exclude, and its
// text: none where there is no such file yet.
func (r Repo) excludes(ctx context.Context) (string, []byte, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if err != nil {
		return "", nil, err
	}
	file := strings.TrimSpace(string(out))
	text, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	return file, text, nil
}

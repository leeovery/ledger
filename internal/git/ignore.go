package git

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// IgnoreRule is a rule git ignores a path by: the file it is set in, as git
// names it, its line there, and its pattern.
type IgnoreRule struct {
	Source  string
	Line    int
	Pattern string
}

// IgnoredBy is the rule git ignores each of paths by, each from the
// repository's root. A path git tracks, or no rule ignores, is left out.
func (r Repo) IgnoredBy(ctx context.Context, paths []string) (map[string]IgnoreRule, error) {
	return r.ignoreRules(ctx, paths)
}

// FolderIgnoredBy is the rule git ignores the folder dir by, from the
// repository's root, so that a file added in it would be ignored, whatever
// git tracks there already; false where no rule does.
func (r Repo) FolderIgnoredBy(ctx context.Context, dir string) (IgnoreRule, bool, error) {
	asked := strings.TrimSuffix(dir, "/") + "/" // a rule for folders alone matches only a path ending in /
	rules, err := r.ignoreRules(ctx, []string{asked}, "--no-index")
	rule, ok := rules[asked]
	return rule, ok, err
}

// IgnoredFiles are the files under paths, each from the repository's root,
// that git ignores and doesn't track, in the order git lists them.
func (r Repo) IgnoredFiles(ctx context.Context, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out, err := r.git(ctx, append([]string{"ls-files", "--others", "--ignored", "--exclude-standard", "--full-name", "-z", "--"}, pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range bytes.SplitSeq(out, []byte{0}) {
		if len(f) > 0 {
			files = append(files, string(f))
		}
	}
	return files, nil
}

// ignoreRules asks git check-ignore, given flags, which rule ignores each of
// paths. It reads the paths from stdin, as it takes no literal pathspec, and
// leaves out a path whose last matching rule is a negation, which lets it
// in, though git prints that rule too.
func (r Repo) ignoreRules(ctx context.Context, paths []string, flags ...string) (map[string]IgnoreRule, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	stdin := []byte(strings.Join(paths, "\x00") + "\x00")
	out, ok, err := r.queryWith(ctx, stdin, append([]string{"check-ignore", "--verbose", "--stdin", "-z"}, flags...)...)
	if !ok {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields)%4 != 0 {
		return nil, fmt.Errorf("git check-ignore printed %q, not a source, a line, a pattern and a path for each", out)
	}
	rules := make(map[string]IgnoreRule)
	for i := 0; i < len(fields); i += 4 {
		line, err := strconv.Atoi(fields[i+1])
		if err != nil {
			return nil, fmt.Errorf("git check-ignore printed %q as a rule's line: %w", fields[i+1], err)
		}
		if !strings.HasPrefix(fields[i+2], "!") {
			rules[fields[i+3]] = IgnoreRule{Source: fields[i], Line: line, Pattern: fields[i+2]}
		}
	}
	return rules, nil
}

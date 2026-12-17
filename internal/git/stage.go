package git

import (
	"context"
	"strings"
)

// Renormalize stages each file git tracks under paths, each from the
// repository's root, cleaned afresh by the filters its attributes name, as
// git add --renormalize does: so a file whose filter changed is staged as
// the filter now stores it, though it is unchanged on disk.
func (r Repo) Renormalize(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.git(ctx, append([]string{"add", "--renormalize", "--"}, pathspecs(paths)...)...)
	return err
}

// Stage stages each file under paths, each from the repository's root, as
// git add does: through the filters its attributes name, and a file git
// doesn't track yet as well.
func (r Repo) Stage(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.git(ctx, append([]string{"add", "--"}, pathspecs(paths)...)...)
	return err
}

// StageRemoved stages the removal of each file under paths, each from the
// repository's root, that the working tree no longer holds, as git rm
// --cached does: a path the index doesn't hold is passed over.
func (r Repo) StageRemoved(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.git(ctx, append([]string{"rm", "--cached", "--quiet", "--ignore-unmatch", "--"}, pathspecs(paths)...)...)
	return err
}

// Staged are the files under paths, each from the repository's root, that
// the index holds otherwise than HEAD does, added, changed or removed, in
// order: what the next commit changes there. With no commit yet, every
// file staged there.
func (r Repo) Staged(ctx context.Context, paths []string) ([]string, error) {
	out, err := r.git(ctx, append([]string{"diff", "--cached", "--name-only", "--no-renames", "-z", "--"}, pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

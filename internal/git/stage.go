package git

import "context"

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

// Untrack takes each file under paths, each from the repository's root, out
// of the index, leaving it on disk where it is there, as git rm --cached
// does, whatever the index held of it. A path the index doesn't hold is
// passed over.
func (r Repo) Untrack(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.git(ctx, append([]string{"rm", "--cached", "-r", "-f", "-q", "--ignore-unmatch", "--"}, pathspecs(paths)...)...)
	return err
}

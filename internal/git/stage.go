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

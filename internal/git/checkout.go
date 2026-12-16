package git

import "context"

// CheckOut writes each file at paths, each from the repository's root, out
// of the index, through the filters its attributes name, as git checkout --
// does. Git passes over a file whose stat matches what the index records,
// however its filter would write it now, so a file to write afresh is
// removed first.
func (r Repo) CheckOut(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.git(ctx, append([]string{"checkout", "--"}, pathspecs(paths)...)...)
	return err
}

package git

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// SavedIndex is what the index held under some paths when SaveIndex read
// it, every stage of each path, for RestoreIndex to put back.
type SavedIndex struct {
	paths []string
	// listed is the entries, as git ls-files --stage -z lists them, which is
	// a form git update-index --index-info reads.
	listed []byte
}

// SaveIndex is what the index holds under paths, each from the
// repository's root.
func (r Repo) SaveIndex(ctx context.Context, paths []string) (SavedIndex, error) {
	listed, err := r.listStages(ctx, paths)
	if err != nil {
		return SavedIndex{}, err
	}
	return SavedIndex{paths: paths, listed: listed}, nil
}

// RestoreIndex puts the index under s's paths back as s holds it: each path
// there now, or then, is taken out, every stage, and s's entries put in, in
// one write of the index, so it lands whole or not at all. Where the index
// there is as s holds it already, it writes nothing, so it needs no lock on
// the index. The files on disk are left as they are.
func (r Repo) RestoreIndex(ctx context.Context, s SavedIndex) error {
	if len(s.paths) == 0 {
		return nil
	}
	now, err := r.listStages(ctx, s.paths)
	if err != nil || bytes.Equal(now, s.listed) {
		return err
	}
	var in bytes.Buffer
	taken := make(map[string]bool)
	for _, e := range append(entries(now), entries(s.listed)...) {
		if !taken[e.path] && len(e.meta) == 3 {
			taken[e.path] = true
			// Mode 0 takes the path out, every stage; the id's zeros are as
			// long as the repository's ids.
			fmt.Fprintf(&in, "0 %s\t%s\x00", strings.Repeat("0", len(e.meta[1])), e.path)
		}
	}
	if len(taken) == 0 {
		return nil
	}
	in.Write(s.listed)
	_, err = r.gitWith(ctx, in.Bytes(), "update-index", "-z", "--index-info")
	return err
}

// listStages is every entry the index holds under paths, every stage, as
// git ls-files --stage -z lists them.
func (r Repo) listStages(ctx context.Context, paths []string) ([]byte, error) {
	return r.git(ctx, append([]string{"ls-files", "--stage", "--full-name", "-z", "--"}, pathspecs(paths)...)...)
}

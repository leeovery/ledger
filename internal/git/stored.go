package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Stored is what git last stored of each file under a folder: what the
// index holds of it, or where a merge left it unmerged, what each side
// holds; and what HEAD holds. It reads them again whenever the index file
// has changed on disk since, so a git command of many steps, as a rebase
// is, never reads an index one of its steps has since replaced, as a
// long-running git cat-file would. It is for one goroutine.
type Stored struct {
	repo  Repo
	dir   string
	index string // the index file's path, once asked
	// seen is the index file as it was when the versions were last read:
	// nil where there was none.
	seen   fs.FileInfo
	read   bool                // the versions have been read
	ids    map[string][]string // the blobs of each file, by path, as Versions orders them
	merged map[string]bool     // whether the index holds each file merged, by path
	blobs  map[string][]byte   // each blob read, by id
}

// StoredUnder is what git last stored of each file under dir, from the
// repository's root, read as Versions asks for it.
func (r Repo) StoredUnder(dir string) *Stored {
	return &Stored{repo: r, dir: dir, blobs: make(map[string][]byte)}
}

// Versions are what git last stored of the file at p, from the root, each
// version once, the one to keep lines from first: what the index holds of
// it, read as the index is now, or where a merge left it unmerged, what
// each side holds, ours then theirs; then what HEAD holds. A path git
// stores nothing at has none.
func (s *Stored) Versions(ctx context.Context, p string) ([][]byte, error) {
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	versions := make([][]byte, len(s.ids[p]))
	for i, id := range s.ids[p] {
		versions[i] = s.blobs[id]
	}
	return versions, nil
}

// InIndex reports whether the index holds the file at p, from the root, for
// git checkout -- to check out: not where a merge left it unmerged, nor
// where only HEAD holds it.
func (s *Stored) InIndex(ctx context.Context, p string) (bool, error) {
	if err := s.refresh(ctx); err != nil {
		return false, err
	}
	return s.merged[p], nil
}

// Gone are what git last stored of each file under the folder that is gone
// from the work tree, as a file moved there leaves it: each path's versions,
// as Versions gives them, the paths in order, each version once.
func (s *Stored) Gone(ctx context.Context) ([][]byte, error) {
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	var versions [][]byte
	seen := make(map[string]bool)
	for _, p := range slices.Sorted(maps.Keys(s.ids)) {
		gone, err := goneFrom(filepath.Join(s.repo.Dir, filepath.FromSlash(p)))
		if err != nil {
			return nil, err
		}
		if !gone {
			continue
		}
		for _, id := range s.ids[p] {
			if !seen[id] {
				seen[id] = true
				versions = append(versions, s.blobs[id])
			}
		}
	}
	return versions, nil
}

// goneFrom reports whether nothing is at p on disk: no file, or a file
// where a folder of the path was.
func goneFrom(p string) (bool, error) {
	_, err := os.Lstat(p)
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return true, nil
	default:
		return false, err
	}
}

// refresh reads the versions again where the index file has changed since
// they were read, and reads each blob not yet read. The index file is
// looked at before the index is read, so an index that changes in between
// is read again the next time.
func (s *Stored) refresh(ctx context.Context) error {
	if s.index == "" {
		p, err := s.repo.indexFile(ctx)
		if err != nil {
			return err
		}
		s.index = p
	}
	now, err := os.Stat(s.index)
	if errors.Is(err, fs.ErrNotExist) {
		now, err = nil, nil
	}
	if err != nil {
		return err
	}
	if s.read && sameFile(s.seen, now) {
		return nil
	}
	ids, merged, err := s.repo.storedIDs(ctx, s.dir)
	if err != nil {
		return err
	}
	if err := s.readBlobs(ctx, ids); err != nil {
		return err
	}
	s.seen, s.ids, s.merged, s.read = now, ids, merged, true
	return nil
}

// readBlobs reads each blob of ids not yet read.
func (s *Stored) readBlobs(ctx context.Context, ids map[string][]string) error {
	var unread []string
	for _, of := range ids {
		for _, id := range of {
			if _, ok := s.blobs[id]; !ok {
				unread = append(unread, id)
			}
		}
	}
	data, err := s.repo.blobs(ctx, unread)
	if err != nil {
		return err
	}
	for _, id := range unread {
		d, ok := data[id]
		if !ok {
			return fmt.Errorf("git cat-file printed nothing for the blob %s", id)
		}
		s.blobs[id] = d
	}
	return nil
}

// sameFile reports whether the index file now is the one seen: none either
// time, or one file, unchanged in size and in when it was written. Git
// writes a new index to a file of its own and renames it into place, so a
// written index is a different file.
func sameFile(seen, now fs.FileInfo) bool {
	if seen == nil || now == nil {
		return seen == nil && now == nil
	}
	return os.SameFile(seen, now) && seen.Size() == now.Size() && seen.ModTime().Equal(now.ModTime())
}

// indexFile is the path of the index file git reads: the checkout's own,
// or the one GIT_INDEX_FILE names.
func (r Repo) indexFile(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	p := strings.TrimSuffix(string(out), "\n")
	if p == "" {
		return "", fmt.Errorf("git rev-parse printed %q, not the index file's path", out)
	}
	return p, nil
}

// storedIDs are the blobs of the regular files under dir that git last
// stored, by path, as Versions orders them, and which of the files the
// index holds merged.
func (r Repo) storedIDs(ctx context.Context, dir string) (ids map[string][]string, merged map[string]bool, err error) {
	staged, err := r.indexEntries(ctx, []string{dir})
	if err != nil {
		return nil, nil, err
	}
	ids, merged = make(map[string][]string), make(map[string]bool)
	add := func(p, id string) {
		if !slices.Contains(ids[p], id) {
			ids[p] = append(ids[p], id)
		}
	}
	for _, e := range staged {
		// mode, blob, stage: a path is listed at stage 0, or, unmerged, at
		// stages 1 to 3, base, ours and theirs, in that order
		if len(e.meta) == 3 && regularFile(e.meta[0]) && e.meta[2] != "1" {
			add(e.path, e.meta[1])
			merged[e.path] = e.meta[2] == "0"
		}
	}
	head, ok, err := r.Commit(ctx, "HEAD")
	if err != nil || !ok {
		return ids, merged, err
	}
	l, err := r.commitListing(ctx, head, []string{dir})
	if err != nil {
		return nil, nil, err
	}
	for _, b := range l.files {
		add(b.path, b.id)
	}
	return ids, merged, nil
}

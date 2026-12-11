package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// errNotRead is a file a tree lists but was made without reading.
var errNotRead = errors.New("its tree was made without reading it")

// Tree is the files the index or a commit holds, as an fs.FS whose paths
// start at the repository's root. Every regular file listed is there; those
// read when the tree was made can be opened and read, and reading any other
// fails. Links and submodules are left out.
type Tree struct {
	files map[string]treeFile
	dirs  map[string]map[string]bool // each folder's children, true for a folder
}

type treeFile struct {
	data []byte
	read bool
}

// blob is a file a listing names, and its blob's id.
type blob struct {
	path, id string
}

// IndexTree is the files under paths, each from the repository's root, that
// the index holds: what the next commit holds. It reads those want accepts.
func (r Repo) IndexTree(ctx context.Context, paths []string, want func(path string) bool) (Tree, error) {
	if len(paths) == 0 {
		return newTree(), nil
	}
	args := []string{"ls-files", "--stage", "--full-name", "-z", "--"}
	for _, p := range paths {
		args = append(args, ":(top,literal)"+p)
	}
	out, err := r.git(ctx, args...)
	if err != nil {
		return Tree{}, err
	}
	var listed []blob
	for _, e := range entries(out) {
		// mode, blob, stage: an unmerged path's stages are left out
		if len(e.meta) == 3 && e.meta[2] == "0" && regular(e.meta[0]) {
			listed = append(listed, blob{path: e.path, id: e.meta[1]})
		}
	}
	return r.tree(ctx, listed, want)
}

// CommitTree is the files under paths, each from the repository's root, that
// the commit holds. It reads those want accepts.
func (r Repo) CommitTree(ctx context.Context, commit string, paths []string, want func(path string) bool) (Tree, error) {
	if len(paths) == 0 {
		return newTree(), nil
	}
	out, err := r.git(ctx, append([]string{"ls-tree", "-r", "--full-tree", "-z", "--end-of-options", commit}, paths...)...)
	if err != nil {
		return Tree{}, err
	}
	var listed []blob
	for _, e := range entries(out) {
		// mode, type, blob
		if len(e.meta) == 3 && e.meta[1] == "blob" && regular(e.meta[0]) {
			listed = append(listed, blob{path: e.path, id: e.meta[2]})
		}
	}
	return r.tree(ctx, listed, want)
}

// Join is the files t holds and those o holds, as one tree; a file both
// hold is o's.
func (t Tree) Join(o Tree) Tree {
	joined := newTree()
	for _, from := range []Tree{t, o} {
		for p, f := range from.files {
			joined.files[p] = f
			joined.addParents(p)
		}
	}
	return joined
}

func newTree() Tree {
	return Tree{files: make(map[string]treeFile), dirs: map[string]map[string]bool{".": {}}}
}

// regular reports whether a listing's mode is a file's, not a link's or a
// submodule's.
func regular(mode string) bool {
	return mode == "100644" || mode == "100755"
}

func (r Repo) tree(ctx context.Context, listed []blob, want func(path string) bool) (Tree, error) {
	var ids []string
	for _, b := range listed {
		if want(b.path) {
			ids = append(ids, b.id)
		}
	}
	data, err := r.blobs(ctx, ids)
	if err != nil {
		return Tree{}, err
	}
	t := newTree()
	for _, b := range listed {
		if !fs.ValidPath(b.path) || b.path == "." {
			return Tree{}, fmt.Errorf("git listed %q, not a file's path from the repository's root", b.path)
		}
		f := treeFile{}
		if want(b.path) {
			d, ok := data[b.id]
			if !ok {
				return Tree{}, fmt.Errorf("git cat-file printed nothing for %s, the blob of %s", b.id, b.path)
			}
			f = treeFile{data: d, read: true}
		}
		t.files[b.path] = f
		t.addParents(b.path)
	}
	return t, nil
}

// addParents records each folder above p, and what each holds.
func (t Tree) addParents(p string) {
	for child, isDir := p, false; child != "."; child, isDir = path.Dir(child), true {
		dir := path.Dir(child)
		if t.dirs[dir] == nil {
			t.dirs[dir] = make(map[string]bool)
		}
		t.dirs[dir][path.Base(child)] = isDir
	}
}

// blobs are the contents of the blobs ids name, read in one run of git.
func (r Repo) blobs(ctx context.Context, ids []string) (map[string][]byte, error) {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) == 0 {
		return nil, nil
	}
	out, err := r.gitWith(ctx, []byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return readBatch(out)
}

// readBatch reads what git cat-file --batch printed: for each blob, a line
// of its id, its type and its size, then its contents and a newline.
func readBatch(out []byte) (map[string][]byte, error) {
	data := make(map[string][]byte)
	for len(out) > 0 {
		header, rest, ok := bytes.Cut(out, []byte("\n"))
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("git cat-file printed %q, not a blob's id, type and size", header)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || len(rest) < size+1 {
			return nil, fmt.Errorf("git cat-file printed %q, then less than its size", header)
		}
		data[fields[0]] = rest[:size:size]
		out = rest[size+1:]
	}
	return data, nil
}

// entry is one of a listing's entries, from git's -z output: the fields
// before its tab, and its path.
type entry struct {
	meta []string
	path string
}

func entries(out []byte) []entry {
	var list []entry
	for item := range bytes.SplitSeq(out, []byte{0}) {
		meta, p, ok := bytes.Cut(item, []byte("\t"))
		if ok {
			list = append(list, entry{meta: strings.Fields(string(meta)), path: string(p)})
		}
	}
	return list
}

// Open opens the file or folder at name.
func (t Tree) Open(name string) (fs.File, error) {
	info, err := t.Stat(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.Unwrap(err)}
	}
	if info.IsDir() {
		entries, _ := t.ReadDir(name) // a folder Stat found always lists
		return &openDir{info: info, entries: entries}, nil
	}
	f := t.files[name]
	if !f.read {
		return &openFile{info: info, err: &fs.PathError{Op: "read", Path: name, Err: errNotRead}}, nil
	}
	return &openFile{info: info, r: bytes.NewReader(f.data)}, nil
}

// Stat describes the file or folder at name.
func (t Tree) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	if f, ok := t.files[name]; ok {
		return fileInfo{name: path.Base(name), size: int64(len(f.data))}, nil
	}
	if _, ok := t.dirs[name]; ok {
		return fileInfo{name: path.Base(name), dir: true}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

// ReadFile is the file at name's contents.
func (t Tree) ReadFile(name string) ([]byte, error) {
	if _, err := t.Stat(name); err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: errors.Unwrap(err)}
	}
	f, ok := t.files[name]
	switch {
	case !ok:
		return nil, &fs.PathError{Op: "read", Path: name, Err: errors.New("is a folder")}
	case !f.read:
		return nil, &fs.PathError{Op: "read", Path: name, Err: errNotRead}
	}
	return bytes.Clone(f.data), nil
}

// ReadDir is what the folder at name holds, sorted by name.
func (t Tree) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	children, ok := t.dirs[name]
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	list := make([]fs.DirEntry, 0, len(children))
	for _, child := range slices.Sorted(maps.Keys(children)) {
		info, _ := t.Stat(path.Join(name, child)) // each child is listed
		list = append(list, fs.FileInfoToDirEntry(info))
	}
	return list, nil
}

type fileInfo struct {
	name string
	size int64
	dir  bool
}

func (i fileInfo) Name() string       { return i.name }
func (i fileInfo) Size() int64        { return i.size }
func (i fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) IsDir() bool        { return i.dir }
func (i fileInfo) Sys() any           { return nil }

func (i fileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

type openFile struct {
	info fs.FileInfo
	r    *bytes.Reader
	err  error // why it can't be read, if it can't
}

func (f *openFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *openFile) Close() error               { return nil }

func (f *openFile) Read(b []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.r.Read(b)
}

type openDir struct {
	info    fs.FileInfo
	entries []fs.DirEntry
	next    int
}

func (d *openDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *openDir) Close() error               { return nil }

func (d *openDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.Name(), Err: errors.New("is a folder")}
}

// ReadDir reads the folder's next n entries, or all those left where n is 0
// or less, as fs.ReadDirFile says.
func (d *openDir) ReadDir(n int) ([]fs.DirEntry, error) {
	left := d.entries[d.next:]
	if n <= 0 {
		d.next = len(d.entries)
		return left, nil
	}
	if len(left) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(left))
	d.next += n
	return left[:n], nil
}

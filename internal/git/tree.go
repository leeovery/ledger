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
// fails. A link Follow follows to a regular file the tree lists is there as
// that file; other links, and submodules, are left out of the fs.FS, but
// Holds counts them, and Links says where each such link leads.
type Tree struct {
	files   map[string]treeFile
	dirs    map[string]map[string]bool // each folder's children, true for a folder
	held    map[string]bool            // every path listed, files, links and submodules, true for a submodule
	links   map[string]Link            // the links listed that lead to no file, by their paths
	through map[string]string          // the file each link listed as one leads to, by the link's path
}

type treeFile struct {
	data []byte
	read bool
	blob string // the id of the blob git listed it with; "" for a file written in
}

// blob is a file a listing names, and its blob's id.
type blob struct {
	path, id string
}

// IndexTree is the files under paths, each from the repository's root, "."
// for all of it, that the index holds: what the next commit holds. It reads
// those want accepts. A link to a file in the index is listed as that file,
// as Tree says.
func (r Repo) IndexTree(ctx context.Context, paths []string, want func(path string) bool) (Tree, error) {
	return r.listedTree(ctx, func(paths []string) (listing, error) { return r.indexListing(ctx, paths) }, paths, want)
}

// listing is what git listed under some paths: the regular files, the
// links, and every other path listed, links and submodules, true for a
// submodule.
type listing struct {
	files, links []blob
	others       map[string]bool
}

// indexListing is what the index holds under paths.
func (r Repo) indexListing(ctx context.Context, paths []string) (listing, error) {
	staged, err := r.indexEntries(ctx, paths)
	if err != nil {
		return listing{}, err
	}
	l := listing{others: make(map[string]bool)}
	for _, e := range staged {
		// mode, blob, stage: an unmerged path's stages are left out
		if len(e.meta) == 3 && e.meta[2] == "0" {
			l.add(e.meta[0], e.meta[1], e.path)
		}
	}
	return l, nil
}

// indexEntries are the index's entries under paths, each unmerged path's
// stages among them, in order.
func (r Repo) indexEntries(ctx context.Context, paths []string) ([]entry, error) {
	out, err := r.git(ctx, append([]string{"ls-files", "--stage", "--full-name", "-z", "--"}, pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	return entries(out), nil
}

// add puts a path listed, of the mode and blob, where it belongs.
func (l *listing) add(mode, id, p string) {
	switch {
	case regularFile(mode):
		l.files = append(l.files, blob{path: p, id: id})
		return
	case mode == symlink:
		l.links = append(l.links, blob{path: p, id: id})
	}
	l.others[p] = mode == gitlink
}

// listedTree is the tree of what list lists under paths, reading those
// want accepts, each link followed as Follow says, through what list lists.
func (r Repo) listedTree(ctx context.Context, list func(paths []string) (listing, error), paths []string, want func(path string) bool) (Tree, error) {
	if len(paths) == 0 {
		return newTree(), nil
	}
	l, err := list(paths)
	if err != nil {
		return Tree{}, err
	}
	look := &listLookup{r: r, list: list, ids: byPath(l.links)}
	links := make([]string, len(l.links))
	for i, b := range l.links {
		links[i] = b.path
	}
	f, err := Follow(ctx, links, look)
	if err != nil {
		return Tree{}, err
	}
	files := l.files
	for link, target := range f.Through {
		files = append(files, blob{path: link, id: look.ids[target]})
	}
	t, err := r.tree(ctx, files, l.others, want)
	if err != nil {
		return Tree{}, err
	}
	t.through = f.Through
	for _, link := range f.Links {
		t.links[link.Path] = link
	}
	return t, nil
}

// listLookup is a Lookup of what list lists, noting the blob of each file
// and link it has listed, by path.
type listLookup struct {
	r    Repo
	list func(paths []string) (listing, error)
	ids  map[string]string
}

func (l *listLookup) Look(_ context.Context, paths []string) (map[string]Entry, error) {
	listed, err := l.list(paths)
	if err != nil {
		return nil, err
	}
	maps.Copy(l.ids, byPath(listed.files))
	maps.Copy(l.ids, byPath(listed.links))
	files, links := byPath(listed.files), byPath(listed.links)
	entries := make(map[string]Entry)
	for _, p := range paths {
		switch {
		case files[p] != "":
			entries[p] = EntryFile
		case links[p] != "":
			entries[p] = EntryLink
		case listed.holdsUnder(p):
			entries[p] = EntryFolder
		}
	}
	return entries, nil
}

func (l *listLookup) Readlink(ctx context.Context, paths []string) (map[string]string, error) {
	ids := make([]string, len(paths))
	for i, p := range paths {
		ids[i] = l.ids[p]
	}
	data, err := l.r.blobs(ctx, ids)
	if err != nil {
		return nil, err
	}
	targets := make(map[string]string, len(paths))
	for _, p := range paths {
		targets[p] = string(data[l.ids[p]])
	}
	return targets, nil
}

// byPath are blobs' ids, by their paths.
func byPath(blobs []blob) map[string]string {
	ids := make(map[string]string, len(blobs))
	for _, b := range blobs {
		ids[b.path] = b.id
	}
	return ids
}

// holdsUnder reports whether the listing holds a submodule at p, or
// anything under it: p is a folder.
func (l listing) holdsUnder(p string) bool {
	if l.others[p] {
		return true
	}
	under := func(q string) bool { return strings.HasPrefix(q, p+"/") }
	for _, b := range slices.Concat(l.files, l.links) {
		if under(b.path) {
			return true
		}
	}
	return slices.ContainsFunc(slices.Collect(maps.Keys(l.others)), under)
}

// WorkingFiles are the files under paths, each from the repository's root,
// "." for all of it, that git sees in the working tree: those it tracks,
// links and submodules among them, and those it doesn't that it doesn't
// ignore, each once, in order. A file it tracks that has since been deleted
// is listed still.
func (r Repo) WorkingFiles(ctx context.Context, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out, err := r.git(ctx, append([]string{"ls-files", "--cached", "--others", "--exclude-standard", "--full-name", "-z", "--"}, pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range bytes.SplitSeq(out, []byte{0}) {
		if len(f) > 0 {
			files = append(files, strings.TrimSuffix(string(f), "/")) // a repository inside, not tracked, ends in /
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil // an unmerged file is listed once for each side
}

// Deleted are the files under paths, each from the repository's root, that
// the index holds and the working tree doesn't, each once, in order.
func (r Repo) Deleted(ctx context.Context, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out, err := r.git(ctx, append([]string{"ls-files", "--deleted", "--full-name", "-z", "--"}, pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range bytes.SplitSeq(out, []byte{0}) {
		if len(f) > 0 {
			files = append(files, string(f))
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil // an unmerged file is listed once for each stage
}

// Ignored reports whether git ignores the path p, from the repository's
// root, in the working tree: a file it tracks never is.
func (r Repo) Ignored(ctx context.Context, p string) (bool, error) {
	_, ignored, err := r.query(ctx, "check-ignore", "--quiet", "--", ":(top)"+p) // it takes no literal pathspec
	return ignored, err
}

// pathspecs are paths, each from the repository's root, "." for all of it,
// as git's literal pathspecs from the top.
func pathspecs(paths []string) []string {
	specs := make([]string, len(paths))
	for i, p := range paths {
		if p == "." {
			p = "" // a literal pathspec names the root by nothing
		}
		specs[i] = ":(top,literal)" + p
	}
	return specs
}

// Files are the paths of the files t holds, in order.
func (t Tree) Files() []string {
	return slices.Sorted(maps.Keys(t.files))
}

// CommitTree is the files under paths, each from the repository's root, "."
// for all of it, that the commit holds. It reads those want accepts. A link
// to a file in the commit is listed as that file, as Tree says.
func (r Repo) CommitTree(ctx context.Context, commit string, paths []string, want func(path string) bool) (Tree, error) {
	return r.listedTree(ctx, func(paths []string) (listing, error) { return r.commitListing(ctx, commit, paths) }, paths, want)
}

// commitListing is what the commit holds under paths.
func (r Repo) commitListing(ctx context.Context, commit string, paths []string) (listing, error) {
	out, err := r.git(ctx, append([]string{"ls-tree", "-r", "--full-tree", "-z", "--end-of-options", commit}, paths...)...)
	if err != nil {
		return listing{}, err
	}
	l := listing{others: make(map[string]bool)}
	for _, e := range entries(out) {
		// mode, type, blob
		if len(e.meta) == 3 {
			l.add(e.meta[0], e.meta[2], e.path)
		}
	}
	return l, nil
}

// Join is the files t holds and those o holds, as one tree; a file both
// hold is o's, unless only t read it.
func (t Tree) Join(o Tree) Tree {
	joined := newTree()
	for _, from := range []Tree{t, o} {
		maps.Copy(joined.links, from.links)
		maps.Copy(joined.through, from.through)
		for p, f := range from.files {
			if had, ok := joined.files[p]; ok && had.read && !f.read {
				continue
			}
			joined.files[p] = f
			joined.addParents(p)
		}
		maps.Copy(joined.held, from.held)
	}
	return joined
}

// Changed is t with each file of written holding its text, read, in place
// of whatever t held at its path, and each of removed gone, with each
// folder that leaves empty. t is left as it is. The zero Tree holds
// nothing, so Tree{}.Changed(files, nil) is a tree of files alone.
func (t Tree) Changed(written map[string][]byte, removed []string) Tree {
	changed := newTree().Join(t)
	for _, p := range removed {
		changed.remove(p)
	}
	for p, data := range written {
		changed.remove(p)
		changed.files[p] = treeFile{data: bytes.Clone(data), read: true}
		changed.held[p] = false
		changed.addParents(p)
	}
	return changed
}

// remove takes whatever t holds at p out of it, and each folder that
// leaves empty.
func (t Tree) remove(p string) {
	delete(t.files, p)
	delete(t.held, p)
	delete(t.links, p)
	delete(t.through, p)
	for child := p; child != "."; child = path.Dir(child) {
		dir := path.Dir(child)
		delete(t.dirs[dir], path.Base(child))
		if dir == "." || len(t.dirs[dir]) > 0 {
			return
		}
		delete(t.dirs, dir)
	}
}

// Map is t with each file it read holding what f makes of it. f is given
// the path of the file whose contents those are, as Target says, so a link
// listed as a file is mapped as the file it leads to; files t didn't read
// stay unread, and a link's own target is never given. It stops at f's
// first error.
func (t Tree) Map(f func(path string, data []byte) ([]byte, error)) (Tree, error) {
	mapped := t
	mapped.files = make(map[string]treeFile, len(t.files))
	for _, p := range t.Files() {
		file := t.files[p]
		if file.read {
			data, err := f(t.Target(p), file.data)
			if err != nil {
				return Tree{}, err
			}
			file.data = data
		}
		mapped.files[p] = file
	}
	return mapped, nil
}

// Holds reports whether t holds a file, a link or a submodule at p, a path
// from the repository's root, or a folder holding one, as Holds judges.
func (t Tree) Holds(p string) bool {
	return Holds(t.held, p)
}

// Holds reports whether held, every path a tree lists, true for a
// submodule, holds p, a path from the repository's root: a file, a link or
// a submodule at it, or a folder holding one. A path inside a submodule is
// held where the submodule is, as git can't look inside it from here.
func Holds(held map[string]bool, p string) bool {
	if _, ok := held[p]; ok || p == "." && len(held) > 0 {
		return true
	}
	for h, submodule := range held {
		if strings.HasPrefix(h, p+"/") || submodule && strings.HasPrefix(p, h+"/") {
			return true
		}
	}
	return false
}

// Links are the links t lists that lead to no file it holds, by path.
func (t Tree) Links() []Link {
	return slices.SortedFunc(maps.Values(t.links), func(a, b Link) int { return strings.Compare(a.Path, b.Path) })
}

// Target is the path of the file t holds at p: where the link at p leads,
// or p itself where it isn't a link.
func (t Tree) Target(p string) string {
	if to, ok := t.through[p]; ok {
		return to
	}
	return p
}

func newTree() Tree {
	return Tree{
		files:   make(map[string]treeFile),
		dirs:    map[string]map[string]bool{".": {}},
		held:    make(map[string]bool),
		links:   make(map[string]Link),
		through: make(map[string]string),
	}
}

// gitlink is a submodule's mode in a listing, and symlink a link's.
const (
	gitlink = "160000"
	symlink = "120000"
)

// regularFile reports whether mode, from a listing, is a regular file's,
// executable or not.
func regularFile(mode string) bool {
	return mode == "100644" || mode == "100755"
}

// tree is the tree of the regular files listed, reading those want
// accepts, and holding others too, the links and submodules listed, true
// for a submodule.
func (r Repo) tree(ctx context.Context, listed []blob, others map[string]bool, want func(path string) bool) (Tree, error) {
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
		f := treeFile{blob: b.id}
		if want(b.path) {
			d, ok := data[b.id]
			if !ok {
				return Tree{}, fmt.Errorf("git cat-file printed nothing for %s, the blob of %s", b.id, b.path)
			}
			f = treeFile{data: d, read: true}
		}
		t.files[b.path] = f
		t.held[b.path] = false
		t.addParents(b.path)
	}
	maps.Copy(t.held, others)
	return t, nil
}

// ReadAll is t with each file it lists but didn't read read too, in one run
// of git: as t would be, made wanting every file. t is left as it is.
func (r Repo) ReadAll(ctx context.Context, t Tree) (Tree, error) {
	var ids []string
	for _, f := range t.files {
		if !f.read {
			ids = append(ids, f.blob)
		}
	}
	data, err := r.blobs(ctx, ids)
	if err != nil {
		return Tree{}, err
	}
	all := t
	all.files = make(map[string]treeFile, len(t.files))
	for p, f := range t.files {
		if !f.read {
			d, ok := data[f.blob]
			if !ok {
				return Tree{}, fmt.Errorf("git cat-file printed nothing for %s, the blob of %s", f.blob, p)
			}
			f.data, f.read = d, true
		}
		all.files[p] = f
	}
	return all, nil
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

// Package gittest fakes the git runner, for the tests of the code that asks
// git through it.
package gittest

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/leeovery/ledger/internal/git"
)

// Runner answers each git command with what was seeded for its arguments,
// and records each it was asked to run, with its folder and what it was
// piped. A tree or an index seeded with Tree, Index or Unmerged answers
// git's listing of it, limited to the paths asked for, git cat-file
// --batch by the blobs piped to it, and git cat-file --batch-check by the
// commits and their files named, as git does. Git's listing of the
// working tree, unless seeded, lists every file and link on disk under the
// command's folder but .git/, as git does where nothing is ignored. The
// repository's own config, once seeded with Local, answers git config
// --local's setting and listing of it.
type Runner struct {
	mu      sync.Mutex
	answers map[string]answer
	trees   map[string]map[string]string // by commit, then path
	index   map[string]string            // by path; nil until seeded
	staged  map[string][3]string         // unmerged files' base, ours and theirs, by path
	blobs   map[string]string            // each seeded file's text, by its blob's id
	local   map[string]string            // the repository's own config, by key; nil until seeded
	ran     []git.Command
}

type answer struct {
	res git.Result
	err error
}

const (
	lsTree    = "ls-tree -r --full-tree -z --end-of-options "
	lsIndex   = "ls-files --stage --full-name -z --"
	lsWorking = "ls-files --cached --others --exclude-standard --full-name -z --"
	catBatch  = "cat-file --batch"
	catCheck  = "cat-file --batch-check"
	topLevel  = ":(top,literal)"
)

// New is a runner with nothing seeded.
func New() *Runner {
	return &Runner{answers: make(map[string]answer), trees: make(map[string]map[string]string), blobs: make(map[string]string)}
}

// Seed answers the command whose arguments, joined by spaces, are args.
func (f *Runner) Seed(args string, res git.Result, err error) *Runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[args] = answer{res: res, err: err}
	return f
}

// Stdout answers the command with what it prints, and exit code 0.
func (f *Runner) Stdout(args, stdout string) *Runner {
	return f.Seed(args, git.Result{Stdout: []byte(stdout)}, nil)
}

// Exit answers the command with exit code alone, printing nothing.
func (f *Runner) Exit(args string, code int) *Runner {
	return f.Seed(args, git.Result{}, &ExitError{Code: code})
}

// Tree is the commit holding files, each path mapped to its text.
func (f *Runner) Tree(commit string, files map[string]string) *Runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trees[commit] = maps.Clone(files)
	f.addBlobs(files)
	return f
}

// Index is the index holding files, each path mapped to its text.
func (f *Runner) Index(files map[string]string) *Runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.index = maps.Clone(files)
	f.addBlobs(files)
	return f
}

// Unmerged is the index holding the file at path unmerged, as a merge in
// conflict leaves it: base, ours and theirs, each its text, at stages 1 to
// 3.
func (f *Runner) Unmerged(path, base, ours, theirs string) *Runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.index == nil {
		f.index = make(map[string]string)
	}
	if f.staged == nil {
		f.staged = make(map[string][3]string)
	}
	delete(f.index, path)
	f.staged[path] = [3]string{base, ours, theirs}
	f.addBlobs(map[string]string{"base": base, "ours": ours, "theirs": theirs})
	return f
}

// Local is the repository's own git config holding settings, each key
// mapped to its value, which git config --local --replace-all then sets,
// and git config --local --null --get-regexp lists, as git does.
func (f *Runner) Local(settings map[string]string) *Runner {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.local = maps.Clone(settings)
	if f.local == nil {
		f.local = make(map[string]string)
	}
	return f
}

func (f *Runner) addBlobs(files map[string]string) {
	for _, text := range files {
		f.blobs[blobID(text)] = text
	}
}

// blobID is the id git gives a blob of this text.
func blobID(text string) string {
	sum := sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(text), text)) //nolint:gosec // git names blobs by SHA-1
	return hex.EncodeToString(sum[:])
}

// Run answers cmd with what was seeded for its arguments. A call made once
// the context has ended returns its error and records nothing.
func (f *Runner) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	if err := ctx.Err(); err != nil {
		return git.Result{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ran = append(f.ran, cmd)
	args := strings.Join(cmd.Args, " ")
	if a, ok := f.answers[args]; ok {
		return a.res, a.err
	}
	if a, ok := f.localConfig(cmd.Args); ok {
		return a.res, a.err
	}
	if out, ok := f.seeded(args, cmd); ok {
		return git.Result{Stdout: []byte(out)}, nil
	}
	return git.Result{}, fmt.Errorf("fake git: nothing seeded for %q", args)
}

// seeded is what git prints for args, run as cmd, from the trees, the
// index and the blobs seeded, or the working tree, and whether they answer
// it.
func (f *Runner) seeded(args string, cmd git.Command) (string, bool) {
	switch {
	case args == catBatch:
		return f.batch(cmd.Stdin)
	case args == catCheck:
		return f.batchCheck(cmd.Stdin), true
	case strings.HasPrefix(args, lsIndex) && f.index != nil:
		return f.indexListing(pathspecs(args, lsIndex)), true
	case strings.HasPrefix(args, lsWorking):
		return working(cmd.Dir, pathspecs(args, lsWorking))
	case strings.HasPrefix(args, lsTree):
		fields := strings.Fields(strings.TrimPrefix(args, lsTree))
		files, ok := f.trees[fields[0]]
		return listing(files, fields[1:], "100644 blob %s\t%s\x00"), ok
	}
	return "", false
}

// localConfig is git's answer to args from the repository's own config,
// where Local seeded it, and whether it answers them: a setting set, or the
// settings whose keys match a pattern listed, git exiting 1 where none do.
func (f *Runner) localConfig(args []string) (answer, bool) {
	if f.local == nil || len(args) != 5 || args[0] != "config" || args[1] != "--local" {
		return answer{}, false
	}
	switch {
	case args[2] == "--replace-all":
		f.local[args[3]] = args[4]
		return answer{}, true
	case args[2] == "--null" && args[3] == "--get-regexp":
		pattern, err := regexp.Compile(args[4])
		if err != nil {
			return answer{err: err}, true
		}
		var out strings.Builder
		for _, key := range slices.Sorted(maps.Keys(f.local)) {
			if pattern.MatchString(key) {
				out.WriteString(key + "\n" + f.local[key] + "\x00")
			}
		}
		if out.Len() == 0 {
			return answer{err: &ExitError{Code: 1}}, true
		}
		return answer{res: git.Result{Stdout: []byte(out.String())}}, true
	}
	return answer{}, false
}

// pathspecs are the paths a listing's arguments, args, name after its
// command, cmd.
func pathspecs(args, cmd string) []string {
	var paths []string
	for p := range strings.FieldsSeq(strings.TrimPrefix(args, cmd)) {
		paths = append(paths, strings.TrimPrefix(p, topLevel))
	}
	return paths
}

// listing lists the files under paths, or all where there are none, each
// by format given its blob's id and path.
func listing(files map[string]string, paths []string, format string) string {
	var out strings.Builder
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if under(p, paths) {
			fmt.Fprintf(&out, format, blobID(files[p]), p)
		}
	}
	return out.String()
}

// indexListing is git's listing of the index's entries under paths, or all
// where there are none: each file at stage 0, and each unmerged one at
// stages 1 to 3, by path, then stage.
func (f *Runner) indexListing(paths []string) string {
	type staged struct {
		path  string
		stage int
		text  string
	}
	var all []staged
	for p, text := range f.index {
		all = append(all, staged{path: p, text: text})
	}
	for p, sides := range f.staged {
		for i, text := range sides {
			all = append(all, staged{path: p, stage: i + 1, text: text})
		}
	}
	slices.SortFunc(all, func(a, b staged) int {
		return cmp.Or(strings.Compare(a.path, b.path), cmp.Compare(a.stage, b.stage))
	})
	var out strings.Builder
	for _, e := range all {
		if under(e.path, paths) {
			fmt.Fprintf(&out, "100644 %s %d\t%s\x00", blobID(e.text), e.stage, e.path)
		}
	}
	return out.String()
}

// under reports whether p lies under any of paths, or there are none.
func under(p string, paths []string) bool {
	return len(paths) == 0 || slices.ContainsFunc(paths, func(at string) bool {
		at = strings.TrimSuffix(at, "/")
		return at == "" || at == "." || p == at || strings.HasPrefix(p, at+"/")
	})
}

// working is git's listing of the files and links on disk under dir, but
// .git/, that lie under paths, and whether it could read them.
func working(dir string, paths []string) (string, bool) {
	var out strings.Builder
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p == ".git":
			return fs.SkipDir
		case (d.Type().IsRegular() || d.Type()&fs.ModeSymlink != 0) && under(p, paths):
			fmt.Fprintf(&out, "%s\x00", p)
		}
		return nil
	})
	return out.String(), err == nil
}

// batch is git cat-file --batch's answer to the blob ids piped to it.
func (f *Runner) batch(stdin []byte) (string, bool) {
	var out strings.Builder
	for id := range strings.FieldsSeq(string(stdin)) {
		text, ok := f.blobs[id]
		if !ok {
			fmt.Fprintf(&out, "%s missing\n", id)
			continue
		}
		fmt.Fprintf(&out, "%s blob %d\n%s\n", id, len(text), text)
	}
	return out.String(), true
}

// batchCheck is git cat-file --batch-check's answer to the names piped to
// it, from the trees seeded: <commit>^{commit} a commit seeded with Tree,
// and <commit>:<path> a file it holds. It doesn't model a bare commit's id,
// with no ^{commit}, which it answers missing, nor a folder a commit holds
// at path, which git answers as a tree and it answers missing.
func (f *Runner) batchCheck(stdin []byte) string {
	var out strings.Builder
	for name := range strings.Lines(string(stdin)) {
		name = strings.TrimSuffix(name, "\n")
		commit, path, isFile := strings.Cut(name, ":")
		files, held := f.trees[strings.TrimSuffix(commit, "^{commit}")]
		text, inTree := files[path]
		switch {
		case isFile && held && inTree:
			fmt.Fprintf(&out, "%s blob %d\n", blobID(text), len(text))
		case !isFile && held && strings.HasSuffix(commit, "^{commit}"):
			fmt.Fprintf(&out, "%s commit 0\n", strings.TrimSuffix(commit, "^{commit}"))
		default:
			fmt.Fprintf(&out, "%s missing\n", name)
		}
	}
	return out.String()
}

// Ran is each command run, in order.
func (f *Runner) Ran() []git.Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]git.Command, len(f.ran))
	copy(out, f.ran)
	return out
}

// ExitError is a run that exited with Code, as exec's ExitError reads.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return "exit status " + strconv.Itoa(e.Code) }

// ExitCode is the code the run exited with.
func (e *ExitError) ExitCode() int { return e.Code }

// Package gittest fakes the git runner, for the tests of the code that asks
// git through it.
package gittest

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/leeovery/ledger/internal/git"
)

// Runner answers each git command with what was seeded for its arguments,
// and records each it was asked to run, with its folder and what it was
// piped. A tree or an index seeded with Tree or Index answers git's listing
// of it, limited to the paths asked for, and git cat-file --batch by the
// blobs piped to it, as git does. Git's listing of the working tree, unless
// seeded, lists every file and link on disk under the command's folder but
// .git/, as git does where nothing is ignored.
type Runner struct {
	mu      sync.Mutex
	answers map[string]answer
	trees   map[string]map[string]string // by commit, then path
	index   map[string]string            // by path; nil until seeded
	blobs   map[string]string            // each seeded file's text, by its blob's id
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

// GitFolder is a repository that isn't bare, its common git folder at
// common, as git answers where Ledger asks whether it is bare.
func (f *Runner) GitFolder(common string) *Runner {
	return f.repository(common, "false")
}

// BareRepository is a bare repository at common, as git answers where
// Ledger asks whether it is bare.
func (f *Runner) BareRepository(common string) *Runner {
	return f.repository(common, "true")
}

// repository answers git's common git folder, common, and whether it is
// bare there.
func (f *Runner) repository(common, bare string) *Runner {
	return f.Stdout("rev-parse --path-format=absolute --git-common-dir", common+"\n").
		Stdout("--git-dir="+common+" rev-parse --is-bare-repository", bare+"\n")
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
	case strings.HasPrefix(args, lsIndex) && f.index != nil:
		return listing(f.index, pathspecs(args, lsIndex), "100644 %s 0\t%s\x00"), true
	case strings.HasPrefix(args, lsWorking):
		return working(cmd.Dir, pathspecs(args, lsWorking))
	case strings.HasPrefix(args, lsTree):
		fields := strings.Fields(strings.TrimPrefix(args, lsTree))
		files, ok := f.trees[fields[0]]
		return listing(files, fields[1:], "100644 blob %s\t%s\x00"), ok
	}
	return "", false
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

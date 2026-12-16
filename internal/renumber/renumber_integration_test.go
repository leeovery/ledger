//go:build integration

package renumber_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
)

// These run the real git, in repositories of their own with no config but
// their own: go test -tags integration ./internal/renumber/

const (
	sessionFile = ".ledger/sessions/2026-12-01.md"
	productFile = ".ledger/product.md"
	said        = "sessions/2026-12-01.md#the-ipad-key"
)

// repo is a checkout with no config but its own.
type repo struct {
	t    *testing.T
	root string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, root: root}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.name", "t")
	r.git("config", "user.email", "t@t")
	r.git("remote", "add", "origin", t.TempDir()) // its refs are set by hand, as a fetch would
	return r
}

func (r *repo) git(args ...string) {
	r.t.Helper()
	if out, err := r.run(args...); err != nil {
		r.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

func (r *repo) run(args ...string) ([]byte, error) {
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.root
	return cmd.CombinedOutput()
}

func (r *repo) write(name, text string) {
	r.t.Helper()
	p := filepath.Join(r.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) read(name string) string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.root, name))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *repo) commit(message string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

func (r *repo) project() project.Project {
	r.t.Helper()
	p, err := project.Open(r.t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

// dec is a decision's line in the log, by Lee, with these fields after the
// text, each a name then its value as JSON.
func dec(id, title string, fields ...string) string {
	line := `{"type":"decision","id":"` + id + `","date":"2026-12-01","by":"Lee","said":"` + said + `","area":"a","title":"` + title + `","text":"x"`
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] == "said" {
			line = strings.Replace(line, `"said":"`+said+`"`, `"said":`+fields[i+1], 1)
			continue
		}
		line += `,"` + fields[i] + `":` + fields[i+1]
	}
	return line + "}\n"
}

// rebased is a repository whose feature branch has just been rebased onto
// main, pushed as origin/main with no origin/HEAD: main added its own D2 and
// a line to the session file; the branch, over two commits, added its own
// D2, under a heading naming it, then D3 relying on it, a line of the
// product page citing both, and code naming D2. It leaves an untracked note
// naming D3, and gives main's log.
func rebased(t *testing.T) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n\nMain chose D2.\n")
	r.write(productFile, "- Main's point (D2).\n")
	mainLog := dec("D1", "t") + dec("D2", "main's")
	r.write(project.LogPath, mainLog)
	r.commit("main")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "feature")
	r.write(sessionFile, r.read(sessionFile)+"\n## Why D2 won\n\nThe branch chose D2.\n")
	r.write(project.LogPath, mainLog+dec("D2", "the branch's", "said", `"sessions/2026-12-01.md#why-d2-won"`))
	r.commit("the branch's D2")
	r.write(project.LogPath, r.read(project.LogPath)+dec("D3", "after it", "relies_on", `["D2"]`))
	r.write(productFile, r.read(productFile)+"- The branch's point (D2, D3).\n")
	r.write("cmd/tool.go", "package main // D2 is a name here\n")
	r.commit("the branch's D3")
	r.write(".ledger/notes.md", "D3 needs a test.\n")
	return r, mainLog
}

func TestRenumberRewritesTheLogAndReportsThePagesAndSessionLines(t *testing.T) {
	r, mainLog := rebased(t)
	pageBefore, sessionBefore := r.read(productFile), r.read(sessionFile)

	got, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())
	if err != nil {
		t.Fatalf("Renumber() error = %v", err)
	}

	moved := []record.Renumbered{{From: "D2", To: "D3"}, {From: "D3", To: "D4"}}
	wantChanges := []renumber.Change{
		{File: project.LogPath, Line: 3, Moved: moved[:1]},
		{File: project.LogPath, Line: 4, Moved: moved},
	}
	// Main's own line 1 of the page, whose D2 rightly means main's, is left
	// out: only the branch's own lines are asked about.
	wantMentions := []renumber.Change{
		{File: productFile, Line: 2, Moved: moved},
		{File: sessionFile, Line: 7, Moved: moved[:1]},
		{File: sessionFile, Line: 9, Moved: moved[:1]},
	}
	if !reflect.DeepEqual(got.Moved, moved) || !reflect.DeepEqual(got.Changes, wantChanges) || !reflect.DeepEqual(got.Mentions, wantMentions) {
		t.Errorf("Renumber() moved %v,\nchanges %+v,\nmentions %+v;\nwant %v,\n%+v,\n%+v", got.Moved, got.Changes, got.Mentions, moved, wantChanges, wantMentions)
	}
	wantLog := mainLog + dec("D3", "the branch's", "said", `"sessions/2026-12-01.md#why-d2-won"`) + dec("D4", "after it", "relies_on", `["D3"]`)
	for name, want := range map[string]string{
		project.LogPath:    wantLog,
		sessionFile:        sessionBefore,
		productFile:        pageBefore,
		".ledger/notes.md": "D3 needs a test.\n",
		"cmd/tool.go":      "package main // D2 is a name here\n",
	} {
		if text := r.read(name); text != want {
			t.Errorf("after Renumber, %s reads\n%s\nwant\n%s", name, text, want)
		}
	}
}

func TestRenumberTakesALocalDefaultBranchAheadOfTheRemoteAsTheDefaultBranchsText(t *testing.T) {
	r := newRepo(t)
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	r.write(project.LogPath, dec("D1", "t"))
	r.commit("main")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "feature")
	r.write(project.LogPath, r.read(project.LogPath)+dec("D2", "the branch's"))
	r.commit("the branch's D2")
	r.git("checkout", "-q", "main")
	r.write(project.LogPath, r.read(project.LogPath)+dec("D2", "main's, not yet pushed"))
	r.commit("main's D2")
	r.git("checkout", "-q", "feature")
	r.write(project.LogPath, dec("D1", "t")+dec("D2", "main's, not yet pushed")+dec("D2", "the branch's"))
	r.git("reset", "-q", "--soft", "main")
	r.commit("rebased onto main")

	got, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

	want := []record.Renumbered{{From: "D2", To: "D3"}}
	if err != nil || !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Renumber() = %v, %v; want %v: main's unpushed D2 is main's", got.Moved, err, want)
	}
	r.commit("renumber")
	r.git("checkout", "-q", "-b", "elsewhere", "refs/remotes/origin/main")
	r.write(project.LogPath, r.read(project.LogPath)+dec("D2", "origin's, fetched"))
	r.commit("origin moves on")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "feature")
	if again, err := (renumber.Renumberer{Git: git.Exec{}}).Renumber(t.Context(), r.project()); err != nil || len(again.Moved) != 0 {
		t.Errorf("Renumber() after a fetch moved origin/main = %v, %v; want nothing moved: the local main is still the base", again.Moved, err)
	}
}

func TestRenumberOnMainAfterAPullRebaseRenumbersAgainstWhatWasPushed(t *testing.T) {
	r := newRepo(t)
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	r.write(project.LogPath, dec("D1", "t"))
	r.commit("main")
	pushed := dec("D1", "t") + dec("D2", "pushed")
	r.write(project.LogPath, pushed)
	r.commit("pushed D2")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("reset", "-q", "--hard", "HEAD~1")
	r.write(project.LogPath, pushed+dec("D2", "mine"))
	r.git("reset", "-q", "--soft", "origin/main")
	r.commit("mine, rebased onto what was pushed")

	got, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

	want := []record.Renumbered{{From: "D2", To: "D3"}}
	if err != nil || !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Renumber() on main after git pull --rebase = %v, %v; want %v", got.Moved, err, want)
	}
	if log := r.read(project.LogPath); log != pushed+dec("D3", "mine") {
		t.Errorf("the log reads\n%s\nwant\n%s", log, pushed+dec("D3", "mine"))
	}
}

func TestRenumberOnMainWithNoRemoteHasNothingToRenumber(t *testing.T) {
	r := newRepo(t)
	r.git("remote", "remove", "origin")
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	log := dec("D1", "t") + dec("D2", "u")
	r.write(project.LogPath, log)
	r.commit("main")

	got, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

	if err != nil || len(got.Moved) != 0 || r.read(project.LogPath) != log {
		t.Errorf("Renumber() on main with no remote = %+v, %v; want nothing moved and the log as it was", got, err)
	}
}

func TestRenumberWhereGitNamesNoDefaultBranchSaysSo(t *testing.T) {
	tests := []struct {
		name   string
		setup  [][]string // git commands making the remotes
		branch string     // the branch the log is committed on; trunk where ""
		want   *git.NoDefaultBranchError
	}{
		{"trunk alone, with no remote", [][]string{{"remote", "remove", "origin"}}, "", &git.NoDefaultBranchError{}},
		{"trunk alone, with a remote holding no branch", nil, "", &git.NoDefaultBranchError{Remote: "origin"}},
		{
			"origin's HEAD naming a branch neither holds",
			[][]string{{"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/develop"}},
			"", &git.NoDefaultBranchError{Remote: "origin", Head: "develop"},
		},
		{
			"a fork with two remotes, neither origin",
			[][]string{{"remote", "rename", "origin", "upstream"}, {"remote", "add", "fork", "https://example.com/fork.git"}},
			"", &git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}},
		},
		{
			"on main in a fork with two remotes, neither origin",
			[][]string{{"remote", "rename", "origin", "upstream"}, {"remote", "add", "fork", "https://example.com/fork.git"}},
			"main", &git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			for _, args := range tt.setup {
				r.git(args...)
			}
			r.git("checkout", "-q", "-B", cmp.Or(tt.branch, "trunk"))
			r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
			r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
			log := dec("D1", "t") + dec("D1", "u")
			r.write(project.LogPath, log)
			r.commit("trunk")

			_, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

			if !reflect.DeepEqual(err, tt.want) || r.read(project.LogPath) != log {
				t.Errorf("Renumber() with trunk alone = %#v; want %#v, and the log as it was", err, tt.want)
			}
		})
	}
}

func TestTheCommitRenumberMakesPassesTheCheck(t *testing.T) {
	r, _ := rebased(t)
	p := r.project()
	checker := check.Checker{Git: git.Exec{}}
	if before, err := checker.Check(t.Context(), p, check.WorkingTree()); err != nil || !before.Refused() {
		t.Fatalf("Check() before Renumber = %+v, %v; want the clash refused", before, err)
	}
	if _, err := (renumber.Renumberer{Git: git.Exec{}}).Renumber(t.Context(), p); err != nil {
		t.Fatalf("Renumber() error = %v", err)
	}
	r.git("add", "-A")

	for _, s := range []check.Subject{check.WorkingTree(), check.Index()} {
		if got, err := checker.Check(t.Context(), p, s); err != nil || got.Refused() {
			t.Errorf("Check(%+v) after Renumber = %+v, %v; want no problems", s, got.Problems, err)
		}
	}
	r.git("commit", "-q", "-m", "renumber")
	if got, err := checker.Check(t.Context(), p, check.Commit("HEAD")); err != nil || got.Refused() {
		t.Errorf("Check(commit HEAD) of the renumbering = %+v, %v; want no problems", got.Problems, err)
	}
}

func TestABranchLineWhoseEvidenceMainDeletedIsReportedNotRefusedOnceRenumbered(t *testing.T) {
	r := newRepo(t)
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	r.write("src/x.go", "package x\n")
	r.write(project.LogPath, dec("D1", "t"))
	r.commit("main")
	r.git("rm", "-q", "src/x.go")
	mainLog := dec("D1", "t") + dec("D2", "main's")
	r.write(project.LogPath, mainLog)
	r.commit("main's D2, and src/x.go gone")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "feature")
	r.write(project.LogPath, mainLog+dec("D2", "the branch's", "evidence", `["../src/x.go"]`))
	r.commit("the branch's D2, naming src/x.go, rebased onto main")
	p := r.project()
	if _, err := (renumber.Renumberer{Git: git.Exec{}}).Renumber(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	r.commit("renumber")

	gone := func(f check.Finding) bool {
		return f.File == project.LogPath && f.Line == 3 && strings.HasPrefix(f.Text, "evidence ../src/x.go is not in ")
	}
	const zeros = "0000000000000000000000000000000000000000"
	for _, s := range []check.Subject{
		check.WorkingTree(), check.Index(), check.Commit("HEAD"),
		check.Pushed("HEAD", check.Push{Remote: "origin", Ref: "refs/heads/feature", Tip: zeros}),
	} {
		got, err := check.Checker{Git: git.Exec{}}.Check(t.Context(), p, s)
		if err != nil || got.Refused() || !slices.ContainsFunc(got.Reports, gone) {
			t.Errorf("Check(%+v) = problems %+v, reports %+v, %v; want src/x.go reported, not refused", s, got.Problems, got.Reports, err)
		}
	}
}

func TestRenumberAgainRepeatsItsMovesAndQuestionsUntilTheLogIsCommitted(t *testing.T) {
	r, _ := rebased(t)
	p := r.project()
	first, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(p.Log().Path)
	if err != nil {
		t.Fatal(err)
	}

	again, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), p)

	first.Repeated = true
	if err != nil || !reflect.DeepEqual(again, first) {
		t.Errorf("Renumber() again, not committed = %+v, %v;\nwant the first run's, repeated: %+v", again, err, first)
	}
	if after, err := os.Stat(p.Log().Path); err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("Renumber() again rewrote the log")
	}
	r.commit("renumber")
	if got, err := (renumber.Renumberer{Git: git.Exec{}}).Renumber(t.Context(), p); err != nil || len(got.Moved) != 0 {
		t.Errorf("Renumber() once the renumbering is committed = %+v, %v; want nothing moved", got, err)
	}
}

func TestRenumberAgainAsksNoMoreAboutALineFixedSince(t *testing.T) {
	r, _ := rebased(t)
	p := r.project()
	first, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	r.write(productFile, strings.Replace(r.read(productFile), "(D2, D3)", "(D3, D4)", 1))

	again, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), p)

	want := slices.DeleteFunc(slices.Clone(first.Mentions), func(c renumber.Change) bool { return c.File == productFile })
	if err != nil || !reflect.DeepEqual(again.Mentions, want) {
		t.Errorf("Renumber() again, the page's line fixed = %+v, %v;\nwant every question but the page's: %+v", again.Mentions, err, want)
	}
}

func TestRenumberAsksOnceOfAFileTwoPagesEntriesReach(t *testing.T) {
	r := newRepo(t)
	r.write(".ledger.toml", "format = 5\nowner = \"Lee\"\npages = [\"CLAUDE.md\", \"AGENTS.md\"]\n")
	r.write(sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	r.write("AGENTS.md", "# Agents\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(r.root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	mainLog := dec("D1", "t") + dec("D2", "main's")
	r.write(project.LogPath, mainLog)
	r.commit("main")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "feature")
	r.write(project.LogPath, mainLog+dec("D2", "the branch's"))
	r.write("AGENTS.md", "# Agents\n\n- The branch's point (D2).\n")
	r.commit("the branch's D2")

	got, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

	want := []renumber.Change{{File: "AGENTS.md", Line: 3, Moved: []record.Renumbered{{From: "D2", To: "D3"}}}}
	if err != nil || !reflect.DeepEqual(got.Mentions, want) {
		t.Errorf("Renumber() = %+v, %v;\nwant one question, of AGENTS.md, the file holding the line: %+v", got.Mentions, err, want)
	}
}

func TestRenumberRefuses(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *repo, mainLog string)
		want  string
	}{
		{
			name: "a log not rebased",
			setup: func(r *repo, _ string) {
				r.write(project.LogPath, dec("D1", "t")+dec("D2", "the branch's"))
			},
			want: "line 2 of the log isn't origin/main's line 2, though the log must open with every line origin/main holds: " +
				"put origin/main's text back from there, the branch's own lines after it, then renumber",
		},
		{
			name: "while a rebase is under way",
			setup: func(r *repo, _ string) {
				r.git("checkout", "-q", "main")
				r.write(project.LogPath, r.read(project.LogPath)+dec("D3", "main's next"))
				r.commit("main again")
				r.git("checkout", "-q", "feature")
				_, _ = r.run("rebase", "-q", "main") // stops on the log's conflict, as it means to
			},
			want: "a rebase is under way: resolve a conflict in the log by keeping the default branch's lines first, then the branch's, " +
				"and one in a session file both sides started the same way, leaving out the branch's copy of a heading the default branch's text already has; " +
				"once the rebase has finished, renumber once, over the whole branch",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, mainLog := rebased(t)
			tt.setup(r, mainLog)
			log := r.read(project.LogPath)

			_, err := renumber.Renumberer{Git: git.Exec{}}.Renumber(t.Context(), r.project())

			if err == nil || err.Error() != tt.want {
				t.Errorf("Renumber() error = %v, want %q", err, tt.want)
			}
			if r.read(project.LogPath) != log {
				t.Errorf("Renumber() refused, but changed the log")
			}
		})
	}
}

// lockedWhere opens nothing, and says a line stayed sealed in each tree that
// read the file at path.
type lockedWhere struct {
	path string
}

func (k lockedWhere) OpenTree(_ context.Context, _ string, t git.Tree) (git.Tree, project.Lock, error) {
	if _, err := t.ReadFile(k.path); err == nil {
		return t, project.Lock{File: k.path, Line: 1, Key: "0badc0de"}, nil
	}
	return t, project.Lock{}, nil
}

func (lockedWhere) OpenFile(context.Context, string, []byte) ([]byte, project.Lock, error) {
	return nil, project.Lock{}, errors.New("a file on disk was opened")
}

const encrypts = "format = 5\nowner = \"Lee\"\nencrypt = true\n"

func TestRenumberRefusesARecordLockedOnThisMachineAndWritesNothing(t *testing.T) {
	r, _ := rebased(t)
	r.write(".ledger.toml", encrypts)
	log := r.read(project.LogPath)

	_, err := renumber.Renumberer{Git: git.Exec{}, Keys: lockedWhere{project.LogPath}}.Renumber(t.Context(), r.project())

	if _, ok := errors.AsType[*renumber.LockedError](err); !ok || r.read(project.LogPath) != log {
		t.Errorf("Renumber() of a record locked here = %v; want a *LockedError, and the log as it was", err)
	}
}

// TestACheckWhoseRenumberingTextIsLockedSaysSoAndReportsNoRenumbering locks
// only the product page, which renumbering reads and the lineage doesn't.
func TestACheckWhoseRenumberingTextIsLockedSaysSoAndReportsNoRenumbering(t *testing.T) {
	r, _ := rebased(t)
	r.write(".ledger.toml", encrypts)
	p := r.project()
	if _, err := (renumber.Renumberer{Git: git.Exec{}, Keys: lockedWhere{"nothing"}}).Renumber(t.Context(), p); err != nil {
		t.Fatalf("Renumber() error = %v", err)
	}
	renumbered := func(r check.Result) bool {
		return slices.ContainsFunc(r.Reports, func(f check.Finding) bool { return strings.Contains(f.Text, "renumbered") })
	}
	if open, err := (check.Checker{Git: git.Exec{}, Keys: lockedWhere{"nothing"}}).Check(t.Context(), p, check.WorkingTree()); err != nil || open.Lock.Locked() || !renumbered(open) {
		t.Fatalf("Check(working tree) with nothing locked = %+v, %v; want the renumbering reported", open, err)
	}

	got, err := check.Checker{Git: git.Exec{}, Keys: lockedWhere{productFile}}.Check(t.Context(), p, check.WorkingTree())

	if err != nil || !got.Lock.Locked() || renumbered(got) {
		t.Errorf("Check(working tree) with the page locked = %+v, %v; want it locked, reporting no renumbering", got, err)
	}
}

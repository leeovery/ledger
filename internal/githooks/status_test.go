package githooks_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
)

const (
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
	locate    = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	off       = "git hooks are off, so nothing checks the record before "
	// bin stands for the folder of the ledger Ledger's hooks call, made in
	// each test.
	bin = "BIN"
)

// ledgers are Ledger's own hooks, in the folder dir, calling the ledger in
// bin.
func ledgers(dir string) map[string]string {
	hooks := make(map[string]string)
	for _, name := range githooks.Names() {
		hooks[dir+"/"+name] = ledgersScript(name)
	}
	return hooks
}

// ledgersScript is Ledger's own hook of the name, calling the ledger in
// bin.
func ledgersScript(name string) string {
	return githooks.Call{Binary: bin + "/ledger"}.Script(name)
}

// own is a project's own hook: one running ledger hook among other
// commands, which Ledger can't confirm runs.
const own = "#!/bin/sh\nnpx lint-staged\nledger hook pre-commit || exit 1\n"

// huskyRunner is the hook husky v9 makes in .husky/_, running the one of
// its name in .husky.
const huskyRunner = "#!/usr/bin/env sh\n. \"$(dirname \"$0\")/h\""

// hooksOf are the same script as each of the three hooks, in the folder
// dir.
func hooksOf(dir, script string) map[string]string {
	hooks := make(map[string]string)
	for _, name := range githooks.Names() {
		hooks[dir+"/"+name] = script
	}
	return hooks
}

// with is hooks with those given added, or, given "", taken away.
func with(hooks, given map[string]string) map[string]string {
	out := maps.Clone(hooks)
	for name, script := range given {
		if script == "" {
			delete(out, name)
			continue
		}
		out[name] = script
	}
	return out
}

// lfsStock is git lfs install's hook of the name.
func lfsStock(name string) string {
	return "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { printf >&2 \"\\n%s\\n\\n\" \"This repository is configured for Git LFS but 'git-lfs' was not found on your path.\"; exit 2; }\n" +
		"git lfs " + name + " \"$@\"\n"
}

func TestFileStatus(t *testing.T) {
	const (
		cant    = "Ledger can't confirm git's hooks check the record: "
		initSay = "; ledger init says what each must run"
		stdin   = ", pre-push given git's stdin, saved first where another command reads it too, such as Git LFS"
		inTree  = "; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote"
		gone    = ""
		run     = "'" + bin + "/ledger'"
		older   = "Ledger's git hooks were written by an older Ledger, and stop every commit and push once ledger is uninstalled; ledger init rewrites them"
	)
	lfs := lfsStock("pre-push")
	all := func(dir string) string {
		return "make " + dir + "/pre-commit run `" + run + " hook pre-commit`, " + dir + "/pre-merge-commit run `" + run + " hook pre-merge-commit` and " +
			dir + "/pre-push run `" + run + " hook pre-push \"$@\"`, each before anything else" + stdin
	}
	notLedgers := func(dir string) string {
		return dir + "/pre-commit isn't Ledger's, " + dir + "/pre-merge-commit isn't Ledger's and " + dir + "/pre-push isn't Ledger's"
	}
	tests := []struct {
		name  string
		set   string            // core.hooksPath; "" for unset
		dir   string            // the folder git runs hooks from, from the root; OUT/ for one outside it
		hooks map[string]string // executable files, by their paths from the root
		plain map[string]string // files git can't execute, by their paths from the root
		links map[string]string // links, by their paths from the root, to where they lead
		noLFS bool              // git-lfs isn't installed
		want  []string          // the reports, as check and the summary say them; none for on
		init  []string          // the reports as init says them, where they differ
	}{
		{name: "Ledger's hooks in git's own folder", dir: ".git/hooks", hooks: ledgers(".git/hooks")},
		{name: "Ledger's hooks, core.hooksPath naming git's own folder", set: ".git/hooks", dir: ".git/hooks", hooks: ledgers(".git/hooks")},
		{
			name: "Ledger's hooks, core.hooksPath naming git's own folder through a link", set: "hooks-link", dir: "hooks-link",
			hooks: ledgers(".git/hooks"), links: map[string]string{"hooks-link": ".git/hooks"},
		},
		{
			name: "none, core.hooksPath naming git's own folder", set: ".git/hooks", dir: ".git/hooks",
			want: []string{off + "a commit or a push: .git/hooks/pre-commit isn't there, .git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push isn't there; run ledger init"},
		},
		{
			name: "Ledger's hooks, pre-push running Git LFS's", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": githooks.Call{Binary: bin + "/ledger", LFS: true}.Script("pre-push")}),
		},
		{
			name: "none, as in a fresh clone", dir: ".git/hooks",
			want: []string{off + "a commit or a push: .git/hooks/pre-commit isn't there, .git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push isn't there; run ledger init"},
		},
		{
			name: "Ledger's pre-push missing, so only pushes go unchecked", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": gone}),
			want: []string{off + "a push: .git/hooks/pre-push isn't there; run ledger init"},
		},
		{
			name: "Ledger's pre-merge-commit missing", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-merge-commit": gone}),
			want: []string{off + "a merge: .git/hooks/pre-merge-commit isn't there; run ledger init"},
		},
		{
			name: "Ledger's hook git can't run", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": gone}), plain: map[string]string{".git/hooks/pre-commit": ledgersScript("pre-commit")},
			want: []string{off + "a commit: git can't run .git/hooks/pre-commit, as it isn't executable; chmod +x .git/hooks/pre-commit"},
		},
		{
			name: "Ledger's hook calling a ledger that isn't there", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-commit")}),
			want:  []string{".git/hooks/pre-commit calls /nowhere/ledger, which isn't there, so every commit goes unchecked until ledger init rewrites it"},
		},
		{
			name: "an older Ledger's hook calling a ledger that isn't there", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": githooks.Call{Binary: "/nowhere/ledger", Older: true}.Script("pre-commit")}),
			want:  []string{".git/hooks/pre-commit calls /nowhere/ledger, which isn't there, so every commit fails until ledger init rewrites it"},
		},
		{
			name: "an older Ledger's hooks", dir: ".git/hooks",
			hooks: map[string]string{
				".git/hooks/pre-commit":       githooks.Call{Binary: bin + "/ledger", Older: true}.Script("pre-commit"),
				".git/hooks/pre-merge-commit": githooks.Call{Binary: bin + "/ledger", Older: true}.Script("pre-merge-commit"),
				".git/hooks/pre-push":         githooks.Call{Binary: bin + "/ledger", LFS: true, Older: true}.Script("pre-push"),
			},
			want: []string{older},
		},
		{
			name: "one of Ledger's hooks as an older Ledger wrote it", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": githooks.Call{Binary: bin + "/ledger", Older: true}.Script("pre-push")}),
			want:  []string{older},
		},
		{
			name: "Ledger's hooks calling a ledger that isn't there, one as an older Ledger wrote it", dir: ".git/hooks",
			hooks: map[string]string{
				".git/hooks/pre-commit":       githooks.Call{Binary: "/nowhere/ledger", Older: true}.Script("pre-commit"),
				".git/hooks/pre-merge-commit": githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-merge-commit"),
				".git/hooks/pre-push":         githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-push"),
			},
			want: []string{
				".git/hooks/pre-commit calls /nowhere/ledger, which isn't there, so every commit fails until ledger init rewrites it",
				".git/hooks/pre-merge-commit and .git/hooks/pre-push call /nowhere/ledger, which isn't there, so every merge and push goes unchecked until ledger init rewrites them",
			},
		},
		{
			name: "each of Ledger's hooks calling a ledger that isn't there, named once", dir: ".git/hooks",
			hooks: map[string]string{
				".git/hooks/pre-commit":       githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-commit"),
				".git/hooks/pre-merge-commit": githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-merge-commit"),
				".git/hooks/pre-push":         githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-push"),
			},
			want: []string{".git/hooks/pre-commit, .git/hooks/pre-merge-commit and .git/hooks/pre-push call /nowhere/ledger, which isn't there, so every commit and push goes unchecked until ledger init rewrites them"},
		},
		{
			name: "Git LFS's stock pre-push beside Ledger's others", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": lfs}),
			want: []string{off + "a push: .git/hooks/pre-push is Git LFS's alone; run ledger init"},
		},
		{
			name: "Ledger's plain pre-push where .gitattributes uses Git LFS", dir: ".git/hooks", hooks: ledgers(".git/hooks"),
			plain: map[string]string{".gitattributes": "# models\n*.bin filter=lfs diff=lfs merge=lfs -text\n"},
			want:  []string{"Git LFS is used here, but .git/hooks/pre-push doesn't run it, so a push sends no LFS objects; run ledger init"},
		},
		{
			name: "Ledger's plain pre-push where .gitattributes uses Git LFS, and git-lfs isn't installed", dir: ".git/hooks", hooks: ledgers(".git/hooks"),
			plain: map[string]string{".gitattributes": "*.bin filter=lfs diff=lfs merge=lfs -text\n"}, noLFS: true,
			want: []string{"Git LFS is used here, but git-lfs isn't installed, so a push sends no LFS objects; install git-lfs, then run ledger init"},
		},
		{
			name: "Ledger's pre-push running Git LFS's, where git-lfs isn't installed", dir: ".git/hooks", noLFS: true,
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": githooks.Call{Binary: bin + "/ledger", LFS: true}.Script("pre-push")}),
			want:  []string{".git/hooks/pre-push runs Git LFS's pre-push, but git-lfs isn't installed, so every push stops; install git-lfs"},
		},
		{
			name: "Ledger's plain pre-push beside Git LFS's post-checkout", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/post-checkout": lfsStock("post-checkout")}),
			want: []string{"Git LFS is used here, but .git/hooks/pre-push doesn't run it, so a push sends no LFS objects; run ledger init"},
		},
		{
			name: "Ledger's plain pre-push, Git LFS named only in a comment", dir: ".git/hooks", hooks: ledgers(".git/hooks"),
			plain: map[string]string{".gitattributes": "# *.bin filter=lfs\n"},
		},
		{
			name: "Git LFS's pre-push, a line added", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-push": lfs + "make lint\n"}),
			want: []string{cant + ".git/hooks/pre-push isn't Ledger's" + initSay},
			init: []string{cant + ".git/hooks/pre-push isn't Ledger's; make .git/hooks/pre-push run `" + run + " hook pre-push \"$@\"`, before anything else" + stdin},
		},
		{
			name: "Git LFS's stock pre-push alone", dir: ".git/hooks", hooks: map[string]string{".git/hooks/pre-push": lfs},
			want: []string{off + "a commit or a push: .git/hooks/pre-commit isn't there, .git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push is Git LFS's alone; run ledger init"},
		},
		{
			name: "a line after exec, which never runs, beside a missing pre-push", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": strings.TrimSuffix(ledgersScript("pre-commit"), "\n") + "\nmake lint\n", ".git/hooks/pre-push": gone}),
			want: []string{
				off + "a push: .git/hooks/pre-push isn't there; run ledger init",
				cant + ".git/hooks/pre-commit isn't Ledger's" + initSay,
			},
			init: []string{
				off + "a push: .git/hooks/pre-push isn't there; run ledger init",
				cant + ".git/hooks/pre-commit isn't Ledger's; make .git/hooks/pre-commit run `" + run + " hook pre-commit`, before anything else",
			},
		},
		{
			name: "a link to Ledger's hook", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": gone, "hooks/pre-commit": ledgersScript("pre-commit")}),
			links: map[string]string{".git/hooks/pre-commit": "../../hooks/pre-commit"},
		},
		{
			name: "a link that leads nowhere", dir: ".git/hooks", hooks: with(ledgers(".git/hooks"), map[string]string{".git/hooks/pre-commit": gone}),
			links: map[string]string{".git/hooks/pre-commit": "nowhere"},
			want:  []string{cant + ".git/hooks/pre-commit isn't Ledger's" + initSay},
			init:  []string{cant + ".git/hooks/pre-commit isn't Ledger's; make .git/hooks/pre-commit run `" + run + " hook pre-commit`, before anything else"},
		},
		{
			name: "lefthook's shims in git's own folder", dir: ".git/hooks", hooks: map[string]string{
				".git/hooks/pre-commit": "#!/bin/sh\nlefthook run pre-commit\n", ".git/hooks/pre-merge-commit": "#!/bin/sh\nlefthook run pre-merge-commit\n", ".git/hooks/pre-push": "#!/bin/sh\nlefthook run pre-push\n",
			},
			plain: map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    ledger:\n      run: ledger hook pre-commit\n"},
			want:  []string{cant + notLedgers(".git/hooks") + initSay},
			init: []string{cant + notLedgers(".git/hooks") + "; in lefthook.yml, make pre-commit run `" + run + " hook pre-commit`, " +
				"pre-merge-commit run `" + run + " hook pre-merge-commit` and pre-push run `" + run + " hook pre-push {1} {2}`, " +
				"pre-push's with use_stdin: true, each before anything else"},
		},
		{
			name: "husky's hooks, running ledger hook among their own", set: ".husky", dir: ".husky", hooks: hooksOf(".husky", own),
			want: []string{cant + "core.hooksPath is .husky" + initSay},
			init: []string{cant + notLedgers(".husky") + "; " + all(".husky") + inTree},
		},
		{
			name: "husky v9's runners, the change going in husky's own hooks", set: ".husky/_", dir: ".husky/_", hooks: hooksOf(".husky/_", huskyRunner),
			plain: map[string]string{".husky/pre-commit": "ledger hook pre-commit\n"},
			want:  []string{cant + "core.hooksPath is .husky/_" + initSay},
			init:  []string{cant + notLedgers(".husky/_") + "; " + all(".husky") + inTree},
		},
		{
			name: "a folder named _ holding hooks husky didn't make", set: "hooks/_", dir: "hooks/_", hooks: hooksOf("hooks/_", own),
			want: []string{cant + "core.hooksPath is hooks/_" + initSay},
			init: []string{cant + notLedgers("hooks/_") + "; " + all("hooks/_") + inTree},
		},
		{
			name: "a committed folder core.hooksPath names, missing", set: ".githooks", dir: ".githooks",
			want: []string{cant + "core.hooksPath is .githooks" + initSay},
			init: []string{cant + ".githooks/pre-commit isn't there, .githooks/pre-merge-commit isn't there and .githooks/pre-push isn't there; " + all(".githooks") + inTree},
		},
		{
			name: "Git LFS's stock pre-push in the folder core.hooksPath names", set: ".githooks", dir: ".githooks", hooks: with(ledgers(".githooks"), map[string]string{".githooks/pre-push": lfs}),
			want: []string{cant + "core.hooksPath is .githooks" + initSay},
			init: []string{cant + ".githooks/pre-push isn't Ledger's; make .githooks/pre-push run `" + run + " hook pre-push \"$@\"`, before anything else" + stdin + inTree},
		},
		{
			name: "Ledger's own hooks in a folder in the working tree core.hooksPath names", set: ".githooks", dir: ".githooks", hooks: ledgers(".githooks"),
			want: []string{cant + "Ledger's are in .githooks, a folder in the working tree that a reset to before they existed takes away; " +
				"unset core.hooksPath with git config --unset core.hooksPath, then run ledger init, or protect the default branch against force pushes on the remote"},
		},
		{
			name: "Ledger's own hooks in a global folder outside the checkout", set: "~/hooks", dir: "OUT/hooks",
			hooks: map[string]string{"OUT/hooks/pre-commit": ledgersScript("pre-commit"), "OUT/hooks/pre-merge-commit": ledgersScript("pre-merge-commit"), "OUT/hooks/pre-push": ledgersScript("pre-push")},
		},
		{
			name: "a global folder outside the checkout", set: "~/hooks", dir: "OUT/hooks",
			hooks: map[string]string{"OUT/hooks/pre-commit": ledgersScript("pre-commit"), "OUT/hooks/pre-merge-commit": ledgersScript("pre-merge-commit"), "OUT/hooks/pre-push": own},
			want:  []string{cant + "core.hooksPath is ~/hooks" + initSay},
			init:  []string{cant + "OUT/hooks/pre-push isn't Ledger's; make OUT/hooks/pre-push run `" + run + " hook pre-push \"$@\"`, before anything else" + stdin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, out, ledgerDir := t.TempDir(), t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(ledgerDir, "ledger"), "#!/bin/sh\n", 0o755)
			at := func(name string) string {
				if rest, ok := strings.CutPrefix(name, "OUT/"); ok {
					return filepath.Join(out, rest)
				}
				return filepath.Join(root, name)
			}
			fake := gittest.New().Stdout(hooksDir, at(tt.dir)+"\n").Stdout("lfs version", "git-lfs/3.8.1\n").Stdout(locate, checkout(root))
			if tt.noLFS {
				fake.Exit("lfs version", 1)
			}
			if tt.set == "" {
				fake.Exit(hooksPath, 1)
			} else {
				fake.Stdout(hooksPath, tt.set+"\n")
			}
			for name, script := range tt.hooks {
				writeFile(t, at(name), strings.ReplaceAll(script, bin, ledgerDir), 0o755)
			}
			for name, script := range tt.plain {
				writeFile(t, at(name), strings.ReplaceAll(script, bin, ledgerDir), 0o644)
			}
			for name, to := range tt.links {
				if err := os.Symlink(to, at(name)); err != nil {
					t.Fatal(err)
				}
			}
			placed := func(lines []string) []string {
				var placed []string
				for _, line := range lines {
					placed = append(placed, strings.ReplaceAll(strings.ReplaceAll(line, "OUT", out), bin, ledgerDir))
				}
				return placed
			}
			want, wantInit := placed(tt.want), placed(tt.want)
			if tt.init != nil {
				wantInit = placed(tt.init)
			}

			got, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || !slices.Equal(got.Reports(), want) || got.On() != (len(want) == 0) {
				t.Errorf("fileStatus(core.hooksPath %q) = on %v, %q, %v\nwant on %v, %q", tt.set, got.On(), got.Reports(), err, len(want) == 0, want)
			}
			if lines := got.InitReports(filepath.Join(ledgerDir, "ledger")); !slices.Equal(lines, wantInit) {
				t.Errorf("InitReports() = %q\nwant %q", lines, wantInit)
			}
			wantHook := slices.DeleteFunc(slices.Clone(want), func(line string) bool { return strings.HasPrefix(line, cant) })
			if lines := got.HookReports(); !slices.Equal(lines, wantHook) {
				t.Errorf("HookReports() = %q\nwant %q", lines, wantHook)
			}
		})
	}
}

func TestInitReportsNameLedgerByNameWhereItsPathIsntKnown(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".husky", "pre-commit"), own, 0o755)
	fake := gittest.New().Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(root, ".husky")+"\n").Stdout(locate, checkout(root))
	got, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	if lines := got.InitReports(""); len(lines) != 1 || !strings.Contains(lines[0], "make .husky/pre-commit run `ledger hook pre-commit`") {
		t.Errorf("InitReports(\"\") = %q, want ledger named by name", lines)
	}
}

func TestFileStatusSaysGitRunsNoHooksWhereCoreHooksPathIsEmpty(t *testing.T) {
	fake := gittest.New().Stdout(hooksPath, "\n") // git can name no hooks folder, so isn't asked for one

	got, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

	want := []string{off + "a commit or a push: core.hooksPath is empty, so git runs no hooks; unset it with git config --unset core.hooksPath, then run ledger init"}
	if err != nil || got.On() || !slices.Equal(got.Reports(), want) {
		t.Errorf("fileStatus(empty core.hooksPath) = on %v, %q, %v; want off, %q", got.On(), got.Reports(), err, want)
	}
}

func TestFileStatusFailsWhereGitDoes(t *testing.T) {
	fake := gittest.New().Exit(hooksPath, 1).Exit(hooksDir, 128)

	if _, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err == nil {
		t.Errorf("fileStatus() where git can't say where its hooks are = nil error, want git's")
	}
}

// fileStatus is the status of the hook files git runs, as init reads it
// until it writes Ledger's entries in git's config.
func fileStatus(ctx context.Context, repo git.Repo) (githooks.Status, error) {
	p, err := githooks.Locate(ctx, repo)
	if err != nil {
		return githooks.Status{}, err
	}
	return p.Status(), nil
}

// checkout is what git prints locating the checkout at root: root, then
// its git folder, .git in it.
func checkout(root string) string {
	return root + "\n" + filepath.Join(root, ".git") + "\n"
}

func writeFile(t *testing.T, path, text string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), perm); err != nil {
		t.Fatal(err)
	}
}

func TestInitLines(t *testing.T) {
	tests := []struct {
		name string
		set  string // core.hooksPath; "" for unset
		want []string
	}{
		{"Ledger's hooks, on", "", []string{"git hooks: on, so ledger hook checks the record before each commit, merge and push"}},
		{"core.hooksPath naming git's own folder, on", ".git/hooks", []string{"git hooks: on, so ledger hook checks the record before each commit, merge and push"}},
		{"core.hooksPath naming a folder beside git's own", ".git/hooks-old", []string{
			"wrote no git hooks: core.hooksPath is .git/hooks-old, where git runs the project's own",
			"report: Ledger can't confirm git's hooks check the record: .git/hooks-old/pre-commit isn't there, .git/hooks-old/pre-merge-commit isn't there and " +
				".git/hooks-old/pre-push isn't there; make .git/hooks-old/pre-commit run `ledger hook pre-commit`, .git/hooks-old/pre-merge-commit run `ledger hook pre-merge-commit` " +
				"and .git/hooks-old/pre-push run `ledger hook pre-push \"$@\"`, each before anything else, pre-push given git's stdin, saved first where another " +
				"command reads it too, such as Git LFS",
		}},
		{"core.hooksPath set", ".husky", []string{
			"wrote no git hooks: core.hooksPath is .husky, where git runs the project's own",
			"report: Ledger can't confirm git's hooks check the record: .husky/pre-commit isn't there, .husky/pre-merge-commit isn't there and " +
				".husky/pre-push isn't there; make .husky/pre-commit run `ledger hook pre-commit`, .husky/pre-merge-commit run `ledger hook pre-merge-commit` " +
				"and .husky/pre-push run `ledger hook pre-push \"$@\"`, each before anything else, pre-push given git's stdin, saved first where another " +
				"command reads it too, such as Git LFS; a hook kept in the working tree lapses on a reset to before it existed, so protect the default " +
				"branch against force pushes on the remote",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n").Stdout(locate, checkout(root))
			if tt.set != "" {
				fake.Stdout(hooksPath, tt.set+"\n").Stdout(hooksDir, filepath.Join(root, tt.set)+"\n")
			}
			writeFile(t, filepath.Join(root, bin, "ledger"), "#!/bin/sh\n", 0o755)
			for name, script := range ledgers(filepath.Join(root, ".git", "hooks")) {
				writeFile(t, name, strings.ReplaceAll(script, bin, filepath.Join(root, bin)), 0o755)
			}
			status, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: root})
			if err != nil {
				t.Fatal(err)
			}

			if got := status.InitLines(""); !slices.Equal(got, tt.want) {
				t.Errorf("InitLines() = %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestInitLinesOfHooksAnOlderLedgerWroteSayTheyCheckAndToRewriteThem(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n").Stdout(locate, checkout(root))
	ledger := filepath.Join(root, bin, "ledger")
	writeFile(t, ledger, "#!/bin/sh\n", 0o755)
	for _, name := range githooks.Names() {
		writeFile(t, filepath.Join(root, ".git", "hooks", name), githooks.Call{Binary: ledger, Older: true}.Script(name), 0o755)
	}
	status, err := fileStatus(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"git hooks: on, so ledger hook checks the record before each commit, merge and push",
		"report: Ledger's git hooks were written by an older Ledger, and stop every commit and push once ledger is uninstalled; ledger init rewrites them",
	}
	if got := status.InitLines(""); !slices.Equal(got, want) {
		t.Errorf("InitLines() = %q\nwant %q", got, want)
	}
}

// binLedger stands for the ledger in bin, made in each test.
const binLedger = bin + "/ledger"

func TestRead(t *testing.T) {
	const (
		unset = "unset it with git config --unset "
		path  = "; run ledger init as the ledger on the PATH"
	)
	tests := []struct {
		name    string
		entries string // what git prints of Ledger's entries in its config; "" for none
		want    []string
	}{
		{name: "Ledger's githookstest.Entries, as it writes them", entries: githookstest.Ledgers(binLedger, githooks.Names()...)},
		{
			name: "Ledger's githookstest.Entries, enabled said in so many words", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-commit.enabled", "true"),
		},
		{
			name: "none, as before ledger init",
			want: []string{off + "a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config " +
				"and hook.ledger-pre-push isn't in git's config; run ledger init"},
		},
		{
			name: "pre-push's missing", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit"),
			want: []string{off + "a push: hook.ledger-pre-push isn't in git's config; run ledger init"},
		},
		{
			name: "pre-merge-commit's missing", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-push"),
			want: []string{off + "a merge: hook.ledger-pre-merge-commit isn't in git's config; run ledger init"},
		},
		{
			name: "pre-commit's out of date", entries: githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push") +
				githookstest.Setting("hook.ledger-pre-commit.event", "pre-commit") + githookstest.Setting("hook.ledger-pre-commit.command", "exec '"+binLedger+"' hook pre-commit"),
			want: []string{off + "a commit: hook.ledger-pre-commit isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "someone else's command under pre-push's name", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-push") + githookstest.Setting("hook.ledger-pre-push.command", "npx lint-staged"),
			want: []string{off + "a push: hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-push's for another event", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-commit") + githookstest.Setting("hook.ledger-pre-push.command", githooks.Command(binLedger, "pre-push")),
			want: []string{off + "a push: hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-commit's with its command alone", entries: githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push") +
				githookstest.Setting("hook.ledger-pre-commit.command", githooks.Command(binLedger, "pre-commit")),
			want: []string{off + "a commit: hook.ledger-pre-commit isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "one missing and one out of date, in one line", entries: githookstest.Ledgers(binLedger, "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-push") + githookstest.Setting("hook.ledger-pre-push.command", "true"),
			want: []string{off + "a commit or a push: hook.ledger-pre-commit isn't in git's config and hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-push's disabled", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-push.enabled", "false"),
			want: []string{off + "a push: hook.ledger-pre-push.enabled is false; " + unset + "hook.ledger-pre-push.enabled"},
		},
		{
			name: "two disabled, as git reads a boolean", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-commit.enabled", "Off") + githookstest.Setting("hook.ledger-pre-push.enabled", "0"),
			want: []string{off + "a commit or a push: hook.ledger-pre-commit.enabled and hook.ledger-pre-push.enabled are false; " +
				"unset them with git config --unset hook.ledger-pre-commit.enabled and git config --unset hook.ledger-pre-push.enabled"},
		},
		{
			name: "disabled and missing, a line each", entries: githookstest.Setting("hook.ledger-pre-commit.enabled", "no") + githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push"),
			want: []string{
				off + "a commit: hook.ledger-pre-commit isn't in git's config; run ledger init",
				off + "a commit: hook.ledger-pre-commit.enabled is false; " + unset + "hook.ledger-pre-commit.enabled",
			},
		},
		{
			name: "pre-commit's calling a ledger that isn't there", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push"),
			want: []string{"hook.ledger-pre-commit calls /nowhere/ledger, which isn't there or can't run, so every commit goes unchecked" + path},
		},
		{
			name: "pre-push's calling a ledger that can't run", entries: githookstest.Entry("pre-push", bin+"/plain/ledger") + githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit"),
			want: []string{"hook.ledger-pre-push calls " + bin + "/plain/ledger, which isn't there or can't run, so every push goes unchecked" + path},
		},
		{
			name: "each calling a ledger that isn't there, named once", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Entry("pre-merge-commit", "/nowhere/ledger") + githookstest.Entry("pre-push", "/nowhere/ledger"),
			want: []string{"hook.ledger-pre-commit, hook.ledger-pre-merge-commit and hook.ledger-pre-push call /nowhere/ledger, which isn't there or can't run, so every commit and push goes unchecked" + path},
		},
		{
			name: "calling two ledgers that aren't there, a line each", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Entry("pre-merge-commit", binLedger) + githookstest.Entry("pre-push", "/gone/ledger"),
			want: []string{
				"hook.ledger-pre-commit calls /nowhere/ledger, which isn't there or can't run, so every commit goes unchecked" + path,
				"hook.ledger-pre-push calls /gone/ledger, which isn't there or can't run, so every push goes unchecked" + path,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ledgerDir := t.TempDir()
			writeFile(t, filepath.Join(ledgerDir, "ledger"), "#!/bin/sh\n", 0o755)
			writeFile(t, filepath.Join(ledgerDir, "plain", "ledger"), "#!/bin/sh\n", 0o644)
			fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, strings.ReplaceAll(tt.entries, bin, ledgerDir))
			if tt.entries == "" {
				fake.Exit(githookstest.Entries, 1)
			}

			got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

			var want []string
			for _, line := range tt.want {
				want = append(want, strings.ReplaceAll(line, bin, ledgerDir))
			}
			if err != nil || !slices.Equal(got.Reports(), want) || got.On() != (len(want) == 0) {
				t.Errorf("Read() = on %v, %q, %v\nwant on %v, %q", got.On(), got.Reports(), err, len(want) == 0, want)
			}
			if lines := got.HookReports(); !slices.Equal(lines, want) {
				t.Errorf("HookReports() = %q\nwant %q", lines, want)
			}
			if lines := got.InitReports(filepath.Join(ledgerDir, "ledger")); !slices.Equal(lines, want) {
				t.Errorf("InitReports() = %q\nwant %q", lines, want)
			}
		})
	}
}

func TestReadSaysTheGitOnThePathRunsNoConfigHooks(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner // answering the probe alone, as Ledger's entries go unread
	}{
		{"a git without git hook", gittest.New().Exit(githookstest.Probe, 1)},
		{"a git without git hook list", gittest.New().Exit(githookstest.Probe, 129)},
		{"a git that lists no config hook", gittest.New().Stdout(githookstest.Probe, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := githooks.Read(t.Context(), git.Repo{Runner: tt.fake, Dir: t.TempDir()})

			want := []string{off + "a commit or a push: the git on the PATH runs no config hooks; upgrade git, then run ledger init"}
			if err != nil || got.On() || !slices.Equal(got.Reports(), want) {
				t.Errorf("Read() = on %v, %q, %v; want off, %q", got.On(), got.Reports(), err, want)
			}
		})
	}
}

func TestReadReadsNothingButLedgersEntries(t *testing.T) {
	fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, "")
	if _, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}

	var ran []string
	for _, c := range fake.Ran() {
		ran = append(ran, strings.Join(c.Args, " "))
	}
	if want := []string{githookstest.Probe, githookstest.Entries}; !slices.Equal(ran, want) {
		t.Errorf("Read() ran git %q, want %q", ran, want)
	}
}

func TestReadFailsWhereGitDoes(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner
	}{
		{"asked whether it runs config hooks", gittest.New().Exit(githookstest.Probe, 128)},
		{"reading its config", gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Exit(githookstest.Entries, 128)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := githooks.Read(t.Context(), git.Repo{Runner: tt.fake, Dir: t.TempDir()}); err == nil {
				t.Errorf("Read() with git failing %s = nil error, want git's", tt.name)
			}
		})
	}
}

func TestInitLinesOfEntriesThatAreOnSayTheyCheck(t *testing.T) {
	ledgerDir := t.TempDir()
	writeFile(t, filepath.Join(ledgerDir, "ledger"), "#!/bin/sh\n", 0o755)
	fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, strings.ReplaceAll(githookstest.Ledgers(binLedger, githooks.Names()...), bin, ledgerDir))
	status, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"git hooks: on, so ledger hook checks the record before each commit, merge and push"}
	if got := status.InitLines(""); !slices.Equal(got, want) {
		t.Errorf("InitLines() = %q, want %q", got, want)
	}
}

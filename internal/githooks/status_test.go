package githooks_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
)

const (
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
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

func TestStatus(t *testing.T) {
	const (
		cant    = "Ledger can't confirm git's hooks check the record: "
		initSay = "; ledger init says what each must run"
		stdin   = ", pre-push given git's stdin, saved first where another command reads it too, such as Git LFS"
		inTree  = "; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote"
		gone    = ""
		// run is how a line in git's own folder, or outside the working
		// tree, calls the ledger: by its full path. A line in a file in the
		// working tree, which is committed, calls it by name.
		run = "'" + bin + "/ledger'"
	)
	lfs := lfsStock("pre-push")
	all := func(dir string) string {
		return "make " + dir + "/pre-commit run `ledger hook pre-commit || exit 1`, " + dir + "/pre-merge-commit run `ledger hook pre-merge-commit || exit 1` and " +
			dir + "/pre-push run `ledger hook pre-push \"$@\" || exit 1`, each before anything else" + stdin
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
			want:  []string{".git/hooks/pre-commit calls /nowhere/ledger, which isn't there, so every commit fails until ledger init rewrites it"},
		},
		{
			name: "each of Ledger's hooks calling a ledger that isn't there, named once", dir: ".git/hooks",
			hooks: map[string]string{
				".git/hooks/pre-commit":       githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-commit"),
				".git/hooks/pre-merge-commit": githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-merge-commit"),
				".git/hooks/pre-push":         githooks.Call{Binary: "/nowhere/ledger"}.Script("pre-push"),
			},
			want: []string{".git/hooks/pre-commit, .git/hooks/pre-merge-commit and .git/hooks/pre-push call /nowhere/ledger, which isn't there, so every commit and push fails until ledger init rewrites them"},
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
			init: []string{cant + ".git/hooks/pre-push isn't Ledger's; make .git/hooks/pre-push run `" + run + " hook pre-push \"$@\" || exit 1`, before anything else" + stdin},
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
				cant + ".git/hooks/pre-commit isn't Ledger's; make .git/hooks/pre-commit run `" + run + " hook pre-commit || exit 1`, before anything else",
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
			init:  []string{cant + ".git/hooks/pre-commit isn't Ledger's; make .git/hooks/pre-commit run `" + run + " hook pre-commit || exit 1`, before anything else"},
		},
		{
			name: "lefthook's shims in git's own folder", dir: ".git/hooks", hooks: map[string]string{
				".git/hooks/pre-commit": "#!/bin/sh\nlefthook run pre-commit\n", ".git/hooks/pre-merge-commit": "#!/bin/sh\nlefthook run pre-merge-commit\n", ".git/hooks/pre-push": "#!/bin/sh\nlefthook run pre-push\n",
			},
			plain: map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    ledger:\n      run: ledger hook pre-commit\n"},
			want:  []string{cant + notLedgers(".git/hooks") + initSay},
			init: []string{cant + notLedgers(".git/hooks") + "; in lefthook.yml, make pre-commit run `ledger hook pre-commit`, " +
				"pre-merge-commit run `ledger hook pre-merge-commit` and pre-push run `ledger hook pre-push {1} {2}`, " +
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
			init: []string{cant + notLedgers(".husky/_") + "; " + all(".husky") +
				"; .husky/pre-merge-commit and .husky/pre-push aren't there yet, so create them, executable" + inTree},
		},
		{
			name: "husky's folder _ not made yet, as in a fresh clone, the change still going in husky's own hooks", set: ".husky/_", dir: ".husky/_",
			plain: map[string]string{".husky/pre-commit": "npm test\n", ".husky/pre-merge-commit": "npm test\n"},
			want:  []string{cant + "core.hooksPath is .husky/_" + initSay},
			init: []string{cant + ".husky/_/pre-commit isn't there, .husky/_/pre-merge-commit isn't there and .husky/_/pre-push isn't there; " + all(".husky") +
				"; .husky/pre-push isn't there yet, so create it, executable" + inTree},
		},
		{
			name: "lefthook's pre-commit beside a shell pre-push, each advised as its own file is", dir: ".git/hooks",
			hooks: with(ledgers(".git/hooks"), map[string]string{
				".git/hooks/pre-commit": "#!/bin/sh\nlefthook run pre-commit\n", ".git/hooks/pre-push": "#!/bin/sh\nmake lint\n",
			}),
			want: []string{cant + ".git/hooks/pre-commit isn't Ledger's and .git/hooks/pre-push isn't Ledger's" + initSay},
			init: []string{cant + ".git/hooks/pre-commit isn't Ledger's and .git/hooks/pre-push isn't Ledger's; make .git/hooks/pre-push run `" + run +
				" hook pre-push \"$@\" || exit 1`, before anything else" + stdin + "; in lefthook.yml, make pre-commit run `ledger hook pre-commit`, before anything else"},
		},
		{
			name: "a folder named _ holding hooks husky didn't make", set: "hooks/_", dir: "hooks/_", hooks: hooksOf("hooks/_", own),
			want: []string{cant + "core.hooksPath is hooks/_" + initSay},
			init: []string{cant + notLedgers("hooks/_") + "; " + all("hooks/_") + inTree},
		},
		{
			name: "a committed folder core.hooksPath names, missing", set: ".githooks", dir: ".githooks",
			want: []string{cant + "core.hooksPath is .githooks" + initSay},
			init: []string{cant + ".githooks/pre-commit isn't there, .githooks/pre-merge-commit isn't there and .githooks/pre-push isn't there; " + all(".githooks") +
				"; .githooks/pre-commit, .githooks/pre-merge-commit and .githooks/pre-push aren't there yet, so create them, executable" + inTree},
		},
		{
			name: "Git LFS's stock pre-push in the folder core.hooksPath names", set: ".githooks", dir: ".githooks", hooks: with(ledgers(".githooks"), map[string]string{".githooks/pre-push": lfs}),
			want: []string{cant + "core.hooksPath is .githooks" + initSay},
			init: []string{cant + ".githooks/pre-push isn't Ledger's; make .githooks/pre-push run `ledger hook pre-push \"$@\" || exit 1`, before anything else" + stdin + inTree},
		},
		{
			name: "Ledger's own hooks in the repository's root, core.hooksPath being .", set: ".", dir: ".", hooks: ledgers("."),
			want: []string{cant + "Ledger's are in ., a folder in the working tree that a reset to before they existed takes away; " +
				"unset core.hooksPath with git config --unset core.hooksPath, then run ledger init, or protect the default branch against force pushes on the remote"},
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
			init:  []string{cant + "OUT/hooks/pre-push isn't Ledger's; make OUT/hooks/pre-push run `" + run + " hook pre-push \"$@\" || exit 1`, before anything else" + stdin},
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
			fake := gittest.New().Stdout(hooksDir, at(tt.dir)+"\n").Stdout("lfs version", "git-lfs/3.8.1\n")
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

			got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || !slices.Equal(got.Reports(), want) || got.On() != (len(want) == 0) {
				t.Errorf("Read(core.hooksPath %q) = on %v, %q, %v\nwant on %v, %q", tt.set, got.On(), got.Reports(), err, len(want) == 0, want)
			}
			if lines := got.InitReports(filepath.Join(ledgerDir, "ledger")); !slices.Equal(lines, wantInit) {
				t.Errorf("InitReports() = %q\nwant %q", lines, wantInit)
			}
		})
	}
}

func TestInitReportsNameLedgerByNameWhereItsPathIsntKnown(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".husky", "pre-commit"), own, 0o755)
	fake := gittest.New().Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(root, ".husky")+"\n")
	got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	if lines := got.InitReports(""); len(lines) != 1 || !strings.Contains(lines[0], "make .husky/pre-commit run `ledger hook pre-commit || exit 1`") {
		t.Errorf("InitReports(\"\") = %q, want ledger named by name", lines)
	}
}

func TestReadSaysGitRunsNoHooksWhereCoreHooksPathIsEmpty(t *testing.T) {
	fake := gittest.New().Stdout(hooksPath, "\n") // git can name no hooks folder, so isn't asked for one

	got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

	want := []string{off + "a commit or a push: core.hooksPath is empty, so git runs no hooks; unset it with git config --unset core.hooksPath, then run ledger init"}
	if err != nil || got.On() || !slices.Equal(got.Reports(), want) {
		t.Errorf("Read(empty core.hooksPath) = on %v, %q, %v; want off, %q", got.On(), got.Reports(), err, want)
	}
}

func TestReadFailsWhereGitDoes(t *testing.T) {
	fake := gittest.New().Exit(hooksPath, 1).Exit(hooksDir, 128)

	if _, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err == nil {
		t.Errorf("Read() where git can't say where its hooks are = nil error, want git's")
	}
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
		{"core.hooksPath set", ".husky", []string{
			"wrote no git hooks: core.hooksPath is .husky, where git runs the project's own",
			"report: Ledger can't confirm git's hooks check the record: .husky/pre-commit isn't there, .husky/pre-merge-commit isn't there and " +
				".husky/pre-push isn't there; make .husky/pre-commit run `ledger hook pre-commit || exit 1`, .husky/pre-merge-commit run `ledger hook pre-merge-commit || exit 1` " +
				"and .husky/pre-push run `ledger hook pre-push \"$@\" || exit 1`, each before anything else, pre-push given git's stdin, saved first where another " +
				"command reads it too, such as Git LFS; .husky/pre-commit, .husky/pre-merge-commit and .husky/pre-push aren't there yet, so create them, " +
				"executable; a hook kept in the working tree lapses on a reset to before it existed, so protect the default " +
				"branch against force pushes on the remote",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
			if tt.set != "" {
				fake.Stdout(hooksPath, tt.set+"\n").Stdout(hooksDir, filepath.Join(root, tt.set)+"\n")
			}
			writeFile(t, filepath.Join(root, bin, "ledger"), "#!/bin/sh\n", 0o755)
			for name, script := range ledgers(filepath.Join(root, ".git", "hooks")) {
				writeFile(t, name, strings.ReplaceAll(script, bin, filepath.Join(root, bin)), 0o755)
			}
			status, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})
			if err != nil {
				t.Fatal(err)
			}

			if got := status.InitLines(""); !slices.Equal(got, tt.want) {
				t.Errorf("InitLines() = %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestHookReportsLeaveOutWhatLedgerCantConfirm(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".husky", "pre-commit"), own, 0o755)
	fake := gittest.New().Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(root, ".husky")+"\n")
	got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	if reports := got.HookReports(); len(reports) != 0 || len(got.Reports()) == 0 {
		t.Errorf("HookReports() = %q, with Reports() %q; want none, though Reports says Ledger can't confirm them", reports, got.Reports())
	}
}

func TestHookReportsKeepWhatsOffInLedgersOwn(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
	got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	if reports := got.HookReports(); !slices.Equal(reports, got.Reports()) || len(reports) != 1 {
		t.Errorf("HookReports() = %q, want what Reports() says, %q", reports, got.Reports())
	}
}

func TestHookReportsKeepGitLFSsLine(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(root, "bin", "ledger")
	writeFile(t, ledger, "#!/bin/sh\n", 0o755)
	for _, name := range githooks.Names() {
		writeFile(t, filepath.Join(root, ".git", "hooks", name), githooks.Call{Binary: ledger}.Script(name), 0o755)
	}
	writeFile(t, filepath.Join(root, ".gitattributes"), "*.bin filter=lfs\n", 0o644)
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n").Stdout("lfs version", "git-lfs/3.8.1\n")
	got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Git LFS is used here, but .git/hooks/pre-push doesn't run it, so a push sends no LFS objects; run ledger init"}
	if reports := got.HookReports(); !slices.Equal(reports, want) {
		t.Errorf("HookReports() = %q, want %q", reports, want)
	}
}

func TestStatusWritingReadsTheScriptsInPlaceOfTheDisk(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(root, "bin", "ledger")
	writeFile(t, ledger, "#!/bin/sh\n", 0o755)
	writeFile(t, filepath.Join(root, ".git", "hooks", githooks.PreCommit), "#!/bin/sh\nmake lint\n", 0o755)
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
	place, err := githooks.Locate(t.Context(), git.Repo{Runner: fake, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	scripts := make(map[string][]byte)
	for _, name := range githooks.Names() {
		scripts[name] = []byte(githooks.Call{Binary: ledger}.Script(name))
	}

	got := place.StatusWriting(scripts)

	if !got.On() {
		t.Errorf("StatusWriting(Ledger's three hooks) = %q, want on", got.Reports())
	}
	if place.Status().On() {
		t.Errorf("Status() of the place itself is on, want what's on disk, the hooks off")
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".git", "hooks")); err != nil || len(entries) != 1 {
		t.Errorf(".git/hooks holds %v, %v; want only the hook it held, nothing written", entries, err)
	}
}

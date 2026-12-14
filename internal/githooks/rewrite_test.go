package githooks_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
)

// olderScript is Ledger's hook of the name as an older Ledger wrote it,
// calling the ledger at binary, pre-push running Git LFS's where lfs is set.
func olderScript(name, binary string, lfs bool) string {
	return githooks.Call{Binary: binary, LFS: lfs, Older: true}.Script(name)
}

// currentScript is Ledger's hook of the name as init writes it now.
func currentScript(name, binary string, lfs bool) string {
	return githooks.Call{Binary: binary, LFS: lfs}.Script(name)
}

func TestRewriteOlder(t *testing.T) {
	const ledger = bin + "/ledger"
	tests := []struct {
		name  string
		hooks map[string]string // executable files, by their paths from .git/hooks
		plain map[string]string // files in .git/hooks git can't execute, by name
		links map[string]string // links in .git/hooks, by name, to where they lead
		want  map[string]string // the hooks rewritten, by name, and what each holds after
	}{
		{
			name:  "an older Ledger's pre-commit",
			hooks: map[string]string{"pre-commit": olderScript("pre-commit", ledger, false)},
			want:  map[string]string{"pre-commit": currentScript("pre-commit", ledger, false)},
		},
		{
			name:  "an older Ledger's pre-merge-commit",
			hooks: map[string]string{"pre-merge-commit": olderScript("pre-merge-commit", ledger, false)},
			want:  map[string]string{"pre-merge-commit": currentScript("pre-merge-commit", ledger, false)},
		},
		{
			name:  "an older Ledger's pre-push",
			hooks: map[string]string{"pre-push": olderScript("pre-push", ledger, false)},
			want:  map[string]string{"pre-push": currentScript("pre-push", ledger, false)},
		},
		{
			name:  "an older Ledger's pre-push running Git LFS's",
			hooks: map[string]string{"pre-push": olderScript("pre-push", ledger, true)},
			want:  map[string]string{"pre-push": currentScript("pre-push", ledger, true)},
		},
		{
			name: "each of an older Ledger's hooks, together",
			hooks: map[string]string{
				"pre-commit":       olderScript("pre-commit", ledger, false),
				"pre-merge-commit": olderScript("pre-merge-commit", ledger, false),
				"pre-push":         olderScript("pre-push", ledger, true),
			},
			want: map[string]string{
				"pre-commit":       currentScript("pre-commit", ledger, false),
				"pre-merge-commit": currentScript("pre-merge-commit", ledger, false),
				"pre-push":         currentScript("pre-push", ledger, true),
			},
		},
		{
			name:  "an older Ledger's hook calling a ledger that isn't there, calling it still",
			hooks: map[string]string{"pre-commit": olderScript("pre-commit", "/nowhere/ledger", false)},
			want:  map[string]string{"pre-commit": currentScript("pre-commit", "/nowhere/ledger", false)},
		},
		{
			name: "an older Ledger's hook beside current ones",
			hooks: map[string]string{
				"pre-commit":       currentScript("pre-commit", ledger, false),
				"pre-merge-commit": currentScript("pre-merge-commit", ledger, false),
				"pre-push":         olderScript("pre-push", ledger, false),
			},
			want: map[string]string{"pre-push": currentScript("pre-push", ledger, false)},
		},
		{
			name:  "Ledger's hooks in the current form",
			hooks: map[string]string{"pre-commit": currentScript("pre-commit", ledger, false), "pre-push": currentScript("pre-push", ledger, true)},
		},
		{
			name:  "a hook of the project's own",
			hooks: map[string]string{"pre-commit": own},
		},
		{
			name:  "an older Ledger's hook with a line added",
			hooks: map[string]string{"pre-commit": olderScript("pre-commit", ledger, false) + "make lint\n"},
		},
		{
			name:  "Git LFS's stock pre-push",
			hooks: map[string]string{"pre-push": lfsStock("pre-push")},
		},
		{
			name: "no hooks",
		},
		{
			name:  "an older Ledger's hook git can't run",
			plain: map[string]string{"pre-commit": olderScript("pre-commit", ledger, false)},
		},
		{
			name:  "a link that leads nowhere",
			links: map[string]string{"pre-commit": "nowhere"},
		},
		{
			name:  "a link to a folder",
			links: map[string]string{"pre-commit": "."},
		},
		{
			name:  "a link to an older Ledger's hook, replaced by a file in the current form",
			hooks: map[string]string{"../../hooks/pre-commit": olderScript("pre-commit", ledger, false)},
			links: map[string]string{"pre-commit": "../../hooks/pre-commit"},
			want:  map[string]string{"pre-commit": currentScript("pre-commit", ledger, false)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, ledgerDir := t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(ledgerDir, "ledger"), "#!/bin/sh\n", 0o755)
			dir := filepath.Join(root, ".git", "hooks")
			placed := func(script string) string { return strings.ReplaceAll(script, bin, ledgerDir) }
			for name, script := range tt.hooks {
				writeFile(t, filepath.Join(dir, name), placed(script), 0o755)
			}
			for name, script := range tt.plain {
				writeFile(t, filepath.Join(dir, name), placed(script), 0o644)
			}
			for name, to := range tt.links {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, dir+"\n")

			got, err := githooks.RewriteOlder(t.Context(), git.Repo{Runner: fake, Dir: root})

			var want []string
			for _, name := range githooks.Names() {
				if _, ok := tt.want[name]; ok {
					want = append(want, ".git/hooks/"+name)
				}
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("RewriteOlder() = %q, %v; want %q, nil", got, err, want)
			}
			for _, name := range githooks.Names() {
				path := filepath.Join(dir, name)
				switch after, rewritten := tt.want[name]; {
				case rewritten:
					wantFile(t, path, placed(after), githooks.Perm)
				case tt.hooks[name] != "":
					wantFile(t, path, placed(tt.hooks[name]), 0o755)
				case tt.plain[name] != "":
					wantFile(t, path, placed(tt.plain[name]), 0o644)
				case tt.links[name] != "":
					if to, err := os.Readlink(path); err != nil || to != tt.links[name] {
						t.Errorf("after RewriteOlder(), %s leads to %q, %v; want the link to %q left alone", name, to, err, tt.links[name])
					}
				default:
					if there, err := githooks.There(path); err != nil || there {
						t.Errorf("after RewriteOlder(), %s is there: %v, %v; want nothing written", name, there, err)
					}
				}
			}
			for name, script := range tt.hooks {
				if !slices.Contains(githooks.Names(), name) {
					wantFile(t, filepath.Join(dir, name), placed(script), 0o755)
				}
			}
		})
	}
}

func TestRewriteOlderLeavesHooksOfTheProjectsOwn(t *testing.T) {
	tests := []struct {
		name string
		set  string // core.hooksPath, from the root
	}{
		{"in a folder core.hooksPath names", ".githooks"},
		{"in a folder beside git's own that core.hooksPath names", ".git/hooks-old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, ledgerDir := t.TempDir(), t.TempDir()
			ledger := filepath.Join(ledgerDir, "ledger")
			writeFile(t, ledger, "#!/bin/sh\n", 0o755)
			dir := filepath.Join(root, tt.set)
			for _, name := range githooks.Names() {
				writeFile(t, filepath.Join(dir, name), olderScript(name, ledger, false), 0o755)
			}
			fake := gittest.New().Stdout(hooksPath, tt.set+"\n").Stdout(hooksDir, dir+"\n").Stdout(locate, checkout(root))

			got, err := githooks.RewriteOlder(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || len(got) != 0 {
				t.Errorf("RewriteOlder(core.hooksPath %s) = %q, %v; want nothing rewritten", tt.set, got, err)
			}
			for _, name := range githooks.Names() {
				wantFile(t, filepath.Join(dir, name), olderScript(name, ledger, false), 0o755)
			}
		})
	}
}

func TestRewriteOlderRewritesNothingWhereGitRunsNoHooks(t *testing.T) {
	fake := gittest.New().Stdout(hooksPath, "\n") // git can name no hooks folder, so isn't asked for one

	got, err := githooks.RewriteOlder(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

	if err != nil || len(got) != 0 {
		t.Errorf("RewriteOlder(empty core.hooksPath) = %q, %v; want nothing rewritten", got, err)
	}
}

func TestRewriteOlderInAFolderItCantWriteChangesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	root, ledgerDir := t.TempDir(), t.TempDir()
	ledger := filepath.Join(ledgerDir, "ledger")
	writeFile(t, ledger, "#!/bin/sh\n", 0o755)
	dir := filepath.Join(root, ".git", "hooks")
	for _, name := range githooks.Names() {
		writeFile(t, filepath.Join(dir, name), olderScript(name, ledger, false), 0o755)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, dir+"\n")

	got, err := githooks.RewriteOlder(t.Context(), git.Repo{Runner: fake, Dir: root})

	if err == nil || len(got) != 0 {
		t.Errorf("RewriteOlder() in a folder it can't write = %q, %v; want an error and nothing rewritten", got, err)
	}
	for _, name := range githooks.Names() {
		wantFile(t, filepath.Join(dir, name), olderScript(name, ledger, false), 0o755)
	}
}

func TestRewriteOlderFailsWhereGitDoes(t *testing.T) {
	fake := gittest.New().Exit(hooksPath, 1).Exit(hooksDir, 128)

	if _, err := githooks.RewriteOlder(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err == nil {
		t.Errorf("RewriteOlder() where git can't say where its hooks are = nil error, want git's")
	}
}

func TestRewroteNotice(t *testing.T) {
	tests := []struct {
		name  string
		shown []string
		want  string
	}{
		{"none", nil, ""},
		{"one", []string{".git/hooks/pre-push"}, "rewrote .git/hooks/pre-push in the current form, which passes with a warning once ledger is uninstalled"},
		{"three", []string{".git/hooks/pre-commit", ".git/hooks/pre-merge-commit", ".git/hooks/pre-push"},
			"rewrote .git/hooks/pre-commit, .git/hooks/pre-merge-commit and .git/hooks/pre-push in the current form, which passes with a warning once ledger is uninstalled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := githooks.RewroteNotice(tt.shown); got != tt.want {
				t.Errorf("RewroteNotice(%q) = %q, want %q", tt.shown, got, tt.want)
			}
		})
	}
}

// wantFile fails the test unless the file at path holds text, with perm.
func wantFile(t *testing.T, path, text string, perm os.FileMode) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != text {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, text)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Errorf("Lstat(%s) error = %v", path, err)
		return
	}
	if info.Mode() != perm {
		t.Errorf("%s has mode %v, want %v", path, info.Mode(), perm)
	}
}

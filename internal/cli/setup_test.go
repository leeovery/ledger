package cli_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	locate    = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	gitDirs   = "rev-parse --path-format=absolute --git-dir --git-common-dir"
	worktrees = "worktree list --porcelain"
	headRef   = "symbolic-ref --quiet HEAD"
)

// linkedTo makes l a linked worktree, on branch, of the repository whose
// main checkout, /work/shop, is on mainBranch.
func linkedTo(l *ledger, branch, mainBranch string) {
	l.git.Stdout(gitDirs, "/work/shop/.git/worktrees/wt\n/work/shop/.git\n").
		Stdout(worktrees, "worktree /work/shop\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/"+mainBranch+"\n\n"+
			"worktree "+l.root+"\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/"+branch+"\n").
		GitFolder("/work/shop/.git").Stdout(headRef, "refs/heads/"+branch+"\n")
}

// linkedToBare makes l a linked worktree, on branch, of the bare
// repository /work/shop.git, whose HEAD names trunk; others are the other
// worktrees' listings.
func linkedToBare(l *ledger, branch, others string) {
	l.git.Stdout(gitDirs, "/work/shop.git/worktrees/wt\n/work/shop.git\n").
		Stdout(worktrees, "worktree /work/shop.git\nbare\n\n"+others+"worktree "+l.root+"\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/"+branch+"\n").
		BareRepository("/work/shop.git").Stdout("--git-dir=/work/shop.git symbolic-ref --quiet HEAD", "refs/heads/trunk\n").Stdout(verify("refs/heads/trunk"), "1111111111111111111111111111111111111111\n").
		Stdout(headRef, "refs/heads/"+branch+"\n")
}

// skipAsRoot skips a test of permissions, which root passes whatever they
// are.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which reads and writes whatever the permissions say")
	}
}

// setUpAlready makes l's repository set up, owned by Dalia.
func setUpAlready(l *ledger) {
	write(l.t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Dalia\"\n")
	write(l.t, filepath.Join(l.root, ".ledger", "record.jsonl"), "")
}

// lfsPrePush is the pre-push hook git lfs install writes.
const lfsPrePush = "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { printf >&2 \"\\n%s\\n\\n\" \"This repository is configured for Git LFS but 'git-lfs' was not found on your path.\"; exit 2; }\n" +
	"git lfs pre-push \"$@\"\n"

// executable writes an executable file at path.
func executable(t *testing.T, path, text string) {
	t.Helper()
	write(t, path, text)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// wholeTree is every file and folder under root, git's own included, by
// its path, with its mode and text.
func wholeTree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := make(map[string]string)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		text := ""
		if !d.IsDir() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text = string(data)
		}
		found[p] = fmt.Sprintf("%v %q", info.Mode(), text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// placed is what setup printed, with the test's own folders put as a
// person would see them: the ledger on the PATH as Homebrew's, this
// ledger, where it is another, in /usr/local/bin, and the root as ROOT.
func (l *ledger) placed(out string) string {
	if l.binary != "" {
		out = strings.ReplaceAll(out, l.binary, "/opt/homebrew/bin/ledger")
	}
	if l.self != "" {
		out = strings.ReplaceAll(out, l.self, "/usr/local/bin/ledger")
	}
	return strings.ReplaceAll(out, l.root, "ROOT")
}

// whatSetupSees is what setup printed before the steps: what it sees of
// the folder, and what init would print here.
func whatSetupSees(out string) string {
	seen, _, _ := strings.Cut(out, "## The steps\n")
	return seen
}

func TestSetupSaysWhatItSeesOfTheFolder(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(l *ledger)
		golden  string
	}{
		{"a fresh repository, its owner from git's user.name", func(*ledger) {}, "setup-fresh"},
		{"set up already, as a fresh clone", setUpAlready, "setup-clone"},
		{".ledger.toml that can't be read", func(l *ledger) {
			skipAsRoot(l.t)
			setUpAlready(l)
			if err := os.Chmod(filepath.Join(l.root, ".ledger.toml"), 0o000); err != nil {
				l.t.Fatal(err)
			}
		}, "setup-unreadable-settings"},
		{"git init on master, nothing committed", func(l *ledger) { l.git.Stdout(headRef, "refs/heads/master\n") }, "setup-fresh-master"},
		{"no git repository", func(l *ledger) {
			l.git.Seed(locate, git.Result{Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, &gittest.ExitError{Code: 128})
		}, "setup-no-repository"},
		{"a linked worktree", func(l *ledger) {
			linkedTo(l, "wt", "main")
			l.git.Stdout(branchList(""), "refs/heads/main\nrefs/heads/wt\n")
		}, "setup-worktree"},
		{"a linked worktree whose main checkout is on another branch", func(l *ledger) {
			linkedTo(l, "feature", "develop")
			l.git.Stdout(branchList(""), "refs/heads/develop\nrefs/heads/feature\nrefs/heads/main\n")
		}, "setup-worktree-main-elsewhere"},
		{"a linked worktree, set up already", func(l *ledger) {
			linkedTo(l, "feature", "develop")
			l.git.Stdout(branchList(""), "refs/heads/develop\nrefs/heads/feature\nrefs/heads/main\n")
			setUpAlready(l)
		}, "setup-worktree-clone"},
		{"a linked worktree of a bare repository, on the default branch", func(l *ledger) { linkedToBare(l, "trunk", "") }, "setup-bare"},
		{"a linked worktree of a bare repository on trunk, which no worktree has", func(l *ledger) {
			linkedToBare(l, "feature", "")
		}, "setup-bare-trunk-unmade"},
		{"a linked worktree of a bare repository, off the default branch", func(l *ledger) {
			linkedToBare(l, "feature", "worktree /work/trunk\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/trunk\n\n")
		}, "setup-bare-off-default"},
		{"a linked worktree of a bare repository whose HEAD names an empty trunk, on main, which holds commits", func(l *ledger) {
			linkedToBare(l, "main", "")
			l.git.Exit(verify("refs/heads/trunk"), 1).Stdout(branchList(""), "refs/heads/feature\nrefs/heads/main\n")
		}, "setup-bare-empty-head"},
		{"a linked worktree of a bare repository whose HEAD names an empty trunk, and no main or master", func(l *ledger) {
			linkedToBare(l, "feature", "")
			l.git.Exit(verify("refs/heads/trunk"), 1).Stdout(branchList(""), "refs/heads/feature\nrefs/heads/other\n")
		}, "setup-bare-no-default"},
		{"a linked worktree of a bare repository, the default branch's worktree folder gone", func(l *ledger) {
			linkedToBare(l, "feature", "worktree /work/trunk\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/trunk\n"+
				"prunable gitdir file points to non-existent location\n\n")
		}, "setup-bare-prunable"},
		{"a linked worktree of a bare repository, set up already", func(l *ledger) {
			linkedToBare(l, "feature", "")
			setUpAlready(l)
		}, "setup-bare-clone"},
		{"on no branch", func(l *ledger) {
			l.git.Exit(headRef, 1).Stdout(branchList(""), "refs/heads/main\n")
		}, "setup-detached"},
		{"no default branch", func(l *ledger) {
			l.git.Stdout(headRef, "refs/heads/feature\n").Stdout(branchList(""), "refs/heads/feature\nrefs/heads/trunk\n")
		}, "setup-no-default-branch"},
		{"a main checkout on a feature branch", func(l *ledger) {
			l.git.Stdout("symbolic-ref --quiet HEAD", "refs/heads/feature\n").Stdout(branchList(""), "refs/heads/feature\nrefs/heads/main\n")
		}, "setup-feature-branch"},
		{"a user.name init can't take", func(l *ledger) { l.git.Stdout("config --get user.name", "Claude Code\n") }, "setup-claude-owner"},
		{"CLAUDE.md a link to itself", func(l *ledger) {
			if err := os.Symlink("CLAUDE.md", filepath.Join(l.root, "CLAUDE.md")); err != nil {
				l.t.Fatal(err)
			}
		}, "setup-looping-link"},
		{"inside a git folder or a bare repository", func(l *ledger) {
			l.git.Seed(locate, git.Result{Stderr: []byte("fatal: this operation must be run in a work tree\n")}, &gittest.ExitError{Code: 128})
		}, "setup-git-folder"},
		{"a fresh repository with no user.name", func(l *ledger) { l.git.Exit("config --get user.name", 1) }, "setup-no-owner"},
		{"no user.name, and no ledger on the PATH", func(l *ledger) {
			l.git.Exit("config --get user.name", 1)
			l.binary = ""
		}, "setup-no-owner-no-ledger"},
		{"CLAUDE.md a link to a file that isn't there", func(l *ledger) {
			if err := os.Symlink("AGENTS.md", filepath.Join(l.root, "CLAUDE.md")); err != nil {
				l.t.Fatal(err)
			}
		}, "setup-dangling-link"},
		{".ledger.toml a folder", func(l *ledger) {
			if err := os.Mkdir(filepath.Join(l.root, ".ledger.toml"), 0o755); err != nil {
				l.t.Fatal(err)
			}
		}, "setup-settings-folder"},
		{"a .ledger folder that isn't Ledger's", func(l *ledger) {
			write(l.t, filepath.Join(l.root, ".ledger", "notes.md"), "mine\n")
		}, "setup-foreign-ledger"},
		{"a branch from before Ledger", func(l *ledger) {
			const main = "1111111111111111111111111111111111111111"
			l.git.Stdout(branchTips, main+" refs/heads/main \n").Stdout("cat-file --batch-check", "2222222222222222222222222222222222222222 blob 20\n").
				Stdout(verify("refs/heads/main"), main+"\n").Stdout("symbolic-ref --quiet HEAD", "refs/heads/old\n").
				Stdout(branchList(""), "refs/heads/main\nrefs/heads/old\n")
		}, "setup-before-ledger"},
		{"the default branch, from before Ledger, the record on a branch still to merge", func(l *ledger) {
			const design = "1111111111111111111111111111111111111111"
			l.git.Stdout(branchTips, design+" refs/heads/design \n").Stdout("cat-file --batch-check", "2222222222222222222222222222222222222222 blob 20\n").
				Stdout(branchList(""), "refs/heads/design\nrefs/heads/main\n").Stdout(verify("refs/heads/main"), design+"\n")
		}, "setup-before-ledger-default"},
		{"no ledger on the PATH", func(l *ledger) { l.binary = "" }, "setup-no-ledger"},
		{"another ledger first on the PATH", func(l *ledger) { l.self = fakeLedger(l.t) }, "setup-another-ledger"},
		{"core.hooksPath set", func(l *ledger) {
			l.git.Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(l.root, ".husky")+"\n")
		}, "setup-hooks-path"},
		{"husky's hooks folder not made yet, as in a fresh clone", func(l *ledger) {
			l.git.Stdout(hooksPath, ".husky/_\n").Stdout(hooksDir, filepath.Join(l.root, ".husky", "_")+"\n")
			write(l.t, filepath.Join(l.root, ".husky", "pre-commit"), "npm test\n")
		}, "setup-husky-unmade"},
		{"another hook of one of Ledger's names", func(l *ledger) {
			executable(l.t, filepath.Join(l.root, ".git", "hooks", "pre-commit"), "#!/bin/sh\nmake lint\n")
		}, "setup-own-hook"},
		{"Git LFS in use", func(l *ledger) {
			l.git.Stdout("lfs version", "git-lfs/3.8.1\n")
			write(l.t, filepath.Join(l.root, ".gitattributes"), "*.bin filter=lfs diff=lfs merge=lfs -text\n")
			executable(l.t, filepath.Join(l.root, ".git", "hooks", "pre-push"), lfsPrePush)
		}, "setup-lfs"},
		{"a newer format", func(l *ledger) {
			write(l.t, filepath.Join(l.root, ".ledger.toml"), "format = 99\nowner = \"Lee\"\nlater = true\n")
		}, "setup-newer-format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newRepo(t)
			tt.arrange(l)

			code, stdout, stderr := l.run(t.Context(), "", "setup")

			if code != 0 || stderr != "" {
				t.Fatalf("ledger setup = %d, stderr %q; want 0", code, stderr)
			}
			checkGolden(t, tt.golden, l.placed(whatSetupSees(stdout)))
		})
	}
}

func TestSetupWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(l *ledger)
	}{
		{"a fresh repository", func(*ledger) {}},
		{"a fresh clone, its hooks missing", func(l *ledger) {
			write(l.t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
		}},
		{"Git LFS's own pre-push", func(l *ledger) {
			l.git.Stdout("lfs version", "git-lfs/3.8.1\n")
			executable(l.t, filepath.Join(l.root, ".git", "hooks", "pre-push"), lfsPrePush)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newRepo(t)
			tt.arrange(l)
			before := wholeTree(t, l.root)

			code, _, stderr := l.run(t.Context(), "", "setup")

			if after := wholeTree(t, l.root); code != 0 || !maps.Equal(after, before) {
				t.Errorf("ledger setup = %d, stderr %q, leaving %v; want 0, and the folder as it was, %v", code, stderr, after, before)
			}
			for _, c := range l.git.Ran() {
				if args := strings.Join(c.Args, " "); strings.HasPrefix(args, "config --local") && !strings.Contains(args, " --get ") {
					t.Errorf("ledger setup ran git %s, want git's config left alone", args)
				}
			}
		})
	}
}

func TestSetupEndsWithTheStepsAndWhatCanGoWrong(t *testing.T) {
	l := newRepo(t)

	_, stdout, _ := l.run(t.Context(), "", "setup")

	if want := "\n\n" + agent.Setup; !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger setup =\n%s\nwant it to end with the guide:\n%s", stdout, want)
	}
}

func TestSetupFailsWhereItCantAskGit(t *testing.T) {
	l := newRepo(t)
	l.git.Seed(locate, git.Result{Stderr: []byte("fatal: detected dubious ownership in repository\n")}, &gittest.ExitError{Code: 128})

	code, stdout, stderr := l.run(t.Context(), "", "setup")

	if code != 1 || stdout != "" || !strings.Contains(stderr, "dubious ownership") {
		t.Errorf("ledger setup where git fails = %d, stdout %q, stderr %q; want 1, nothing, and git's failure", code, stdout, stderr)
	}
}

func TestTheRootHelpPointsANewcomerToSetup(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"says to start with setup", "To start, run ledger setup in the project: it prints the guide Claude follows to set Ledger up."},
		{"lists setup", "setup       Print the guide Claude follows to set Ledger up for the owner, changing nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newRepo(t)

			_, stdout, _ := l.run(t.Context(), "", "--help")

			if !strings.Contains(stdout, tt.want) {
				t.Errorf("ledger --help =\n%s\nwant it to hold %q", stdout, tt.want)
			}
		})
	}
}

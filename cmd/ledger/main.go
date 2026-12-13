// Ledger keeps a project's design record: the decisions, questions, findings
// and experiments a product is shaped by.
package main

import (
	"context"
	"io"
	"os"
	"os/exec" //nolint:depguard // for LookPath alone, finding the ledger git's hooks call; git still runs through internal/git
	"os/signal"
	"path/filepath"
	"time"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/cli"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
	"github.com/leeovery/ledger/internal/setup"
)

// version is set by the release build, with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run builds Ledger's dependencies, runs the command args name, and returns
// the exit code: 0 done, 1 failed or refused, 2 a usage error, 130
// interrupted. Ledger reads no setting of its own from the environment, but
// the PATH, where init finds the ledger its git hooks call; the git it runs
// inherits it, as git reads its own there.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	repo := git.Repo{Runner: git.Exec{}}
	writes := record.Format // the record's format this Ledger writes, given to all that read or write it
	deps := cli.Deps{
		Version:     version,
		Open:        func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, writes) },
		Locate:      func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, writes) },
		Now:         time.Now,
		Out:         stdout,
		Err:         stderr,
		ReadFile:    os.ReadFile,
		Checker:     check.Checker{Git: git.Exec{}},
		Renumberer:  renumber.Renumberer{Git: git.Exec{}},
		Initialiser: setup.Initialiser{Git: git.Exec{}, Format: writes, Binary: onPath(), Self: self()},
		Guard:       claudehooks.Guard{Git: git.Exec{}, Format: writes},
		Git:         git.Exec{},
		GitLFS:      git.Exec{},
		Migrator:    migrate.Migrator{Git: git.Exec{}, Migrations: migrate.Migrations()},
	}
	root := cli.NewRootCommand(deps) //nolint:contextcheck // NewRootCommand takes no context; the command gets ctx from ExecuteContext
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return cli.Execute(ctx, root, args, stdout, stderr)
}

// self is this ledger's own path; "" where the system can't say.
func self() string {
	at, err := os.Executable()
	if err != nil {
		return ""
	}
	return at
}

// onPath is the ledger on the PATH, by the whole path the PATH gives it, so
// a Homebrew install is its stable link rather than one version's folder;
// "" where none is, or only through a relative folder.
func onPath() string {
	at, err := exec.LookPath("ledger")
	if err != nil || !filepath.IsAbs(at) {
		return ""
	}
	return at
}

// Ledger keeps a project's design record: the decisions, questions, findings
// and experiments a product is shaped by.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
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

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run builds Ledger's dependencies, runs the command args name, and returns
// the exit code: 0 done, 1 failed or refused, 2 a usage error, 130
// interrupted. Ledger reads nothing from the environment.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	repo := git.Repo{Runner: git.Exec{}}
	writes := record.Format // the record's format this Ledger writes, given to all that read or write it
	deps := cli.Deps{
		Open:        func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, writes) },
		Locate:      func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, writes) },
		Now:         time.Now,
		Out:         stdout,
		ReadFile:    os.ReadFile,
		Checker:     check.Checker{Git: git.Exec{}},
		Renumberer:  renumber.Renumberer{Git: git.Exec{}},
		Initialiser: setup.Initialiser{Git: git.Exec{}, Format: writes},
		Guard:       claudehooks.Guard{Git: git.Exec{}, Format: writes},
		Git:         git.Exec{},
		Migrator:    migrate.Migrator{Migrations: migrate.Migrations()},
	}
	root := cli.NewRootCommand(deps) //nolint:contextcheck // NewRootCommand takes no context; the command gets ctx from ExecuteContext
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return cli.Execute(ctx, root, args, stdout, stderr)
}

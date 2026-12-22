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
	"syscall"
	"time"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/cli"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/gh"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/guidance"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

// version is set by the release build, with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run builds Ledger's dependencies, runs the command args name, and returns
// the exit code: 0 done, 1 failed or refused, 2 a usage error, 130
// interrupted, by Ctrl-C, SIGTERM or SIGHUP, so a command stopped any of
// those ways undoes what it must, as github on takes a grant back. From the environment, Ledger reads GITHUB_ACTIONS, which
// GitHub Actions sets to true where a check runs on it; the PATH, where it finds
// the ledger git's hooks and filter call, and gh, which keeps the secret of
// the check on GitHub; LEDGER_KEY, a key given beside the keys folder;
// XDG_CONFIG_HOME, or else HOME, for where the keys folder is;
// CLAUDE_CODE_SESSION_ID, which Claude Code sets to the conversation's id
// for each command Claude runs; and what os.UserCacheDir reads, for where
// the conversations' markers are. The git and gh it runs inherit it all, as
// each reads its own there.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	repo := git.Repo{Runner: git.Exec{}}
	writes := record.Format // the record's format this Ledger writes, given to all that read or write it
	migrations := migrate.Migrations()
	binary, at := onPath(), self()
	folder := keysFolder()
	machine := setup.Machine{Git: git.Exec{}, Binary: binary, Self: at}
	reopener := encryption.Reopener{Git: git.Exec{}}
	grants := encryption.Access{Git: git.Exec{}, Now: time.Now}
	services := people.ServiceAdder{Git: git.Exec{}, NewService: record.RandomService, Access: grants}
	removes := people.ServiceRemover{Git: git.Exec{}, Now: time.Now, Access: grants}
	hub := gh.CLI{Runner: gh.Exec{}}
	deps := cli.Deps{
		Version:        version,
		Open:           func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, writes) },
		Locate:         func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, writes) },
		Now:            time.Now,
		NewID:          record.RandomID,
		Out:            stdout,
		Err:            stderr,
		LastErr:        lastWriter{stderr},
		ReadFile:       os.ReadFile,
		Checker:        check.Checker{Git: git.Exec{}, Migrations: migrations, ReflogAction: os.Getenv("GIT_REFLOG_ACTION"), Hosted: os.Getenv("GITHUB_ACTIONS") == "true"},
		Initialiser:    setup.Initialiser{Git: git.Exec{}, Format: writes, Binary: binary, Self: at, NewPerson: record.RandomPerson},
		Guard:          claudehooks.Guard{Git: git.Exec{}, Format: writes},
		Conversation:   guidance.Conversation{ID: os.Getenv("CLAUDE_CODE_SESSION_ID"), Folder: conversationsFolder(), Now: time.Now},
		Git:            git.Exec{},
		Migrator:       migrate.Migrator{Git: git.Exec{}, Migrations: migrations},
		Keys:           folder,
		LedgerKey:      keys.Given(os.Getenv("LEDGER_KEY")),
		Machine:        machine,
		Enabler:        encryption.Enabler{Git: git.Exec{}, Keys: folder, Machine: machine, Now: time.Now},
		Disabler:       encryption.Disabler{Git: git.Exec{}, Reopener: reopener},
		Access:         grants,
		Reopener:       reopener,
		Joiner:         people.Joiner{Git: git.Exec{}, NewPerson: record.RandomPerson, Keys: folder, Access: grants},
		Leaver:         people.Leaver{Git: git.Exec{}, Now: time.Now, Access: grants},
		NewContact:     record.RandomContact,
		ServiceAdder:   services,
		ServiceRemover: removes,
		GitHubOn:       github.Enabler{Git: git.Exec{}, GitHub: hub, Service: services, Version: version},
		GitHubOff:      github.Disabler{Git: git.Exec{}, GitHub: hub, Service: removes},
		Repinner:       github.Repinner{Git: git.Exec{}, Version: version},
	}
	root := cli.NewRootCommand(deps) //nolint:contextcheck // NewRootCommand takes no context; the command gets ctx from ExecuteContext
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return cli.Execute(ctx, root, args, deps)
}

// lastWriter is a stream for what is said once a command is done. Go ends
// the process at a write to a closed stderr, which would change the exit
// code of a command that has done its work, and so refuse a commit: here
// the write returns its error. SIGPIPE stays ignored from then until the
// process exits, as Go can't undo it, so this is only for the run's last
// write.
type lastWriter struct{ w io.Writer }

func (l lastWriter) Write(b []byte) (int, error) {
	signal.Ignore(syscall.SIGPIPE)
	return l.w.Write(b)
}

// self is this ledger's own path; "" where the system can't say.
func self() string {
	at, err := os.Executable()
	if err != nil {
		return ""
	}
	return at
}

// keysFolder is where the person's private keys are: ledger/keys in
// $XDG_CONFIG_HOME, where it is set to a whole path, else in ~/.config; ""
// where neither can be found.
func keysFolder() keys.Folder {
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		config = filepath.Join(home, ".config")
	}
	return keys.Folder(filepath.Join(config, "ledger", "keys"))
}

// conversationsFolder is where the markers of what each Claude Code
// conversation has read are: ledger/conversations in the person's cache
// folder; "" where there is none.
func conversationsFolder() string {
	cache, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(cache, "ledger", "conversations")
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

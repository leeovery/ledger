package cli_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/filelock"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

// packets is git's pkt-line framing of lines, each a text packet, then a
// flush.
func packets(lines ...string) string {
	var out strings.Builder
	for _, line := range lines {
		fmt.Fprintf(&out, "%04x%s\n", len(line)+5, line)
	}
	return out.String() + "0000"
}

func TestFilterKeepsGitsStdoutToTheProtocolAndSaysWhyItRefusesOnStderr(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout("rev-parse --path-format=absolute --git-path index", filepath.Join(l.root, ".git", "index")+"\n").Index(map[string]string{})
	git := packets("git-filter-client", "version=2") + packets("capability=clean", "capability=smudge") +
		packets("command=clean", "pathname=.ledger/now.md") + packets("a plain line")

	code, stdout, stderr := l.run(t.Context(), git, "filter")

	wantOut := packets("git-filter-server", "version=2") + packets("capability=clean", "capability=smudge") + packets("status=error")
	wantErr := "ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored\n" +
		"fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder\n"
	if code != 0 || stdout != wantOut || stderr != wantErr {
		t.Errorf("ledger filter with no key, cleaning a plain line = %d, stdout %q, stderr %q; want 0, %q and %q", code, stdout, stderr, wantOut, wantErr)
	}
}

func TestFilterRefusingAPlainLineOfAnOlderRecordSaysItsMigrationWaits(t *testing.T) {
	l := newLedger(t)
	l.writes = 11
	l.git.Stdout("rev-parse --path-format=absolute --git-path index", filepath.Join(l.root, ".git", "index")+"\n").Index(map[string]string{})
	git := packets("git-filter-client", "version=2") + packets("capability=clean", "capability=smudge") +
		packets("command=clean", "pathname=.ledger/now.md") + packets("a plain line")

	code, stdout, stderr := l.run(t.Context(), git, "filter")

	wantErr := "ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored\nfix: " + migrationWaits + "\n"
	if code != 0 || stderr != wantErr {
		t.Errorf("ledger filter with no key, cleaning a plain line of a format 10 record, by a Ledger writing format 11 = %d, stdout %q, stderr %q; want 0 and %q",
			code, stdout, stderr, wantErr)
	}
}

func TestFilterChecksOutWhatItCanWhereLEDGER_KEYIsntAKeyAndSaysHowToMendIt(t *testing.T) {
	l := newLedger(t)
	l.given = "not a key"
	stored := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA"
	git := packets("git-filter-client", "version=2") + packets("capability=clean", "capability=smudge") +
		packets("command=smudge", "pathname=.ledger/now.md") + packets(stored) +
		packets("command=smudge", "pathname=.ledger/record.jsonl") + packets(stored)

	code, stdout, stderr := l.run(t.Context(), git, "filter")

	answer := packets("status=success") + packets(stored) + "0000"
	wantOut := packets("git-filter-server", "version=2") + packets("capability=clean", "capability=smudge") + answer + answer
	if code != 0 || stdout != wantOut {
		t.Errorf("ledger filter with a bad LEDGER_KEY, checking out two files = %d, stdout %q; want 0 and %q, each file as stored", code, stdout, wantOut)
	}
	wantErr := "ledger: lines of .ledger were left sealed, as finding the keys to open them failed: LEDGER_KEY isn't a key Ledger can use: "
	wantFix := "\nfix: set LEDGER_KEY to the whole of a key file ledger key new made, or unset it; then any ledger command checks them out again, opened\n"
	if !strings.HasPrefix(stderr, wantErr) || !strings.HasSuffix(stderr, wantFix) || strings.Count(stderr, "\n") != 2 {
		t.Errorf("ledger filter with a bad LEDGER_KEY said %q on stderr; want once %q…%q", stderr, wantErr, wantFix)
	}
}

// encryptedLedger is a project set up for Ledger, its record encrypted.
func encryptedLedger(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), settingsWith("encrypt = true\n"))
	return l
}

// filterSetUp is the machine with Ledger's filter set up in the global git
// config.
func (l *ledger) filterSetUp() *gittest.Runner {
	l.t.Helper()
	return l.git.Stdout(globalRead, "filter.ledger.process\n'"+l.binary+"' filter\x00filter.ledger.required\ntrue\x00diff.ledger.textconv\ncat\x00")
}

func TestACommandInAnEncryptedProjectSetsUpAMissingFilterAndSaysSo(t *testing.T) {
	l := encryptedLedger(t)
	process := "'" + l.binary + "' filter"
	l.git.Stdout(globalRead, "filter.ledger.required\ntrue\x00diff.ledger.textconv\ncat\x00").
		Stdout("config --global --replace-all filter.ledger.process "+process, "")

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain\n"
	if code != 0 || stdout != "no entries match\n" || stderr != want {
		t.Errorf("ledger list with the filter missing = %d, stdout %q, stderr %q; want 0, the list and %q", code, stdout, stderr, want)
	}
}

func TestACommandInAnEncryptedProjectThatCantSetUpTheFilterWarnsAndGoesOn(t *testing.T) {
	l := encryptedLedger(t)
	l.binary = ""
	l.git.Exit(globalRead, 1)

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: this record is encrypted: the global git config lacks Ledger's filter: ledger isn't on the PATH, " +
		"so the filter Ledger sets in the global git config would have nothing to call, and it set nothing there\n" +
		"fix: put ledger on the PATH, then run the command again\n"
	if code != 0 || stdout != "no entries match\n" || stderr != want {
		t.Errorf("ledger list, the filter missing and no ledger on the PATH = %d, stdout %q, stderr %q; want 0, the list and %q", code, stdout, stderr, want)
	}
}

func TestACommandInAnEncryptedProjectThatCantReadTheGlobalConfigSaysSo(t *testing.T) {
	l := encryptedLedger(t)
	l.git.Seed(globalRead, git.Result{Stderr: []byte("fatal: $HOME not set\n")}, &gittest.ExitError{Code: 128})

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: this record is encrypted: can't read the global git config, to see whether Ledger's filter is there: "
	if code != 0 || stdout != "no entries match\n" || !strings.HasPrefix(stderr, want) || !strings.Contains(stderr, "$HOME not set") || strings.Contains(stderr, "missing") {
		t.Errorf("ledger list, the global config unreadable = %d, stdout %q, stderr %q; want 0, the list and %q…, naming git's reason", code, stdout, stderr, want)
	}
}

func TestACommandInAProjectNotEncryptedAsksNothingOfTheGlobalConfig(t *testing.T) {
	l := newLedger(t)

	if code, _, stderr := l.run(t.Context(), "", "list"); code != 0 || stderr != "" {
		t.Fatalf("ledger list = %d, stderr %q", code, stderr)
	}

	for _, c := range l.git.Ran() {
		if args := strings.Join(c.Args, " "); strings.Contains(args, "--global") {
			t.Errorf("ledger list in a project not encrypted ran git %s, want the global config left alone", args)
		}
	}
}

// nowLocked is what a reader says of now.md left sealed under 0badc0de, a
// key no machine here holds.
const nowLocked = "ledger: the record is locked on this machine, so only what it can read is shown: " +
	".ledger/now.md:1 is sealed with key 0badc0de, which no key here opens\n"

func TestACommandInAnEncryptedProjectThatCantOpenWhatACheckoutLeftSealedSaysWhyAndGoesOn(t *testing.T) {
	l := encryptedLedger(t)
	l.given = "not a key"
	sealed := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"
	write(t, filepath.Join(l.root, ".ledger", "now.md"), sealed)
	l.filterSetUp().
		Index(map[string]string{".ledger/now.md": sealed})

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: lines a checkout left sealed stay sealed: open .ledger/now.md: LEDGER_KEY isn't a key Ledger can use: "
	wantFix := "\nfix: set LEDGER_KEY to the whole of a key file ledger key new made, or unset it\n" + nowLocked
	if code != 0 || stdout != "no entries match\n" || !strings.HasPrefix(stderr, want) || !strings.HasSuffix(stderr, wantFix) || strings.Count(stderr, "LEDGER_KEY isn't") != 1 {
		t.Errorf("ledger list, now.md left sealed and LEDGER_KEY not a key = %d, stdout %q, stderr %q; want 0, the list, and %q…%q, once", code, stdout, stderr, want, wantFix)
	}
}

func TestACommandWhileAnotherReopensTheRecordLeavesItToThatOne(t *testing.T) {
	l := encryptedLedger(t)
	l.given = "not a key" // reopening would say it can't read the keys
	sealed := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"
	write(t, filepath.Join(l.root, ".ledger", "now.md"), sealed)
	l.filterSetUp().
		Index(map[string]string{".ledger/now.md": sealed})
	unlock, err := filelock.Take(t.Context(), filepath.Join(l.root, ".git", "ledger.reopen.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock() }()

	code, stdout, stderr := l.run(t.Context(), "", "list")

	if code != 0 || stdout != "no entries match\n" || stderr != nowLocked {
		t.Errorf("ledger list while another command reopens the record = %d, stdout %q, stderr %q; want 0, the list, and only %q", code, stdout, stderr, nowLocked)
	}
}

func TestAReaderWhoseKeysCantBeReadReadsTheLogUpToItsFirstStoredLine(t *testing.T) {
	for _, busy := range []bool{false, true} {
		for _, args := range [][]string{{"list"}, {"search", "globe"}, {"overview"}} {
			t.Run(fmt.Sprintf("%s, reopening busy %t", strings.Join(args, " "), busy), func(t *testing.T) {
				_, wantStdout, _ := newLedger(t).run(t.Context(), "", args...)
				l := encryptedLedger(t)
				l.given = "not a key"
				sealed := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"
				write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), sealed)
				l.filterSetUp().Index(map[string]string{".ledger/record.jsonl": sealed})
				if busy {
					unlock, err := filelock.Take(t.Context(), filepath.Join(l.root, ".git", "ledger.reopen.lock"), 0)
					if err != nil {
						t.Fatal(err)
					}
					defer func() { _ = unlock() }()
				}

				code, stdout, stderr := l.run(t.Context(), "", args...)

				want := "ledger: the record is locked on this machine, so only what it can read is shown: " +
					".ledger/record.jsonl:1 is sealed with key 0badc0de, which no key here opens\n"
				if code != 0 || stdout != wantStdout || !strings.HasSuffix(stderr, want) || strings.Contains(stderr, "JSON") {
					t.Errorf("ledger %q, the log sealed and LEDGER_KEY not a key = %d, stdout %q, stderr %q; want 0, %q, and the lock named, %q", args, code, stdout, stderr, wantStdout, want)
				}
			})
		}
	}
}

package cli_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/unlock"
)

// ringOf is a ring of one new key.
func ringOf(t *testing.T) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// sealedBy is text in stored form under ring.
func sealedBy(t *testing.T, ring crypt.Ring, text string) string {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// sealedLedger is an encrypted project, Ledger's filter in the global git
// config, whose index holds a log of D1, then D2, sealed under ours and
// theirs: the machine holds ours, in the repository's cache, and the log on
// disk is as a checkout gives it, each line ours opens plain.
func sealedLedger(t *testing.T, ours, theirs crypt.Ring) *ledger {
	t.Helper()
	l := newLedger(t)
	l.add(dec("title", q("first")), dec("title", q("second")))
	d1, d2, _ := strings.Cut(read(t, l.root, ".ledger/record.jsonl"), "\n")
	stored := sealedBy(t, ours, d1+"\n") + sealedBy(t, theirs, d2)
	l.git.Index(map[string]string{".ledger/record.jsonl": stored})
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), string(ours.Open([]byte(stored))))
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 6\nencrypt = true\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	if _, err := unlock.CacheIn(filepath.Join(l.root, ".git")).Add(t.Context(), unlock.Opens(ours)); err != nil {
		t.Fatal(err)
	}
	l.filterSetUp()
	return l
}

// lockedLedger is a sealed ledger whose D2 is under a key the machine
// lacks, whose id it gives.
func lockedLedger(t *testing.T) (*ledger, crypt.KeyID) {
	t.Helper()
	theirs := ringOf(t)
	key, _ := theirs.Newest()
	return sealedLedger(t, ringOf(t), theirs), key.ID()
}

// lockedAt is where a locked ledger's record is locked, as every locked
// message names it.
func lockedAt(key crypt.KeyID) string {
	return ".ledger/record.jsonl:2 is sealed with key " + string(key) + ", which no key here opens"
}

func TestAReaderOfALockedRecordSaysSoOnceAndGoesOnWithWhatItCanRead(t *testing.T) {
	tests := [][]string{
		{"list"},
		{"list", "--json"},
		{"show", "D1"},
		{"overview"},
		{"area", "ipad"},
		{"search", "first"},
		{"affected"},
		{"refs", ".ledger/sessions/2026-12-01.md"},
		{"agent", "close", "--area", "ipad"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			readable := newLedger(t)
			readable.add(dec("title", q("first")))
			_, wantStdout, _ := readable.run(t.Context(), "", args...)
			l, key := lockedLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", args...)

			want := "ledger: the record is locked on this machine, so only what it can read is shown: " + lockedAt(key) + "\n"
			if code != 0 || stdout != wantStdout || stderr != want {
				t.Errorf("ledger %q of a record locked at D2 = %d, stdout %q, stderr %q; want 0, what D1 alone shows, %q, and %q",
					args, code, stdout, stderr, wantStdout, want)
			}
		})
	}
}

func TestAWriterRefusesALockedRecordAndWritesNothing(t *testing.T) {
	tests := []struct {
		command string
		stdin   string
	}{
		{"add", dec("title", q("third"))},
		{"migrate", ""},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			l, key := lockedLedger(t)
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.command)

			want := "ledger: the record is locked on this machine, so ledger " + tt.command + " can't write it: " + lockedAt(key) + "\n" +
				"fix: ask someone who can read the record to give your key access; where this machine has no key, ledger key new makes one, and ledger key list prints its public key\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger %s of a locked record = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.command, code, stdout, stderr, want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger %s of a locked record changed the files", tt.command)
			}
		})
	}
}

func TestTheSummarySaysTheRecordIsLockedAndHowAccessComesNamingTheKeysFolder(t *testing.T) {
	for _, args := range [][]string{{"agent"}, {"hook", "session-start"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l, key := lockedLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", args...)

			want := "# Where the record stands\n" +
				"the record is locked on this machine, so what follows is only what it can read: " + lockedAt(key) + "\n" +
				"fix: ask someone who can read the record to give your key access; your keys are in " + string(l.keys) +
				", where ledger key new makes one, and ledger key list prints its public key\n" +
				"read first:"
			if code != 0 || !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, "in the record: 1 decision in force") || stderr != "" {
				t.Errorf("ledger %q of a record locked at D2 = %d, stdout %q, stderr %q; want 0, opening %q, D1 counted, and nothing on stderr",
					args, code, stdout, stderr, want)
			}
		})
	}
}

func TestAnEncryptedRecordTheKeysOpenSaysNothingOfALock(t *testing.T) {
	ours := ringOf(t)
	l := sealedLedger(t, ours, ours)

	for _, args := range [][]string{{"list"}, {"agent"}} {
		code, stdout, stderr := l.run(t.Context(), "", args...)
		// The practice, after what is said, always names a locked record.
		said, _, _ := strings.Cut(stdout, "\n# How to keep the record\n")
		if code != 0 || stderr != "" || strings.Contains(said, "locked") {
			t.Errorf("ledger %q of an encrypted record the keys open = %d, stdout %q, stderr %q; want 0, and no lock said before the practice", args, code, stdout, stderr)
		}
	}
}

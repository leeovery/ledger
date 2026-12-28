package cli_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/access"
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
	write(t, filepath.Join(l.root, ".ledger.toml"), settingsWith("encrypt = true\n"))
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
		{"refs", sessionPath},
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

// migrationWaits is how a record at an older format moves on, where it is
// locked on this machine, which can't migrate it.
const migrationWaits = "its migration waits on someone with access: once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access"

// olderLocked is what a command that reads the record says first of one at
// format 10, to a Ledger that writes format 11, where it is locked here, so
// can't be migrated here and is read as far as it opens.
const olderLocked = "ledger: the record is format 10, older than this Ledger, which writes format 11, and locked on this machine, so " + migrationWaits + "\n"

func TestAReaderOfAnOlderRecordLockedHereSaysItsMigrationWaitsAndGoesOnWithWhatItCanRead(t *testing.T) {
	tests := [][]string{
		{"list"},
		{"list", "--json"},
		{"show", "D1"},
		{"overview"},
		{"search", "first"},
		{"check"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l, _ := lockedLedger(t)
			wantCode, wantStdout, wantStderr := l.run(t.Context(), "", args...)
			l.writes = 11

			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != wantCode || stdout != wantStdout || stderr != olderLocked+wantStderr {
				t.Errorf("ledger %q of an older record locked here = %d, stdout %q, stderr %q; want %d, %q, and %q",
					args, code, stdout, stderr, wantCode, wantStdout, olderLocked+wantStderr)
			}
		})
	}
}

func TestEachWayOnFromAnOlderRecordLockedHereRefusesOnceSayingItsMigrationWaits(t *testing.T) {
	olderHere := "ledger: .ledger.toml: the record is format 10, older than this Ledger, which writes format 11, and locked on this machine, which can't migrate it\n"
	tests := []struct {
		args  []string
		stdin string
		want  func(key crypt.KeyID) string
	}{
		{[]string{"migrate"}, "", func(key crypt.KeyID) string {
			return "ledger: the record is locked on this machine, so ledger migrate can't write it: " + lockedAt(key) + "\n"
		}},
		{[]string{"add"}, dec("title", q("third")), func(key crypt.KeyID) string {
			return "ledger: the record is locked on this machine, so ledger add can't write it: " + lockedAt(key) + "\n"
		}},
		{[]string{"join", "--name", "Sam"}, "", func(crypt.KeyID) string { return olderHere }},
		{[]string{"contact", "add", "Counsel"}, "", func(crypt.KeyID) string { return olderHere }},
		{[]string{"access", "list"}, "", func(crypt.KeyID) string { return olderHere }},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l, key := lockedLedger(t)
			l.writes = 11
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			want := tt.want(key) + "fix: " + migrationWaits + "\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger %q of an older record locked here = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger %q of an older record locked here changed the files", tt.args)
			}
		})
	}
}

// What a locked record holds can't be counted, so no closing read is said to
// be due, however many decisions open here.
func TestTheSummaryOfALockedRecordSaysNothingOfAClosingRead(t *testing.T) {
	l, _ := lockedLedger(t)
	log := filepath.Join(l.root, ".ledger", "record.jsonl")
	write(t, log, read(t, l.root, ".ledger/record.jsonl")+loggedDecisions(3, 100))

	for _, writes := range []int{l.writes, 11} {
		l.writes = writes
		code, stdout, stderr := l.run(t.Context(), "", "agent")

		if code != 0 || stderr != "" || !strings.Contains(stdout, "\nthe record is locked on this machine") || strings.Contains(stdout, "closing read due") {
			t.Errorf("ledger agent of a locked record of 101 readable decisions, by a Ledger writing format %d = %d, stderr %q:\n%s\nwant it locked, and no closing read due",
				writes, code, stderr, stdout)
		}
	}
}

func TestTheSummaryOfAnOlderRecordLockedHereSumsUpWhatItCanReadThenSaysItsMigrationWaits(t *testing.T) {
	l, key := lockedLedger(t)
	l.writes = 11

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	opening := "# Where the record stands\nat the keyboard: Lee\n" +
		"the record is locked on this machine, so the summary leaves out what the record holds until it opens here: " + lockedAt(key) + "\nread first:"
	older := "\n.ledger.toml: the record is format 10, older than this Ledger, which writes format 11, and locked on this machine, which can't migrate it\n" +
		"fix: " + migrationWaits + "\n\n# How to keep the record\n"
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, opening) || strings.Contains(stdout, "in the record:") ||
		strings.Count(stdout, older) != 1 || strings.Contains(summaryOf(stdout), "ledger join --name") {
		t.Errorf("ledger agent of an older record locked at D2 = %d, stderr %q:\n%s\nwant 0, nothing on stderr, opening %q, nothing counted, %q once, and no join to run",
			code, stderr, stdout, opening, older)
	}
}

func TestTheSummaryOfAnOlderRecordLockedHereOnboardsNoOne(t *testing.T) {
	l, _ := lockedLedger(t)
	l.writes = 11
	l.git.Exit(personRead, 1)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(summaryOf(stdout), "onboard first") || !strings.Contains(stdout, "fix: "+migrationWaits+"\n") {
		t.Errorf("ledger agent of an older record locked here, on a machine with no person:\n%s\nwant no onboarding, as join waits on the migration, which it names", stdout)
	}
}

func TestWhatAnOlderRecordLockedHereSaysOfJoiningOrNamingSomeoneWaitsOnItsMigration(t *testing.T) {
	const joinWaits = "ledger join waits on the record's migration, which waits on someone with access"
	peopleWait := "fix: the people and the contacts come with the record's migration, which waits on someone with access: " +
		"once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access\n"
	tests := []struct {
		name string
		args []string
		says func(stdout, stderr string) bool
		want string
	}{
		{"the overview, to a machine with no person", []string{"overview"}, func(stdout, _ string) bool {
			return strings.Contains(stdout, "\nwaiting on: no one, as this machine's person isn't one of the people; "+joinWaits+"\n")
		}, "that joining waits on the migration"},
		{"the summary's session file of today, to a machine with no person", []string{"agent"}, func(stdout, _ string) bool {
			return strings.Contains(stdout, "\ntoday's session file: none until this machine's person joins, and "+joinWaits+"\n")
		}, "that joining waits on the migration"},
		{"list --ask, naming no contact", []string{"list", "--ask", "Pat"}, func(_, stderr string) bool {
			return strings.HasSuffix(stderr, "ledger: --ask names Pat, who isn't one of the contacts\n"+peopleWait)
		}, "that the contacts come with the migration"},
		{"list --for, naming no person", []string{"list", "--for", "Sam"}, func(_, stderr string) bool {
			return strings.HasSuffix(stderr, "ledger: --for names Sam, who isn't one of the people, nor Claude\n"+peopleWait)
		}, "that the people come with the migration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := lockedLedger(t)
			l.writes = 11
			l.git.Exit(personRead, 1)

			_, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if !tt.says(stdout, stderr) {
				t.Errorf("ledger %q of an older record locked here, stdout:\n%s\nstderr:\n%s\nwant it to say %s, which waits on someone with access",
					tt.args, stdout, stderr, tt.want)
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
				"fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder\n"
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
				"at the keyboard: Lee\n" +
				"the record is locked on this machine, so the summary leaves out what the record holds until it opens here: " + lockedAt(key) + "\n" +
				"fix: ledger join --name Lee asks for access, with your key or one it makes, for someone with access to grant; " +
				"your keys folder, " + string(l.keys) + ", isn't made yet: joining makes it with a key, or make it with mkdir -m 700 -p " + string(l.keys) + " to bring one in\n" +
				"read first:"
			if code != 0 || !strings.HasPrefix(stdout, want) || stderr != "" {
				t.Errorf("ledger %q of a record locked at D2 = %d, stdout %q, stderr %q; want 0, opening %q, and nothing on stderr",
					args, code, stdout, stderr, want)
			}
			for _, unread := range []string{"today's session file:", "in the record:", "open questions for", "Claude's calls", "live specs:"} {
				if strings.Contains(summaryOf(stdout), unread) {
					t.Errorf("ledger %q of a record locked at D2 says %q:\n%s\nwant nothing it can't read", args, unread, summaryOf(stdout))
				}
			}
		})
	}
}

func TestTheSummaryOfALockedRecordSaysHowAccessComesAsThePersonsAccessFileStands(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, l *ledger)
		want    string // the fix, its folder as %s, and {none} saying it isn't made
	}{
		{
			name: "a machine whose person isn't one of the people, its keys folder made",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				l.git.Exit(personRead, 1)
				if err := os.MkdirAll(string(l.keys), 0o700); err != nil {
					t.Fatal(err)
				}
			},
			want: "fix: joining asks for access too, with your key or one it makes, for someone with access to grant; your keys are in %s",
		},
		{
			name: "a file locking the ring for a key elsewhere, the keys folder made",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				locked, err := access.Lock(ringOf(t), publicKey(t))
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
				if err := os.MkdirAll(string(l.keys), 0o700); err != nil {
					t.Fatal(err)
				}
			},
			want: "fix: .ledger/access/" + lee + ", your access file, is for a key on another machine: bring that key into your keys folder, %s; ledger key list on that machine names it",
		},
		{
			name:    "a machine whose person isn't one of the people",
			arrange: func(_ *testing.T, l *ledger) { l.git.Exit(personRead, 1) },
			want:    "fix: joining asks for access too, with your key or one it makes, for someone with access to grant; {none}",
		},
		{
			name:    "a request for a key here",
			arrange: requestsForAKeyHere,
			want:    "fix: your request, .ledger/access/" + lee + ".request, waits on someone with access, who grants it with ledger access add Lee; once you pull that, the record opens here",
		},
		{
			name:    "no access file, the name shared",
			arrange: func(t *testing.T, l *ledger) { t.Helper(); shareLeesName(t, l) },
			want:    "fix: ledger join --name " + lee + " asks for access, with your key or one it makes, for someone with access to grant; {none}",
		},
		{
			name: "a request for a key here, the name shared",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				shareLeesName(t, l)
				requestsForAKeyHere(t, l)
			},
			want: "fix: your request, .ledger/access/" + lee + ".request, waits on someone with access, who grants it with ledger access add " + lee + "; once you pull that, the record opens here",
		},
		{
			name:    "no access file, the name two words",
			arrange: func(t *testing.T, l *ledger) { t.Helper(); nameLee(t, l, "Lee Ray") },
			want:    "fix: ledger join --name 'Lee Ray' asks for access, with your key or one it makes, for someone with access to grant; {none}",
		},
		{
			name: "a request for a key here, the name two words",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				nameLee(t, l, "Lee Ray")
				requestsForAKeyHere(t, l)
			},
			want: "fix: your request, .ledger/access/" + lee + ".request, waits on someone with access, who grants it with ledger access add 'Lee Ray'; once you pull that, the record opens here",
		},
		{
			name: "access that can't be read",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				write(t, filepath.Join(l.root, ".ledger", "access", "build"), "a\n")
			},
			want: "fix: " + access.GetAccess + "; {none}",
		},
		{
			name: "a request for a key elsewhere",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				write(t, filepath.Join(l.root, ".ledger", "access", lee+".request"), "recipient: "+publicKey(t)+"\n")
			},
			want: "fix: .ledger/access/" + lee + ".request, your request, is for a key on another machine: bring that key into your keys folder, %s, which you make first with mkdir -m 700 -p %s; ledger key list on that machine names it",
		},
		{
			name: "a file locking the ring for a key elsewhere",
			arrange: func(t *testing.T, l *ledger) {
				t.Helper()
				locked, err := access.Lock(ringOf(t), publicKey(t))
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
			},
			want: "fix: .ledger/access/" + lee + ", your access file, is for a key on another machine: bring that key into your keys folder, %s, which you make first with mkdir -m 700 -p %s; ledger key list on that machine names it",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := lockedLedger(t)
			tt.arrange(t, l)

			_, stdout, _ := l.run(t.Context(), "", "agent")

			said := summaryOf(stdout)
			none := "your keys folder, %s, isn't made yet: joining makes it with a key, or make it with mkdir -m 700 -p %s to bring one in"
			if want := strings.ReplaceAll(strings.ReplaceAll(tt.want, "{none}", none), "%s", string(l.keys)) + "\n"; !strings.Contains(said, want) || strings.Contains(said, "key new") {
				t.Errorf("ledger agent, %s:\n%s\nwant it to hold %q, and never to make a key with ledger key new", tt.name, said, want)
			}
		})
	}
}

// requestsForAKeyHere makes a key in l's keys folder, and Lee's request for
// it.
func requestsForAKeyHere(t *testing.T, l *ledger) {
	t.Helper()
	k, err := l.keys.New("laptop")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", lee+".request"), "recipient: "+k.Recipient()+"\n")
	// A key in the keys folder has the record's lines read again, which
	// asks git what is under way.
	for _, head := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"} {
		l.git.Exit("rev-parse --verify --quiet --end-of-options "+head+"^{commit}", 1)
	}
	l.git.Stdout(branchTips, "")
}

// nameLee lists Lee by name among l's people.
func nameLee(t *testing.T, l *ledger, name string) {
	t.Helper()
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, `name = "Lee"`, `name = "`+name+`"`, 1))
}

// shareLeesName lists another person named Lee among l's people.
func shareLeesName(t *testing.T, l *ledger) {
	t.Helper()
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, "]\n\ncontacts", "  { id = \"p8nbdy\", name = \"Lee\" },\n]\n\ncontacts", 1))
}

func TestAnEncryptedRecordTheKeysOpenSaysNothingOfALock(t *testing.T) {
	ours := ringOf(t)
	l := sealedLedger(t, ours, ours)

	for _, args := range [][]string{{"list"}, {"agent"}} {
		code, stdout, stderr := l.run(t.Context(), "", args...)
		// The practice, after what is said, always names a locked record.
		said := summaryOf(stdout)
		if code != 0 || stderr != "" || strings.Contains(said, "locked") {
			t.Errorf("ledger %q of an encrypted record the keys open = %d, stdout %q, stderr %q; want 0, and no lock said before the practice", args, code, stdout, stderr)
		}
	}
}

func TestTheSummaryOfALockedRecordOnAMachineNotJoinedNamesJoinOnce(t *testing.T) {
	l, _ := lockedLedger(t)
	l.git.Exit(personRead, 1)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	said := summaryOf(stdout)
	if n := strings.Count(said, "ledger join"); n != 1 {
		t.Errorf("ledger agent on a machine not joined, the record locked:\n%s\nwant ledger join named once, got %d", said, n)
	}
}

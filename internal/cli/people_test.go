package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

// unseated is the machine with no person in git's config, which joining
// sets in the global git config to the first person drawn.
func (l *ledger) unseated() *ledger {
	l.git.Exit(personRead, 1).Exit(globalPersonRead, 1).Stdout(seat, "").Stdout("add -- :(top,literal).ledger/people.toml", "")
	return l
}

func TestJoinSaysWhatItDidAndWhatIsLeftToCommit(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(l *ledger)
		joins   string
		want    string
	}{
		{
			name:    "someone new, on a machine with no person",
			arrange: func(l *ledger) { l.unseated() },
			joins:   "Sam",
			want: "added Sam to the people in .ledger/people.toml, as " + firstPerson + ", and staged it\n" +
				"set ledger.person = " + firstPerson + " in the global git config: every project knows this machine's person by it\n" +
				"next: commit .ledger/people.toml, and push\n",
		},
		{
			name:    "one of the people, on a machine with no person",
			arrange: func(l *ledger) { l.unseated() },
			joins:   "Dalia",
			want: "this machine is Dalia's, " + dalia + ", one of the people already\n" +
				"set ledger.person = " + dalia + " in the global git config: every project knows this machine's person by it\n",
		},
		{
			name:    "on a machine whose person is one of the people",
			arrange: func(l *ledger) { l.git.Stdout(globalPersonRead, lee+"\n") },
			joins:   "Lee",
			want:    "this machine's person is Lee, " + lee + ", one of the people already\nnothing to change\n",
		},
		{
			name: "on a machine whose repository's git config alone names one of the people",
			arrange: func(l *ledger) {
				l.git.Exit(globalPersonRead, 1).Stdout("config --global --replace-all ledger.person "+lee, "")
			},
			joins: "Lee",
			want: "this machine's person is Lee, " + lee + ", one of the people already\n" +
				"set ledger.person = " + lee + " in the global git config: every project knows this machine's person by it\n",
		},
		{
			name:    "one of the people, by their id",
			arrange: func(l *ledger) { l.unseated() },
			joins:   dalia,
			want: "this machine is Dalia's, " + dalia + ", one of the people already\n" +
				"set ledger.person = " + dalia + " in the global git config: every project knows this machine's person by it\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			tt.arrange(l)
			l.git.Stdout("config --global --replace-all ledger.person "+dalia, "")

			code, stdout, stderr := l.run(t.Context(), "", "join", "--name", tt.joins)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger join --name %s = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.joins, code, stdout, stderr, tt.want)
			}
		})
	}
}

// lockedJoining is an encrypted project, on a machine with no person, whose
// log holds a line sealed under a key the machine lacks, as a checkout
// leaves it: the record is locked here.
func lockedJoining(t *testing.T) *ledger {
	t.Helper()
	l := encryptedLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), sealedBy(t, ringOf(t), dec("title", q("first"))))
	l.filterSetUp().Index(map[string]string{})
	l.unseated().git.Stdout("add -- :(top,literal).ledger/access/"+firstPerson+".request", "")
	return l
}

func TestJoinOfAnEncryptedRecordAsksForAccessAndTheSummaryOfSomeoneWithAccessSaysSo(t *testing.T) {
	l := lockedJoining(t)

	code, stdout, stderr := l.run(t.Context(), "", "join", "--name", "Sam")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "asked for access: wrote .ledger/access/"+firstPerson+".request, holding only your public key, and staged it\n") ||
		!strings.HasSuffix(stdout, "next: commit .ledger/people.toml and .ledger/access/"+firstPerson+".request, and push\n"+
			"then someone with access grants it with ledger access add Sam, and once you pull that, the record opens here\n") {
		t.Fatalf("ledger join --name Sam = %d, stdout %q, stderr %q; want the request written, and what is left to do", code, stdout, stderr)
	}
	if got := read(t, l.root, ".ledger/access/"+firstPerson+".request"); !strings.HasPrefix(got, "recipient: age1pq1") || strings.Count(got, "\n") != 1 {
		t.Errorf(".ledger/access/%s.request reads %q, want only Sam's public key", firstPerson, got)
	}
}

func TestJoinOfARecordThatOpensHereAlreadyAsksForAccessSayingNothingOfItOpening(t *testing.T) {
	l := encryptedLedger(t)
	l.filterSetUp().Index(map[string]string{})
	l.unseated().git.Stdout("add -- :(top,literal).ledger/access/"+firstPerson+".request", "")

	code, stdout, stderr := l.run(t.Context(), "", "join", "--name", "Sam")

	if want := "then someone with access grants it with ledger access add Sam\n"; code != 0 || stderr != "" || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger join --name Sam, the record open on this machine already = %d, stdout %q, stderr %q; want the request written, ending %q",
			code, stdout, stderr, want)
	}
}

func TestJoinOfARecordKeptPlainReadsNoKeys(t *testing.T) {
	l := newLedger(t)
	l.unseated()
	l.given = "not a key"

	code, stdout, stderr := l.run(t.Context(), "", "join", "--name", "Sam")

	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "added Sam to the people in .ledger/people.toml") {
		t.Errorf("ledger join --name Sam of a plain record, LEDGER_KEY no key = %d, stdout %q, stderr %q; want Sam added, the keys never read", code, stdout, stderr)
	}
}

func TestTheSummaryNamesEachPersonWaitingForAccess(t *testing.T) {
	ours := ringOf(t)
	l := sealedLedger(t, ours, ours)
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+id.Recipient().String()+"\n")

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if want := "\nDalia is waiting for access, to grant as ledger agent people says: ledger access add Dalia\n"; !strings.Contains(stdout, want) {
		t.Errorf("ledger agent with Dalia's request:\n%s\nwant it to hold %q", stdout, want)
	}
}

func TestTheSummaryNamesAPersonWaitingForAccessByIDWhereTheirNameIsShared(t *testing.T) {
	ours := ringOf(t)
	l := sealedLedger(t, ours, ours)
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, "]\n\ncontacts", "  { id = \"p8nbdy\", name = \"Dalia\" },\n]\n\ncontacts", 1))
	write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+publicKey(t)+"\n")

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if want := "\nDalia is waiting for access, to grant as ledger agent people says: ledger access add " + dalia + "\n"; !strings.Contains(stdout, want) {
		t.Errorf("ledger agent with the request of one of two Dalias:\n%s\nwant it to hold %q", stdout, want)
	}
}

func TestTheSummaryOpensWithTheOnboardingWhereTheMachinesPersonIsntOneOfThePeople(t *testing.T) {
	tests := []struct {
		name    string
		machine func(l *ledger)
		why     string
	}{
		{"no machine's person", func(l *ledger) { l.git.Exit(personRead, 1) }, "git's config names no ledger.person"},
		{"a person the project doesn't know", func(l *ledger) { l.git.Stdout(personRead, "global\tp8nbdy\n") }, "git's config names p8nbdy, whom the project doesn't know"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")))
			tt.machine(l)

			_, stdout, _ := l.run(t.Context(), "", "agent")

			want := "# Where the record stands\n" +
				"onboard first, as ledger agent people says: this machine's person isn't one of the project's people, as " + tt.why +
				"; ask their name, offering Lee or Dalia, or someone new, run ledger join --name NAME, commit and push if it says to, then run ledger agent again\n"
			waiting := "waiting on: no one, as this machine's person isn't one of the people\n"
			summary := summaryOf(stdout)
			if !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, waiting) || strings.Contains(stdout, "Which key?") || strings.Count(summary, "ledger join") != 1 {
				t.Errorf("ledger agent, %s:\n%s\nwant it opening %q, saying %q, naming ledger join once, and listing no one's questions", tt.name, stdout, want, waiting)
			}
		})
	}
}

func TestContactAddAddsAContactAQuestionMayAsk(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout("add -- :(top,literal).ledger/people.toml", "")

	code, stdout, stderr := l.run(t.Context(), "", "contact", "add", "the accountant")

	want := "added the accountant to the contacts in .ledger/people.toml, as " + firstContact + ", and staged it\nnext: commit .ledger/people.toml, and push\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("ledger contact add = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("VAT?"), "ask", q("the accountant")))
	if log := read(t, l.root, ".ledger/record.jsonl"); !strings.Contains(log, `"ask":"`+firstContact+`"`) {
		t.Errorf("the log reads %q, want the question asking %s", log, firstContact)
	}
}

func TestAddStoresEachNameAsItsID(t *testing.T) {
	l := newLedger(t)

	l.add(dec("by", q("Claude")),
		entry("question", "by", q("dalia"), "said", said, "area", q("ipad"), "text", q("Which key?"), "ask", q("Counsel")),
		entry("agree", "by", q("Dalia"), "said", said, "ids", `["D1"]`),
		entry("assign", "by", q(lee), "said", said, "ids", `["Q1"]`, "for", q("Claude")),
		dec("by", q("Lee"), "from", q("counsel")))

	log := read(t, l.root, ".ledger/record.jsonl")
	for _, want := range []string{
		`"by":"Claude","with":"` + lee + `"`,
		`"by":"` + dalia + `","said":` + saidLine + `,"area":"ipad","for":"` + lee + `","ask":"` + counsel + `"`,
		`"type":"agree","date":"2026-12-11","by":"` + dalia + `"`,
		`"by":"` + lee + `","said":` + saidLine + `,"ids":["Q1"],"for":"Claude"`,
		`"by":"` + lee + `","from":"` + counsel + `"`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log reads\n%s\nwant it to hold %s", log, want)
		}
	}
}

func TestAddRefusesWhatNamesNoOneAndWritesNothing(t *testing.T) {
	const joinFix = "fix: a person joins with ledger join --name NAME, on their own machine; someone outside Ledger is a contact, added with ledger contact add NAME, and named in ask or from\n"
	tests := []struct {
		name    string
		machine func(l *ledger)
		input   string
		want    string
	}{
		{
			name:  "someone the project doesn't know",
			input: dec("by", q("Natasha")),
			want:  "ledger: new entry: by names Natasha, who isn't one of the people, nor Claude\n" + joinFix,
		},
		{
			name:  "a contact as the author",
			input: dec("by", q("counsel")),
			want:  "ledger: new entry: by names counsel, a contact: give one of the people, or Claude, and name the contact in ask or from\n",
		},
		{
			name:  "one of the people as whom to ask",
			input: entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "ask", q("Dalia")),
			want:  "ledger: new entry: ask names Dalia, one of the people, not a contact: a person is named in by, for or agreed, and a contact, outside Ledger, in ask or from\n",
		},
		{
			name:  "with, which add gives",
			input: dec("by", q("Claude"), "with", q("Dalia")),
			want:  "ledger: new entry: with is given, but add gives it\n",
		},
		{
			name:    "a machine with no person",
			machine: func(l *ledger) { l.git.Exit(personRead, 1) },
			input:   dec(),
			want: "ledger: this machine's person isn't one of the project's people: git's config sets no ledger.person, so nothing says whose session this is\n" +
				"fix: join the project, as the person at the keyboard: ledger join --name NAME\n",
		},
		{
			name:    "a machine whose person the project doesn't know",
			machine: func(l *ledger) { l.git.Stdout(personRead, "global\tp8nbdy\n") },
			input:   dec(),
			want: "ledger: this machine's person, p8nbdy in git's config, isn't one of the project's people, so nothing says whose session this is\n" +
				"fix: join the project, as the person at the keyboard: ledger join --name NAME\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			if tt.machine != nil {
				tt.machine(l)
			}

			code, stdout, stderr := l.run(t.Context(), tt.input, "add")

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger add %s = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.input, code, stdout, stderr, tt.want)
			}
			if log := read(t, l.root, ".ledger/record.jsonl"); log != "" {
				t.Errorf("ledger add that was refused wrote %q", log)
			}
		})
	}
}

func TestListAskListsTheQuestionsAContactIsAsked(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "ask", q("counsel")),
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("A pedal?")))

	_, byName, _ := l.run(t.Context(), "", "list", "--ask", "Counsel")
	_, byID, _ := l.run(t.Context(), "", "list", "--ask", counsel)

	if !strings.Contains(byName, "Q1") || strings.Contains(byName, "Q2") || byID != byName {
		t.Errorf("ledger list --ask counsel = %q, by id %q; want Q1 alone, either way", byName, byID)
	}
}

func TestListAskRefusesAPersonSayingTheyreOne(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "list", "--ask", "Dalia")

	want := "ledger: --ask names Dalia, one of the people, not a contact: a person is named in by, for or agreed, and a contact, outside Ledger, in ask or from\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Errorf("ledger list --ask Dalia = %d, stdout %q, stderr %q; want 2, nothing and %q", code, stdout, stderr, want)
	}
}

func TestReadersSayWhoseWordAnEntryRecords(t *testing.T) {
	l := newLedger(t)
	l.add(dec("from", q("counsel")), entry("note", "by", q("Lee"), "said", said, "id", q("D1"), "text", q("Filed."), "from", q("counsel")))

	_, show, _ := l.run(t.Context(), "", "show", "D1")
	_, list, _ := l.run(t.Context(), "", "list")

	if !strings.HasPrefix(show, "D1 decision, 2026-12-11, by Lee, from counsel, in ipad\n") || !strings.Contains(show, "note, 2026-12-11, by Lee, from counsel: Filed.\n") || strings.Contains(show, "from: ") {
		t.Errorf("ledger show D1:\n%s\nwant the decision and its note each by Lee, from counsel", show)
	}
	if !strings.Contains(list, "D1 2026-12-11, ipad, from counsel, in force: ") {
		t.Errorf("ledger list:\n%s\nwant D1 from counsel", list)
	}
}

func TestReadersPrintThePersonsNameAsItIsNow(t *testing.T) {
	l := newLedger(t)
	l.add(dec("by", q("Dalia")))
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, `name = "Dalia"`, `name = "Dalia Ruiz"`, 1))

	_, stdout, _ := l.run(t.Context(), "", "show", "D1")

	if !strings.HasPrefix(stdout, "D1 decision, 2026-12-11, by Dalia Ruiz, in ipad\n") || strings.Contains(stdout, dalia) {
		t.Errorf("ledger show D1 once Dalia is renamed:\n%s\nwant her by her name now, and no id", stdout)
	}
}

func TestAnyoneChangesAnyonesDecisionAndClaudesCallsWaitOnWhoseSessionMadeThem(t *testing.T) {
	l := newLedger(t)
	l.add(dec("by", q("Dalia")), dec("by", q("Claude"), "title", q("Lee's call")))
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "01-"+dalia+".md"), session)
	l.add(dec("by", q("Claude"), "title", q("Dalia's call")))

	_, summary, _ := l.run(t.Context(), "", "agent")
	_, shown, _ := l.run(t.Context(), "", "show", "D2")
	if !strings.Contains(summary, "at the keyboard: Dalia\n") || !strings.Contains(summary, "Claude's calls from their sessions, not agreed: D3\n") ||
		!strings.Contains(shown, "Claude's call, not yet agreed: it waits on Lee, whose session made it\n") {
		t.Fatalf("Dalia's summary:\n%s\nD2:\n%s\nwant Dalia's own call alone waiting on her, and D2 on Lee", summary, shown)
	}

	l.add(entry("agree", "by", q("Dalia"), "said", said, "ids", `["D2"]`),
		entry("withdraw", "by", q("Lee"), "said", said, "id", q("D1"), "why", q("Recorded too soon.")))

	_, shown, _ = l.run(t.Context(), "", "show", "D2")
	if !strings.Contains(shown, "agreed, 2026-12-11, by Dalia\n") {
		t.Errorf("D2 once Dalia agrees it:\n%s\nwant it agreed by Dalia", shown)
	}
}

func TestEncryptOnRefusesAMachineWhosePersonIsntOneOfThePeople(t *testing.T) {
	l := newLedger(t)
	l.git.Exit(personRead, 1)

	code, stdout, stderr := l.run(t.Context(), "", "encrypt", "on")

	want := "ledger: this machine's person isn't one of the project's people: git's config sets no ledger.person, so nothing says whose session this is\n" +
		"fix: join the project, as the person at the keyboard: ledger join --name NAME\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger encrypt on, unjoined = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if s := read(t, l.root, ".ledger.toml"); s != settingsWith("") {
		t.Errorf("ledger encrypt on that was refused wrote .ledger.toml as %q", s)
	}
}

func TestTheOverviewOnAMachineNotJoinedSaysNothingWaitsAndHowToJoin(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")))
	l.git.Exit(personRead, 1)

	_, stdout, _ := l.run(t.Context(), "", "overview")

	if want := "\nwaiting on: no one, as this machine's person isn't one of the people; ledger join --name NAME joins them\n"; !strings.Contains(stdout, want) {
		t.Errorf("ledger overview on a machine not joined:\n%s\nwant it to hold %q", stdout, want)
	}
}

func TestContactAddsHelpNamesThePeopleFileItWrites(t *testing.T) {
	l := newLedger(t)

	_, stdout, _ := l.run(t.Context(), "", "contact", "add", "--help")

	if !strings.Contains(stdout, "Add a contact to .ledger/people.toml") || !strings.Contains(stdout, "stages .ledger/people.toml") || strings.Contains(stdout, ".ledger.toml") {
		t.Errorf("ledger contact add --help:\n%s\nwant it naming .ledger/people.toml, which it writes, and never .ledger.toml", stdout)
	}
}

func TestJoinWithNoNameIsAUsageError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no --name", []string{"join"}},
		{"an empty --name", []string{"join", "--name", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			want := "ledger: join takes --name NAME: the name you go by, or the id of the person you are\n"
			if code != 2 || stdout != "" || stderr != want {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 2, nothing and %q", tt.args, code, stdout, stderr, want)
			}
		})
	}
}

func TestListForTakesTheIDOfSomeoneTakenOutOfThePeople(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "for", q("Dalia")))
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, "  { id = \""+dalia+"\", name = \"Dalia\" },\n", "", 1))

	code, stdout, stderr := l.run(t.Context(), "", "list", "--for", dalia)

	if code != 0 || !strings.Contains(stdout, "Which key?") || stderr != "" {
		t.Errorf("ledger list --for %s, Dalia taken out = %d, stdout %q, stderr %q; want 0 and Dalia's question listed", dalia, code, stdout, stderr)
	}
}

// The fix unsets ledger.person in the config holding it, as git config
// --unset alone unsets only the repository's own.
func TestTheSummaryJoinAndAddSayTheSameOfALedgerPersonThatIsntAnID(t *testing.T) {
	const why = "git's config holds ledger.person = lee, which isn't a person's id, such as p4tq8n"
	tests := []struct {
		scope, fix string
	}{
		{"global", "take it out with git config --global --unset ledger.person, then run the command again"},
		{"local", "take it out with git config --unset ledger.person, then run the command again"},
		{"worktree", "take it out with git config --worktree --unset ledger.person, then run the command again"},
		{"command", "take it out of git's command config, which sets it, then run the command again"},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			l := newLedger(t)
			l.git.Stdout(personRead, tt.scope+"\tlee\n")

			_, summary, _ := l.run(t.Context(), "", "agent")
			_, _, joined := l.run(t.Context(), "", "join", "--name", "Lee")
			_, _, added := l.run(t.Context(), entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")), "add")

			if want := "# Where the record stands\nonboard first, as ledger agent people says: " + why + "\nfix: " + tt.fix + "\n"; !strings.HasPrefix(summary, want) {
				t.Errorf("ledger agent with ledger.person = lee in the %s config:\n%s\nwant it opening %q", tt.scope, summary, want)
			}
			for command, stderr := range map[string]string{"join": joined, "add": added} {
				if want := "ledger: " + why + "\nfix: " + tt.fix + "\n"; stderr != want {
					t.Errorf("ledger %s with ledger.person = lee in the %s config: stderr %q, want %q", command, tt.scope, stderr, want)
				}
			}
		})
	}
}

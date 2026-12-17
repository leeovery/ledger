//go:build integration

package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// joined is what join prints first of someone new: their name, and the id
// it gave them.
var joined = regexp.MustCompile(`^added (\w+) to the people in \.ledger/people\.toml, as (p[2-9][2-9a-hjkmnp-z]{4}), and staged it\n`)

// samsMachine is Sam's own machine, with a home, a keys folder and a global
// git config of its own, and no person yet, and on it a clone of what f
// pushed, set up as f's: a git user, and Ledger's hooks. Sam works in it.
func samsMachine(t *testing.T, f *flow) (*machine, string) {
	t.Helper()
	sam := newMachine(t)
	sam.unseat()
	clone := filepath.Join(t.TempDir(), "sam")
	sam.gitAt(sam.dir, "clone", "-q", "-b", "main", f.remote, clone)
	for _, kv := range [][2]string{{"user.name", "s"}, {"user.email", "s@s"}} {
		sam.gitAt(clone, "config", kv[0], kv[1])
	}
	sam.setEntries(clone, sam.ledgerAt)
	sam.cd(clone)
	return sam, clone
}

// add adds the entry input, failing the test where add refuses it, and
// gives the id it took.
func (m *machine) add(input string) string {
	m.t.Helper()
	code, stdout, stderr := m.ledger(input, "add")
	if code != 0 {
		m.t.Fatalf("ledger add %s = %d, stdout %q, stderr %q", input, code, stdout, stderr)
	}
	return strings.TrimSpace(stdout)
}

// join joins Sam, on m, and gives the id join gave them.
func join(t *testing.T, m *machine) string {
	t.Helper()
	return joinAs(t, m, "Sam")
}

// joinAs joins someone new named name, on m, and gives the id join gave
// them.
func joinAs(t *testing.T, m *machine, name string) string {
	t.Helper()
	code, stdout, stderr := m.ledger("", "join", "--name", name)
	found := joined.FindStringSubmatch(stdout)
	if code != 0 || found == nil || found[1] != name {
		t.Fatalf("ledger join --name %s = %d, stdout %q, stderr %q; want %s added with a new id", name, code, stdout, stderr, name)
	}
	return found[2]
}

func TestTwoPeopleOnTwoMachinesEachJoinAndRecord(t *testing.T) {
	t.Parallel()
	lee := newFlow(t)
	lee.decide("first", "the-ipad-key", "")
	lee.commit("D1")
	lee.git("push", "-q", "origin", "main")
	sam, clone := samsMachine(t, lee)

	if code, _, stderr := sam.ledger(`{"type":"decision","by":"Claude","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"t","text":"x"}`, "add"); code != 1 || !strings.HasSuffix(stderr, "ledger join --name NAME\n") {
		t.Fatalf("ledger add on Sam's machine before joining = %d, stderr %q; want 1, naming ledger join", code, stderr)
	}
	_, onboarding, _ := sam.ledger("", "agent")
	if want := "# Where the record stands\nonboard first, as ledger agent people says: this machine's person isn't one of the project's people, as git's config names no ledger.person; ask their name, offering Lee, or someone new"; !strings.HasPrefix(onboarding, want) {
		t.Fatalf("ledger agent on Sam's machine before joining:\n%s\nwant it opening %q", onboarding, want)
	}
	id := join(t, sam)
	if got := strings.TrimSpace(sam.gitAt(clone, "config", "--global", "--get", "ledger.person")); got != id {
		t.Errorf("Sam's global ledger.person = %q, want %s", got, id)
	}
	write(t, filepath.Join(clone, ".ledger", "sessions", "2026", "12", "01-"+id+".md"), "# 1 Dec 2026\n\n## The iPad key\n\nSam's talk.\n")
	call := sam.add(`{"type":"decision","by":"Claude","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"Sam's call","text":"x"}`)
	question := sam.add(`{"type":"question","by":"Sam","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","text":"Which key?"}`)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	leeCall := lee.add(`{"type":"decision","by":"Claude","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"Lee's call","text":"x"}`)
	_, leeSees, _ := lee.ledger("", "agent")
	_, samSees, _ := sam.ledger("", "agent")
	_, shown, _ := lee.ledger("", "show", call)

	if !strings.Contains(leeSees, "at the keyboard: Lee\n") || !strings.Contains(leeSees, "Claude's calls from their sessions, not agreed: "+leeCall+"\n") ||
		!strings.Contains(leeSees, "open questions for Lee: none\n") {
		t.Errorf("Lee's summary:\n%s\nwant Lee at the keyboard, Lee's call %s alone waiting, and none of Sam's questions", leeSees, leeCall)
	}
	if !strings.Contains(samSees, "at the keyboard: Sam\n") || !strings.Contains(samSees, "Claude's calls from their sessions, not agreed: "+call+"\n") ||
		!strings.Contains(samSees, "- "+question+": Which key?\n") {
		t.Errorf("Sam's summary:\n%s\nwant Sam at the keyboard, with Sam's call %s and question %s", samSees, call, question)
	}
	if !strings.Contains(shown, "with: Sam\n") || !strings.Contains(shown, "it waits on Sam, whose session made it") {
		t.Errorf("ledger show %s on Lee's machine:\n%s\nwant it made in Sam's session, and waiting on Sam", call, shown)
	}
	if log := lee.read(logFile); !strings.Contains(log, `"by":"Claude","with":"`+id+`"`) || strings.Contains(log, `"Sam"`) {
		t.Errorf("the log reads\n%s\nwant Sam named by id alone", log)
	}
}

func TestTwoPeopleWritingTheirOwnSessionFilesOnOneDayMergeAndRebaseWithNoConflict(t *testing.T) {
	t.Parallel()
	for _, w := range together {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			lee := plainAndPushed(t)
			sam, clone := samsMachine(t, lee)
			id := join(t, sam)
			samsFile := ".ledger/sessions/2026/12/01-" + id + ".md"
			const samsTalk = "# 1 Dec 2026\n\n## Pedals\n\nSam's talk.\n"
			write(t, filepath.Join(clone, filepath.FromSlash(samsFile)), samsTalk)
			samsCall := sam.add(`{"type":"decision","by":"Claude","said":{"day":"2026-12-01","heading":"pedals"},"area":"a","title":"Sam's call","text":"x"}`)
			sam.gitAt(clone, "add", "-A")
			sam.gitAt(clone, "commit", "-q", "-m", "Sam's talk")
			sam.gitAt(clone, "push", "-q", "origin", "main")
			leesChoice := lee.talk("Lee", 1)
			lee.git("fetch", "-q", "origin")

			out, err := lee.gitMay(w.args...)

			if err != nil {
				t.Fatalf("git %s = %v, %q; want no conflict, and the hooks to pass", strings.Join(w.args, " "), err, out)
			}
			lee.replaysWith(3, samsCall, leesChoice)
			lee.heldOnce("The iPad key", "Lee talk")
			if got := lee.read(samsFile); got != samsTalk {
				t.Errorf("%s on Lee's machine reads %q, want Sam's talk as Sam wrote it, %q", samsFile, got, samsTalk)
			}
			if out, err := lee.gitMay("push", "-q", "origin", "main"); err != nil {
				t.Fatalf("git push of Lee's main = %v, %q; want the pre-push check to pass", err, out)
			}
			sam.gitAt(clone, "pull", "-q", "--ff-only", "origin", "main")
			if code, stdout, stderr := sam.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger check on Sam's machine after the pull = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
			}
		})
	}
}

// withDalia is a flow listing Lee and Dalia, holding D1, committed and
// pushed.
func withDalia(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), leeAndDalia)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1, Dalia listed")
	f.git("push", "-q", "origin", "main")
	return f
}

// daliaLeaves marks Dalia as having left on main, with ledger leave, and
// commits and pushes it.
func (f *flow) daliaLeaves() {
	f.t.Helper()
	f.git("checkout", "-q", "main")
	f.mustLedger("leave", "Dalia")
	f.commit("Dalia leaves")
	f.git("push", "-q", "origin", "main")
}

// daliasFile is Dalia's session file of 2 Dec, from the repository's root.
const daliasFile = ".ledger/sessions/2026/12/02-" + dalia + ".md"

func TestABranchMadeBeforeSomeoneLeftComesTogetherWithMainAndPushes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		together [][]string // the commands that bring side onto main, from side
	}{
		{"merged", [][]string{{"checkout", "-q", "main"}, {"merge", "-q", "--no-ff", "-m", "merge side", "side"}}},
		{"rebased", [][]string{{"rebase", "-q", "main"}, {"checkout", "-q", "main"}, {"merge", "-q", "--ff-only", "side"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := withDalia(t)
			f.git("checkout", "-q", "-b", "side")
			write(t, filepath.Join(f.root, filepath.FromSlash(daliasFile)), "# 2 Dec 2026\n\n## Keys\n\nDalia's talk.\n")
			// Her entries, made while she was on the project, are new to main
			// when side comes onto it, after she has left (D90).
			daliasKeys := `{"day":"2026-12-02","person":"Dalia","heading":"keys"}`
			f.add(`{"type":"decision","by":"Dalia","said":` + daliasKeys + `,"area":"a","title":"Dalia's","text":"x"}`)
			f.add(`{"type":"question","by":"Lee","said":` + daliasKeys + `,"area":"a","text":"Which key?","for":"Dalia"}`)
			f.commit("Dalia's talk and entries on side")
			f.daliaLeaves()
			f.git("checkout", "-q", "side")

			for _, args := range tt.together {
				if out, err := f.gitMay(args...); err != nil {
					t.Fatalf("git %s, Dalia's session file and entries on side and Dalia gone from main = %v, %q; want it through, the hooks passing",
						strings.Join(args, " "), err, out)
				}
			}

			for _, args := range [][]string{{"check"}, {"check", "--commit", "HEAD"}} {
				if code, stdout, stderr := f.ledger("", args...); code != 0 || stdout != "" || stderr != "" {
					t.Errorf("ledger %s on main = %d, stdout %q, stderr %q; want 0 and nothing", strings.Join(args, " "), code, stdout, stderr)
				}
			}
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
				t.Errorf("git push of main holding Dalia's session file = %v, %q; want the pre-push check to pass", err, out)
			}
		})
	}
}

func TestASessionFileOfSomeoneWhoLeftCommitsAsAnyOtherDoes(t *testing.T) {
	t.Parallel()
	f := withDalia(t)
	f.daliaLeaves()
	write(t, filepath.Join(f.root, filepath.FromSlash(daliasFile)), "# 2 Dec 2026\n")
	f.git("add", "-A")

	if out, err := f.gitMay("commit", "-q", "-m", "Dalia's file"); err != nil {
		t.Errorf("git commit of a session file of Dalia's, who has left = %v, %q; want it through: her line stays, marked", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push of it = %v, %q; want the pre-push check to pass", err, out)
	}
}

func TestASaidAndACitesIntoTheFileOfSomeoneWhoLeftAreAccepted(t *testing.T) {
	t.Parallel()
	f := withDalia(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(daliasFile)), "# 2 Dec 2026\n\n## Keys\n\nDalia's talk.\n")
	f.commit("Dalia's talk")
	f.daliaLeaves()
	daliasKeys := `{"day":"2026-12-02","person":"` + dalia + `","heading":"keys"}`

	said := f.add(`{"type":"decision","by":"Lee","said":` + daliasKeys + `,"area":"a","title":"said","text":"x"}`)
	cites := f.add(`{"type":"decision","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"cites":[` + daliasKeys + `],"area":"a","title":"cites","text":"x"}`)
	f.git("add", "-A")

	if out, err := f.gitMay("commit", "-q", "-m", said+" and "+cites); err != nil {
		t.Errorf("git commit of %s and %s, naming a section of Dalia's file = %v, %q; want it through", said, cites, err, out)
	}
	if _, shown, _ := f.ledger("", "show", cites); !strings.Contains(shown, "\ncites: "+daliasFile+"#keys\n") {
		t.Errorf("ledger show %s:\n%s\nwant it to cite %s#keys", cites, shown, daliasFile)
	}
}

func TestDotfilesAndWhatGitIgnoresUnderSessionsAreNoneOfTheRecord(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	write(t, filepath.Join(f.root, ".gitignore"), "*.bak\n")
	write(t, filepath.Join(f.root, ".ledger", "sessions", ".DS_Store"), "finder\n")
	write(t, filepath.Join(f.root, ".ledger", "sessions", "2026", "12", ".01-"+lee+".md.swp"), "swap\n")
	write(t, filepath.Join(f.root, ".ledger", "sessions", "2026", "12", "01-"+lee+".md.bak"), "backup\n")
	f.decide("first", "the-ipad-key", "")

	if code, stdout, stderr := f.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check beside a .DS_Store, a swap file and an ignored backup = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "-m", "D1"); err != nil {
		t.Errorf("git commit holding the .DS_Store and the swap file = %v, %q; want it through", err, out)
	}
}

func TestJoiningAnEncryptedRecordAsksForAccessWhichTheSummaryNamesAndTheGrantOpens(t *testing.T) {
	t.Parallel()
	lee := encryptedAndPushed(t)
	sam, clone := samsMachine(t, lee)

	id := join(t, sam)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")
	if request := read(t, filepath.Join(clone, ".ledger", "access", id+".request")); !strings.HasPrefix(request, "recipient: age1pq1") || strings.Count(request, "\n") != 1 {
		t.Fatalf(".ledger/access/%s.request reads %q, want only Sam's public key", id, request)
	}

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	_, summary, _ := lee.ledger("", "agent")
	if want := "\nSam is waiting for access, to grant as ledger agent people says: ledger access add Sam\n"; !strings.Contains(summary, want) {
		t.Fatalf("Lee's summary after the pull:\n%s\nwant it to hold %q", summary, want)
	}
	granted := lee.mustLedger("access", "add", "Sam")
	if want := "granted Sam's request: renamed .ledger/access/" + id + ".request to .ledger/access/" + id + ", locking the ring for its key, and staged it\n"; !strings.HasPrefix(granted, want) {
		t.Errorf("ledger access add Sam = %q, want it to open %q", granted, want)
	}
	if staged := lines(lee.git("diff", "--cached", "--name-status", "--no-renames")); !slices.Equal(staged, []string{"A\t.ledger/access/" + id, "D\t.ledger/access/" + id + ".request"}) {
		t.Errorf("staged once granted = %q, want Sam's request gone and Sam's access file in its place, alone", staged)
	}
	lee.git("commit", "-q", "-m", "Sam given access")
	lee.git("push", "-q", "origin", "main")
	_, after, _ := lee.ledger("", "agent")
	if strings.Contains(summaryOf(after), "waiting for access") {
		t.Errorf("Lee's summary once Sam has access:\n%s\nwant no one waiting", after)
	}

	sam.gitAt(clone, "pull", "-q", "--ff-only")
	code, listed, _ := sam.ledger("", "list")
	if code != 0 || !strings.Contains(listed, "first") {
		t.Errorf("ledger list on Sam's machine once granted = %d, %q; want D1 read", code, listed)
	}
	if got, want := read(t, filepath.Join(clone, logFile)), lee.read(logFile); got != want {
		t.Errorf("Sam's log reads %q, want it plain, %q", got, want)
	}
}

func TestTwoPeopleJoiningOnOneDayMergeWithNoConflict(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		pull string
	}{
		{"merged", "--no-rebase"},
		{"rebased", "--rebase"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lee := newFlow(t)
			lee.decide("first", "the-ipad-key", "")
			lee.commit("D1")
			lee.git("push", "-q", "origin", "main")
			ann, annsClone := samsMachine(t, lee)
			bob, bobsClone := samsMachine(t, lee)
			annID, bobID := joinAs(t, ann, "Ann"), joinAs(t, bob, "Bob")
			ann.gitAt(annsClone, "commit", "-q", "-m", "Ann joins")
			ann.gitAt(annsClone, "push", "-q", "origin", "main")
			bob.gitAt(bobsClone, "commit", "-q", "-m", "Bob joins")

			_, stderr, err := bob.gitMayAt(bobsClone, "pull", "-q", tt.pull, "--no-edit", "origin", "main")

			if err != nil {
				t.Fatalf("git pull %s of Ann's join onto Bob's = %v, %q; want no conflict", tt.pull, err, stderr)
			}
			people := read(t, filepath.Join(bobsClone, filepath.FromSlash(peopleFile)))
			if !strings.Contains(people, `{ id = "`+annID+`", name = "Ann" }`) || !strings.Contains(people, `{ id = "`+bobID+`", name = "Bob" }`) {
				t.Errorf("%s once %s reads\n%s\nwant Ann and Bob both listed", peopleFile, tt.name, people)
			}
			if code, _, stderr := bob.ledger("", "check"); code != 0 {
				t.Errorf("ledger check once %s = %d, stderr %q; want the people file read", tt.name, code, stderr)
			}
			if code, _, stderr := bob.ledger("", "contact", "add", "counsel"); code != 0 {
				t.Fatalf("ledger contact add once %s = %d, stderr %q", tt.name, code, stderr)
			}
			if people := read(t, filepath.Join(bobsClone, filepath.FromSlash(peopleFile))); strings.Contains(people, "},\n  {") {
				t.Errorf("%s once %s and a contact added reads\n%s\nwant a blank line after each entry again", peopleFile, tt.name, people)
			}
		})
	}
}

func TestJoiningAsSomeoneWhoseKeyIsElsewhereSetsTheMachinesPersonThenCarriesOnOnceTheKeyIsHere(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	laptop, clone := samsMachine(t, f)

	code, stdout, stderr := laptop.ledger("", "join", "--name", "Lee")

	want := "\nledger: Lee has access already: .ledger/access/" + lee + " locks the ring for a key on another machine, and no key here opens it\n" +
		"fix: bring that key to this machine, into your keys folder, as each person keeps one key; ledger key list on the other machine names it; " +
		"this machine knows you as Lee, by ledger.person = " + lee + " in git's config, so once the key is here, carry on: the record opens\n"
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, want) {
		t.Errorf("ledger join --name Lee on a second machine = %d, stdout %q, stderr %q; want 1, nothing, and stderr ending %q", code, stdout, stderr, want)
	}
	if status := laptop.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
	if got := strings.TrimSpace(laptop.gitAt(clone, "config", "--global", "--get", "ledger.person")); got != lee {
		t.Errorf("the global ledger.person after the refusal = %q, want %s", got, lee)
	}
	keys := filepath.Join(laptop.getenv("XDG_CONFIG_HOME"), "ledger", "keys")
	write(t, filepath.Join(keys, "lee"), read(t, filepath.Join(f.getenv("XDG_CONFIG_HOME"), "ledger", "keys", "lee")))
	if summary := laptop.mustLedger("agent"); !strings.HasPrefix(summary, "# Where the record stands\nat the keyboard: Lee\nread first:") {
		t.Errorf("ledger agent on the second machine once the key is here:\n%s\nwant Lee at the keyboard, and the record open", summary)
	}
}

// lines is each line of text, sorted.
func lines(text string) []string {
	return slices.Sorted(slices.Values(strings.Split(strings.TrimSuffix(text, "\n"), "\n")))
}

// pushJoin commits and pushes, from clone on m, what joining staged.
func pushJoin(m *machine, clone string) {
	m.t.Helper()
	m.gitAt(clone, "commit", "-q", "-m", "joins")
	m.gitAt(clone, "push", "-q", "origin", "main")
}

func TestASecondMachineOfSomeoneWhoHasAskedIsToldToBringTheirKey(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	first, firstClone := samsMachine(t, f)
	id := joinAs(t, first, "Kim")
	pushJoin(first, firstClone)
	second, clone := samsMachine(t, f)

	code, stdout, stderr := second.ledger("", "join", "--name", "Kim")

	want := "\nledger: Kim has asked for access already, from another machine: .ledger/access/" + id + ".request holds the public key of a key there, and no key here is it\n" +
		"fix: bring that key to this machine, into your keys folder, as each person keeps one key; ledger key list on the other machine names it; " +
		"this machine knows you as Kim, by ledger.person = " + id + " in git's config, so once the key is here, carry on: the record opens\n"
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, want) {
		t.Errorf("ledger join --name Kim on a second machine = %d, stdout %q, stderr %q; want 1, nothing, and stderr ending %q", code, stdout, stderr, want)
	}
	if status := second.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

// TestARequestMergedInWhileEncryptionIsOffStaysARequestOnceItIsOn: Sam
// asks for access while Lee turns encryption off, and Lee merges the
// request in. Turning encryption on again locks the ring for Lee alone.
func TestARequestMergedInWhileEncryptionIsOffStaysARequestOnceItIsOn(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	sam, clone := samsMachine(t, f)
	id := join(t, sam)
	request := read(t, filepath.Join(clone, ".ledger", "access", id+".request"))
	f.turnEncryptionOff()
	f.git("commit", "-q", "-m", "encryption off")
	pushJoin(sam, clone)
	f.git("pull", "-q", "--no-rebase", "--no-edit", "origin", "main")

	on := f.mustLedger("encrypt", "on")
	f.git("commit", "-q", "-m", "encryption on")

	if strings.Contains(on, "kept") {
		t.Errorf("ledger encrypt on = %q, want no key kept locked for, as Sam's request gives none", on)
	}
	if got := lines(f.git("ls-files", ".ledger/access")); !slices.Equal(got, lines(".ledger/access/"+lee+"\n.ledger/access/"+id+".request\n")) {
		t.Errorf("git tracks %q under .ledger/access once encryption is on again, want Lee's access file, and Sam's request %s.request as it was", got, id)
	}
	if got := f.read(".ledger/access/" + id + ".request"); got != request {
		t.Errorf("Sam's request once encryption is on again reads %q, want it as Sam wrote it, %q", got, request)
	}
	sam.gitAt(clone, "pull", "-q", "--no-rebase", "--no-edit", "origin", "main")
	if log := read(t, filepath.Join(clone, logFile)); !allStored(log) {
		t.Errorf("Sam's log once encryption is on again reads %q, want it sealed: Sam's key opens nothing until granted", log)
	}
}

func TestAccessGivenByKeyBeforeJoiningIsRefusedAndJoiningThenAsks(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	pat, _ := samsMachine(t, f)
	made := strings.Split(pat.mustLedger("key", "new", "pat"), "\n")

	code, stdout, stderr := f.ledger("", "access", "add", "Pat", made[2])

	want := "ledger: Pat isn't one of the people, and access is given only to one of them\n" +
		"fix: Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("ledger access add Pat KEY before Pat joins = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	id := joinAs(t, pat, "Pat")
	if out := pat.mustLedger("agent"); !strings.Contains(out, "your request, .ledger/access/"+id+".request, waits on someone with access") {
		t.Errorf("Pat's summary once joined:\n%s\nwant Pat's request waiting", out)
	}
}

func TestOnePersonRenamedTwoWaysOnTwoBranchesIsRefusedUntilMended(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	other, clone := samsMachine(t, f)
	rename(t, clone, "Lee", "Lew")
	other.gitAt(clone, "add", "-A")
	pushJoin(other, clone)
	rename(t, f.root, "Lee", "Leo")
	f.commit("Lee is Leo")

	_, _, _ = f.gitMayAt(f.root, "pull", "-q", "--no-rebase", "--no-edit", "origin", "main")

	want := lee + " is listed twice, as Leo and Lew: keep the line with the name they go by now"
	code, stdout, stderr := f.ledger("", "check")
	if code == 0 || !strings.Contains(stdout+stderr, want) {
		t.Fatalf("ledger check once merged = %d, stdout %q, stderr %q; want it refused, saying %q", code, stdout, stderr, want)
	}
	people := f.read(peopleFile)
	mended := regexp.MustCompile(`(?m)^  \{ id = "`+lee+`", name = "Lew" \},\n`).ReplaceAllString(people, "")
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), mended)
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Errorf("git commit of the people file mended = %v, %q; want it through", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 {
		t.Errorf("ledger check once mended = %d, stdout %q, stderr %q; want it to pass", code, stdout, stderr)
	}
}

func TestRenamesAndJoinsOnTwoBranchesMergeThePeopleFileEachIDOnce(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		theirs func(t *testing.T, m *machine, clone string) // what the other branch does, Sam one of the people already where sam is
		sam    bool
		want   []string // the names the people file lists once merged
	}{
		{
			name: "a rename beside a join",
			theirs: func(t *testing.T, m *machine, _ string) {
				t.Helper()
				joinAs(t, m, "Kim")
			},
			want: []string{"Leo", "Kim"},
		},
		{
			name: "two neighbours renamed",
			theirs: func(t *testing.T, _ *machine, clone string) {
				t.Helper()
				rename(t, clone, "Sam", "Sammy")
			},
			sam:  true,
			want: []string{"Leo", "Sammy"},
		},
		{
			name: "a rename beside a rename and a join",
			theirs: func(t *testing.T, m *machine, clone string) {
				t.Helper()
				rename(t, clone, "Sam", "Sammy")
				joinAs(t, m, "Kim")
			},
			sam:  true,
			want: []string{"Leo", "Sammy", "Kim"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFlow(t)
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			f.git("push", "-q", "origin", "main")
			other, clone := samsMachine(t, f)
			if tt.sam {
				join(t, other)
				pushJoin(other, clone)
				f.git("pull", "-q", "--no-rebase", "--no-edit", "origin", "main")
				other.unseat()
			}
			tt.theirs(t, other, clone)
			other.gitAt(clone, "add", "-A")
			pushJoin(other, clone)
			rename(t, f.root, "Lee", "Leo")
			f.commit("Lee is Leo")

			if _, stderr, err := f.gitMayAt(f.root, "pull", "-q", "--no-rebase", "--no-edit", "origin", "main"); err != nil {
				t.Fatalf("git pull of the other branch = %v, %q; want no conflict", err, stderr)
			}

			people := f.read(peopleFile)
			names := regexp.MustCompile(`name = "(\w+)"`).FindAllStringSubmatch(people, -1)
			var got []string
			for _, n := range names {
				got = append(got, n[1])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s once merged lists %q, want %q, each once:\n%s", peopleFile, got, tt.want, people)
			}
			if code, stdout, stderr := f.ledger("", "check"); code != 0 {
				t.Errorf("ledger check once merged = %d, stdout %q, stderr %q; want it to pass", code, stdout, stderr)
			}
		})
	}
}

// rename renames from to name in the people file of clone, as a person
// does by hand.
func rename(t *testing.T, clone, from, name string) {
	t.Helper()
	path := filepath.Join(clone, filepath.FromSlash(peopleFile))
	write(t, path, strings.Replace(read(t, path), `name = "`+from+`"`, `name = "`+name+`"`, 1))
}

// TestAccessByKeyAndARequestOnTwoBranchesLeaveTheRequestPassedOver: Lee
// gives Sam's key access on main while Sam, on a branch, asks for it.
// Rebased together they leave Sam's access file and request side by side:
// the request asks for nothing, and blocks nothing.
func TestAccessByKeyAndARequestOnTwoBranchesLeaveTheRequestPassedOver(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	sam, clone := samsMachine(t, f)
	id := join(t, sam)
	pushJoin(sam, clone)
	f.git("pull", "-q", "--ff-only", "origin", "main")
	f.mustLedger("key", "new", "lee")
	f.mustLedger("encrypt", "on")
	f.commit("encrypted")
	f.git("push", "-q", "origin", "main")
	sam.gitAt(clone, "pull", "-q", "--ff-only")
	sam.mustLedger("join", "--name", "Sam")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam asks")
	_, samsKey, _ := strings.Cut(strings.TrimSuffix(sam.mustLedger("key", "list"), "\n"), " ")
	f.mustLedger("access", "add", "Sam", samsKey)
	f.commit("Sam given access")
	f.git("push", "-q", "origin", "main")
	sam.gitAt(clone, "pull", "-q", "--rebase", "origin", "main")
	if out, stderr, err := sam.gitMayAt(clone, "push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push of Sam's request rebased beside Sam's access file = %v, %q, %q; want the pre-push check to pass", err, out, stderr)
	}
	f.git("pull", "-q", "--ff-only", "origin", "main")

	code, listed, stderr := f.ledger("", "access", "list")
	_, summary, _ := f.ledger("", "agent")
	checked, report, _ := f.ledger("", "check")

	if lines := strings.Split(strings.TrimSuffix(listed, "\n"), "\n"); code != 0 || len(lines) != 2 || strings.Contains(listed, "request") {
		t.Errorf("ledger access list = %d, stdout %q, stderr %q; want Lee's access file and Sam's, the request passed over", code, listed, stderr)
	}
	if strings.Contains(summaryOf(summary), "waiting for access") {
		t.Errorf("Lee's summary:\n%s\nwant no one waiting: Sam has access", summary)
	}
	want := "report: .ledger/access/" + id + ".request: asks for access for Sam, who has it in .ledger/access/" + id +
		", so it asks for nothing, and is passed over; take the request out with git rm .ledger/access/" + id + ".request\n"
	if checked != 0 || !strings.Contains(report, want) {
		t.Errorf("ledger check = %d, stdout %q; want 0, reporting %q", checked, report, want)
	}
	f.mustLedger("access", "rotate")
	f.commit("rotated")
	f.git("push", "-q", "origin", "main")
	sam.gitAt(clone, "pull", "-q", "--ff-only")
	if code, _, stderr := sam.ledger("", "list"); code != 0 || strings.Contains(stderr, "locked") {
		t.Errorf("ledger list on Sam's machine after the rotation = %d, stderr %q; want the record open", code, stderr)
	}
}

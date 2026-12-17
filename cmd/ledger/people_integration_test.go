//go:build integration

package main

import (
	"path/filepath"
	"regexp"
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

	if code, _, stderr := sam.ledger(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"t","text":"x"}`, "add"); code != 1 || !strings.HasSuffix(stderr, "ledger join --name NAME\n") {
		t.Fatalf("ledger add on Sam's machine before joining = %d, stderr %q; want 1, naming ledger join", code, stderr)
	}
	_, onboarding, _ := sam.ledger("", "agent")
	if want := "# Where the record stands\nonboard first: this machine's person isn't one of the project's people, as git's config names no ledger.person; ask their name, offering Lee, or someone new"; !strings.HasPrefix(onboarding, want) {
		t.Fatalf("ledger agent on Sam's machine before joining:\n%s\nwant it opening %q", onboarding, want)
	}
	id := join(t, sam)
	if got := strings.TrimSpace(sam.gitAt(clone, "config", "--global", "--get", "ledger.person")); got != id {
		t.Errorf("Sam's global ledger.person = %q, want %s", got, id)
	}
	call := sam.add(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"Sam's call","text":"x"}`)
	question := sam.add(`{"type":"question","by":"Sam","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","text":"Which key?"}`)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	leeCall := lee.add(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"Lee's call","text":"x"}`)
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

func TestJoiningAnEncryptedRecordAsksForAccessWhichTheSummaryNamesAndTheGrantOpens(t *testing.T) {
	t.Parallel()
	lee := encryptedAndPushed(t)
	sam, clone := samsMachine(t, lee)

	id := join(t, sam)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")
	if request := read(t, filepath.Join(clone, ".ledger", "access", id)); !strings.HasPrefix(request, "recipient: age1pq1") || strings.Count(request, "\n") != 1 {
		t.Fatalf(".ledger/access/%s reads %q, want only Sam's public key", id, request)
	}

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	_, summary, _ := lee.ledger("", "agent")
	if want := "\nSam is waiting for access: ledger access add Sam\n"; !strings.Contains(summary, want) {
		t.Fatalf("Lee's summary after the pull:\n%s\nwant it to hold %q", summary, want)
	}
	if granted := lee.mustLedger("access", "add", "Sam"); !strings.HasPrefix(granted, "locked the ring for Sam, in .ledger/access/"+id+", and staged it\n") {
		t.Errorf("ledger access add Sam = %q, want Sam's request locked", granted)
	}
	lee.commit("Sam given access")
	lee.git("push", "-q", "origin", "main")
	_, after, _ := lee.ledger("", "agent")
	if strings.Contains(after, "waiting for access") {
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
		})
	}
}

func TestJoiningAsSomeoneWhoseKeyIsElsewhereIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	laptop, clone := samsMachine(t, f)

	code, stdout, stderr := laptop.ledger("", "join", "--name", "Lee")

	want := "\nledger: Lee has access already: .ledger/access/" + lee + " locks the ring for a key on another machine, and no key here opens it\n" +
		"fix: bring that key to this machine, into your keys folder, as each person keeps one key and one access file; ledger key list on the other machine names it\n"
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, want) {
		t.Errorf("ledger join --name Lee on a second machine = %d, stdout %q, stderr %q; want 1, nothing, and stderr ending %q", code, stdout, stderr, want)
	}
	if status := laptop.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
	if out, _, err := laptop.gitMayAt(clone, "config", "--get", "ledger.person"); err == nil {
		t.Errorf("ledger.person after the refusal = %q, want none set", out)
	}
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

	want := "\nledger: Kim has asked for access already, from another machine: .ledger/access/" + id + " holds the public key of a key there, and no key here is it\n" +
		"fix: bring that key to this machine, into your keys folder, as each person keeps one key and one access file; ledger key list on the other machine names it\n"
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, want) {
		t.Errorf("ledger join --name Kim on a second machine = %d, stdout %q, stderr %q; want 1, nothing, and stderr ending %q", code, stdout, stderr, want)
	}
	if status := second.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

func TestTurningEncryptionOffThenOnGrantsNoRequest(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	sam, clone := samsMachine(t, f)
	id := join(t, sam)
	pushJoin(sam, clone)
	f.git("pull", "-q", "--ff-only", "origin", "main")

	off := f.turnEncryptionOff()
	f.commit("encryption off")
	f.mustLedger("encrypt", "on")
	f.commit("encryption on")

	if want := "took out each request for access not granted, as turning encryption on again locks the record only for those with access: Sam\n"; !strings.Contains(off, want) {
		t.Errorf("ledger encrypt off = %q, want it to hold %q", off, want)
	}
	if got := f.git("ls-files", ".ledger/access"); got != ".ledger/access/"+lee+"\n" {
		t.Errorf("git tracks %q under .ledger/access once encryption is on again, want Lee's file alone, and no access for Sam's request %s", got, id)
	}
}

func TestAccessGivenByKeyBeforeJoiningIsNamedByTheirIDOnceTheyJoin(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	pat, clone := samsMachine(t, f)
	made := strings.Split(pat.mustLedger("key", "new", "pat"), "\n")
	f.mustLedger("access", "add", "Pat", made[2])
	f.commit("Pat given access")
	f.git("push", "-q", "origin", "main")
	pat.gitAt(clone, "pull", "-q", "--ff-only")

	stdout := pat.mustLedger("join", "--name", "Pat")
	found := regexp.MustCompile(`, as (p\w{5}), and staged it\n`).FindStringSubmatch(stdout)
	if found == nil {
		t.Fatalf("ledger join --name Pat = %q, want Pat added with a new id", stdout)
	}
	id := found[1]

	if want := "renamed .ledger/access/Pat to .ledger/access/" + id + ", as a person's access file is named by their id, and staged it\n"; !strings.Contains(stdout, want) || strings.Contains(stdout, "asked for access") {
		t.Errorf("ledger join --name Pat = %q, want it to hold %q, and to ask for nothing", stdout, want)
	}
	if staged := pat.gitAt(clone, "diff", "--cached", "--name-status", "-M"); !strings.Contains(staged, "R100\t.ledger/access/Pat\t.ledger/access/"+id+"\n") {
		t.Errorf("staged after joining = %q, want access/Pat renamed to access/%s", staged, id)
	}
	pushJoin(pat, clone)
	f.git("pull", "-q", "--ff-only", "origin", "main")
	if out := f.mustLedger("access", "remove", "Pat"); !strings.HasPrefix(out, "removed .ledger/access/"+id+"\n") {
		t.Errorf("ledger access remove Pat = %q, want Pat's file, named by their id, removed", out)
	}
}

func TestAPeopleFileUnionMergedToListOnePersonTwiceIsRefusedUntilMended(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		theirs func(t *testing.T, m *machine, clone string)
		want   string
	}{
		{
			name: "a rename against a join",
			theirs: func(t *testing.T, m *machine, _ string) {
				t.Helper()
				joinAs(t, m, "Sam")
			},
			want: lee + " is listed twice, as Leo and Lee: keep one line",
		},
		{
			name: "one person renamed two ways",
			theirs: func(t *testing.T, m *machine, clone string) {
				t.Helper()
				rename(t, m, clone, "Lew")
			},
			want: lee + " is listed twice, as Leo and Lew: keep one line",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFlow(t)
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			f.git("push", "-q", "origin", "main")
			other, clone := samsMachine(t, f)
			tt.theirs(t, other, clone)
			other.gitAt(clone, "add", "-A")
			pushJoin(other, clone)
			rename(t, f.machine, f.root, "Leo")
			f.commit("Lee is Leo")

			_, _, _ = f.gitMayAt(f.root, "pull", "-q", "--no-rebase", "--no-edit", "origin", "main")

			code, stdout, stderr := f.ledger("", "check")
			if code == 0 || !strings.Contains(stdout+stderr, tt.want) {
				t.Fatalf("ledger check once merged = %d, stdout %q, stderr %q; want it refused, saying %q", code, stdout, stderr, tt.want)
			}
			people := f.read(peopleFile)
			mended := regexp.MustCompile(`(?m)^  \{ id = "`+lee+`", name = "(Lee|Lew)" \},\n`).ReplaceAllString(people, "")
			write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), mended)
			f.git("add", "-A")
			if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
				t.Errorf("git commit of the people file mended = %v, %q; want it through", err, out)
			}
			if code, stdout, stderr := f.ledger("", "check"); code != 0 {
				t.Errorf("ledger check once mended = %d, stdout %q, stderr %q; want it to pass", code, stdout, stderr)
			}
		})
	}
}

// rename renames Lee to name in the people file of clone, on m, as a
// person does by hand.
func rename(t *testing.T, m *machine, clone, name string) {
	t.Helper()
	path := filepath.Join(clone, filepath.FromSlash(peopleFile))
	write(t, path, strings.Replace(read(t, path), `name = "Lee"`, `name = "`+name+`"`, 1))
}

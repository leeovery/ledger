//go:build integration

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The session files of the format 6 record encryptedFormat6 makes, before
// and after the migration, and the log it holds.
const (
	flat30Nov    = ".ledger/sessions/2026-11-30.md"
	flat1Dec     = ".ledger/sessions/2026-12-01.md"
	text30Nov    = "# 30 Nov 2026\n\n## Billing\n\nWe talked billing.\n"
	text1Dec     = "# 1 Dec 2026\n\n## Refunds\n\nRefunds pro-rate.\n"
	format6Lines = `{"type":"decision","id":"D1","date":"2026-11-30","by":"Lee","said":"sessions/2026-11-30.md#billing","area":"billing","title":"Bill monthly","text":"x"}` + "\n" +
		`{"type":"decision","id":"D2","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#refunds","area":"billing","title":"Refunds pro-rate","text":"x",` +
		`"evidence":["sessions/2026-11-30.md"],"cites":["sessions/2026-11-30.md#billing"]}` + "\n" +
		`{"type":"question","id":"Q1","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#refunds","area":"billing","text":"Monthly or yearly?"}` + "\n" +
		claudeAnswers6
	// claudeAnswers6 is Claude's answer to Lee's Q1, at format 6, which
	// format 7 refuses of a new entry.
	claudeAnswers6 = `{"type":"answer","date":"2026-12-02","by":"Claude","said":"sessions/2026-12-01.md#refunds","id":"Q1","dropped":"moot"}` + "\n"
)

// encryptedFormat6 is a flow whose record is format 6, kept encrypted with
// lee's key, as atFormat6 makes it.
func encryptedFormat6(t *testing.T) *flow {
	t.Helper()
	f := encryptedAndPushed(t)
	f.git("mv", ".ledger/access/"+lee, ".ledger/access/lee")
	return atFormat6(t, f)
}

// plainFormat6 is a flow whose record is format 6, kept plain, as atFormat6
// makes it.
func plainFormat6(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	f.commit("set up")
	f.git("push", "-q", "origin", "main")
	return atFormat6(t, f)
}

// atFormat6 is f, its record taken back by hand to format 6's shape, as no
// command writes an older format: its owner Lee, with session files of 30
// Nov and 1 Dec, all committed and pushed past the hooks, which refuse a
// commit at an older format, as a Ledger before format 7 committed it. The
// commit is made the history's first, as a format only ever moves on.
func atFormat6(t *testing.T, f *flow) *flow {
	t.Helper()
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 10\n", "format = 6\nowner = \"Lee\"\n", 1))
	var attrs strings.Builder
	for line := range strings.Lines(f.read(".ledger/.gitattributes")) {
		if !strings.HasPrefix(line, "people.toml ") {
			attrs.WriteString(line)
		}
	}
	write(t, filepath.Join(f.root, ".ledger", ".gitattributes"), attrs.String())
	f.git("rm", "-qf", peopleFile)
	f.git("rm", "-qf", sessionFile)
	write(t, filepath.Join(f.root, filepath.FromSlash(flat30Nov)), text30Nov)
	write(t, filepath.Join(f.root, filepath.FromSlash(flat1Dec)), text1Dec)
	write(t, filepath.Join(f.root, logFile), format6Lines)
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "format 6")
	f.git("reset", "-q", "--soft", strings.TrimSpace(f.git("commit-tree", "HEAD^{tree}", "-m", "format 6")))
	f.git("push", "-q", "--no-verify", "--force", "origin", "main")
	return f
}

func TestAnEncryptedFormat6RecordMigratesThroughTheFilterAndReadsOnAnotherMachine(t *testing.T) {
	t.Parallel()
	f := encryptedFormat6(t)
	moved30Nov, moved1Dec := ".ledger/sessions/2026/11/30-p938es.md", ".ledger/sessions/2026/12/01-p938es.md"

	code, stdout, stderr := f.ledger("", "migrate")

	if want := "migrated the record from format 6 to format 10\n"; code != 0 || !strings.Contains(stdout, want) || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, holding %q, and nothing", code, stdout, stderr, want)
	}
	f.git("commit", "-q", "-m", "migrate to format 7")
	f.git("push", "-q", "origin", "main")
	for _, p := range []string{logFile, moved30Nov, moved1Dec} {
		if blob := f.git("cat-file", "blob", "HEAD:"+p); !allStored(blob) {
			t.Errorf("git stores %s as %q once migrated, want every line sealed", p, blob)
		}
	}
	if blob, people := f.git("cat-file", "blob", "HEAD:"+peopleFile), f.read(peopleFile); blob != people || !strings.Contains(blob, `name = "Lee"`) {
		t.Errorf("git stores %s as %q once migrated, want it plain, as on disk: %q", peopleFile, blob, people)
	}
	log := f.read(logFile)
	for _, want := range []string{
		`"said":{"day":"2026-11-30","person":"p938es","heading":"billing"}`,
		`"evidence":["sessions/2026/11/30-p938es.md"]`,
		`"cites":[{"day":"2026-11-30","person":"p938es","heading":"billing"}]`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log on Lee's machine reads\n%s\nwant it plain on disk, holding %s", log, want)
		}
	}

	other := leesOtherMachine(t, f)
	clone := filepath.Join(t.TempDir(), "other")
	other.gitAt(other.dir, "clone", "-q", "-b", "main", f.remote, clone)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		other.gitAt(clone, "config", kv[0], kv[1])
	}
	other.setEntries(clone, other.ledgerAt)
	other.cd(clone)

	for f, want := range map[string]string{moved30Nov: text30Nov, moved1Dec: text1Dec, logFile: log} {
		if got := read(t, filepath.Join(clone, filepath.FromSlash(f))); got != want {
			t.Errorf("%s on the other machine reads %q, want it plain, %q", f, got, want)
		}
	}
	if code, stdout, stderr := other.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check on the other machine = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	if _, shown, _ := other.ledger("", "show", "D2"); !strings.Contains(shown, "\nsaid: "+moved1Dec+"#refunds\n") {
		t.Errorf("ledger show D2 on the other machine:\n%s\nwant it said in %s#refunds", shown, moved1Dec)
	}
}

func TestTheMigrationLeavesWhatGitIgnoresUnderSessionsAlone(t *testing.T) {
	t.Parallel()
	f := encryptedFormat6(t)
	ignoredNotes, ignoredDay := ".ledger/sessions/scratch.md", ".ledger/sessions/2026-12-02.md"
	write(t, filepath.Join(f.root, ".git", "info", "exclude"), "/"+ignoredNotes+"\n/"+ignoredDay+"\n")
	write(t, filepath.Join(f.root, filepath.FromSlash(ignoredNotes)), "# Scratch\n")
	write(t, filepath.Join(f.root, filepath.FromSlash(ignoredDay)), "# 2 Dec 2026\n")

	code, stdout, stderr := f.ledger("", "migrate")

	// The first line says what the migration did; a report line below it
	// says git ignores a file in .ledger/, as ledger check does.
	did, _, _ := strings.Cut(stdout, "\n")
	if code != 0 || stderr != "" || !strings.Contains(did, "moved 2 session files") || strings.Contains(did, "left each file") {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, saying it moved the 2 session files git tracks, and left none it ignores", code, stdout, stderr)
	}
	for _, p := range []string{ignoredNotes, ignoredDay} {
		if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(p))); err != nil {
			t.Errorf("%s, which git ignores, once migrated: %v; want it where it was", p, err)
		}
	}
	if staged := f.git("diff", "--cached", "--name-only"); strings.Contains(staged, "scratch") || strings.Contains(staged, "02-") {
		t.Errorf("git stages\n%s\nwant nothing git ignores", staged)
	}
}

// leesOtherMachine is a second machine of Lee's, set up as f's is: its
// global git config, Ledger's filter and Lee's person in it, and Lee's keys
// copied across.
func leesOtherMachine(t *testing.T, f *flow) *machine {
	t.Helper()
	other := newMachine(t)
	config, err := os.ReadFile(f.getenv("GIT_CONFIG_GLOBAL"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, other.getenv("GIT_CONFIG_GLOBAL"), string(config))
	if err := os.CopyFS(filepath.Join(other.getenv("XDG_CONFIG_HOME"), "ledger"), os.DirFS(filepath.Join(f.getenv("XDG_CONFIG_HOME"), "ledger"))); err != nil {
		t.Fatal(err)
	}
	return other
}

func TestAFormat6RecordMigratesThenCommitsAndPushesThroughTheHooks(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		format func(t *testing.T) *flow
	}{
		{"kept plain", plainFormat6},
		{"kept encrypted", encryptedFormat6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := tt.format(t)
			f.mustLedger("migrate")

			if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 7"); err != nil || out != "" {
				t.Fatalf("git commit of the migration = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
			}
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
				t.Fatalf("git push of the migration = %v, %q; want the pre-push check to pass, saying nothing", err, out)
			}
			if code, stdout, stderr := f.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger check once migrated = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
			}
		})
	}
}

func TestABranchMadeBeforeMigratingMigratesItselfAndMergesAsOne(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		more func(f *flow) // what the branch adds before it commits its migration
	}{
		{"its migration committed alone", func(*flow) {}},
		{"its migration committed with a new entry", func(f *flow) {
			// The machine takes Lee's id from the migration, as joining
			// would, so ledger add takes the entry.
			f.git("config", "ledger.person", "p938es")
			f.decide("Refunds by card", "refunds", "")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := plainFormat6(t)
			f.git("checkout", "-q", "-b", "feature")
			f.append(logFile, `{"type":"question","id":"Q2","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#refunds","area":"billing","text":"Refunds by card?"}`+"\n"+
				`{"type":"answer","date":"2026-12-02","by":"Claude","said":"sessions/2026-12-01.md#refunds","id":"Q2","dropped":"moot"}`+"\n")
			f.git("commit", "-qam", "Q2, answered by Claude, at format 6", "--no-verify")
			f.git("checkout", "-q", "main")
			f.mustLedger("migrate")
			f.commit("migrate to format 7")
			f.git("push", "-q", "origin", "main")
			f.git("checkout", "-q", "feature")

			f.mustLedger("migrate")
			tt.more(f)
			f.commit("migrate to format 7")
			if out, err := f.gitMay("push", "-q", "origin", "feature"); err != nil {
				t.Fatalf("git push of the branch that migrated itself = %v, %q; want the pre-push check to pass", err, out)
			}
			f.git("checkout", "-q", "main")
			if out, err := f.gitMay("merge", "-q", "--no-edit", "--no-ff", "feature"); err != nil {
				t.Fatalf("git merge of the branch that migrated itself = %v, %q; want it merged with no conflict, the pre-merge-commit check passing", err, out)
			}
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
				t.Fatalf("git push of the merge = %v, %q; want the pre-push check to pass", err, out)
			}

			log, branchs := f.read(logFile), f.git("show", "feature:"+logFile)
			if log != branchs || !strings.Contains(log, `"by":"Claude","with":"p938es"`) || !strings.Contains(log, `{"type":"answer","id":"Q2","date":"2026-12-02","by":"Claude","with":"p938es"`) {
				t.Errorf("the log merged reads\n%s\nwant the branch's, holding main's lines, its Q2 and Claude's old answer to it, each once:\n%s", log, branchs)
			}
			if moved := f.git("ls-files", ".ledger/sessions"); moved != ".ledger/sessions/2026/11/30-p938es.md\n.ledger/sessions/2026/12/01-p938es.md\n" {
				t.Errorf("the session files merged are\n%s\nwant each moved once, under Lee's id", moved)
			}
		})
	}
}

// olderHook is what a git hook says of the record at format 6, to this
// Ledger.
const olderHook = "the record is format 6, older than this Ledger, which writes format 10, so the commit is refused: run ledger migrate now, do the steps it prints, and commit"

func TestTheHooksRefuseACommitOfCodeAloneWhileTheRecordIsOlder(t *testing.T) {
	t.Parallel()
	f := plainFormat6(t)
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.git("add", "main.go")

	out, err := f.gitMay("commit", "-q", "-m", "code")

	if err == nil || out != ".ledger.toml: "+olderHook+"\n" {
		t.Fatalf("git commit of code alone on a format 6 record = %v, %q; want the pre-commit check to refuse it, saying only to migrate", err, out)
	}
	f.mustLedger("migrate")
	if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 7, and code"); err != nil || out != "" {
		t.Errorf("git commit of code once migrated = %v, %q; want it to pass, saying nothing", err, out)
	}
}

// migrationWaits is how a record at an older format moves on, on a machine
// where it is locked, which can't migrate it.
const migrationWaits = "its migration waits on someone with access: once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access"

func TestOnAMachineWhereAnOlderRecordIsLockedItsMigrationWaitsOnSomeoneWithAccess(t *testing.T) {
	t.Parallel()
	f := encryptedFormat6(t)
	sam, clone := samsMachine(t, f)
	sam.mustLedger("key", "new", "sam")

	summary, _, _ := strings.Cut(sam.mustLedger("agent"), "# How to keep the record")
	if !strings.HasSuffix(summary, "\nfix: "+migrationWaits+"\n\n") || strings.Count(summary, "fix:") != 1 || strings.Contains(summary, "onboard") {
		t.Errorf("ledger agent on Sam's machine, the format 6 record locked there:\n%s\nwant its migration to wait on someone with access, and nothing else to run", summary)
	}
	olderHere := "ledger: .ledger.toml: the record is format 6, older than this Ledger, which writes format 10, and locked on this machine, which can't migrate it\n"
	for _, args := range [][]string{{"migrate"}, {"join", "--name", "Sam"}, {"access", "list"}} {
		code, stdout, stderr := sam.ledger("", args...)
		if code != 1 || stdout != "" || !strings.HasSuffix(stderr, "\nfix: "+migrationWaits+"\n") || strings.Count(stderr, "fix:") != 1 {
			t.Errorf("ledger %q on Sam's machine = %d, stdout %q, stderr %q; want 1, refused once, its fix that the migration waits", args, code, stdout, stderr)
		}
		if args[0] != "migrate" && !strings.HasPrefix(stderr, olderHere) {
			t.Errorf("ledger %q on Sam's machine said %q, want it to open %q", args, stderr, olderHere)
		}
	}
	sam.waitsOnTheMigration(clone, summary)
	write(t, filepath.Join(clone, "main.go"), "package main\n")
	sam.gitAt(clone, "add", "main.go")
	out, stderr, err := sam.gitMayAt(clone, "commit", "-q", "-m", "code")
	said := "ledger: the record is format 6, older than this Ledger, which writes format 10, and locked on this machine, so " + migrationWaits + "\n" +
		"ledger: " + checkedLocked
	if err != nil || out != "" || !strings.HasPrefix(stderr, said) {
		t.Errorf("git commit of code on Sam's machine = %v, %q, %q; want it to pass, saying the migration waits, then that the record is locked", err, out, stderr)
	}
	sam.gitAt(clone, "reset", "-q", "--hard", "HEAD~1")

	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("push", "-q", "origin", "main")
	sam.gitAt(clone, "pull", "-q", "--ff-only")

	if _, _, stderr := sam.ledger("", "check", "--commit", "HEAD~1"); strings.Contains(stderr, "format") || !strings.Contains(stderr, checkedLocked) {
		t.Errorf("ledger check --commit of the format 6 commit, on Sam's machine once the record is migrated, said %q; want only that the record is locked here", stderr)
	}
	if code, stdout, stderr := sam.ledger("", "join", "--name", "Sam"); code != 0 || !strings.Contains(stdout, ".request") {
		t.Errorf("ledger join --name Sam once the record is migrated = %d, stdout %q, stderr %q; want it to ask for access", code, stdout, stderr)
	}
}

// waitsOnTheMigration checks that each way m, a machine with no person,
// where the format 6 record in clone is locked, might join it or name
// someone, as summary, its summary, and each command says, waits on the
// migration, which waits on someone with access.
func (m *machine) waitsOnTheMigration(clone, summary string) {
	m.t.Helper()
	const joinWaits = "ledger join waits on the record's migration, which waits on someone with access"
	peopleWait := "\nfix: the people and the contacts come with the record's migration, which waits on someone with access: " +
		"once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access\n"
	if want := "\ntoday's session file: none until this machine's person joins, and " + joinWaits + "\n"; !strings.Contains(summary, want) {
		m.t.Errorf("ledger agent on Sam's machine:\n%s\nwant it to hold %q", summary, want)
	}
	if _, stdout, _ := m.ledger("", "overview"); !strings.Contains(stdout, "\nwaiting on: no one, as this machine's person isn't one of the people; "+joinWaits+"\n") {
		m.t.Errorf("ledger overview on Sam's machine = %q, want joining to wait on the migration", stdout)
	}
	if _, _, stderr := m.ledger("", "list", "--ask", "Pat"); !strings.HasSuffix(stderr, peopleWait) {
		m.t.Errorf("ledger list --ask Pat on Sam's machine said %q, want it to end %q", stderr, peopleWait)
	}
	edit := `{"cwd":"` + clone + `","tool_name":"Edit","tool_input":{"file_path":".ledger/record.jsonl"}}`
	if code, _, stderr := m.ledger(edit, "hook", "guard"); code != 2 || !strings.HasSuffix(stderr, "\nfix: "+migrationWaits+"\n") {
		m.t.Errorf("ledger hook guard of an edit of the log on Sam's machine = %d, %q; want 2, its fix that the migration waits", code, stderr)
	}
	write(m.t, filepath.Join(clone, filepath.FromSlash(flat1Dec)), text1Dec+"More talk.\n")
	wantFix := editRefusedFix(flat1Dec, migrationWaits)
	if _, stderr, err := m.gitMayAt(clone, "add", flat1Dec); err == nil || !strings.Contains(stderr, wantFix) {
		m.t.Errorf("git add of a session file on Sam's machine = %v, %q; want the filter to refuse it, with %q", err, stderr, wantFix)
	}
	m.gitAt(clone, "checkout", "--", flat1Dec)
}

// branchAtFormat6 is a plain flow whose main is migrated, committed and
// pushed, beside the branch old, made before main migrated, at format 6.
func branchAtFormat6(t *testing.T) *flow {
	t.Helper()
	f := plainFormat6(t)
	f.git("branch", "old")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("push", "-q", "origin", "main")
	return f
}

// lineWith is the line of text holding each of parts.
func lineWith(t *testing.T, text string, parts ...string) string {
	t.Helper()
	for line := range strings.Lines(text) {
		if !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(line, p) }) {
			return line
		}
	}
	t.Fatalf("no line of\n%s\nholds %q", text, parts)
	return ""
}

func TestABareFormatBumpLetsNoLineFromBeforeTheFormatPass(t *testing.T) {
	t.Parallel()
	f := branchAtFormat6(t)
	// Q2 and Claude's answer to it, each as the format 6 log holds Q1 and
	// Claude's answer to that, and as the migration rewrites them.
	asQ2 := func(line string) string { return strings.ReplaceAll(line, `"id":"Q1"`, `"id":"Q2"`) }
	migrated := f.read(logFile)
	q2, answer := asQ2(lineWith(t, migrated, `"id":"Q1"`, `"type":"question"`)), asQ2(lineWith(t, migrated, `"id":"Q1"`, `"type":"answer"`))
	f.git("checkout", "-q", "old")
	f.append(logFile, asQ2(lineWith(t, format6Lines, `"id":"Q1"`, `"type":"question"`))+asQ2(claudeAnswers6))
	f.git("commit", "-qam", "Q2, answered by Claude, at format 6", "--no-verify")
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 6\n", "format = 10\n", 1))
	f.git("commit", "-qam", "the format alone", "--no-verify")
	f.git("checkout", "-q", "main")
	f.append(logFile, q2+answer)
	f.git("add", logFile)

	out, err := f.gitMay("commit", "-q", "-m", "Claude answers Q2")

	refused := "an answer by Claude to Q2, which is for Lee"
	if err == nil || !strings.Contains(out, refused) {
		t.Fatalf("git commit of Claude answering Lee's Q2, which a branch holds behind the format moved on alone = %v, %q; want the pre-commit check to refuse it, %q", err, out, refused)
	}
	f.git("commit", "-q", "--no-verify", "-m", "Claude answers Q2")
	if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, refused) {
		t.Errorf("git push of Claude answering Lee's Q2 = %v, %q; want the pre-push check to refuse it, %q", err, out, refused)
	}
}

func TestAPushOfABranchAtAnOlderFormatIsRefusedUntilItMigrates(t *testing.T) {
	t.Parallel()
	f := branchAtFormat6(t)
	f.git("checkout", "-q", "old")
	f.append(flat1Dec, "More talk.\n")
	f.git("commit", "-qam", "more talk, at format 6", "--no-verify")
	old := f.commitID("HEAD")

	out, err := f.gitMay("push", "-q", "origin", "old")

	want := ".ledger.toml: the branch old is at format 6, older than this Ledger, which writes format 10: check it out, run ledger migrate and commit, then push it; " +
		"or, where origin may hold it since you last fetched, run git fetch origin first\n" +
		"pre-push: pushing refs/heads/old (" + old + ") to refs/heads/old fails ledger check\n"
	if err == nil || !strings.HasPrefix(out, want) {
		t.Fatalf("git push of a branch at format 6 = %v, %q; want the pre-push check to refuse it, saying only to migrate it: %q", err, out, want)
	}
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	if out, err := f.gitMay("push", "-q", "origin", "old"); err != nil || out != "" {
		t.Errorf("git push of the branch once it migrated itself = %v, %q; want the pre-push check to pass, reading the commits behind it through the migrations", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check", "--commit", old); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit of the format 6 commit = %d, stdout %q, stderr %q; want it read through the migrations, passing, saying nothing", code, stdout, stderr)
	}
}

// q2At6 is a question of Lee's, as a log at format 6 holds it.
const q2At6 = `{"type":"question","id":"Q2","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#refunds","area":"billing","text":"Refunds by card?"}` + "\n"

// neverMigrated is a plain flow whose main migrated, beside the branch old,
// made before it, holding Q2 at format 6, which never migrated, and aaa, a
// stale copy of old, named to come before it.
func neverMigrated(t *testing.T) *flow {
	t.Helper()
	f := plainFormat6(t)
	f.git("checkout", "-q", "-b", "old")
	f.append(logFile, q2At6)
	f.git("commit", "-qam", "Q2, at format 6", "--no-verify")
	f.git("branch", "aaa")
	f.git("checkout", "-q", "main")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	return f
}

// What the one refusal of lines from before format 7 says of where they
// came from, and how to undo them, as git tells it, setting work aside and
// never discarding it.
const (
	mergedFromOld = "which came in from old, a branch that hadn't migrated: undo the merge with git merge --abort; then run ledger migrate on old and commit, and merge it again"
	mergedFromAny = "which came in from a branch that hadn't migrated: undo the merge with git merge --abort; then run ledger migrate on the branch they came from and commit"
	onlyHere      = "from the branch or stash they came from, which hadn't migrated, by a squash, a stash or a checkout: " +
		"set the log's changes aside, putting it back as HEAD holds it and keeping every other change, " +
		`with git stash push -m "ledger: lines from before format 7" -- .ledger/record.jsonl; ` +
		"then add again with ledger add each entry meant to be kept, from what that stash holds, which git stash show -p shows"
	thisBranchFrom = "which this branch holds, brought in from a branch that hadn't migrated by a rebase, a pull with rebase, a cherry-pick, or a merge made without Ledger's hooks"
	reflogReset    = "find in git reflog the entry that began bringing them in: the (start) of a rebase or a pull with rebase, " +
		"or else the first cherry-pick, merge or commit that brought them; " +
		"reset to the commit on the line just below that entry, keeping what isn't committed, with git reset --keep COMMIT"
	thisBranch = thisBranchFrom + ": " + reflogReset
	itsBranch  = "brought in from a branch that hadn't migrated by a merge, a squash, a rebase or a cherry-pick: check out its branch, then " + reflogReset
)

// asError is the start of the one refusal of lines from before format 7,
// what it says of them and its fix, as a command's error prints it, its
// fix on a line of its own.
func asError(what, fix string) string {
	return ".ledger/record.jsonl: holds lines from before format 7, " + what + "\nfix: " + fix
}

// belowInReflog is the commit on the line of git reflog just below the
// newest entry holding began, as the refusal says to find the commit
// before what brought the lines in.
func (f *flow) belowInReflog(began string) string {
	f.t.Helper()
	lines := strings.Split(strings.TrimSpace(f.git("reflog")), "\n")
	for i := range len(lines) - 1 {
		if strings.Contains(lines[i], began) {
			return strings.Fields(lines[i+1])[0]
		}
	}
	f.t.Fatalf("git reflog holds no entry %q with a line below it:\n%s", began, strings.Join(lines, "\n"))
	return ""
}

// setLogAside follows the refusal of lines from before format 7 that the
// working tree or the index alone holds: it stashes the log's changes, as
// it says, and gives what that stash holds, as git stash show -p shows it.
func (f *flow) setLogAside() string {
	f.t.Helper()
	f.git("stash", "push", "-q", "-m", "ledger: lines from before format 7", "--", logFile)
	return f.git("stash", "show", "-p")
}

// refusedOnce reports whether out, what git or ledger printed, refuses the
// record once, as lines from before format 7, saying says, and nothing
// else of the log.
func refusedOnce(out, says string) bool {
	refusals := slices.DeleteFunc(strings.Split(out, "\n"), func(line string) bool { return !strings.HasPrefix(line, ".ledger") })
	return len(refusals) == 1 && strings.HasPrefix(refusals[0], ".ledger/record.jsonl: holds lines from before format 7, ") && strings.Contains(refusals[0], says)
}

func TestMergingABranchThatNeverMigratedIsRefusedOnceNamingItThenMergesOnceItMigrates(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		merge func(f *flow) []string // git merge's arguments
		says  string
	}{
		{"by its name, beside a stale copy of it", func(*flow) []string { return []string{"old"} }, mergedFromOld},
		{"by its commit, beside a stale copy of it", func(f *flow) []string { return []string{f.commitID("old")} }, mergedFromAny},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := neverMigrated(t)

			out, err := f.gitMay(append([]string{"merge", "-q", "--no-edit"}, tt.merge(f)...)...)

			if err == nil || !refusedOnce(out, tt.says) {
				t.Fatalf("git merge of a branch that never migrated = %v, %q; want the pre-merge-commit check to refuse it once, %q", err, out, tt.says)
			}
			f.git("merge", "--abort")
			f.git("checkout", "-q", "old")
			f.mustLedger("migrate")
			f.commit("migrate to format 7")
			f.git("checkout", "-q", "main")
			if out, err := f.gitMay("merge", "-q", "--no-edit", "old"); err != nil {
				t.Errorf("git merge of the branch once it migrated = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
			}
		})
	}
}

func TestMergingTheMigratedBranchIntoOneThatNeverMigratedSaysToMigrateThisOneFirst(t *testing.T) {
	t.Parallel()
	f := neverMigrated(t)
	f.git("checkout", "-q", "old")

	out, err := f.gitMay("merge", "-q", "--no-edit", "main")

	says := "this branch's own, as HEAD is at format 6, not yet migrated: undo the merge with git merge --abort; then run ledger migrate here and commit, and merge main again"
	if err == nil || !refusedOnce(out, says) {
		t.Fatalf("git merge main on a branch that never migrated = %v, %q; want the pre-merge-commit check to refuse it once, %q", err, out, says)
	}
	f.git("merge", "--abort")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	if out, err := f.gitMay("merge", "-q", "--no-edit", "main"); err != nil {
		t.Errorf("git merge main once this branch migrated = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "old"); err != nil {
		t.Errorf("git push of the branch merged = %v, %q; want the pre-push check to pass", err, out)
	}
}

func TestASquashOfTheMigratedBranchIntoOneThatNeverMigratedSetsEverythingAsideAndLosesNothing(t *testing.T) {
	t.Parallel()
	f := neverMigrated(t)
	f.git("checkout", "-q", "old")
	write(t, filepath.Join(f.root, ".ledger/now.md"), "# Now\n\n- Refunds.\n")
	f.git("add", ".ledger/now.md")
	f.git("commit", "-q", "-m", "now, at format 6", "--no-verify")
	edited := "# Now\n\n- Refunds, by card too.\n"
	write(t, filepath.Join(f.root, ".ledger/now.md"), edited)
	f.git("merge", "-q", "--squash", "main")

	out, err := f.gitMay("commit", "-q", "-m", "main, squashed")

	says := "this branch's own, as HEAD is at format 6, not yet migrated: set everything aside, so nothing is lost, " +
		`with git stash push --include-untracked -m "ledger: brought in before this branch migrated"; ` +
		"then run ledger migrate here and commit; then bring it all back with git stash pop, resolving any conflict; then run ledger check"
	if err == nil || !refusedOnce(out, says) {
		t.Fatalf("git commit of a squash of main on a branch that never migrated = %v, %q; want the pre-commit check to refuse it once, %q", err, out, says)
	}
	f.git("stash", "push", "-q", "--include-untracked", "-m", "ledger: brought in before this branch migrated")
	if status := f.git("status", "--porcelain"); status != "" {
		t.Fatalf("git stash push --include-untracked left %q, want nothing changed", status)
	}
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	if out, err := f.gitMay("stash", "pop", "-q"); err != nil {
		t.Fatalf("git stash pop once this branch migrated = %v, %q; want everything back, with no conflict", err, out)
	}
	if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, onlyHere) {
		t.Fatalf("ledger check once all came back = %q; want the old copies the union merge brought back refused once, %q", stderr, onlyHere)
	}
	if aside := f.setLogAside(); !strings.Contains(aside, "+"+strings.TrimSuffix(q2At6, "\n")) {
		t.Errorf("git stash show -p of the log set aside:\n%s\nwant the old copy of Q2 in it", aside)
	}
	if now := f.read(".ledger/now.md"); now != edited {
		t.Errorf(".ledger/now.md once all came back reads %q, want the edit made before the squash, %q", now, edited)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check of the squash once this branch migrated = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	f.commit("main, squashed")
	if q2 := f.git("show", "HEAD:"+logFile); !strings.Contains(q2, `"id":"Q2","date":"2026-12-02","by":"p938es"`) {
		t.Errorf("the log committed reads\n%s\nwant this branch's Q2, migrated", q2)
	}
}

func TestASquashOfABranchThatNeverMigratedIsRefusedOnceAndUndone(t *testing.T) {
	t.Parallel()
	f := neverMigrated(t)
	head := f.commitID("HEAD")
	f.git("merge", "-q", "--squash", "old")

	out, err := f.gitMay("commit", "-q", "-m", "old, squashed")

	if err == nil || !refusedOnce(out, onlyHere) {
		t.Fatalf("git commit of a squash of a branch that never migrated = %v, %q; want the pre-commit check to refuse it once, %q", err, out, onlyHere)
	}
	if aside := f.setLogAside(); !strings.Contains(aside, "Refunds by card?") {
		t.Errorf("git stash show -p of the log set aside after the squash:\n%s\nwant Q2 in it", aside)
	}
	if status := f.git("status", "--porcelain"); f.commitID("HEAD") != head || status != "" {
		t.Errorf("the log set aside after the squash left HEAD at %s, and %q; want main as it was, %s, and nothing changed", f.commitID("HEAD"), status, head)
	}
	f.git("checkout", "-q", "old")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("checkout", "-q", "main")
	if out, err := f.gitMay("merge", "-q", "--no-edit", "old"); err != nil {
		t.Errorf("git merge of the branch once it migrated = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
}

// migratedApart is a plain flow on old, a branch made before the
// migration, holding Q2 at format 6, then migrated itself, its tip
// migrated; main migrated apart from it, and pushed.
func migratedApart(t *testing.T) (f *flow, migrated string) {
	t.Helper()
	f = plainFormat6(t)
	f.git("checkout", "-q", "-b", "old")
	f.append(logFile, q2At6)
	f.git("commit", "-qam", "Q2, at format 6", "--no-verify")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	migrated = f.commitID("HEAD")
	f.git("checkout", "-q", "main")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "old")
	return f, migrated
}

func TestARebaseUnderWayOfABranchMadeBeforeTheMigrationIsRefusedOnceAndAborted(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		rebase func(f *flow) error // starts the rebase of old onto main, which stops
	}{
		{"stopped by a step", func(f *flow) error {
			_, err := f.gitMay("rebase", "-q", "--exec", "false", "main")
			return err
		}},
		{"stopped on a conflict", func(f *flow) error {
			f.git("checkout", "-q", "main")
			write(f.t, filepath.Join(f.root, "notes.txt"), "main's\n")
			f.commit("notes, on main")
			f.git("checkout", "-q", "old")
			write(f.t, filepath.Join(f.root, "notes.txt"), "old's\n")
			f.commit("notes, on old")
			_, err := f.gitMay("rebase", "-q", "main")
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, _ := migratedApart(t)
			if err := tt.rebase(f); err == nil {
				t.Fatal("git rebase of old onto main went through; want it stopped part way")
			}
			before := f.commitID("ORIG_HEAD")

			says := "which the rebase under way replays from this branch's commits from before the migration: undo it with git rebase --abort"
			if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, says) {
				t.Errorf("ledger check of the rebase under way = %q; want it refused once, %q", stderr, says)
			}
			f.git("rebase", "--abort")
			if f.commitID("HEAD") != before {
				t.Fatalf("git rebase --abort left old at %s, want it as it was, %s", f.commitID("HEAD"), before)
			}
			f.git("checkout", "-q", "main")
			if out, err := f.gitMay("merge", "-q", "--no-edit", "-X", "theirs", "old"); err != nil {
				t.Errorf("git merge of the branch, as it migrated itself = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
			}
		})
	}
}

func TestARebaseOfABranchMadeBeforeTheMigrationIsRefusedOnceAtItsPushAndUndone(t *testing.T) {
	t.Parallel()
	f, migrated := migratedApart(t)
	f.git("rebase", "-q", "main")

	out, err := f.gitMay("push", "-q", "origin", "old")

	if err == nil || !refusedOnce(out, itsBranch) {
		t.Fatalf("git push of a branch made before the migration, rebased onto it = %v, %q; want the pre-push check to refuse it once, %q", err, out, itsBranch)
	}
	if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, thisBranch) {
		t.Errorf("ledger check of the branch rebased = %q; want it refused once, %q", stderr, thisBranch)
	}
	f.git("reset", "-q", "--keep", f.belowInReflog("rebase (start)"))
	if f.commitID("HEAD") != migrated {
		t.Fatalf("git reset --keep to the commit below the rebase's (start) left old at %s, want its own commits on it, as it migrated itself, %s", f.commitID("HEAD"), migrated)
	}
	f.git("checkout", "-q", "main")
	if out, err := f.gitMay("merge", "-q", "--no-edit", "old"); err != nil {
		t.Errorf("git merge of the branch, as it migrated itself = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
}

// migratedElsewhere migrates f's record, kept plain, on another machine,
// and pushes it, so main on origin is at format 7 while f's is not.
func migratedElsewhere(t *testing.T, f *flow) {
	t.Helper()
	other := newMachine(t)
	clone := filepath.Join(t.TempDir(), "other")
	other.gitAt(other.dir, "clone", "-q", "-b", "main", f.remote, clone)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		other.gitAt(clone, "config", kv[0], kv[1])
	}
	other.setEntries(clone, other.ledgerAt)
	other.cd(clone)
	if code, stdout, stderr := other.ledger("", "migrate"); code != 0 {
		t.Fatalf("ledger migrate on the other machine = %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	other.gitAt(clone, "add", "-A")
	other.gitAt(clone, "commit", "-q", "-m", "migrate to format 7")
	other.gitAt(clone, "push", "-q", "origin", "main")
}

func TestAPullWithRebaseOfACommitMadeBeforeTheMigrationIsRefusedOnceEverywhereAndUndone(t *testing.T) {
	t.Parallel()
	f := plainFormat6(t)
	f.append(logFile, q2At6)
	f.git("commit", "-qam", "Q2, at format 6", "--no-verify")
	unpushed := f.commitID("HEAD")
	migratedElsewhere(t, f)

	f.git("pull", "-q", "--rebase", "origin", "main")

	if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, thisBranch) {
		t.Errorf("ledger check after the pull with rebase = %q; want it refused once, %q", stderr, thisBranch)
	}
	unreadable := "mend what this names before anything else:\n" + asError(thisBranchFrom, reflogReset)
	if _, summary, _ := f.ledger("", "agent"); !strings.Contains(summary, unreadable) || strings.Contains(summary, "give the entry an id") {
		t.Errorf("ledger agent after the pull with rebase:\n%s\nwant it to say only the one refusal, %q", summary, unreadable)
	}
	write(t, filepath.Join(f.root, "notes.txt"), "Refunds by card.\n")
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "-m", "now"); err == nil || !refusedOnce(out, thisBranch) {
		t.Errorf("git commit after the pull with rebase = %v, %q; want the pre-commit check to refuse it once, %q", err, out, thisBranch)
	}
	f.git("reset", "-q", "--keep", f.belowInReflog("(start)"))
	if f.commitID("HEAD") != unpushed {
		t.Fatalf("git reset --keep to the commit below the pull's (start) left main at %s, want its own commit on it, made at format 6, %s", f.commitID("HEAD"), unpushed)
	}
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	if out, err := f.gitMay("pull", "-q", "--no-rebase", "--no-edit", "origin", "main"); err != nil {
		t.Fatalf("git pull with a merge once migrated here = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check once merged = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push of the merge = %v, %q; want the pre-push check to pass", err, out)
	}
}

func TestACherryPickOfACommitMadeBeforeTheMigrationIsRefusedOnceAndUndone(t *testing.T) {
	t.Parallel()
	f := neverMigrated(t)
	head := f.commitID("HEAD")

	f.git("cherry-pick", "old")

	if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, thisBranch) {
		t.Errorf("ledger check after the cherry-pick = %q; want it refused once, %q", stderr, thisBranch)
	}
	for _, args := range [][]string{{"show", "D1"}, {"add"}} {
		if code, _, stderr := f.ledger(`{"type":"note","by":"p938es","text":"n"}`, args...); code != 1 || !strings.HasPrefix(stderr, "ledger: "+asError(thisBranchFrom, reflogReset)) {
			t.Errorf("ledger %s after the cherry-pick = %d, %q; want 1, the one refusal, %q", args[0], code, stderr, "ledger: "+asError(thisBranchFrom, reflogReset))
		}
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !refusedOnce(out, itsBranch) {
		t.Errorf("git push of the cherry-pick = %v, %q; want the pre-push check to refuse it once, %q", err, out, itsBranch)
	}
	f.git("reset", "-q", "--keep", f.belowInReflog("cherry-pick:"))
	if f.commitID("HEAD") != head {
		t.Fatalf("git reset --keep to the commit below the cherry-pick left main at %s, want it as it was, %s", f.commitID("HEAD"), head)
	}
	f.git("checkout", "-q", "old")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("checkout", "-q", "main")
	if out, err := f.gitMay("merge", "-q", "--no-edit", "old"); err != nil {
		t.Errorf("git merge of the branch once it migrated = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
}

func TestLinesFromBeforeTheMigrationInTheWorkingTreeAloneAreRefusedOnceAndPutBack(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		brought func(t *testing.T) *flow // main, migrated, with the lines brought into its working tree
	}{
		{"a stash made before the migration, popped", func(t *testing.T) *flow {
			t.Helper()
			f := plainFormat6(t)
			f.append(logFile, q2At6)
			f.git("stash", "push", "-q")
			f.mustLedger("migrate")
			f.commit("migrate to format 7")
			f.git("stash", "pop", "-q")
			return f
		}},
		{"the record checked out of a branch that never migrated", func(t *testing.T) *flow {
			t.Helper()
			f := neverMigrated(t)
			f.git("checkout", "old", "--", logFile)
			return f
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := tt.brought(t)
			head := f.commitID("HEAD")

			if _, stderr, _ := f.ledger("", "check"); !refusedOnce(stderr, onlyHere) {
				t.Errorf("ledger check of %s = %q; want it refused once, %q", tt.name, stderr, onlyHere)
			}
			f.git("add", "-A")
			if out, err := f.gitMay("commit", "-q", "-m", "Q2"); err == nil || !refusedOnce(out, onlyHere) {
				t.Errorf("git commit of %s = %v, %q; want the pre-commit check to refuse it once, %q", tt.name, err, out, onlyHere)
			}
			if aside := f.setLogAside(); !strings.Contains(aside, "+"+strings.TrimSuffix(q2At6, "\n")) {
				t.Errorf("git stash show -p of the log set aside:\n%s\nwant Q2 in it, as it came in: %s", aside, q2At6)
			}
			if status := f.git("status", "--porcelain"); f.commitID("HEAD") != head || status != "" {
				t.Fatalf("the log set aside left HEAD at %s, and %q; want main as it was, %s, and nothing changed", f.commitID("HEAD"), status, head)
			}
			f.git("config", "ledger.person", "p938es")
			again := `{"type":"question","by":"p938es","said":{"day":"2026-12-01","heading":"refunds"},"area":"billing","text":"Refunds by card?"}`
			if code, _, stderr := f.ledger(again, "add"); code != 0 {
				t.Fatalf("ledger add of Q2 again, from the stash = %d, %q; want it added", code, stderr)
			}
			if out, err := f.gitMay("commit", "-qam", "Q2, added again"); err != nil {
				t.Errorf("git commit of the entry added again = %v, %q; want the pre-commit check to pass", err, out)
			}
		})
	}
}

func TestATagOfACommitAtAnOlderFormatPushes(t *testing.T) {
	t.Parallel()
	f := branchAtFormat6(t)
	f.git("tag", "-a", "-m", "v0.1", "v0.1", "old")
	f.git("tag", "light-old", "old")
	backup := filepath.Join(t.TempDir(), "backup.git")
	f.git("init", "-q", "--bare", backup)
	f.git("remote", "add", "backup", backup)

	for _, push := range [][]string{
		{"push", "-q", "--follow-tags", "origin", "main"},
		{"push", "-q", "backup", "--tags"},
		{"push", "-q", "origin", "old"},
	} {
		if out, err := f.gitMay(push...); err != nil || out != "" {
			t.Errorf("git %q of tags, or a branch the remote holds, at format 6 = %v, %q; want the pre-push check to pass, saying nothing", push, err, out)
		}
	}
	if tags := f.git("ls-remote", "--tags", "backup"); !strings.Contains(tags, "refs/tags/v0.1") || !strings.Contains(tags, "refs/tags/light-old") {
		t.Errorf("the backup holds the tags\n%s\nwant v0.1 and light-old", tags)
	}
}

func TestTheMigrationSaysWhoJoinsAsThisMachineStands(t *testing.T) {
	t.Parallel()
	const each = "then each person joins at their first session after this, as the summary says, this machine's among them, as git's config names "
	for _, tt := range []struct {
		name string
		seat func(f *flow)
		want string
	}{
		{"no person", func(f *flow) { f.unseat() }, each + "no ledger.person"},
		{"a person the record doesn't know", func(*flow) {}, each + lee + ", whom the project doesn't know"},
		{"a ledger.person that isn't an id", func(f *flow) { f.git("config", "ledger.person", "lee") },
			"then each person joins at their first session after this, as the summary says, this machine's among them, " +
				"as git's config holds ledger.person = lee, which isn't a person's id, such as p4tq8n: the summary says how to mend it"},
		{"Lee as the migration names him", func(f *flow) { f.git("config", "ledger.person", "p938es") },
			"then each other person joins at their first session after this, as the summary says; this machine's person is Lee, one of the people already"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := plainFormat6(t)
			tt.seat(f)

			out := f.mustLedger("migrate")

			if !strings.Contains(out, "\n"+tt.want+"\n") || strings.Contains(out, "no machine knows its person yet") {
				t.Errorf("ledger migrate printed\n%s\nwant the line %q", out, tt.want)
			}
		})
	}
}

func TestTheFirstSessionAfterTheMigrationOnboardsAMachineWithNoPerson(t *testing.T) {
	t.Parallel()
	f := plainFormat6(t)
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.unseat()

	summary := f.mustLedger("agent")

	want := "# Where the record stands\nonboard first, as ledger agent people says: this machine's person isn't one of the project's people, as git's config names no ledger.person; " +
		"ask their name, offering Lee, or someone new, run ledger join --name NAME, commit and push if it says to, then run ledger agent again\n"
	if !strings.HasPrefix(summary, want) {
		t.Fatalf("ledger agent on a machine with no person, once migrated:\n%s\nwant it to open %q", summary, want)
	}
	if joined := f.mustLedger("join", "--name", "Lee"); !strings.Contains(joined, "p938es") {
		t.Errorf("ledger join --name Lee = %q, want it to name Lee's id, p938es, which the migration gave him", joined)
	}
	if summary := f.mustLedger("agent"); !strings.HasPrefix(summary, "# Where the record stands\nat the keyboard: Lee\n") {
		t.Errorf("ledger agent once joined:\n%s\nwant Lee at the keyboard", summary)
	}
}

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
// commit at an older format, as a Ledger before format 7 committed it.
func atFormat6(t *testing.T, f *flow) *flow {
	t.Helper()
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 7\n", "format = 6\nowner = \"Lee\"\n", 1))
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
	f.git("push", "-q", "--no-verify", "origin", "main")
	return f
}

func TestAnEncryptedFormat6RecordMigratesThroughTheFilterAndReadsOnAnotherMachine(t *testing.T) {
	t.Parallel()
	f := encryptedFormat6(t)
	moved30Nov, moved1Dec := ".ledger/sessions/2026/11/30-p938es.md", ".ledger/sessions/2026/12/01-p938es.md"

	code, stdout, stderr := f.ledger("", "migrate")

	if want := "migrated the record from format 6 to format 7\n"; code != 0 || !strings.Contains(stdout, want) || stderr != "" {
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
const olderHook = "the record is format 6, older than this Ledger, which writes format 7: run ledger migrate now, do the steps it prints, and commit"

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
	olderHere := "ledger: .ledger.toml: the record is format 6, older than this Ledger, which writes format 7, and locked on this machine, which can't migrate it\n"
	for _, args := range [][]string{{"migrate"}, {"join", "--name", "Sam"}, {"access", "list"}} {
		code, stdout, stderr := sam.ledger("", args...)
		if code != 1 || stdout != "" || !strings.HasSuffix(stderr, "\nfix: "+migrationWaits+"\n") || strings.Count(stderr, "fix:") != 1 {
			t.Errorf("ledger %q on Sam's machine = %d, stdout %q, stderr %q; want 1, refused once, its fix that the migration waits", args, code, stdout, stderr)
		}
		if args[0] != "migrate" && !strings.HasPrefix(stderr, olderHere) {
			t.Errorf("ledger %q on Sam's machine said %q, want it to open %q", args, stderr, olderHere)
		}
	}
	write(t, filepath.Join(clone, "main.go"), "package main\n")
	sam.gitAt(clone, "add", "main.go")
	out, stderr, err := sam.gitMayAt(clone, "commit", "-q", "-m", "code")
	said := "ledger: the record is format 6, older than this Ledger, which writes format 7, and locked on this machine, so " + migrationWaits + "\n" +
		"ledger: the record is locked on this machine, so its content wasn't checked: "
	if err != nil || out != "" || !strings.HasPrefix(stderr, said) {
		t.Errorf("git commit of code on Sam's machine = %v, %q, %q; want it to pass, saying the migration waits, then that the record is locked", err, out, stderr)
	}
	sam.gitAt(clone, "reset", "-q", "--hard", "HEAD~1")

	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("push", "-q", "origin", "main")
	sam.gitAt(clone, "pull", "-q", "--ff-only")

	if _, _, stderr := sam.ledger("", "check", "--commit", "HEAD~1"); strings.Contains(stderr, "format") || !strings.Contains(stderr, "so its content wasn't checked") {
		t.Errorf("ledger check --commit of the format 6 commit, on Sam's machine once the record is migrated, said %q; want only that the record is locked here", stderr)
	}
	if code, stdout, stderr := sam.ledger("", "join", "--name", "Sam"); code != 0 || !strings.Contains(stdout, ".request") {
		t.Errorf("ledger join --name Sam once the record is migrated = %d, stdout %q, stderr %q; want it to ask for access", code, stdout, stderr)
	}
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
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 6\n", "format = 7\n", 1))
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

func TestAPushOfACommitAtAnOlderFormatIsRefusedUntilItsBranchMigrates(t *testing.T) {
	t.Parallel()
	f := branchAtFormat6(t)
	f.git("checkout", "-q", "old")
	f.append(flat1Dec, "More talk.\n")
	f.git("commit", "-qam", "more talk, at format 6", "--no-verify")
	old := f.commitID("HEAD")

	out, err := f.gitMay("push", "-q", "origin", "old")

	if want := ".ledger.toml: " + olderHook + "\npre-push: pushing refs/heads/old (" + old + ") to refs/heads/old fails ledger check\n"; err == nil || !strings.HasPrefix(out, want) {
		t.Fatalf("git push of a branch at format 6 = %v, %q; want the pre-push check to refuse it, saying only to migrate: %q", err, out, want)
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

func TestMergingABranchThatNeverMigratedIsRefusedOnceSayingToMigrateItFirst(t *testing.T) {
	t.Parallel()
	f := plainFormat6(t)
	f.git("checkout", "-q", "-b", "old")
	f.append(logFile, `{"type":"question","id":"Q2","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#refunds","area":"billing","text":"Refunds by card?"}`+"\n")
	f.git("commit", "-qam", "Q2, at format 6", "--no-verify")
	f.git("checkout", "-q", "main")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")

	out, err := f.gitMay("merge", "-q", "--no-edit", "old")

	want := ".ledger/record.jsonl: holds lines from old, a branch at format 6, older than this Ledger, which writes format 7, as they stood before any migration: " +
		"abort the merge with git merge --abort, run ledger migrate on old and commit, then merge again\n"
	refusals := slices.DeleteFunc(strings.Split(out, "\n"), func(line string) bool { return !strings.HasPrefix(line, ".ledger") })
	if err == nil || !strings.Contains(out, "\n"+want) || len(refusals) != 1 {
		t.Fatalf("git merge of a branch that never migrated = %v, %q; want the pre-merge-commit check to refuse it once: %q", err, out, want)
	}
	f.git("merge", "--abort")
	f.git("checkout", "-q", "old")
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.git("checkout", "-q", "main")
	if out, err := f.gitMay("merge", "-q", "--no-edit", "old"); err != nil {
		t.Errorf("git merge of the branch once it migrated = %v, %q; want it merged, the pre-merge-commit check passing", err, out)
	}
}

func TestTheFirstSessionAfterTheMigrationOnboardsAMachineWithNoPerson(t *testing.T) {
	t.Parallel()
	f := plainFormat6(t)
	f.mustLedger("migrate")
	f.commit("migrate to format 7")
	f.unseat()

	summary := f.mustLedger("agent")

	want := "# Where the record stands\nonboard first: this machine's person isn't one of the project's people, as git's config names no ledger.person; " +
		"ask their name, offering Lee, or someone new, run ledger join --name NAME, commit what it staged, and carry on\n"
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

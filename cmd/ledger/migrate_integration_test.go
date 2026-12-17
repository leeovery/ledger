//go:build integration

package main

import (
	"os"
	"path/filepath"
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
		`"evidence":["sessions/2026-11-30.md"],"cites":["sessions/2026-11-30.md#billing"]}` + "\n"
)

// encryptedFormat6 is a flow whose record is format 6, kept encrypted with
// lee's key, its owner Lee, with session files of 30 Nov and 1 Dec, all
// committed and pushed. It is made at this Ledger's format, then taken back
// to format 6's shape by hand, as no command writes an older format.
func encryptedFormat6(t *testing.T) *flow {
	t.Helper()
	f := encryptedAndPushed(t)
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 7\n", "format = 6\nowner = \"Lee\"\n", 1))
	var attrs strings.Builder
	for line := range strings.Lines(f.read(".ledger/.gitattributes")) {
		if !strings.HasPrefix(line, "people.toml ") {
			attrs.WriteString(line)
		}
	}
	write(t, filepath.Join(f.root, ".ledger", ".gitattributes"), attrs.String())
	f.git("rm", "-qf", peopleFile)
	f.git("mv", ".ledger/access/"+lee, ".ledger/access/lee")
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
	// The hooks refusing the migration's own commit is mended apart.
	f.git("commit", "-q", "--no-verify", "-m", "migrate to format 7")
	f.git("push", "-q", "--no-verify", "origin", "main")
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

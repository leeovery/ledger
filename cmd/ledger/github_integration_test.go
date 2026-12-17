//go:build integration

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// workflowFile is where ledger github on writes the workflow.
const workflowFile = ".github/workflows/ledger.yml"

// fakeGh is a stand-in for gh, first on the machine's PATH: signed in, it
// notes each call in calls, and keeps each secret set, as fed on stdin, in
// a file of its name in secrets, which deleting it removes; but while a
// file is at refusing, it refuses to set one, as GitHub refuses a person
// who can't change the repository's settings. It reaches no network.
type fakeGh struct {
	calls, secrets, refusing string
}

// withFakeGh puts a stand-in for gh first on the machine's PATH, and gives
// the flow's origin a URL on GitHub, acme/shop, which git reads as its
// remote on disk.
func (f *flow) withFakeGh() fakeGh {
	f.t.Helper()
	bin, kept := f.t.TempDir(), f.t.TempDir()
	gh := fakeGh{calls: filepath.Join(kept, "calls"), secrets: filepath.Join(kept, "secrets"), refusing: filepath.Join(kept, "refusing")}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> '" + gh.calls + "'\n" +
		"case \"$1 $2\" in\n" +
		"'auth status') exit 0 ;;\n" +
		"'secret set') if [ -e '" + gh.refusing + "' ]; then echo 'HTTP 403: Resource not accessible by integration' >&2; exit 1; fi\n" +
		"  mkdir -p '" + gh.secrets + "' && cat > '" + gh.secrets + "'/\"$3\" ;;\n" +
		"'secret delete') rm '" + gh.secrets + "'/\"$3\" ;;\n" +
		"*) exit 1 ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.setenv("PATH", bin+string(os.PathListSeparator)+f.getenv("PATH"))
	f.git("remote", "set-url", "origin", "git@github.com:acme/shop.git")
	f.git("config", "url."+f.remote+".insteadOf", "git@github.com:acme/shop.git")
	return gh
}

// called is each call the stand-in for gh was given, a line each.
func (g fakeGh) called(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(g.calls)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// secret is the secret name the stand-in for gh holds, and whether it
// holds one.
func (g fakeGh) secret(t *testing.T, name string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(g.secrets, name))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

// holding are the files under each of dirs whose text holds text.
func holding(t *testing.T, text string, dirs ...string) []string {
	t.Helper()
	var found []string
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(at)
			if err == nil && strings.Contains(string(data), text) {
				found = append(found, at)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// D6863s: github on gives the check on an encrypted record a key of its
// own, made in memory and kept only as the repository's secret, which
// opens the record as the workflow's check reads it; on again leaves it
// alone; and off takes the workflow, the service and the secret away.
func TestGitHubOnGivesTheCheckAKeyOnlyTheSecretHoldsAndOffTakesItAway(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	gh := p.withFakeGh()

	stdout := p.mustLedger("github", "on")

	id := servicesID(t, stdout)
	want := "listed GitHub checks among the services in .ledger/people.toml, as " + id + ", and staged it\n" +
		"locked the ring for GitHub checks, in .ledger/access/" + id + ", and staged it\n" +
		"set the LEDGER_KEY secret of acme/shop to the private key of GitHub checks, which no file holds\n" +
		"wrote " + workflowFile + ", which checks each pull request, and each push to main, with Ledger " + released + ", and staged it\n" +
		"next: commit .ledger/people.toml, .ledger/access/" + id + " and " + workflowFile + ", and push\n" +
		"then make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main requiring the status check ledger\n"
	if stdout != want {
		t.Errorf("ledger github on = %q, want %q", stdout, want)
	}
	if calls := gh.called(t); calls != "auth status --hostname github.com\nsecret set LEDGER_KEY --repo acme/shop\n" {
		t.Errorf("ledger github on called gh with %q, want auth status, then secret set, with nothing secret on its command line", calls)
	}
	key, set := gh.secret(t, "LEDGER_KEY")
	if !set || !strings.HasPrefix(key, "AGE-SECRET-KEY-PQ-1") {
		t.Fatalf("ledger github on set LEDGER_KEY to %d bytes, want a private key, fed on stdin", len(key))
	}
	if found := holding(t, strings.TrimSpace(key), p.root, p.lee); len(found) > 0 {
		t.Errorf("the service's private key is in %q, want it in no file of the repository or the keys folder", found)
	}
	p.commit("the check on GitHub")
	p.git("push", "-q", "origin", "main")

	checks := service{private: key, config: t.TempDir(), global: filepath.Join(t.TempDir(), "gitconfig")}
	clone := p.servicesClone(checks)
	p.asService(checks, func() {
		p.cd(clone)
		defer p.cd(p.root)
		if code, stdout, stderr := p.ledger("", "check", "--commit", "HEAD"); code != 0 || strings.Contains(stderr, "locked") {
			t.Errorf("ledger check --commit HEAD as the workflow runs it, with the secret = %d, stdout %q, stderr %q; want 0, the record opened", code, stdout, stderr)
		}
	})

	stdout = p.mustLedger("github", "on")
	if !strings.Contains(stdout, "left GitHub checks and the LEDGER_KEY secret of acme/shop as they are") {
		t.Errorf("ledger github on again = %q, want it to leave the service and its secret alone", stdout)
	}
	if again, _ := gh.secret(t, "LEDGER_KEY"); again != key || strings.Count(gh.called(t), "secret set") != 1 {
		t.Errorf("ledger github on again called gh with %q; want the secret left as it was", gh.called(t))
	}

	stdout = p.mustLedger("github", "off")
	if !strings.HasPrefix(stdout, "took "+workflowFile+" out, and staged it\nremoved .ledger/access/"+id) ||
		!strings.Contains(stdout, "deleted the LEDGER_KEY secret of acme/shop\n") {
		t.Errorf("ledger github off = %q, want the workflow, the service's access and its secret taken away", stdout)
	}
	if _, set := gh.secret(t, "LEDGER_KEY"); set || !strings.HasSuffix(gh.called(t), "secret delete LEDGER_KEY --repo acme/shop\n") {
		t.Errorf("ledger github off called gh with %q, want the secret deleted", gh.called(t))
	}
	if people := p.read(peopleFile); !strings.Contains(people, `{ id = "`+id+`", name = "GitHub checks", removed = `+today()+` }`) {
		t.Errorf("the people file after ledger github off reads %q, want GitHub checks marked removed", people)
	}
	if _, err := os.Stat(filepath.Join(p.root, workflowFile)); !os.IsNotExist(err) {
		t.Errorf("ledger github off left the workflow: %v", err)
	}
}

// A pull request from a fork gets no secrets on GitHub, so its check has no
// key: it reads no entries, says so, and passes where what stays plain
// does, refusing what stays plain that doesn't.
func TestTheCheckWithNoKeyReadsNoEntriesAndJudgesWhatStaysPlain(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	fork := service{config: t.TempDir(), global: filepath.Join(t.TempDir(), "gitconfig")}
	clone := p.servicesClone(fork)

	p.asService(fork, func() {
		p.cd(clone)
		defer p.cd(p.root)
		code, stdout, stderr := p.ledger("", "check", "--commit", "HEAD")
		if code != 0 || strings.Contains(stdout, "ledger: ") || !strings.HasPrefix(stderr, "ledger: "+checkedLocked) {
			t.Errorf("ledger check --commit HEAD with no key = %d, stdout %q, stderr %q; want 0, saying it read no entries", code, stdout, stderr)
		}

		write(t, filepath.Join(clone, ".ledger", "sessions", "notes.md"), "# Notes\n")
		p.gitAt(clone, "add", "-A")
		p.gitAt(clone, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "a note")
		code, stdout, _ = p.ledger("", "check", "--commit", "HEAD")
		if code != 1 || !strings.Contains(stdout, "\n.ledger/sessions/notes.md: is no session file") {
			t.Errorf("ledger check --commit HEAD with no key, of a note under sessions/ = %d, stdout %q; want 1, refusing its name as well as its plain line", code, stdout)
		}
	})
}

// Where GitHub refuses the secret, github on takes back the access it gave,
// leaving the files and the index as they were.
func TestGitHubOnTakesTheGrantBackWhereTheSecretIsRefused(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	gh := p.withFakeGh()
	write(t, gh.refusing, "")
	people, status := p.read(peopleFile), p.git("status", "--porcelain", "--untracked-files=all")

	code, stdout, stderr := p.ledger("", "github", "on")

	want := "ledger: can't set the LEDGER_KEY secret of acme/shop: gh secret set: HTTP 403: Resource not accessible by integration; " +
		"so took the access given to GitHub checks back, and nothing is written\n" +
		"fix: check gh can set the repository's secrets, as gh secret list --repo acme/shop shows, then run ledger github on again\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger github on, the secret refused = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if got := p.read(peopleFile); got != people {
		t.Errorf("the people file after the grant was taken back reads %q, want it as it was, %q", got, people)
	}
	if got := p.git("status", "--porcelain", "--untracked-files=all"); got != status {
		t.Errorf("git status after the grant was taken back = %q, want it as it was, %q", got, status)
	}
}

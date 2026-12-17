//go:build integration

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// workflowFile is where ledger github on writes the workflow.
const workflowFile = ".github/workflows/ledger.yml"

// fakeGh is a stand-in for gh, first on the machine's PATH: signed in, it
// notes each call in calls, and keeps each secret set, as fed on stdin, in
// a file of its name in secrets, which deleting it removes, failing as gh
// does where there's no such secret; but while a
// file is at refusing, it refuses to set one, as GitHub refuses a person
// who can't change the repository's settings. It reaches no network.
type fakeGh struct {
	calls, secrets, refusing string
	// interrupting, while a file is there, holds the name of a signal the
	// stand-in sends ledger as it sets a secret, then waits to be stopped.
	interrupting string
}

// withFakeGh puts a stand-in for gh first on the machine's PATH, and gives
// the flow's origin a URL on GitHub, acme/shop, which git reads as its
// remote on disk, whose HEAD names the branch checked out, as GitHub's
// names the default branch.
func (f *flow) withFakeGh() fakeGh {
	f.t.Helper()
	bin, kept := f.t.TempDir(), f.t.TempDir()
	gh := fakeGh{
		calls: filepath.Join(kept, "calls"), secrets: filepath.Join(kept, "secrets"),
		refusing: filepath.Join(kept, "refusing"), interrupting: filepath.Join(kept, "interrupting"),
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> '" + gh.calls + "'\n" +
		"case \"$1 $2\" in\n" +
		"'auth status') exit 0 ;;\n" +
		"'secret set') if [ -e '" + gh.refusing + "' ]; then echo 'HTTP 403: Resource not accessible by integration' >&2; exit 1; fi\n" +
		"  if [ -e '" + gh.interrupting + "' ]; then kill -s \"$(cat '" + gh.interrupting + "')\" \"$PPID\"; exec sleep 5; fi\n" +
		"  mkdir -p '" + gh.secrets + "' && cat > '" + gh.secrets + "'/\"$3\" ;;\n" +
		"'secret list') exit 0 ;;\n" +
		"'secret delete') if [ ! -e '" + gh.secrets + "'/\"$3\" ]; then echo \"failed to delete secret $3: HTTP 404: Not Found (https://api.github.com/repos/$5/actions/secrets/$3)\" >&2; exit 1; fi\n" +
		"  rm '" + gh.secrets + "'/\"$3\" ;;\n" +
		"*) exit 1 ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.setenv("PATH", bin+string(os.PathListSeparator)+f.getenv("PATH"))
	f.git("remote", "set-url", "origin", "git@github.com:acme/shop.git")
	f.git("config", "url."+f.remote+".insteadOf", "git@github.com:acme/shop.git")
	branch := strings.TrimSpace(f.git("branch", "--show-current"))
	f.git("-C", f.remote, "symbolic-ref", "HEAD", "refs/heads/"+branch)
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
		"next: commit " + workflowFile + ", .ledger/access/" + id + " and .ledger/people.toml, and push\n" +
		"then, if it isn't required yet, make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main " +
		"that requires the status check ledger to pass, with branches up to date before merging\n"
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
	if _, err := os.Stat(filepath.Join(p.root, ".github")); !os.IsNotExist(err) {
		t.Errorf("ledger github off left .github/, empty: %v", err)
	}

	stdout = p.mustLedger("github", "on")
	rings := slices.Sorted(slices.Values([]string{".ledger/access/" + id, ".ledger/access/" + lee}))
	want = "next: commit " + rings[0] + " and " + rings[1] + ", and push\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("ledger github on after off, nothing committed between = %q; want it to name only what differs from HEAD, the rings off and on locked again, as %q", stdout, want)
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

// A pull request is judged by every commit it brings, as pre-push judges
// what it sends: a line committed plain on a machine without Ledger's
// filter, then taken out again, stays in history once merged (D104), and
// the check on GitHub, given the merge's first parent, HEAD^1, as its
// base, refuses it, though the merge's own tree holds no plain line.
func TestTheCheckSinceABaseRefusesAPlainLineAPullRequestTookOutAgain(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	fork := service{config: t.TempDir(), global: filepath.Join(t.TempDir(), "gitconfig")}
	clone := p.servicesClone(fork)
	session := filepath.Join(clone, filepath.FromSlash(sessionFile))
	sealed := read(t, session)

	p.asService(fork, func() {
		p.setenv("GITHUB_ACTIONS", "true")
		defer p.setenv("GITHUB_ACTIONS", "")
		p.cd(clone)
		defer p.cd(p.root)
		commitAs := func(message string) {
			p.gitAt(clone, "add", "-A")
			p.gitAt(clone, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", message)
		}
		p.gitAt(clone, "checkout", "-q", "-b", "feature")
		write(t, session, sealed+"a plain line\n")
		commitAs("a plain line")
		plain := strings.TrimSpace(p.gitAt(clone, "rev-parse", "HEAD"))
		write(t, session, sealed)
		commitAs("the plain line taken out")
		p.gitAt(clone, "checkout", "-q", "main")
		p.gitAt(clone, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-ff", "--no-verify", "--no-edit", "feature")

		if code, stdout, _ := p.ledger("", "check", "--commit", "HEAD"); code != 0 {
			t.Fatalf("ledger check --commit HEAD of the merge alone = %d, %q; want 0, as its tree holds no plain line", code, stdout)
		}
		code, stdout, stderr := p.ledger("", "check", "--commit", "HEAD", "--since", "HEAD^1")
		want := sessionFile + ":" + fmt.Sprint(strings.Count(sealed, "\n")+1) + ": stored plain by commit " + plain + ", in a record kept encrypted"
		if code != 1 || !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, "rewrite the branch that holds it from that commit") {
			t.Errorf("ledger check --commit HEAD --since HEAD^1, the merge's base = %d, stdout %q; want 1, starting %q", code, stdout, want)
		}
		if strings.Contains(stdout+stderr, "git hooks are off") {
			t.Errorf("ledger check on GitHub Actions said %q; want no word of git hooks, which GitHub never runs", stdout+stderr)
		}
	})
}

// A merge inside a pull request's branch whose sides both changed access,
// with no rotate run in it, is refused by the check given the pull
// request's base, though the pull request's own merge crosses nothing
// (D3vqfn).
func TestTheCheckSinceABaseRefusesAnUnrotatedMergeInsideThePullRequest(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	base := tr.commitID("HEAD")
	tr.git("checkout", "-q", "grant")
	tr.git("merge", "-q", "--no-verify", "--no-edit", "main")
	inside := tr.commitID("HEAD")
	tr.decide("after the merge", "the-ipad-key", "")
	tr.commit("after the merge")
	tr.git("checkout", "-q", "main")
	tr.git("merge", "-q", "--no-ff", "--no-verify", "--no-edit", "grant")

	if code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD"); code != 0 {
		t.Fatalf("ledger check --commit HEAD of the pull request's merge alone = %d, %q; want 0, as it crosses nothing", code, stdout)
	}
	code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD", "--since", base)
	fix := "on a machine with Ledger's hooks, undo the merge " + inside + " on the branch that holds it; then merge again, run ledger access rotate in the merge, and commit it; then push the branch again"
	if code != 1 || !strings.Contains(stdout, crossingRefused) || !strings.Contains(stdout, fix) {
		t.Errorf("ledger check --commit HEAD --since its base = %d, stdout %q; want 1, refusing the merge inside it, saying %q", code, stdout, fix)
	}

	tr.setenv("GITHUB_ACTIONS", "true")
	code, stdout, _ = tr.ledger("", "check", "--commit", "HEAD", "--since", base)
	if code != 1 || !strings.Contains(stdout, crossingRefused) || !strings.Contains(stdout, mendHosted) || strings.Contains(stdout, "undo the merge") {
		t.Errorf("ledger check --commit HEAD --since its base, on GitHub Actions = %d, stdout %q; want 1, saying %q", code, stdout, mendHosted)
	}

	if code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD", "--since", "grant"); code != 0 {
		t.Errorf("ledger check --commit HEAD --since the branch holding the merge = %d, %q; want 0, as what the base holds is judged already", code, stdout)
	}
}

// GitHub gives a branch pushed new a before of zeros: the check then judges
// the commit alone.
func TestTheCheckSinceZerosJudgesTheCommitAlone(t *testing.T) {
	t.Parallel()
	p := newPair(t)

	code, stdout, stderr := p.ledger("", "check", "--commit", "HEAD", "--since", "0000000000000000000000000000000000000000")

	if code != 0 || stdout != "" {
		t.Errorf("ledger check --commit HEAD --since zeros = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

// A push forced over the default branch gives a before that a fresh clone,
// as GitHub's checkout makes, doesn't hold: the check judges HEAD alone,
// exiting by it, and says the commits before it weren't judged one by one.
func TestTheCheckSinceACommitAForcePushTookAwayJudgesHEADAlone(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	now := filepath.Join(p.root, ".ledger", "now.md")
	write(t, now, "- the iPad key, pushed, then forced away\n")
	p.commit("pushed, then forced away")
	p.git("push", "-q", "origin", "main")
	before := p.commitID("HEAD")
	p.git("reset", "-q", "--hard", "HEAD^")
	write(t, now, "- the iPad key, pushed in its place\n")
	p.commit("pushed in its place")
	p.git("push", "-q", "--force", "origin", "main")
	clone := filepath.Join(t.TempDir(), "checkout")
	p.git("clone", "-q", "--no-local", "-b", "main", p.remote, clone)
	p.cd(clone)
	defer p.cd(p.root)
	p.setenv("GITHUB_ACTIONS", "true")

	code, stdout, stderr := p.ledger("", "check", "--commit", "HEAD", "--since", before)

	want := "--since " + before + " names no commit this clone holds, as after a push forced over it, so the commits before HEAD weren't judged one by one; the check judged HEAD alone"
	if code != 0 || stdout != "" || !strings.Contains(stderr, want) {
		t.Errorf("ledger check --commit HEAD --since a commit forced away = %d, stdout %q, stderr %q; want 0, saying %q", code, stdout, stderr, want)
	}
}

// On GitHub Actions no one can undo the merge the check judges, GitHub's
// own of a pull request, so the fix says how to mend it on a machine with
// Ledger's hooks.
func TestOnGitHubActionsAnUnrotatedMergeIsMendedOnAMachineWithTheHooks(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.grantCrossingARotate()
	tr.setenv("GITHUB_ACTIONS", "true")

	code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD")

	if code != 1 || !strings.Contains(stdout, crossingRefused) || !strings.Contains(stdout, mendHosted) || strings.Contains(stdout, "git reset") {
		t.Errorf("ledger check --commit HEAD of an unrotated merge on GitHub Actions = %d, %q; want 1, saying %q", code, stdout, mendHosted)
	}
}

// mendHosted is how the check on GitHub says to mend a merge that crossed
// access unrotated, as no one there can undo it.
const mendHosted = "on a machine with Ledger's hooks, merge the default branch into the pull request's branch, run ledger access rotate in the merge, commit it, and push the branch; " +
	"where the merge is on the default branch already, run ledger access rotate there, commit it, and push"

// With no origin/HEAD, as after git init -b trunk, a remote added and a
// push, github on asks origin which branch its HEAD names, and the workflow
// checks the pushes to trunk.
func TestGitHubOnChecksThePushesToTheBranchOriginsHEADNames(t *testing.T) {
	t.Parallel()
	f := newFlowOn(t, "trunk", "origin")
	f.commit("first")
	f.git("push", "-q", "origin", "trunk")
	f.withFakeGh()

	stdout := f.mustLedger("github", "on")

	if !strings.HasPrefix(stdout, "wrote "+workflowFile+", which checks each pull request, and each push to trunk,") ||
		!strings.Contains(f.read(workflowFile), "branches: [\"trunk\"]") {
		t.Errorf("ledger github on with trunk the default branch = %q, the workflow %q; want pushes to trunk checked", stdout, f.read(workflowFile))
	}
}

// Sam has joined and asked for access, which no one has granted yet: github
// on refuses, saying it needs a machine whose key opens the record, never
// sending Sam back to join.
func TestGitHubOnOnAMachineWithNoAccessSaysItNeedsOne(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.withFakeGh()
	clone := p.samsClone()

	p.asSam(func() {
		p.cd(clone)
		defer p.cd(p.root)
		code, stdout, stderr := p.ledger("", "github", "on", "--repo", "acme/shop")

		want := "ledger: ledger github on changes the access of GitHub checks, so needs a machine whose key opens the record, and no key here opens an access file in .ledger/access\n" +
			"fix: run it on a machine whose key opens the record; where you've asked for access from this one, run it here once your request is granted and you've pulled the grant\n"
		if code != 1 || stdout != "" || !strings.HasSuffix(stderr, want) || strings.Contains(stderr, "ledger join") {
			t.Errorf("ledger github on with no access here = %d, stdout %q, stderr %q; want 1, ending %q", code, stdout, stderr, want)
		}
		if status := p.gitAt(clone, "status", "--porcelain"); status != "" {
			t.Errorf("ledger github on with no access here left git status %q, want nothing changed", status)
		}
	})
}

// A secret someone deleted on GitHub already is as github off would leave
// it: off goes through, and says the secret is deleted.
func TestGitHubOffWithTheSecretGoneAlreadyGoesThrough(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	gh := p.withFakeGh()
	p.mustLedger("github", "on")
	p.commit("the check on GitHub")
	if err := os.RemoveAll(gh.secrets); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := p.ledger("", "github", "off")

	if code != 0 || !strings.Contains(stdout, "deleted the LEDGER_KEY secret of acme/shop\n") {
		t.Errorf("ledger github off with the secret gone already = %d, stdout %q, stderr %q; want 0, the secret deleted", code, stdout, stderr)
	}
}

// Ctrl-C, SIGTERM or SIGHUP while gh sets the secret stops github on: it
// takes the grant back, says so, and how to go on, and exits 130.
func TestGitHubOnStoppedSettingTheSecretTakesTheGrantBack(t *testing.T) {
	for _, signal := range []string{"INT", "TERM", "HUP"} {
		t.Run(signal, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			gh := p.withFakeGh()
			write(t, gh.interrupting, signal)

			code, stdout, stderr := p.ledger("", "github", "on")

			want := "ledger: interrupted while giving GitHub checks access and setting its secret; so took the access given to GitHub checks back, and nothing is written\n" +
				"fix: run ledger github on again\n"
			if code != 130 || stdout != "" || !strings.HasSuffix(stderr, want) {
				t.Errorf("ledger github on, sent SIG%s setting the secret = %d, stdout %q, stderr %q; want 130, nothing and %q", signal, code, stdout, stderr, want)
			}
			if status := p.git("status", "--porcelain"); status != "" {
				t.Errorf("ledger github on, sent SIG%s, left git status %q; want nothing changed", signal, status)
			}
		})
	}
}

// The check set up while the record was plain has no key: encrypt on says
// to run github on again, and github on then gives it one.
func TestEncryptOnWithTheCheckOnGitHubSetUpSaysToGiveItAKey(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), leeAndSam)
	f.mustLedger("key", "new", "lee")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	gh := f.withFakeGh()
	f.mustLedger("github", "on")
	f.commit("the check on GitHub")

	stdout := f.mustLedger("encrypt", "on")

	want := "then run ledger github on again, to give the check on GitHub a key of its own: set up while the record was plain, it reads no entries until it has one\n"
	if !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger encrypt on with the check on GitHub keyless = %q; want it to end %q", stdout, want)
	}
	f.commit("encrypted")
	if stdout := f.mustLedger("github", "on"); !strings.HasPrefix(stdout, "listed GitHub checks among the services") {
		t.Errorf("ledger github on once encrypted = %q; want GitHub checks listed and given a key", stdout)
	}
	if _, ok := gh.secret(t, "LEDGER_KEY"); !ok {
		t.Error("ledger github on once encrypted set no LEDGER_KEY secret")
	}
}

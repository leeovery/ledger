//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// service is a key made for a service, such as a check on GitHub: its
// public key, as ledger key new printed it, and the key file whole, as
// LEDGER_KEY gives it; and the machine it runs on, with no keys folder, no
// ledger.person and nothing of Ledger in its global git config until a
// command run there sets it up.
type service struct {
	public, private string
	config, global  string // the folder XDG_CONFIG_HOME names, and GIT_CONFIG_GLOBAL
}

// newService makes a key for a service, on a machine no one else uses.
func (p *pair) newService() service {
	p.t.Helper()
	folder := p.t.TempDir()
	s := service{config: p.t.TempDir(), global: filepath.Join(p.t.TempDir(), "gitconfig")}
	write(p.t, s.global, noMaintenance)
	p.setenv("XDG_CONFIG_HOME", folder)
	s.public = strings.Split(p.mustLedger("key", "new", "github"), "\n")[2]
	p.setenv("XDG_CONFIG_HOME", p.lee)
	s.private = read(p.t, filepath.Join(folder, "ledger", "keys", "github"))
	return s
}

// servicesID is the id ledger service add gave the service it listed, as
// it printed it.
func servicesID(t *testing.T, stdout string) string {
	t.Helper()
	_, after, ok := strings.Cut(stdout, ".ledger/people.toml, as ")
	id, _, _ := strings.Cut(after, ",")
	if !ok || len(id) != 6 || id[0] != 's' {
		t.Fatalf("ledger service add printed %q, want the service's id", stdout)
	}
	return id
}

// asService runs do on the service's machine, as a check on GitHub runs:
// with the service's key in LEDGER_KEY alone.
func (p *pair) asService(s service, do func()) {
	p.t.Helper()
	m := p.on(p.t)
	m.setenv("XDG_CONFIG_HOME", s.config)
	m.setenv("GIT_CONFIG_GLOBAL", s.global)
	m.setenv("LEDGER_KEY", s.private)
	saved := p.machine
	p.machine = m
	defer func() { p.machine = saved }()
	do()
}

// servicesClone is a clone of what Lee pushed, made as the service makes
// one, with no hooks: a check reads the record, and writes nothing.
func (p *pair) servicesClone(s service) string {
	p.t.Helper()
	clone := filepath.Join(p.t.TempDir(), "service")
	p.asService(s, func() { p.gitAt(p.root, "clone", "-q", "-b", "main", p.remote, clone) })
	return clone
}

// readsAll fails the test unless ledger check passes in the clone, made as
// the service makes one, run there with the service's key, and the clone
// then reads every line of the log plain, each of titles among them. The
// check's first run on the machine sets up Ledger's filter, and checks the
// record out again, opened.
func (p *pair) readsAll(s service, clone string, titles ...string) {
	p.t.Helper()
	p.asService(s, func() {
		p.cd(clone)
		defer p.cd(p.root)
		if code, stdout, stderr := p.ledger("", "check"); code != 0 {
			p.t.Errorf("ledger check in the service's clone = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
		}
	})
	log := read(p.t, filepath.Join(clone, logFile))
	if strings.Contains(log, "L1:") {
		p.t.Errorf("the service's clone reads the log as %q, want every line plain", log)
	}
	for _, title := range titles {
		if !strings.Contains(log, `"title":"`+title+`"`) {
			p.t.Errorf("the service's clone reads the log as %q, want it to hold %q", log, title)
		}
	}
}

func TestAServiceAddedOpensTheRecordWithLEDGER_KEYAloneAndRemovedOpensNothingAfter(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	checks := p.newService()

	stdout := p.mustLedger("service", "add", "GitHub checks", checks.public)
	id := servicesID(t, stdout)
	want := "listed GitHub checks among the services in .ledger/people.toml, as " + id + ", and staged it\n" +
		"locked the ring for GitHub checks, in .ledger/access/" + id + ", and staged it\n" +
		"next: commit .ledger/people.toml and .ledger/access/" + id + ", and push\n" +
		"the service opens the record with its private key in LEDGER_KEY, kept wherever it keeps its secrets\n"
	if stdout != want {
		t.Errorf("ledger service add = %q, want %q", stdout, want)
	}
	p.commit("GitHub checks given access")
	p.git("push", "-q", "origin", "main")
	if listed := p.mustLedger("access", "list"); !strings.Contains(listed, "GitHub checks (service) "+checks.public+"\n") {
		t.Errorf("ledger access list = %q, want GitHub checks marked as a service, with its key", listed)
	}
	clone := p.servicesClone(checks)
	p.readsAll(checks, clone, "first")

	stdout = p.mustLedger("service", "remove", "GitHub checks")
	key := newestKey(t, stdout)
	want = "removed .ledger/access/" + id + ", the access file of GitHub checks\n" +
		"made the project key " + key + ", and locked the ring again for Lee\n" +
		"staged .ledger/access/\n" +
		"marked GitHub checks as removed, on " + today() + ", in .ledger/people.toml, and staged it\n" +
		"next: commit .ledger/people.toml and .ledger/access/, and push\n" +
		"new lines seal with " + key + " here at once, and on other machines once it reaches the default branch\n"
	if stdout != want {
		t.Errorf("ledger service remove = %q, want %q", stdout, want)
	}
	p.commit("GitHub checks removed")
	if people := p.read(peopleFile); !strings.Contains(people, `{ id = "`+id+`", name = "GitHub checks", removed = `) {
		t.Errorf("the people file after ledger service remove reads %q, want the service's line kept, marked removed", people)
	}
	p.decide("after the service", "the-ipad-key", "")
	p.commit("a line after")
	p.git("push", "-q", "origin", "main")
	p.asService(checks, func() { p.gitAt(clone, "pull", "-q", "--ff-only") })
	if last := lastLine(read(t, filepath.Join(clone, logFile))); !strings.HasPrefix(last, "L1:"+key+":") {
		t.Errorf("the service's clone reads the line recorded after its removal as %q, want it sealed with %s", last, key)
	}
}

// F3xyxk, for a service: a service given access on one branch while main
// rotates is an access change, so the merge is refused until a rotate,
// after which the service's key opens what each side sealed (D3vqfn).
func TestAServiceGrantedCrossingARotateMergesOnlyOnceRotatedAndReadsBothSides(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	checks := p.newService()
	p.git("checkout", "-q", "-b", "service")
	p.mustLedger("service", "add", "GitHub checks", checks.public)
	p.commit("GitHub checks given access")
	p.decide("sealed on the branch", "the-ipad-key", "")
	p.commit("a line on the branch")
	p.git("checkout", "-q", "main")
	p.mustLedger("access", "rotate")
	p.commit("rotated")
	p.decide("sealed on main", "the-ipad-key", "")
	p.commit("a line on main")

	out, err := p.gitMay("merge", "-q", "--no-edit", "service")
	if err == nil || !strings.Contains(out, crossingRefused) {
		t.Fatalf("git merge of a service given access into a rotate = %v, %q; want pre-merge-commit to refuse it", err, out)
	}
	key := newestKey(t, p.mustLedger("access", "rotate"))
	if out, err := p.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge once rotated = %v, %q; want it through", err, out)
	}
	p.decide("after the merge", "the-ipad-key", "")
	p.commit("after the merge")
	p.git("push", "-q", "origin", "main")

	clone := p.servicesClone(checks)
	if last := p.git("cat-file", "blob", "HEAD:"+logFile); !strings.HasPrefix(lastLine(last), "L1:"+key+":") {
		t.Errorf("the line after the merge is stored as %q, want it sealed with the merge's key, %s", lastLine(last), key)
	}
	p.readsAll(checks, clone, "sealed on the branch", "sealed on main", "after the merge")
}

func TestAServiceIsNeverJoinedLeftOrNamedInAnEntry(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.mustLedger("service", "add", "GitHub checks", p.newService().public)
	p.commit("GitHub checks given access")

	refusals := map[string]struct {
		args []string
		want string
	}{
		"leave":      {[]string{"leave", "GitHub checks"}, "ledger: GitHub checks is a service, and only the people leave\n"},
		"access add": {[]string{"access", "add", "GitHub checks", p.samKey}, "ledger: GitHub checks is a service, whose access comes and goes with it\n"},
	}
	for name, r := range refusals {
		if code, _, stderr := p.ledger("", r.args...); code != 1 || !strings.HasPrefix(stderr, r.want) {
			t.Errorf("ledger %s = %d, stderr %q; want 1, opening %q", name, code, stderr, r.want)
		}
	}
	entry := `{"type":"decision","by":"GitHub checks","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"ipad","title":"t","text":"x"}`
	if code, _, stderr := p.ledger(entry, "add"); code != 1 || !strings.Contains(stderr, "by names GitHub checks, a service, which holds access and is named by no entry") {
		t.Errorf("ledger add by GitHub checks = %d, stderr %q; want it refused, naming the service", code, stderr)
	}
}

// The access reviewer's case: Sam and a service hold access, and a branch
// rotates while main removes the service. Its line kept, marked removed,
// the merge settles with a rotate, which leaves the service's access file
// out, so its key opens nothing recorded after (D3kx4v).
func TestAServiceRemovedOnMainWhileABranchRotatesSettlesWithARotate(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	audit := p.newService()
	id := servicesID(t, p.mustLedger("service", "add", "Nightly audit", audit.public))
	p.commit("Nightly audit given access")
	p.git("push", "-q", "origin", "main")
	clone := p.servicesClone(audit)
	p.readsAll(audit, clone, "first")
	p.git("checkout", "-q", "-b", "rotated")
	p.mustLedger("access", "rotate")
	p.commit("rotated")
	p.git("checkout", "-q", "main")
	p.mustLedger("service", "remove", "Nightly audit")
	p.commit("Nightly audit removed")

	if out, err := p.gitMay("merge", "-q", "--no-edit", "rotated"); err == nil {
		t.Fatalf("git merge of a rotate into a service's removal = %q, want it stopped for a rotate", out)
	}
	key := newestKey(t, p.mustLedger("access", "rotate"))
	if out, err := p.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge once rotated = %v, %q; want it through", err, out)
	}

	if people := p.read(peopleFile); strings.Count(people, id) != 1 || !strings.Contains(people, `name = "Nightly audit", removed = `) {
		t.Errorf("the people file after the merge reads %q, want Nightly audit listed once, marked removed", people)
	}
	if held := p.git("ls-files", ".ledger/access"); strings.Contains(held, id) {
		t.Errorf("the merge holds %q, want Nightly audit's access file out", held)
	}
	if code, stdout, stderr := p.ledger("", "check"); code != 0 {
		t.Errorf("ledger check after the merge = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
	p.decide("after the merge", "the-ipad-key", "")
	p.commit("after the merge")
	p.git("push", "-q", "origin", "main")
	p.asService(audit, func() { p.gitAt(clone, "pull", "-q", "--ff-only") })
	if last := lastLine(read(t, filepath.Join(clone, logFile))); !strings.HasPrefix(last, "L1:"+key+":") {
		t.Errorf("the service's clone reads the line recorded after the merge as %q, want it sealed with %s", last, key)
	}
}

// A service removed on main while another is added on a branch: the merge,
// settled with a rotate, lists both, the removed one still marked, and
// adding a service by its name brings that one back rather than listing a
// second (D3kx4v).
func TestAServiceRemovedOnMainWhileAnotherIsAddedOnABranchMergesWithBothLinesRight(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	audit, checks := p.newService(), p.newService()
	auditID := servicesID(t, p.mustLedger("service", "add", "Nightly audit", audit.public))
	p.commit("Nightly audit given access")
	p.git("checkout", "-q", "-b", "checks")
	checksID := servicesID(t, p.mustLedger("service", "add", "GitHub checks", checks.public))
	p.commit("GitHub checks given access")
	p.git("checkout", "-q", "main")
	p.mustLedger("service", "remove", "Nightly audit")
	p.commit("Nightly audit removed")

	if out, err := p.gitMay("merge", "-q", "--no-edit", "checks"); err == nil {
		t.Fatalf("git merge of a service added into another's removal = %q, want it stopped for a rotate", out)
	}
	p.mustLedger("access", "rotate")
	if out, err := p.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge once rotated = %v, %q; want it through", err, out)
	}

	people := p.read(peopleFile)
	removed, kept := `{ id = "`+auditID+`", name = "Nightly audit", removed = `, `{ id = "`+checksID+`", name = "GitHub checks" },`
	if strings.Count(people, auditID) != 1 || !strings.Contains(people, removed) || !strings.Contains(people, kept) {
		t.Errorf("the people file after the merge reads %q, want Nightly audit once, marked removed, and GitHub checks", people)
	}
	if held := p.git("ls-files", ".ledger/access"); strings.Contains(held, auditID) || !strings.Contains(held, checksID) {
		t.Errorf("the merge holds %q, want GitHub checks' access file, and Nightly audit's out", held)
	}
	stdout := p.mustLedger("service", "add", "nightly audit", p.newService().public)
	if back := servicesID(t, stdout); back != auditID || !strings.HasPrefix(stdout, "brought Nightly audit back among the services") {
		t.Errorf("ledger service add of a removed service's name = %q, want Nightly audit brought back, as %s", stdout, auditID)
	}
}

// A removed service brought back with a new key reads again what's recorded
// after, its line no longer marked, its id kept (D3kx4v).
func TestAServiceRemovedThenBroughtBackOpensWhatsRecordedAfter(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	id := servicesID(t, p.mustLedger("service", "add", "Nightly audit", p.newService().public))
	p.commit("Nightly audit given access")
	p.mustLedger("service", "remove", "Nightly audit")
	p.commit("Nightly audit removed")
	if code, _, stderr := p.ledger("", "service", "remove", "Nightly audit"); code != 1 || !strings.HasPrefix(stderr, "ledger: Nightly audit was removed already, on "+today()+"\n") {
		t.Errorf("ledger service remove of a service removed = %d, stderr %q; want it refused, saying so", code, stderr)
	}
	audit := p.newService()

	stdout := p.mustLedger("service", "add", "Nightly audit", audit.public)

	want := "brought Nightly audit back among the services in .ledger/people.toml, as " + id + ", and staged it\n" +
		"locked the ring for Nightly audit, in .ledger/access/" + id + ", and staged it\n"
	if !strings.HasPrefix(stdout, want) {
		t.Errorf("ledger service add of Nightly audit, removed = %q, want it opening %q", stdout, want)
	}
	if people := p.read(peopleFile); !strings.Contains(people, `{ id = "`+id+`", name = "Nightly audit" },`) {
		t.Errorf("the people file after bringing Nightly audit back reads %q, want its line, no longer marked", people)
	}
	p.commit("Nightly audit brought back")
	p.decide("after it came back", "the-ipad-key", "")
	p.commit("a line after")
	p.git("push", "-q", "origin", "main")
	p.readsAll(audit, p.servicesClone(audit), "first", "after it came back")
}

// A service's key never joins, nor keeps the record open: a fresh clone
// with LEDGER_KEY set to a service's key can't join as a person, and the
// last of the people's access files is never taken away beside a
// service's (D7nsx4, D9ns72).
func TestAServicesKeyNeitherJoinsNorCountsAsThePeoplesLastAccess(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	audit := p.newService()
	p.mustLedger("service", "add", "Nightly audit", audit.public)
	p.commit("Nightly audit given access")
	p.git("push", "-q", "origin", "main")
	clone := p.servicesClone(audit)
	p.readsAll(audit, clone, "first")

	var code int
	var stdout, stderr string
	p.asService(audit, func() {
		p.cd(clone)
		defer p.cd(p.root)
		code, stdout, stderr = p.ledger("", "join", "--name", "Pat")
	})
	want := "ledger: the keys here open no person's access file, only that of the service Nightly audit, and a service's key is never a person's\n" +
		"fix: join with a key of your own: unset LEDGER_KEY, which holds the service's key; then run ledger join again, which asks for access with your key, or one it makes\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger join, LEDGER_KEY a service's key = %d, stdout %q, stderr %q; want 1, nothing, and %q", code, stdout, stderr, want)
	}
	if people := read(t, filepath.Join(clone, filepath.FromSlash(peopleFile))); strings.Contains(people, "Pat") {
		t.Errorf("the clone's people file after a refused join reads %q, want no Pat", people)
	}
	if code, _, stderr := p.ledger("", "access", "remove", "Lee"); code != 1 || !strings.HasPrefix(stderr, "ledger: taking away the access file of Lee would leave none of the people's") {
		t.Errorf("ledger access remove Lee, Nightly audit holding access = %d, stderr %q; want it refused, as a service's access never counts", code, stderr)
	}
}

// noPersonKept is the refusal of a rotate in a merge that keeps the
// access of services alone, as each side took a person's away.
const noPersonKept = "ledger: the merge keeps none of the people's access files, as each side took away access the other kept, " +
	"and writing the services' alone would lock every person out of the record: " +
	"a service still holding access is no help, as its key may live only where no one can read it back, such as a repository's secret\n" +
	"fix: undo the merge with git merge --abort; give one of the people access again on one side, with ledger access add NAME KEY, and commit it; then merge again\n"

// The lockout merge: Lee, Sam and a service hold access. On a branch Lee
// takes Sam's away, while on main Sam takes Lee's, so the merge keeps the
// service's alone. Each person's machine, holding only its own key, is
// refused with a fix a person can follow, never told to leave the merge to
// a key that opens both sides, which only the service's does (D9ns72).
func TestAMergeKeepingOnlyAServicesAccessRefusesEachPersonWithAFixTheyCanFollow(t *testing.T) {
	t.Parallel()
	for name, takeSams := range map[string][]string{
		"access remove crossing access remove": {"access", "remove", "Sam"},
		"leave crossing access remove":         {"leave", "Sam"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			p.giveSam()
			p.mustLedger("service", "add", "Nightly audit", p.newService().public)
			p.commit("Nightly audit given access")
			p.git("push", "-q", "origin", "main")
			sams := p.samsClone()
			p.gitAt(sams, "config", "ledger.person", samID)
			p.git("checkout", "-q", "-b", "without-sam")
			p.mustLedger(takeSams...)
			p.commit("Sam's access taken")
			p.git("push", "-q", "origin", "without-sam")
			p.asSam(func() {
				p.cd(sams)
				defer p.cd(p.root)
				p.mustLedger("access", "remove", "Lee")
				p.gitAt(sams, "commit", "-q", "-m", "Lee's access taken")
				p.gitAt(sams, "push", "-q", "origin", "main")
			})

			p.git("checkout", "-q", "main")
			p.git("pull", "-q", "--ff-only", "origin", "main")
			if out, err := p.gitMay("merge", "-q", "--no-edit", "without-sam"); err == nil {
				t.Fatalf("git merge on Lee's machine of two sides each taking access = %q, want it stopped", out)
			}
			code, stdout, stderr := p.ledger("", "access", "rotate")
			if code != 1 || stdout != "" || stderr != noPersonKept {
				t.Errorf("ledger access rotate in the merge on Lee's machine = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, noPersonKept)
			}
			p.asSam(func() {
				p.gitAt(sams, "fetch", "-q", "origin")
				if out, _, err := p.gitMayAt(sams, "merge", "-q", "--no-edit", "origin/without-sam"); err == nil {
					t.Fatalf("git merge on Sam's machine of two sides each taking access = %q, want it stopped", out)
				}
				p.cd(sams)
				defer p.cd(p.root)
				code, stdout, stderr = p.ledger("", "access", "rotate")
			})
			if code != 1 || stdout != "" || stderr != noPersonKept {
				t.Errorf("ledger access rotate in the merge on Sam's machine = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, noPersonKept)
			}
		})
	}
}

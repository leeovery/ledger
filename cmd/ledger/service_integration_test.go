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
		"took GitHub checks out of the services in .ledger/people.toml, and staged it\n" +
		"next: commit .ledger/people.toml and .ledger/access/, and push\n" +
		"new lines seal with " + key + " here at once, and on other machines once it reaches the default branch\n"
	if stdout != want {
		t.Errorf("ledger service remove = %q, want %q", stdout, want)
	}
	p.commit("GitHub checks removed")
	if people := p.read(peopleFile); strings.Contains(people, id) {
		t.Errorf("the people file after ledger service remove reads %q, want the service's line gone", people)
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

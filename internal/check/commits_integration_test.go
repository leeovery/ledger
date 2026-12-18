//go:build integration

package check

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// specAndCode is a repository whose first commit after setting up, code,
// holds code alone, and whose next, signed, the spec keys, each by its full
// hash.
func specAndCode(t *testing.T) (r *repo, code, signed string) {
	t.Helper()
	r = newRepo(t, plainSettings)
	r.write("main.go", "package main\n")
	r.commit()
	code = r.commitID("HEAD")
	r.write(".ledger/specs/keys.md", "# Keys\n")
	r.commit()
	return r, code, r.commitID("HEAD")
}

// logReports are what the check of s reports of the log.
func (r *repo) logReports(s Subject) []Finding {
	r.t.Helper()
	return slices.DeleteFunc(r.check(s).Reports, func(f Finding) bool { return f.File != logPath })
}

// A sign-off's commit holding none of its specs is reported, as is a
// scrapping's, replacing a sign-off; a decision resting on the spec,
// naming the code it was built at, older than the spec, by commits, is not.
func TestCheckReportsASignOffsOrAScrappingsCommitHoldingNoneOfItsSpecs(t *testing.T) {
	r, code, signed := specAndCode(t)
	r.write(logPath, dec("D1", "title", q("Sign off specs/keys.md"), "specs", `["keys"]`, "commits", `["`+signed+`","`+code+`"]`)+
		dec("D2", "title", q("Keys at start"), "specs", `["keys"]`, "commits", `["`+code+`"]`)+
		dec("D3", "title", q("Sign off specs/keys.md"), "specs", `["keys"]`, "commits", `["`+signed+`"]`)+
		dec("D4", "title", q("No keys"), "text", q("Nothing is keyed. specs/keys.md is scrapped."), "replaces", `["D3"]`, "reason", q("changed-mind"),
			"commits", `["`+code+`"]`))
	r.commit()

	got := r.check(Commit("HEAD"))

	holdsNone := " holds none of the specs the decision signs off or scraps: it holds no specs/keys.md or specs/built/keys.md"
	want := []Finding{{File: logPath, Line: 1, Text: "commits " + code + holdsNone}, {File: logPath, Line: 4, Text: "commits " + code + holdsNone}}
	if got.Refused() || !reflect.DeepEqual(r.logReports(Commit("HEAD")), want) {
		t.Errorf("Check(HEAD) = problems %+v, reports %+v; want no problems, and the log's reports %+v: the sign-off's alone", got.Problems, got.Reports, want)
	}
}

// A commit the repository held once, as a branch pushed and since deleted
// and pruned, or a history rewritten, is reported, never refused.
func TestCheckReportsACommitTheRepositoryNoLongerHolds(t *testing.T) {
	r, _, _ := specAndCode(t)
	r.git("checkout", "-q", "-b", "spike")
	r.write("spike.go", "package main\n")
	r.commit()
	spike := r.commitID("HEAD")
	r.git("checkout", "-q", "main")
	r.write(logPath, dec("D1", "commits", `["`+spike+`"]`))
	r.commit()
	if got := r.logReports(Commit("HEAD")); len(got) != 0 {
		t.Fatalf("Check(HEAD) while the spike is held reports %+v, want nothing of the log", got)
	}
	r.git("branch", "-q", "-D", "spike")
	r.git("reflog", "expire", "--expire=now", "--all")
	r.git("gc", "-q", "--prune=now")

	got := r.check(Commit("HEAD"))

	want := []Finding{{File: logPath, Line: 1, Text: notHeld(spike)}}
	if got.Refused() || !reflect.DeepEqual(r.logReports(Commit("HEAD")), want) {
		t.Errorf("Check(HEAD) once the spike is gone = problems %+v, reports %+v; want no problems, and the log's reports %+v", got.Problems, got.Reports, want)
	}
}

func TestCheckInAShallowCloneReportsOnceThatItCantTestCommits(t *testing.T) {
	r, code, signed := specAndCode(t)
	r.write(logPath, dec("D1", "specs", `["keys"]`, "commits", `["`+code+`"]`)+dec("D2", "commits", `["`+signed+`"]`))
	r.commit()
	clone := filepath.Join(t.TempDir(), "clone")
	r.git("clone", "-q", "--depth", "1", "file://"+r.root, clone)
	p, err := project.Open(t.Context(), git.Repo{Runner: git.Exec{}, Dir: clone}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	got, err := Checker{Git: git.Exec{}, Migrations: migrate.Migrations()}.Check(t.Context(), p, Commit("HEAD"))

	reports := slices.DeleteFunc(got.Reports, func(f Finding) bool { return f.File != logPath })
	want := []Finding{{File: logPath, Text: shallowClone}}
	if err != nil || got.Refused() || !reflect.DeepEqual(reports, want) {
		t.Errorf("Check(HEAD) in a shallow clone = problems %+v, reports %+v, %v; want no problems, and the log's reports %+v alone", got.Problems, got.Reports, err, want)
	}
}

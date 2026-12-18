//go:build integration

package check

import (
	"reflect"
	"testing"
)

// renameHint is what the check reports of evidence ../access-design.md,
// which the subject lacks, as what words it, git having seen it renamed to
// docs/access.md.
func renameHint(what string) string {
	return "evidence ../access-design.md " + what + "; git saw it renamed to docs/access.md: if it moved there, record the move, " +
		"its said the heading of today's session file where the move is talked of: " +
		`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../access-design.md","to":"../docs/access.md"}`
}

// A rename git saw is a hint, in what it reports, whether the rename is
// in the working tree, staged, or committed; never the record.
func TestCheckNamesWhereGitSawMissingEvidenceRenamed(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write("access-design.md", "# Access\n\nWho may read the record, and how.\n")
	r.write(logPath, dec("D1", "evidence", `["../access-design.md"]`))
	r.commit()
	r.write("docs/.keep", "")
	r.git("mv", "access-design.md", "docs/access.md")

	for _, tt := range []struct {
		name    string
		subject Subject
		what    string
	}{
		{"the working tree", WorkingTree(), "is not in the working tree"},
		{"the index", Index(), "is not in the index"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := []Finding{{File: logPath, Line: 1, Text: renameHint(tt.what)}}
			if got := r.logReports(tt.subject); !reflect.DeepEqual(got, want) {
				t.Errorf("Check(%s) reports of the log %+v, want %+v", tt.name, got, want)
			}
		})
	}
	r.commit()
	want := []Finding{{File: logPath, Line: 1, Text: renameHint("is not in this commit")}}
	if got := r.logReports(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(HEAD), the rename committed, reports of the log %+v, want %+v", got, want)
	}
}

func TestCheckIsQuietOnceTheMoveIsRecorded(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write("access-design.md", "# Access\n\nWho may read the record, and how.\n")
	r.write(logPath, dec("D1", "evidence", `["../access-design.md"]`))
	r.commit()
	r.write("docs/.keep", "")
	r.git("mv", "access-design.md", "docs/access.md")
	r.write(logPath, r.read(logPath)+change("moved", "path", q("../access-design.md"), "to", q("../docs/access.md")))
	r.commit()

	got := r.check(Commit("HEAD"))

	if got.Refused() || len(r.logReports(Commit("HEAD"))) != 0 {
		t.Errorf("Check(HEAD), the move recorded = problems %+v, reports %+v; want nothing of the log", got.Problems, got.Reports)
	}
}

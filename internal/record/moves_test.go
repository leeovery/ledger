package record

import (
	"maps"
	"testing"
)

// moveOf is the moved entry moving from, a path, to to.
func moveOf(from, to string) Entry {
	return Entry{Type: TypeMoved, By: Claude, Path: from, To: to}
}

// commitMoveOf is the moved entry moving the commit from to to.
func commitMoveOf(from, to Commit) Entry {
	return Entry{Type: TypeMoved, By: Claude, Commit: from, To: string(to)}
}

// citing is a finding citing evidence and naming commits.
func citing(evidence string, commits ...Commit) Entry {
	return Entry{Type: TypeFinding, By: Claude, Text: "t", Known: KnownRead, Evidence: []string{evidence}, Commits: commits}
}

// logOf is entries as the lines of a log, in order, from line 1, each
// entry on its line, as ParseLog reads them.
func logOf(entries ...Entry) []Line {
	lines := make([]Line, len(entries))
	for i, e := range entries {
		e.line = i + 1
		lines[i] = Line{Num: i + 1, Entry: e}
	}
	return lines
}

func TestAMoveAppliesToWhatWasRecordedBeforeIt(t *testing.T) {
	tests := []struct {
		name string
		log  []Entry
		at   int // the line, from 1, of the entry whose evidence is read
		want string
	}{
		{"a file moved", []Entry{citing("../access-design.md"), moveOf("../access-design.md", "../docs/access.md")}, 1, "../docs/access.md"},
		{"a chain of moves, to its end", []Entry{citing("../a.md"), moveOf("../a.md", "../b.md"), moveOf("../b.md", "../c.md")}, 1, "../c.md"},
		{"a path cited again after a move left it, the file there now", []Entry{citing("../README.md"), moveOf("../README.md", "../docs/readme.md"), citing("../README.md")}, 3, "../README.md"},
		{"a move undone", []Entry{citing("../a.md"), moveOf("../a.md", "../b.md"), moveOf("../b.md", "../a.md")}, 1, "../a.md"},
		{"opposite moves merged from two branches, as two in a row", []Entry{citing("../a.md"), citing("../b.md"), moveOf("../a.md", "../b.md"), moveOf("../b.md", "../a.md")}, 2, "../a.md"},
		{"a move, evidence, then a move, for the earlier", []Entry{citing("../a.md"), moveOf("../a.md", "../b.md"), citing("../b.md"), moveOf("../b.md", "../c.md")}, 1, "../c.md"},
		{"a move, evidence, then a move, for the later", []Entry{citing("../a.md"), moveOf("../a.md", "../b.md"), citing("../b.md"), moveOf("../b.md", "../c.md")}, 3, "../c.md"},
		{"a merge putting a move before evidence, which it leaves", []Entry{moveOf("../a.md", "../b.md"), citing("../a.md")}, 2, "../a.md"},
		{"a file in a folder moved", []Entry{citing("../docs/keys/ipad.md"), moveOf("../docs/", "../guide/")}, 1, "../guide/keys/ipad.md"},
		{"a folder into a folder inside it, once", []Entry{citing("../docs/access.md"), moveOf("../docs/", "../docs/old/")}, 1, "../docs/old/access.md"},
		{"a file whose path only starts as the folder's does", []Entry{citing("../docsx/access.md"), moveOf("../docs/", "../guide/")}, 1, "../docsx/access.md"},
		{"a folder's move, then its file's own", []Entry{citing("../docs/access.md"), moveOf("../docs/", "../guide/"), moveOf("../guide/access.md", "../access.md")}, 1, "../access.md"},
		{"a file that became a research report, moving no further", []Entry{citing("../survey.md"), moveOf("../survey.md", "R8"), moveOf("R8", "../r8.md")}, 1, "R8"},
		{"evidence not written plainly, matched as it reads from the root", []Entry{citing("./notes.md"), moveOf("notes.md", "history/notes.md")}, 1, "history/notes.md"},
		{"a web address", []Entry{citing("https://example.com/a.md"), moveOf("../a.md", "../b.md")}, 1, "https://example.com/a.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := logOf(tt.log...)

			got := MovesOf(lines).Evidence(lines[tt.at-1].Entry)[0].Now

			if got != tt.want {
				t.Errorf("Evidence(line %d) = %q, want %q", tt.at, got, tt.want)
			}
		})
	}
}

func TestEvidenceNotYetWrittenIsAfterEveryMove(t *testing.T) {
	m := MovesOf(logOf(citing("../a.md"), moveOf("../a.md", "../b.md")))

	if got := m.Evidence(citing("../a.md"))[0].Now; got != "../a.md" {
		t.Errorf("Evidence(a new entry citing ../a.md) = %q, want it as it is", got)
	}
}

func TestACommitIsReadThroughTheMovesAfterIt(t *testing.T) {
	lines := logOf(citing("../a.md", gone), commitMoveOf(gone, spec), citing("../a.md", spec), commitMoveOf(spec, built))
	m := MovesOf(lines)

	for at, want := range map[int]Commit{1: built, 3: built} {
		if got := m.Commits(lines[at-1].Entry)[0].Now; got != string(want) {
			t.Errorf("Commits(line %d) = %s, want %s", at, got, want)
		}
	}
	after := logOf(commitMoveOf(gone, spec), citing("../a.md", gone))
	if got := MovesOf(after).Commits(after[1].Entry)[0].Now; got != string(gone) {
		t.Errorf("Commits() of a line after the commit's move = %s, want %s, as recorded", got, gone)
	}
}

func TestChangedMapsEachRecordedValueAMoveChangedToWhereItIsNow(t *testing.T) {
	lines := logOf(Entry{Type: TypeFinding, Evidence: []string{"../a.md", "../c.md"}, Commits: []Commit{gone, code}},
		moveOf("../a.md", "../b.md"), commitMoveOf(gone, spec))

	got := MovesOf(lines).Changed(lines[0].Entry)

	want := map[string]string{"../a.md": "../b.md", string(gone): string(spec)}
	if !maps.Equal(got, want) {
		t.Errorf("Changed() = %v, want %v", got, want)
	}
}

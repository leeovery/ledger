package record

import (
	"maps"
	"testing"
)

// moveOf is the moved entry moving from, a path or a research report's
// id, to to.
func moveOf(from, to string) Entry {
	return Entry{Type: TypeMoved, By: Claude, Path: from, To: to}
}

// commitMove is the moved entry moving the commit from to to.
func commitMove(from, to Commit) Entry {
	return Entry{Type: TypeMoved, By: Claude, Commit: from, To: string(to)}
}

// movesOf are the moves entries make, in order, as lines of the log.
func movesOf(entries ...Entry) Moves {
	lines := make([]Line, len(entries))
	for i, e := range entries {
		lines[i] = Line{Num: i + 1, Entry: e}
	}
	return MovesOf(lines)
}

func TestMovesFollowAPathToWhereItIsNow(t *testing.T) {
	tests := []struct {
		name     string
		moves    Moves
		evidence string
		want     string
	}{
		{"a path no move names", movesOf(moveOf("../a.md", "../b.md")), "../c.md", "../c.md"},
		{"a file moved", movesOf(moveOf("../access-design.md", "../docs/access.md")), "../access-design.md", "../docs/access.md"},
		{"a chain of moves, to its end", movesOf(moveOf("../a.md", "../b.md"), moveOf("../b.md", "../c.md")), "../a.md", "../c.md"},
		{"a chain recorded out of order, as two branches merged", movesOf(moveOf("../b.md", "../c.md"), moveOf("../a.md", "../b.md")), "../a.md", "../c.md"},
		{"a file in a folder moved", movesOf(moveOf("../docs/", "../guide/")), "../docs/access.md", "../guide/access.md"},
		{"a file deep in a folder moved", movesOf(moveOf("../docs/", "../guide/")), "../docs/keys/ipad.md", "../guide/keys/ipad.md"},
		{"a file whose path only starts as the folder's does", movesOf(moveOf("../docs/", "../guide/")), "../docsx/access.md", "../docsx/access.md"},
		{"a file of a folder moved, then moved on its own", movesOf(moveOf("../docs/", "../guide/"), moveOf("../guide/access.md", "../access.md")), "../docs/access.md", "../access.md"},
		{"a file's own move over its folder's", movesOf(moveOf("../docs/", "../guide/"), moveOf("../docs/access.md", "../access.md")), "../docs/access.md", "../access.md"},
		{"a file that became a research report", movesOf(moveOf("../survey.md", "R8")), "../survey.md", "R8"},
		{"a file in .ledger/ moved", movesOf(moveOf("history/a.md", "history/b.md")), "history/a.md", "history/b.md"},
		{"one move recorded twice, as two branches both made it", movesOf(moveOf("../a.md", "../b.md"), moveOf("../a.md", "../b.md")), "../a.md", "../b.md"},
		{"a web address", movesOf(moveOf("../a.md", "../b.md")), "https://example.com/a.md", "https://example.com/a.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.moves.Path(tt.evidence); got != tt.want {
				t.Errorf("Path(%q) = %q, want %q", tt.evidence, got, tt.want)
			}
		})
	}
}

// Two branches can each record a move that, merged, makes a loop: a read
// still ends.
func TestMovesThatLoopStillEnd(t *testing.T) {
	m := movesOf(moveOf("../a.md", "../b.md"), moveOf("../b.md", "../a.md"))

	if _, looped := m.followPath("../a.md"); !looped {
		t.Errorf("followPath(../a.md) through a loop of moves = not looped, want looped")
	}
	commits := movesOf(commitMove(gone, spec), commitMove(spec, gone))
	if _, looped := commits.followCommit(gone); !looped {
		t.Errorf("followCommit(%s) through a loop of moves = not looped, want looped", gone)
	}
}

func TestMovesFollowACommitToWhereItIsNow(t *testing.T) {
	m := movesOf(commitMove(gone, spec), commitMove(spec, built))

	if got := m.Commit(gone); got != built {
		t.Errorf("Commit(%s) = %s, want %s, the chain's end", gone, got, built)
	}
	if got := m.Commit(code); got != code {
		t.Errorf("Commit(%s), a commit no move names = %s, want it as it is", code, got)
	}
}

func TestChangedMapsEachRecordedValueAMoveChangesToWhereItIsNow(t *testing.T) {
	m := movesOf(moveOf("../a.md", "../b.md"), commitMove(gone, spec))
	e := Entry{Evidence: []string{"../a.md", "../c.md"}, Commits: []Commit{gone, code}}

	got := m.Changed(e)

	want := map[string]string{"../a.md": "../b.md", string(gone): string(spec)}
	if !maps.Equal(got, want) {
		t.Errorf("Changed() = %v, want %v", got, want)
	}
}

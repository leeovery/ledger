package record

import (
	"slices"
	"strings"
	"testing"
)

func TestHistoryNamesAQuestionsPartsInTheOrderMade(t *testing.T) {
	w := newWorld(t)
	w.must(
		question(),                                // Q1
		question("part_of", "Q1"),                 // Q2
		question(),                                // Q3
		question("part_of", "Q1"),                 // Q4
		question("part_of", "Q2"),                 // Q5, part of a part
		question("part_of", "Q3"),                 // Q6
		question("part_of", "Q1", "area", "keys"), // Q7, in another area
	)
	s := w.state()

	tests := []struct {
		id   ID
		want []ID
	}{
		{id: "Q1", want: ids2("Q2", "Q4", "Q7")},
		{id: "Q2", want: ids2("Q5")},
		{id: "Q4", want: nil},
	}
	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			if got := w.history(s, tt.id).Parts; !slices.Equal(got, tt.want) {
				t.Errorf("History(%s).Parts = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestTreeListsEachPartUnderItsParent(t *testing.T) {
	w := newWorld(t)
	w.must(
		question(),                // Q1
		question("part_of", "Q1"), // Q2
		question(),                // Q3, answered
		question("part_of", "Q1"), // Q4
		question("part_of", "Q2"), // Q5, part of a part
		question("part_of", "Q3"), // Q6, its parent answered
		question("area", "keys"),  // Q7, in another area
		question("part_of", "Q7"), // Q8, its parent in another area
		question("part_of", "Q1"), // Q9, answered
		change("answer", "id", "Q3", "dropped", "d"),
		change("answer", "id", "Q9", "dropped", "d"),
	)

	got := drawn(questionsIn(t, w.state(), "ipad").Tree())

	if want := "Q1(Q2(Q5) Q4) Q6 Q8"; got != want {
		t.Errorf("Tree() = %s, want %s: parts under their parents in the order made, those whose parent isn't shown at the top", got, want)
	}
}

func TestTreeFollowsARetag(t *testing.T) {
	w := newWorld(t)
	w.must(
		question(), // Q1
		question("part_of", "Q1", "area", "keys"), // Q2, retagged into its parent's area
		question("area", "keys"),                  // Q3, retagged into its part's area
		question("part_of", "Q3"),                 // Q4
		retag("ids", ids("Q2", "Q3"), "area", "ipad"),
	)

	got := drawn(questionsIn(t, w.state(), "ipad").Tree())

	if want := "Q1(Q2) Q3(Q4)"; got != want {
		t.Errorf("Tree() after a retag = %s, want %s: each part under its parent in the area it is in now", got, want)
	}
}

func TestTreeShowsEachQuestionOfALoop(t *testing.T) {
	w := newWorld(t)
	w.raw(question("id", "Q1", "date", "2026-12-01", "part_of", "Q2"))
	w.raw(question("id", "Q2", "date", "2026-12-01", "part_of", "Q1"))
	w.raw(question("id", "Q3", "date", "2026-12-01"))

	got := drawn(questionsIn(t, w.state(), "ipad").Tree())

	if want := "Q3 Q1(Q2)"; got != want {
		t.Errorf("Tree() of a loop = %s, want %s", got, want)
	}
}

// questionsIn is the questions part of area a's view.
func questionsIn(t *testing.T, s *State, a Area) ViewPart {
	t.Helper()
	v, err := s.AreaView(a)
	if err != nil {
		t.Fatalf("AreaView(%s) error = %v", a, err)
	}
	for _, p := range v.Parts {
		if p.Kind.MadeBy == TypeQuestion {
			return p
		}
	}
	t.Fatalf("AreaView(%s) has no questions part", a)
	return ViewPart{}
}

// drawn is a tree as its ids, each branch's parts in brackets after it.
func drawn(tree []Branch) string {
	out := make([]string, len(tree))
	for i, b := range tree {
		out[i] = string(b.History.Entry.ID)
		if len(b.Parts) > 0 {
			out[i] += "(" + drawn(b.Parts) + ")"
		}
	}
	return strings.Join(out, " ")
}

package record

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The commits the world's repository holds, in commitsWorld: spec holds the
// spec keys, live, and built the built spec keys; code holds neither.
const (
	spec  Commit = "5f824a1c0ffee0d4e5a6b7c8d9e0f1a2b3c4d5e6"
	built Commit = "8f9887fbadc0de0d4e5a6b7c8d9e0f1a2b3c4d5e"
	code  Commit = "db8cbf3feedface4e5a6b7c8d9e0f1a2b3c4d5e6"
	// gone is a full hash the repository doesn't hold.
	gone Commit = "1bfe740deadbeef4e5a6b7c8d9e0f1a2b3c4d5e6"
	// billing is a commit holding another spec, billing, where a test gives
	// the repository it.
	billing Commit = "b111aa9badc0de0d4e5a6b7c8d9e0f1a2b3c4d5e"
)

// commitsWorld is a world whose repository holds spec, built and code.
func commitsWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.files.commits = map[Commit][]string{
		spec:  {".ledger/specs/keys.md"},
		built: {".ledger/specs/built/keys.md"},
		code:  {"cmd/fumi/keys.go"},
	}
	w.files.text["specs/keys.md"] = "# Keys\n"
	return w
}

func TestAddStoresEachCommitByItsFullHash(t *testing.T) {
	w := commitsWorld(t)

	e, err := w.add(dec("commits", ids(string(spec[:7]), string(code))))

	want := `"commits":["` + string(spec) + `","` + string(code) + `"]`
	if err != nil || !slices.Equal(e.Commits, []Commit{spec, code}) || !strings.Contains(string(w.log.text), want) {
		t.Errorf("add(a short commit and a full one) = %v, %v, writing %q; want both stored in full, as %s", e.Commits, err, w.log.text, want)
	}
}

func TestAddStoresACommitGivenTwiceOnceInTheOrderGiven(t *testing.T) {
	w := commitsWorld(t)

	e, err := w.add(dec("commits", ids(string(code), string(spec[:7]), string(code[:9]), string(spec))))

	if err != nil || !slices.Equal(e.Commits, []Commit{code, spec}) {
		t.Errorf("add(two commits, each given short and in full) = %v, %v; want %v, each once, first first", e.Commits, err, []Commit{code, spec})
	}
}

func TestAddRefusesACommitTheRepositoryDoesntHoldNamingIt(t *testing.T) {
	w := commitsWorld(t)

	_, err := w.add(finding("commits", ids(string(spec), "c0ffee1")))

	want := "new entry: commits c0ffee1 names no commit this repository holds: give one by its hash, long enough to name only it"
	if err == nil || err.Error() != want {
		t.Errorf("add(a commit the repository lacks) error = %v, want %q", err, want)
	}
	if len(w.log.text) != 0 {
		t.Errorf("a refused add wrote %q", w.log.text)
	}
}

// In a shallow clone, a commit it lacks may be one older than the history
// it fetched, not a wrong hash.
func TestAddInAShallowCloneSaysACommitItLacksMayBeBeyondItsHistory(t *testing.T) {
	w := commitsWorld(t)
	w.files.shallow = true

	_, err := w.add(finding("commits", ids("c0ffee1")))

	want := "new entry: commits c0ffee1 names no commit this repository holds, but it is a shallow clone, " +
		"so the commit may be older than the history it fetched: git fetch --unshallow fetches the rest"
	if err == nil || err.Error() != want {
		t.Errorf("add(a commit a shallow clone lacks) error = %v, want %q", err, want)
	}
}

func TestCommitsAreOnADecisionAFindingAnExperimentAProgressAndANoteAlone(t *testing.T) {
	w := commitsWorld(t)
	w.must(dec(), designed())
	commits := ids(string(code))
	for _, o := range []obj{
		dec("commits", commits), finding("commits", commits), designed("commits", commits),
		change("progress", "id", "E1", "status", "running", "commits", commits), change("note", "id", "D1", "text", "built", "commits", commits),
	} {
		if _, err := w.add(o); err != nil {
			t.Errorf("add(%s) error = %v, want the commits taken", o["type"], err)
		}
	}
	for _, o := range []obj{
		question("commits", commits), change("agree", "ids", ids("D1"), "commits", commits),
		change("answer", "id", "Q1", "dropped", "d", "commits", commits), retag("ids", ids("D1"), "commits", commits),
	} {
		if _, err := w.add(o); err == nil || !strings.Contains(err.Error(), "unknown field commits") {
			t.Errorf("add(%s with commits) error = %v, want commits refused as a field it doesn't hold", o["type"], err)
		}
	}
}

func TestPlacesRefusesACommitTheLineHoldsShort(t *testing.T) {
	l := NewLine(4, Entry{Commits: []Commit{spec, "5f824a1", "HEAD"}})

	got := errorTexts(Places(l, func(string) bool { return false }))

	want := []string{
		`.ledger/record.jsonl:4: commits must each be a commit's full hash, as ledger add writes it, not "5f824a1"`,
		`.ledger/record.jsonl:4: commits must each be a commit's full hash, as ledger add writes it, not "HEAD"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Places() = %q, want %q", got, want)
	}
}

func TestUnheldNamesACommitTheRepositoryDoesntHold(t *testing.T) {
	w := commitsWorld(t)
	l := NewLine(2, Entry{Type: TypeFinding, Commits: []Commit{code, gone}})

	got := unheldTexts(t, []Line{l}, w.files)

	want := []string{".ledger/record.jsonl:2: " + notHeld(string(gone), gone)}
	if !slices.Equal(got, want) {
		t.Errorf("Unheld() = %q, want %q", got, want)
	}
}

// notHeld is what Unheld says of a commit, named so, the repository doesn't
// hold, where it is now: with the move that maps it to the commit a history
// rewrite put in its place.
func notHeld(named string, now Commit) string {
	return "commits " + named + " names a commit this repository doesn't hold: if a history rewrite replaced it, record the move to the commit " +
		"that took its place, with said as the heading of today's session file where the rewrite is talked of: " +
		`ledger add {"type":"moved","by":"Claude","said":"<heading>","commit":"` + string(now) + `","to":"<new commit>"}`
}

// unheldTexts are the problems Unheld finds with the commits of lines.
func unheldTexts(t *testing.T, lines []Line, repo Commits) []string {
	t.Helper()
	found, err := Unheld(t.Context(), lines, SpecsTested(lines), Moves{}, repo)
	if err != nil {
		t.Fatalf("Unheld() error = %v", err)
	}
	return errorTexts(found)
}

// However many lines name commits and specs, the repository is asked once,
// and each thing once; a commit not in its form, never.
func TestUnheldAsksTheRepositoryOnceForEveryLine(t *testing.T) {
	w := commitsWorld(t)
	signOff := Entry{Type: TypeDecision, Title: "Sign off specs/keys.md", Specs: []SpecName{"keys"}, Commits: []Commit{spec}}
	lines := []Line{NewLine(1, signOff), NewLine(2, signOff), NewLine(3, Entry{Type: TypeNote, Commits: []Commit{code, "HEAD", spec}})}

	found := unheldTexts(t, lines, w.files)

	want := [][]Object{{{Commit: spec}, {spec, ".ledger/specs/keys.md"}, {spec, ".ledger/specs/built/keys.md"}, {Commit: code}}}
	if len(found) != 0 || !reflect.DeepEqual(w.files.asked, want) {
		t.Errorf("Unheld() = %q, asking the repository %v; want nothing found, asking %v, and nothing of HEAD, which Places refuses", found, w.files.asked, want)
	}
}

// Only a sign-off's or a scrapping's commits must hold one of its specs:
// any other decision naming specs, as one resting on a spec, names its code
// by commits, which may be older than the spec, and a decision worded as a
// sign-off or a scrapping, but not one, is held to no spec either.
func TestASignOffsOrAScrappingsCommitHoldsItsSpecLiveOrBuilt(t *testing.T) {
	const (
		signOff   = "Sign off specs/keys.md"
		holdsNone = " holds none of the specs the decision signs off or scraps: it holds no specs/keys.md or specs/built/keys.md"
	)
	keys := []SpecName{"keys"}
	// signed and scrapped are the practice's own examples, as ledger agent
	// spec gives them.
	signed := Entry{Type: TypeDecision, ID: "D6wn3t", Title: "Sign off specs/billing.md", Text: "Sam signed off specs/billing.md, having read it.",
		Specs: []SpecName{"billing"}, Commits: []Commit{billing}}
	scrapped := func(c Commit) Entry {
		return Entry{Type: TypeDecision, ID: "D9qb3s", Title: "No billing", Text: "The product is free; nothing is billed. specs/billing.md is scrapped.",
			Replaces: []ID{"D7k2mx", "D4hq9r", "D6wn3t"}, Reason: "changed-mind", Commits: []Commit{c}}
	}
	tests := []struct {
		name string
		log  []Entry
		want []string
	}{
		{"the practice's sign-off, its commit holding the spec live", []Entry{signed}, nil},
		{"the practice's sign-off, its commit holding neither", []Entry{{Type: TypeDecision, Title: "Sign off specs/billing.md",
			Text: "Sam signed off specs/billing.md, having read it.", Specs: []SpecName{"billing"}, Commits: []Commit{code}}},
			[]string{".ledger/record.jsonl:1: commits " + string(code) + " holds none of the specs the decision signs off or scraps: " +
				"it holds no specs/billing.md or specs/built/billing.md"}},
		{"a sign-off's commit holding it built", []Entry{{Type: TypeDecision, Title: signOff, Specs: keys, Commits: []Commit{built}}}, nil},
		{"a sign-off's commit holding neither", []Entry{{Type: TypeDecision, Title: signOff, Specs: keys, Commits: []Commit{spec, code}}},
			[]string{".ledger/record.jsonl:1: commits " + string(code) + holdsNone}},
		{"a sign-off of one of two specs, its commit holding the other alone",
			[]Entry{{Type: TypeDecision, Title: signOff, Specs: []SpecName{"billing", "keys"}, Commits: []Commit{billing}}},
			[]string{".ledger/record.jsonl:1: commits " + string(billing) + holdsNone}},
		{"the practice's scrapping, its commit holding the spec", []Entry{signed, scrapped(billing)}, nil},
		{"the practice's scrapping, its commit holding neither", []Entry{signed, scrapped(code)},
			[]string{".ledger/record.jsonl:2: commits " + string(code) + " holds none of the specs the decision signs off or scraps: " +
				"it holds no specs/billing.md or specs/built/billing.md"}},
		{"a sign-off worded otherwise, as \"is signed off as it stands\"",
			[]Entry{{Type: TypeDecision, Title: "Pages and specs signed off, unread", Text: "The spec specs/keys.md is signed off as it stands.", Specs: keys, Commits: []Commit{code}}}, nil},
		{"a decision saying a draft is scrapped, which replaces no sign-off",
			[]Entry{{Type: TypeDecision, Title: "Keys", Text: "specs/keys.md stays; the old draft is scrapped.", Specs: keys, Commits: []Commit{code}}}, nil},
		{"a decision resting on the spec, its code committed before it", []Entry{{Type: TypeDecision, Title: "Keys at start", Specs: keys, Commits: []Commit{code}}}, nil},
		{"a decision naming no specs", []Entry{{Type: TypeDecision, Commits: []Commit{code}}}, nil},
		{"a finding naming specs", []Entry{{Type: TypeFinding, Specs: keys, Commits: []Commit{code}}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := commitsWorld(t)
			w.files.commits[billing] = []string{".ledger/specs/billing.md"}
			lines := make([]Line, len(tt.log))
			for i, e := range tt.log {
				lines[i] = NewLine(i+1, e)
			}

			got := unheldTexts(t, lines, w.files)

			if !slices.Equal(got, tt.want) {
				t.Errorf("Unheld() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A commit not in its form is never tested, so a line naming only such is
// none a check tests; and a spec not in its form, as one holding a newline,
// is asked nothing of.
func TestOnlyCommitsAndSpecsInTheirFormAreTested(t *testing.T) {
	w := commitsWorld(t)
	malformed := NewLine(1, Entry{Type: TypeFinding, Commits: []Commit{"5f824a1", "HEAD"}})
	signOff := NewLine(2, Entry{Type: TypeDecision, Title: "Sign off specs/keys.md", Specs: []SpecName{"keys\nmore", "keys"}, Commits: []Commit{spec}})

	tested := CommitsTested([]Line{malformed, signOff})
	found := unheldTexts(t, tested, w.files)

	want := [][]Object{{{Commit: spec}, {spec, ".ledger/specs/keys.md"}, {spec, ".ledger/specs/built/keys.md"}}}
	if len(tested) != 1 || tested[0].Num != 2 || len(found) != 0 || !reflect.DeepEqual(w.files.asked, want) {
		t.Errorf("CommitsTested() = %v, Unheld() = %q, asking %v; want line 2 alone, nothing found, asking %v", tested, found, w.files.asked, want)
	}
}

// The state tests the commits of an entry in force, and of a note on one,
// and of one out of force none, as D71 does evidence.
func TestTheCommitsOfAnEntryOutOfForceAreHistory(t *testing.T) {
	w := commitsWorld(t)
	w.files.commits[gone] = nil
	w.must(
		dec("commits", ids(string(gone))),
		change("note", "id", "D1", "text", "built", "commits", ids(string(gone))),
		dec("commits", ids(string(gone))),
		change("note", "id", "D2", "text", "built", "commits", ids(string(gone))),
		dec("replaces", ids("D2"), "reason", "changed-mind"),
	)
	delete(w.files.commits, gone)
	s := w.state()

	got := unheldTexts(t, s.CommitsTested(s.lines), w.files)

	want := []string{
		".ledger/record.jsonl:1: " + notHeld(string(gone), gone),
		".ledger/record.jsonl:2: " + notHeld(string(gone), gone),
	}
	if !slices.Equal(got, want) {
		t.Errorf("Unheld() of the lines tested = %q, want %q: D1 and its note, in force, alone", got, want)
	}
}

func TestACommitIsShownByItsFirstTwelveCharacters(t *testing.T) {
	if got := spec.Short(); got != "5f824a1c0ffe" {
		t.Errorf("Short() = %q, want %q", got, "5f824a1c0ffe")
	}
}

package record

import (
	"path"
	"slices"
)

// SignedOff is the decision that signs off the spec at file, a path from
// .ledger/, live or built: the latest decision in force naming it, by its
// name, in its specs (D2raru). The decision's own words say at which commit
// and whether it was read; this reads neither.
func (s *State) SignedOff(file string) (ID, bool) {
	name, ok := SpecNameOf(file)
	if !ok {
		return "", false
	}
	signing := s.pick(func(id ID) bool {
		e, _ := s.entry(id)
		return e.Type == TypeDecision && s.InForce(id) && slices.Contains(e.Specs, name)
	})
	if len(signing) == 0 {
		return "", false
	}
	return signing[len(signing)-1], true
}

// SignOff is the spec e signs off, and whether it signs one off: e is a
// decision titled as the practice writes a sign-off, "Sign off
// specs/<name>.md", naming <name> in its specs.
func SignOff(e Entry) (SpecName, bool) {
	if e.Type != TypeDecision {
		return "", false
	}
	at := slices.IndexFunc(e.Specs, func(n SpecName) bool { return e.Title == "Sign off "+n.Live() })
	if at < 0 {
		return "", false
	}
	return e.Specs[at], true
}

// SpecsTested are the specs the commits of the entry on each of lines, the
// whole log in order, must hold one of, live or built, by its line
// (D4cez8): a sign-off's, the spec it signs off, as SignOff reads it; and a
// scrapping's, a decision with commits that replaces a sign-off, the spec
// of each sign-off it replaces. Any other entry's commits are only held.
func SpecsTested(lines []Line) map[int][]SpecName {
	signedOff := make(map[ID]SpecName)
	out := make(map[int][]SpecName)
	for _, l := range lines {
		e := l.Entry
		if n, ok := SignOff(e); ok {
			signedOff[e.ID] = n
			out[l.Num] = []SpecName{n}
			continue
		}
		if e.Type != TypeDecision || len(e.Commits) == 0 {
			continue
		}
		for _, id := range e.Replaces {
			if n, ok := signedOff[id]; ok && !slices.Contains(out[l.Num], n) {
				out[l.Num] = append(out[l.Num], n)
			}
		}
	}
	return out
}

// SpecObjects are each of specs, live and built, as the commit c would hold
// it: none for a spec not in its form, which Places refuses.
func SpecObjects(c Commit, specs []SpecName) []Object {
	var out []Object
	for _, n := range specs {
		if n.formError() == nil {
			out = append(out, Object{c, path.Join(Dir, n.Live())}, Object{c, path.Join(Dir, n.Built())})
		}
	}
	return out
}

// HoldsASpec reports whether the commit c holds one of specs, live or
// built, as held says what the repository holds of SpecObjects.
func HoldsASpec(c Commit, specs []SpecName, held map[Object]bool) bool {
	return slices.ContainsFunc(SpecObjects(c, specs), func(o Object) bool { return held[o] })
}

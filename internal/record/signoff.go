package record

import (
	"path"
	"regexp"
	"slices"
)

// SignedOff is the decision that signs off the spec at file, a path from
// .ledger/, live or built: the latest decision in force that signs it off,
// as SignsOff reads it (D2raru). The decision's own words say at which
// commit and whether it was read; this reads neither.
func (s *State) SignedOff(file string) (ID, bool) {
	name, ok := SpecNameOf(file)
	if !ok {
		return "", false
	}
	signing := s.pick(func(id ID) bool {
		e, _ := s.entry(id)
		return s.InForce(id) && slices.Contains(e.Specs, name) && SignsOff(e)
	})
	if len(signing) == 0 {
		return "", false
	}
	return signing[len(signing)-1], true
}

// SignsOff reports whether e is a decision that signs off or scraps one of
// the specs it names: its title or text says so of the spec, named by its
// path, as the practice writes a sign-off, "Sign off specs/<name>.md" and
// "signed off specs/<name>.md", and a scrapping, "specs/<name>.md is
// scrapped". A word alone, as "a sign-off gives its commit", is none, nor
// a decision naming a spec it rests on. Only a sign-off's or a scrapping's
// commits must hold one of its specs (D4cez8).
func SignsOff(e Entry) bool {
	if e.Type != TypeDecision {
		return false
	}
	return slices.ContainsFunc(e.Specs, func(n SpecName) bool {
		says := signsOff(n)
		return says.MatchString(e.Title) || says.MatchString(e.Text)
	})
}

// signsOff reads a title or a text that says the spec n was signed off or
// scrapped, the spec named by its path.
func signsOff(n SpecName) *regexp.Regexp {
	at := regexp.QuoteMeta(n.Live())
	return regexp.MustCompile(`(?is)\bsign(s|ed)?[ -]off ` + at + `\b|` + at + `\b.*\bscrap(s|ped)\b`)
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

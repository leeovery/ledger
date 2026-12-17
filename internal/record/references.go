package record

import "fmt"

// Reports are the research reports there are, by number: R6 exists where
// .ledger/research/ holds a file named 06-, then anything.
type Reports struct {
	numbers map[int]bool
}

// NewReports are reports with these numbers.
func NewReports(numbers ...int) Reports {
	r := Reports{numbers: make(map[int]bool, len(numbers))}
	for _, n := range numbers {
		r.numbers[n] = true
	}
	return r
}

// Has reports whether report n exists.
func (r Reports) Has(n int) bool { return r.numbers[n] }

// reference is one field's ids, the kinds it may name, and how a problem
// with one is worded.
type reference struct {
	what     string // "relies on", "related"
	ids      []ID
	kinds    []Kind
	research bool // it may name research reports
}

// References are the problems with what the entry on line l names, judged on
// the whole record, as an entry may name one made after it: each id in its
// relies_on, related, part_of and sources, and the decisions an answer names,
// exist, and are of a kind the field takes. A research report is a file, so
// whether it is there is Missing's to judge. What an agree names is judged
// in order, by Apply.
func (s *State) References(l Line) []error {
	var problems []error
	for _, ref := range s.references(l.Entry) {
		for _, id := range ref.ids {
			if err := s.refersTo(ref, id); err != nil {
				problems = append(problems, l.refuse(err))
			}
		}
	}
	return problems
}

func (s *State) references(e Entry) []reference {
	ks := s.rules.Kinds
	decision, _ := ks.MadeBy(TypeDecision)
	question, _ := ks.MadeBy(TypeQuestion)
	refs := []reference{
		{what: "relies on", ids: e.ReliesOn, kinds: ks.All()},
		{what: "related", ids: e.Related, kinds: ks.All(), research: true},
		{what: "sources", ids: e.Sources, research: true},
		{what: "answered by", ids: e.Answered(), kinds: []Kind{decision}},
	}
	if e.PartOf != "" {
		refs = append(refs, reference{what: "part of", ids: []ID{e.PartOf}, kinds: []Kind{question}})
	}
	return refs
}

// refersTo is the problem with ref naming id, if there is one.
func (s *State) refersTo(ref reference, id ID) error {
	if id.Prefix() == ResearchPrefix {
		if !ref.research {
			return fmt.Errorf("%s %s, which is not %s", ref.what, id, ref.names())
		}
		return nil
	}
	kind, known := s.rules.Kinds.Of(id)
	if known && !ref.takes(kind) {
		return fmt.Errorf("%s %s, which is not %s", ref.what, id, ref.names())
	}
	if _, made := s.made[id]; !made {
		return fmt.Errorf("%s %s, which does not exist", ref.what, id)
	}
	return nil
}

// takes reports whether the field may name an entry of kind k.
func (ref reference) takes(k Kind) bool {
	for _, t := range ref.kinds {
		if t.Prefix == k.Prefix {
			return true
		}
	}
	return false
}

// names words what the reference may name.
func (ref reference) names() string {
	if len(ref.kinds) == 0 {
		return "a research report"
	}
	return names(ref.kinds)
}

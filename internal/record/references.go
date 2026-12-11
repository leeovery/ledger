package record

import "fmt"

// Reports are the research reports there are, by number: R6 exists where
// .ledger/research/ holds a file whose name starts 06-.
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
// exist, and are of a kind the field takes. An answer to a question for the
// owner names only decisions the owner made or agreed, or is the owner's own
// drop. What an agree names is judged in order, by Apply.
func (s *State) References(l Line, reports Reports) []error {
	var problems []error
	for _, ref := range s.references(l.Entry) {
		for _, id := range ref.ids {
			if err := s.refersTo(ref, id, reports); err != nil {
				problems = append(problems, l.refuse(err))
			}
		}
	}
	if l.Entry.Type == TypeAnswer {
		problems = append(problems, s.ownersToAnswer(l)...)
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
func (s *State) refersTo(ref reference, id ID, reports Reports) error {
	if id.Prefix() == ResearchPrefix {
		if !ref.research {
			return fmt.Errorf("%s %s, which is not %s", ref.what, id, ref.names())
		}
		if !reports.Has(id.Number()) {
			return fmt.Errorf("%s %s, which has no report in research/", ref.what, id)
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

// ownersToAnswer are the problems with the answer on line l where its
// question was for the owner: it is closed only by the owner dropping it, or
// by decisions each the owner's or agreed.
func (s *State) ownersToAnswer(l Line) []error {
	e := l.Entry
	a, ok := s.answers[e.ID]
	if !ok || s.lines[a.line].Num != l.Num || a.forWho != s.rules.Owner {
		return nil
	}
	owner := s.rules.Owner
	if len(e.Answered()) == 0 && e.By != owner {
		return []error{l.refuse(fmt.Errorf("%s is %s's to answer: %s drops it, or decisions that are %s's or agreed answer it",
			e.ID, owner, owner, owner))}
	}
	var problems []error
	for _, d := range e.Answered() {
		decision, made := s.entry(d)
		if made && decision.Type == TypeDecision && !s.ownersOrAgreed(d) {
			problems = append(problems, l.refuse(fmt.Errorf("%s is %s's to answer, and %s is %s's, not agreed by %s: name decisions that are %s's or agreed",
				e.ID, owner, d, decision.By, owner, owner)))
		}
	}
	return problems
}

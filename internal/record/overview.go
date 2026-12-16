package record

// Overview is the record at a glance: each area with what stands in it, and
// what waits on one person.
type Overview struct {
	Areas   []AreaSummary // by name
	Waiting Waiting
}

// AreaSummary is what stands in an area, a part for each kind in the kinds
// table's order: what is in force or open, and the experiments running.
type AreaSummary struct {
	Area  Area
	Parts []SummaryPart
}

// SummaryPart is the ids of one kind an area's summary counts.
type SummaryPart struct {
	Kind Kind
	IDs  []ID
}

// AreaView is an area's entries in force or open, and its experiments at
// any status, a part for each kind in the kinds table's order, each part in
// the order made.
type AreaView struct {
	Area  Area
	Parts []ViewPart
}

// ViewPart is the entries of one kind an area's view shows.
type ViewPart struct {
	Kind    Kind
	Entries []History
}

// Waiting is what waits on one person: the open questions for them, the
// calls in force their sessions made that no one has agreed (D2gns6), and
// what stands on entries since replaced.
type Waiting struct {
	On        Person
	Questions []History
	Calls     []History
	Affected  []Affected
}

// Overview is each area with what stands in it, and what waits on who.
func (s *State) Overview(who Person) Overview {
	o := Overview{Waiting: s.Waiting(who)}
	for _, a := range s.Areas() {
		o.Areas = append(o.Areas, AreaSummary{Area: a, Parts: s.summary(func(id ID) bool { return s.area[id] == a })})
	}
	return o
}

// Totals is what stands across every area, a part for each kind in the
// kinds table's order: what is in force or open, and the experiments
// running.
func (s *State) Totals() []SummaryPart {
	return s.summary(func(ID) bool { return true })
}

// summary is the parts an overview counts among the ids in: a part for each
// kind, in the kinds table's order.
func (s *State) summary(in func(ID) bool) []SummaryPart {
	var parts []SummaryPart
	for _, k := range s.rules.Kinds.All() {
		parts = append(parts, SummaryPart{
			Kind: k,
			IDs:  s.pick(func(id ID) bool { return in(id) && id.Prefix() == k.Prefix && s.summed(k, id) }),
		})
	}
	return parts
}

// AreaView is what area a holds that stands, and its experiments. It
// refuses an area no entry is under.
func (s *State) AreaView(a Area) (AreaView, error) {
	if err := s.ensureArea(a); err != nil {
		return AreaView{}, err
	}
	v := AreaView{Area: a}
	for _, k := range s.rules.Kinds.All() {
		ids := s.pick(func(id ID) bool { return s.area[id] == a && id.Prefix() == k.Prefix && s.shown(k, id) })
		v.Parts = append(v.Parts, ViewPart{Kind: k, Entries: s.histories(ids)})
	}
	return v, nil
}

// Waiting is what waits on who, each part in the order made: the open
// questions for them, the calls in force their sessions made that no one has
// agreed, and what is affected.
func (s *State) Waiting(who Person) Waiting {
	return Waiting{
		On:        who,
		Questions: s.histories(s.pick(func(id ID) bool { return s.Open(id) && s.For(id) == who })),
		Calls:     s.histories(s.pick(func(id ID) bool { return s.Unagreed(id) && s.with(id) == who })),
		Affected:  s.Affected(),
	}
}

// IDsOf are the ids of the entries the histories are of.
func IDsOf(hs []History) []ID {
	out := make([]ID, len(hs))
	for i, h := range hs {
		out[i] = h.Entry.ID
	}
	return out
}

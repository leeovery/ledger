package record

import (
	"fmt"
	"maps"
	"slices"
)

// Renumbered is an id, and the id it takes instead.
type Renumbered struct {
	From, To ID
}

// Renumber gives each of ids, made by entries after those s replayed, the
// next free id of its kind after the highest s holds, in order: what ledger
// renumber gives a branch's own entries after a rebase. An id already the
// next free one keeps its number.
func (s *State) Renumber(ids []ID) ([]Renumbered, error) {
	highest := maps.Clone(s.highest)
	out := make([]Renumbered, 0, len(ids))
	for _, id := range ids {
		highest[id.Prefix()]++
		to := newID(id.Prefix(), highest[id.Prefix()])
		if _, err := ParseID(string(to)); err != nil {
			return nil, fmt.Errorf("no id is left for %s: %s is past the highest an id may be", id, to)
		}
		out = append(out, Renumbered{From: id, To: to})
	}
	return out, nil
}

// Renumbered is e with each id to maps changed, in every field that names
// ids and wherever its words mention one, and the ids it changed, each once.
// Its said, cites and evidence name places, and its origin is an import's,
// so they are left as they are.
func (e Entry) Renumbered(to map[ID]ID, sc Scanner) (Entry, []ID) {
	return e.mapIDs(sc, func(id ID) (ID, bool) {
		n, ok := to[id]
		return n, ok
	})
}

// idMask stands in for every id in ButForIDs.
const idMask ID = "#"

// ButForIDs is e with every id it names, in every field that names ids and
// wherever its words mention one, its own among them, made the same: two
// entries alike but for their ids are equal once each is made this.
func (e Entry) ButForIDs(sc Scanner) Entry {
	masked, _ := e.mapIDs(sc, func(ID) (ID, bool) { return idMask, true })
	return masked
}

// mapIDs is e with each id it names that to maps changed, and the ids it
// changed, each once.
func (e Entry) mapIDs(sc Scanner, to func(ID) (ID, bool)) (Entry, []ID) {
	r := renumbering{to: to}
	e = e.clone()
	e.ID, e.PartOf, e.Decision = r.id(e.ID), r.id(e.PartOf), r.id(e.Decision)
	for _, list := range e.idLists() {
		for i, id := range *list.ids {
			(*list.ids)[i] = r.id(id)
		}
	}
	for _, text := range e.proseFields() {
		*text = sc.rewrite(*text, r.id)
	}
	return e, r.changed
}

// renumbering changes ids by to, noting each it changes.
type renumbering struct {
	to      func(ID) (ID, bool)
	changed []ID
}

func (r *renumbering) id(id ID) ID {
	if id == "" {
		return id
	}
	n, ok := r.to(id)
	if !ok {
		return id
	}
	if !slices.Contains(r.changed, id) {
		r.changed = append(r.changed, id)
	}
	return n
}

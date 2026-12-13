package record

// Branch is an entry a view shows, with the parts of it the view shows too.
type Branch struct {
	History History
	Parts   []Branch
}

// Tree is the part's entries as a tree, each level in the order made: a
// question under the question it is part of where the part shows that one
// too, and at the top level where its parent is in another area, or answered.
func (p ViewPart) Tree() []Branch {
	shown := make(map[ID]History, len(p.Entries))
	for _, h := range p.Entries {
		shown[h.Entry.ID] = h
	}
	placed := make(map[ID]bool, len(p.Entries))
	var grow func(h History) Branch
	grow = func(h History) Branch {
		placed[h.Entry.ID] = true
		b := Branch{History: h}
		for _, id := range h.Parts {
			if part, ok := shown[id]; ok && !placed[id] {
				b.Parts = append(b.Parts, grow(part))
			}
		}
		return b
	}
	var tree []Branch
	for _, h := range p.Entries {
		if _, nested := shown[h.Entry.PartOf]; !nested {
			tree = append(tree, grow(h))
		}
	}
	// A loop of questions, each part of the next, has no top. Add never
	// makes one, but a record changed by hand can hold one, and each of its
	// questions still shows.
	for _, h := range p.Entries {
		if !placed[h.Entry.ID] {
			tree = append(tree, grow(h))
		}
	}
	return tree
}

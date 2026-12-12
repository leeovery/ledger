package git

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"slices"
)

// MaxLinks is the most links a chain of them is followed through.
const MaxLinks = 8

// Leads is where a link leads that isn't followed to a file.
type Leads int

// Where a link leads that isn't followed to a file.
const (
	LeadsUnlisted Leads = iota // to a path in the repository that the subject doesn't list
	LeadsOutside               // out of the repository
	LeadsToFolder              // to a folder, or a submodule
	LeadsOn                    // through more than MaxLinks links
)

// Link is a link a subject lists that isn't followed to a file it lists.
type Link struct {
	Path string // the link's, from the repository's root
	// Target is where it leads: the path from the root its chain ends at,
	// or, where that leads out of the repository, the last link's target
	// as it holds it.
	Target string
	Leads  Leads
}

// Entry is what a subject lists at a path.
type Entry int

// What a subject lists at a path.
const (
	EntryFile   Entry = iota + 1 // a regular file
	EntryLink                    // a link
	EntryFolder                  // a folder, or a submodule
)

// Lookup is a subject's files, as following its links reads them.
type Lookup interface {
	// Look is what the subject lists at each of paths, from the
	// repository's root; none for a path it doesn't list.
	Look(ctx context.Context, paths []string) (map[string]Entry, error)
	// Readlink is the target each link at paths, each listed as one,
	// holds.
	Readlink(ctx context.Context, paths []string) (map[string]string, error)
}

// Followed is what following links found: the file each link that leads
// to one leads to, by the link's path, and each other link.
type Followed struct {
	Through map[string]string
	Links   []Link
}

// chain is a link being followed: the link, and the link its chain has
// reached.
type chain struct {
	link, at string
}

// Follow follows each of links, a link at a time, through no more than
// MaxLinks, to a file the subject lists, as l says: a link to anything
// else it doesn't list, leads out of the repository, to a folder, or on
// past MaxLinks, isn't followed, and says so. It asks nothing of a path
// the subject doesn't list.
func Follow(ctx context.Context, links []string, l Lookup) (Followed, error) {
	f := Followed{Through: make(map[string]string)}
	chains := make([]chain, len(links))
	for i, link := range links {
		chains[i] = chain{link: link, at: link}
	}
	for range MaxLinks {
		if len(chains) == 0 {
			return f, nil
		}
		next, err := f.step(ctx, chains, l)
		if err != nil {
			return Followed{}, err
		}
		chains = next
	}
	for _, c := range chains {
		f.Links = append(f.Links, Link{Path: c.link, Target: c.at, Leads: LeadsOn})
	}
	return f, nil
}

// step follows each chain one link on, into f where it ends: the chains
// that reach another link.
func (f *Followed) step(ctx context.Context, chains []chain, l Lookup) ([]chain, error) {
	ats := make([]string, len(chains))
	for i, c := range chains {
		ats[i] = c.at
	}
	targets, err := l.Readlink(ctx, slices.Compact(slices.Sorted(slices.Values(ats))))
	if err != nil {
		return nil, err
	}
	at := make(map[string][]chain) // the chains, by the path from the root each leads to next
	for _, c := range chains {
		target, ok := LinkTarget(c.at, targets[c.at])
		switch {
		case !ok:
			f.Links = append(f.Links, Link{Path: c.link, Target: targets[c.at], Leads: LeadsOutside})
		case target == ".":
			f.Links = append(f.Links, Link{Path: c.link, Target: target, Leads: LeadsToFolder})
		default:
			at[target] = append(at[target], c)
		}
	}
	if len(at) == 0 {
		return nil, nil
	}
	entries, err := l.Look(ctx, slices.Sorted(maps.Keys(at)))
	if err != nil {
		return nil, err
	}
	var next []chain
	for _, target := range slices.Sorted(maps.Keys(at)) {
		for _, c := range at[target] {
			switch entries[target] {
			case EntryFile:
				f.Through[c.link] = target
			case EntryLink:
				next = append(next, chain{link: c.link, at: target})
			case EntryFolder:
				f.Links = append(f.Links, Link{Path: c.link, Target: target, Leads: LeadsToFolder})
			default:
				f.Links = append(f.Links, Link{Path: c.link, Target: target, Leads: LeadsUnlisted})
			}
		}
	}
	return next, nil
}

// LinkTarget is where the link at link, a path from the repository's root,
// leads, holding target: a path from the root, "." for the root itself;
// and whether that lies within the repository. An absolute target is taken
// as out of it.
func LinkTarget(link, target string) (string, bool) {
	if target == "" || path.IsAbs(target) {
		return "", false
	}
	to := path.Join(path.Dir(link), target)
	return to, fs.ValidPath(to)
}

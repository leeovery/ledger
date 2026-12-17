package check

import (
	"path"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/settings"
)

// accessNames are the files in the subject's .ledger/access whose names
// make them no one's access file or request: from format 7, each is named
// by the id of one of the people, alone for their access file, or with
// ".request" for their request, and a person keeps one or the other
// (D34w9t). Dotfiles are passed over. The names are read whether the
// record is locked here or not, as they are plain.
func accessNames(v subjectView) []Finding {
	if v.p.Settings.Format < settings.PeopleFormat {
		return nil
	}
	var names []string
	for _, f := range v.tree.Files() {
		if path.Dir(f) == access.Dir {
			names = append(names, path.Base(f))
		}
	}
	_, wrong := access.Entries(names, v.p.Rules().People)
	found := make([]Finding, len(wrong))
	for i, w := range wrong {
		found[i] = Finding{File: w.Path, Text: w.Why + "; " + w.Fix}
	}
	return found
}

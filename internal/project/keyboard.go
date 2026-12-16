package project

import (
	"context"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
)

// PersonSetting is the git setting holding the machine's person, by id: in
// the global git config, beside Ledger's filter, or in a repository's own,
// which wins there (D2pdsm).
const PersonSetting = "ledger.person"

// Keyboard is the machine's person, by the id git's config gives as git
// reads it in the checkout, and whether they are one of the project's
// people: the person at the keyboard. The id is "" where git's config gives
// none.
func (p Project) Keyboard(ctx context.Context, r git.Runner) (record.Person, bool, error) {
	id, _, err := p.Git(r).Setting(ctx, PersonSetting)
	if err != nil {
		return "", false, err
	}
	who := record.Person(id)
	return who, id != "" && p.rules.People.Has(who), nil
}

// Seat sets the machine's person to id in the global git config, where it
// holds none, and reports whether it did. One set is never changed.
func Seat(ctx context.Context, repo git.Repo, id record.Person) (bool, error) {
	_, set, err := repo.GlobalSetting(ctx, PersonSetting)
	if err != nil || set {
		return false, err
	}
	if err := repo.SetGlobal(ctx, PersonSetting, string(id)); err != nil {
		return false, err
	}
	return true, nil
}

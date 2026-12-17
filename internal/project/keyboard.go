package project

import (
	"context"
	"fmt"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
)

// PersonSetting is the git setting holding the machine's person, by id: in
// the global git config, beside Ledger's filter, or in a repository's own,
// which wins there (D2pdsm).
const PersonSetting = "ledger.person"

// MachinePerson is the machine's person, by the id PersonSetting gives in
// git's config, as git reads it in repo's checkout: "" where it gives none.
// It refuses a setting that isn't a person's id, with *PersonSettingError.
func MachinePerson(ctx context.Context, repo git.Repo) (record.Person, error) {
	id, set, err := repo.Setting(ctx, PersonSetting)
	if err != nil || !set {
		return "", err
	}
	person, err := record.ParsePersonID(id)
	if err != nil {
		return "", &PersonSettingError{Value: id}
	}
	return person, nil
}

// PersonSettingError is a PersonSetting in git's config that isn't a
// person's id.
type PersonSettingError struct {
	Value string
}

func (e *PersonSettingError) Error() string {
	return fmt.Sprintf("git's config holds %s = %s, which isn't a person's id, such as p4tq8n", PersonSetting, e.Value)
}

// Fix is to take the setting out, so the machine's person joins again.
func (*PersonSettingError) Fix() string {
	return fmt.Sprintf("take it out with git config --unset %s, in the repository's git config or the global one, wherever it is set, then run the command again", PersonSetting)
}

// Keyboard is the machine's person, as MachinePerson reads them in the
// checkout, and whether they are one of the project's people: the person
// at the keyboard. It refuses as MachinePerson does.
func (p Project) Keyboard(ctx context.Context, r git.Runner) (record.Person, bool, error) {
	who, err := MachinePerson(ctx, p.Git(r))
	if err != nil {
		return "", false, err
	}
	return who, who != "" && p.rules.People.Has(who), nil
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

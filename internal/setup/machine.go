package setup

import (
	"context"

	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
)

// filterCall is git's filter calling a ledger, the one the global git
// config names.
var filterCall = gitCall{
	caller:   "the filter Ledger sets in the global git config",
	undone:   "it set nothing there",
	fixNone:  "put ledger on the PATH, then run the command again",
	fixOther: "run the command again as the ledger on the PATH, or put this one first on it",
}

// Machine sets a machine up for encrypted records: Ledger's filter in the
// person's global git config, run by the ledger at Binary, the first on the
// PATH, as the PATH gives it, where it is this ledger, at Self.
type Machine struct {
	Git    git.Runner
	Binary string
	Self   string
}

// SetUp sets each of the filter's settings, as filter.GitConfig gives them,
// that the global git config lacks or holds otherwise, and reports whether
// it set any. Where git would call another ledger, or none, it refuses and
// sets nothing.
func (m Machine) SetUp(ctx context.Context) (bool, error) {
	ledger := calledLedger(m.Binary, m.Self, filterCall)
	if ledger.unusable != nil {
		return false, ledger.unusable
	}
	repo := git.Repo{Runner: m.Git}
	changed := false
	for _, s := range filter.GitConfig(ledger.path) {
		value, set, err := repo.GlobalSetting(ctx, s.Key)
		if err != nil {
			return changed, err
		}
		if set && value == s.Value {
			continue
		}
		if err := repo.SetGlobal(ctx, s.Key, s.Value); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// Mend sets the filter up, as SetUp does, where the global git config lacks
// any of its settings, and reports whether it set any. Where the config
// holds them all, however they are set, it asks nothing more of git, and
// refuses nothing.
func (m Machine) Mend(ctx context.Context) (bool, error) {
	repo := git.Repo{Runner: m.Git}
	for _, s := range filter.GitConfig(m.Binary) {
		_, set, err := repo.GlobalSetting(ctx, s.Key)
		if err != nil {
			return false, err
		}
		if !set {
			return m.SetUp(ctx)
		}
	}
	return false, nil
}

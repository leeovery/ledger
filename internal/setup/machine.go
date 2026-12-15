package setup

import (
	"context"
	"fmt"
	"regexp"
	"strings"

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
	held, err := m.held(ctx)
	if err != nil {
		return false, fmt.Errorf("read the global git config: %w", err)
	}
	var unlike []filter.Setting
	for _, s := range filter.GitConfig(ledger.path) {
		if value, ok := held[s.Key]; !ok || value != s.Value {
			unlike = append(unlike, s)
		}
	}
	return m.set(ctx, unlike)
}

// Mend sets each of the filter's settings the global git config lacks, and
// reports whether it set any. A setting already there, it leaves as it is,
// however it is set, as a process of the person's own. Only where the
// process setting is missing must git call this ledger: where it wouldn't,
// Mend refuses as SetUp does, and sets nothing.
func (m Machine) Mend(ctx context.Context) (bool, error) {
	held, err := m.held(ctx)
	if err != nil {
		return false, fmt.Errorf("can't read the global git config, to see whether Ledger's filter is there: %w", err)
	}
	if _, ok := held[filter.ProcessKey]; !ok {
		if ledger := calledLedger(m.Binary, m.Self, filterCall); ledger.unusable != nil {
			return false, fmt.Errorf("the global git config lacks Ledger's filter: %w", ledger.unusable)
		}
	}
	var missing []filter.Setting
	for _, s := range filter.GitConfig(m.Binary) {
		if _, ok := held[s.Key]; !ok {
			missing = append(missing, s)
		}
	}
	return m.set(ctx, missing)
}

// held is what the global git config holds of the filter's settings, read
// in one go.
func (m Machine) held(ctx context.Context) (map[string]string, error) {
	var keys []string
	for _, s := range filter.GitConfig("") {
		keys = append(keys, regexp.QuoteMeta(s.Key))
	}
	return git.Repo{Runner: m.Git}.GlobalSettings(ctx, "^("+strings.Join(keys, "|")+")$")
}

// set sets each of settings in the global git config, and reports whether
// it set any.
func (m Machine) set(ctx context.Context, settings []filter.Setting) (bool, error) {
	repo := git.Repo{Runner: m.Git}
	for i, s := range settings {
		if err := repo.SetGlobal(ctx, s.Key, s.Value); err != nil {
			return i > 0, err
		}
	}
	return len(settings) > 0, nil
}

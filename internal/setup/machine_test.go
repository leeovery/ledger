package setup_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/setup"
)

// globalGet and globalSet are how git is asked for a setting in the global
// git config, and told to set one.
func globalGet(key string) string { return "config --global --get " + key }

func globalSet(key, value string) string {
	return "config --global --replace-all " + key + " " + value
}

// sets are the global settings fake was told to set, each as its key and
// value.
func sets(fake *gittest.Runner) []string {
	var out []string
	for _, c := range fake.Ran() {
		args := strings.Join(c.Args, " ")
		if rest, ok := strings.CutPrefix(args, "config --global --replace-all "); ok {
			out = append(out, rest)
		}
	}
	return out
}

func TestMachineSetUpSetsTheFilterTheGlobalConfigLacks(t *testing.T) {
	binary := fakeLedger(t)
	process := "'" + binary + "' filter"
	fake := gittest.New().
		Exit(globalGet("filter.ledger.process"), 1).
		Stdout(globalGet("filter.ledger.required"), "true\n").
		Stdout(globalGet("diff.ledger.textconv"), "less\n").
		Stdout(globalSet("filter.ledger.process", process), "").
		Stdout(globalSet("diff.ledger.textconv", "cat"), "")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.SetUp(t.Context())

	want := []string{"filter.ledger.process " + process, "diff.ledger.textconv cat"}
	if err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("SetUp() = %v, %v, setting %q; want true, setting %q", changed, err, sets(fake), want)
	}
}

func TestMachineSetUpSetsNothingWhereTheFilterIsThere(t *testing.T) {
	binary := fakeLedger(t)
	fake := gittest.New().
		Stdout(globalGet("filter.ledger.process"), "'"+binary+"' filter\n").
		Stdout(globalGet("filter.ledger.required"), "true\n").
		Stdout(globalGet("diff.ledger.textconv"), "cat\n")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.SetUp(t.Context())

	if err != nil || changed || len(sets(fake)) != 0 {
		t.Errorf("SetUp() = %v, %v, setting %q; want false, setting nothing", changed, err, sets(fake))
	}
}

func TestMachineSetUpRefusesWhereGitWouldCallAnotherLedgerOrNone(t *testing.T) {
	self := fakeLedger(t)
	tests := []struct {
		name    string
		onPath  string
		want    string
		wantFix string
	}{
		{
			name:    "none on the PATH",
			want:    "ledger isn't on the PATH, so the filter Ledger sets in the global git config would have nothing to call, and it set nothing there",
			wantFix: "put ledger on the PATH, then run the command again",
		},
		{
			name:    "another first on the PATH",
			onPath:  fakeLedger(t),
			want:    "would run another, and it set nothing there",
			wantFix: "run the command again as the ledger on the PATH, or put this one first on it",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New()

			_, err := setup.Machine{Git: fake, Binary: tt.onPath, Self: self}.SetUp(t.Context())

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.HasSuffix(err.Error(), tt.want) || fixer.Fix() != tt.wantFix || len(fake.Ran()) != 0 {
				t.Errorf("SetUp() error = %v, running %d git commands; want %q, fix %q, and none run", err, len(fake.Ran()), tt.want, tt.wantFix)
			}
		})
	}
}

func TestMachineMendSetsTheFilterUpWhereASettingIsMissing(t *testing.T) {
	binary := fakeLedger(t)
	process := "'" + binary + "' filter"
	fake := gittest.New().
		Stdout(globalGet("filter.ledger.process"), process+"\n").
		Exit(globalGet("filter.ledger.required"), 1).
		Stdout(globalSet("filter.ledger.required", "true"), "").
		Stdout(globalGet("diff.ledger.textconv"), "cat\n")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.Mend(t.Context())

	if want := []string{"filter.ledger.required true"}; err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("Mend() = %v, %v, setting %q; want true, setting %q", changed, err, sets(fake), want)
	}
}

func TestMachineMendLeavesAFilterSetOtherwiseAndRefusesNothing(t *testing.T) {
	fake := gittest.New().
		Stdout(globalGet("filter.ledger.process"), "'/opt/ledger' filter\n").
		Stdout(globalGet("filter.ledger.required"), "true\n").
		Stdout(globalGet("diff.ledger.textconv"), "cat\n")

	changed, err := setup.Machine{Git: fake, Binary: "", Self: fakeLedger(t)}.Mend(t.Context())

	if err != nil || changed || len(sets(fake)) != 0 {
		t.Errorf("Mend() with every setting there, though no ledger is on the PATH = %v, %v, setting %q; want false, nil, setting nothing", changed, err, sets(fake))
	}
}

func TestMachineMendRefusesAsSetUpDoesWhereItMustSetOne(t *testing.T) {
	fake := gittest.New().Exit(globalGet("filter.ledger.process"), 1)

	changed, err := setup.Machine{Git: fake, Binary: "", Self: fakeLedger(t)}.Mend(t.Context())

	if err == nil || changed || len(sets(fake)) != 0 || !strings.HasPrefix(err.Error(), "ledger isn't on the PATH") {
		t.Errorf("Mend() with the filter missing and no ledger on the PATH = %v, %v, setting %q; want refused, setting nothing", changed, err, sets(fake))
	}
}

package setup_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/setup"
)

// globalRead is how git is asked for the filter's settings in the global
// git config, and globalSet how it is told to set one.
const globalRead = `config --global --null --get-regexp ^(filter\.ledger\.process|filter\.ledger\.required|diff\.ledger\.textconv)$`

// holding is what git answers globalRead with, where the global config
// holds settings, each a key, then its value.
func holding(settings ...string) string {
	var out strings.Builder
	for i := 0; i+1 < len(settings); i += 2 {
		out.WriteString(settings[i] + "\n" + settings[i+1] + "\x00")
	}
	return out.String()
}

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
		Stdout(globalRead, holding("filter.ledger.required", "true", "diff.ledger.textconv", "less")).
		Stdout(globalSet("filter.ledger.process", process), "").
		Stdout(globalSet("diff.ledger.textconv", "cat"), "")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.SetUp(t.Context())

	want := []string{"filter.ledger.process " + process, "diff.ledger.textconv cat"}
	if err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("SetUp() = %v, %v, setting %q; want true, setting %q", changed, err, sets(fake), want)
	}
}

func TestMachineSetUpTakesALinkOnThePathToThisLedgerAsThisOneAndNamesTheLink(t *testing.T) {
	self := fakeLedger(t)
	link := linkTo(t, self, filepath.Join(t.TempDir(), "bin", "ledger"))
	process := "'" + link + "' filter"
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.required", "true", "diff.ledger.textconv", "cat")).
		Stdout(globalSet("filter.ledger.process", process), "")

	changed, err := setup.Machine{Git: fake, Binary: link, Self: self}.SetUp(t.Context())

	if want := []string{"filter.ledger.process " + process}; err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("SetUp() with a link on the PATH to this ledger = %v, %v, setting %q; want true, setting %q", changed, err, sets(fake), want)
	}
}

func TestMachineSetUpSetsNothingWhereTheFilterIsThere(t *testing.T) {
	binary := fakeLedger(t)
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.process", "'"+binary+"' filter", "filter.ledger.required", "true", "diff.ledger.textconv", "cat"))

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

func TestMachineMendSetsOnlyTheSettingsMissingLeavingThePersonsOwn(t *testing.T) {
	binary := fakeLedger(t)
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.process", "'/opt/my ledger' filter", "diff.ledger.textconv", "less")).
		Stdout(globalSet("filter.ledger.required", "true"), "")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.Mend(t.Context())

	if want := []string{"filter.ledger.required true"}; err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("Mend() = %v, %v, setting %q; want true, setting %q alone", changed, err, sets(fake), want)
	}
	if reads := len(fake.Ran()) - len(sets(fake)); reads != 1 {
		t.Errorf("Mend() read the global config with %d git commands, want 1", reads)
	}
}

func TestMachineMendSetsAMissingProcessToTheLedgerOnThePath(t *testing.T) {
	binary := fakeLedger(t)
	process := "'" + binary + "' filter"
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.required", "true", "diff.ledger.textconv", "cat")).
		Stdout(globalSet("filter.ledger.process", process), "")

	changed, err := setup.Machine{Git: fake, Binary: binary, Self: binary}.Mend(t.Context())

	if want := []string{"filter.ledger.process " + process}; err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("Mend() = %v, %v, setting %q; want true, setting %q", changed, err, sets(fake), want)
	}
}

func TestMachineMendLeavesAFilterSetOtherwiseAndRefusesNothing(t *testing.T) {
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.process", "'/opt/ledger' filter", "filter.ledger.required", "false", "diff.ledger.textconv", "less"))

	changed, err := setup.Machine{Git: fake, Binary: "", Self: fakeLedger(t)}.Mend(t.Context())

	if err != nil || changed || len(sets(fake)) != 0 {
		t.Errorf("Mend() with every setting there, though no ledger is on the PATH = %v, %v, setting %q; want false, nil, setting nothing", changed, err, sets(fake))
	}
}

func TestMachineMendSetsAMissingSettingThatCallsNoLedgerWhateverIsOnThePath(t *testing.T) {
	fake := gittest.New().
		Stdout(globalRead, holding("filter.ledger.process", "'/opt/ledger' filter", "diff.ledger.textconv", "cat")).
		Stdout(globalSet("filter.ledger.required", "true"), "")

	changed, err := setup.Machine{Git: fake, Binary: "", Self: fakeLedger(t)}.Mend(t.Context())

	if want := []string{"filter.ledger.required true"}; err != nil || !changed || !slices.Equal(sets(fake), want) {
		t.Errorf("Mend() with no ledger on the PATH, the process set = %v, %v, setting %q; want %q set", changed, err, sets(fake), want)
	}
}

func TestMachineMendSaysWhy(t *testing.T) {
	tests := []struct {
		name    string
		read    git.Result
		readErr error
		want    string
	}{
		{
			name: "the process missing, and no ledger on the PATH",
			want: "the global git config lacks Ledger's filter: ledger isn't on the PATH, ",
		},
		{
			name:    "a global config git can't read",
			read:    git.Result{Stderr: []byte("fatal: $HOME not set\n")},
			readErr: &gittest.ExitError{Code: 128},
			want:    "can't read the global git config, to see whether Ledger's filter is there: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Seed(globalRead, tt.read, tt.readErr)

			changed, err := setup.Machine{Git: fake, Binary: "", Self: fakeLedger(t)}.Mend(t.Context())

			if err == nil || changed || len(sets(fake)) != 0 || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("Mend() = %v, %v, setting %q; want %q…, setting nothing", changed, err, sets(fake), tt.want)
			}
		})
	}
}

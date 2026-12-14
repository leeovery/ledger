package cli_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/cli"
)

func TestExecuteExitCodes(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		args  []string
		want  int
	}{
		{"adds an entry", dec(), []string{"add"}, 0},
		{"shows an entry", "", []string{"show", "D1"}, 0},
		{"shows its help", "", []string{"--help"}, 0},
		{"refuses an unknown command", "", []string{"shwo", "D1"}, 2},
		{"refuses an unknown flag", "", []string{"show", "D1", "--all"}, 2},
		{"refuses show without an id", "", []string{"show"}, 2},
		{"refuses show with two ids", "", []string{"show", "D1", "D2"}, 2},
		{"refuses show of what isn't an id", "", []string{"show", "d1"}, 2},
		{"refuses add given an argument", dec(), []string{"add", "D1"}, 2},
		{"fails to show an entry that doesn't exist", "", []string{"show", "D9"}, 1},
		{"fails to add an entry the record refuses", dec("by", q("Natasha")), []string{"add"}, 1},
		{"checks a sound record", "", []string{"check"}, 0},
		{"refuses check with both its flags", "", []string{"check", "--staged", "--commit", "HEAD"}, 2},
		{"says where ids stand, found or not", "D1 D9", []string{"refs"}, 0},
		{"refuses refs given two files", "", []string{"refs", "a.md", "b.md"}, 2},
		{"refuses renumber given an argument", "", []string{"renumber", "D1"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.add(dec())

			code, _, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			if code != tt.want {
				t.Errorf("ledger %q = %d, want %d; stderr:\n%s", tt.args, code, tt.want, stderr)
			}
		})
	}
}

func TestEveryCommandSaysWhereTheProjectIsNotSetUp(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"add", []string{"add"}},
		{"show", []string{"show", "D1"}},
		{"check", []string{"check"}},
		{"refs", []string{"refs"}},
		{"renumber", []string{"renumber"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.root = filepath.Join(l.root, ".ledger") // a folder with no .ledger.toml

			code, stdout, stderr := l.run(t.Context(), dec(), tt.args...)

			want := "ledger: this project isn't set up for Ledger: there's no .ledger.toml at " + l.root + "\nfix: ledger setup\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, want)
			}
		})
	}
}

func TestErrorsAreOneJSONDocumentWithJSON(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "a usage error",
			args: []string{"show", "--json", "D1", "D2"},
			want: `{"error":{"kind":"usage","message":"accepts 1 arg(s), received 2"}}` + "\n",
		},
		{
			name: "a parse failure, before any flag is read",
			args: []string{"show", "--json", "--bogus"},
			want: `{"error":{"kind":"usage","message":"unknown flag: --bogus"}}` + "\n",
		},
		{
			name: "a project not set up, with its fix",
			args: []string{"add", "--json"},
			want: `{"error":{"kind":"failed","message":"this project isn't set up for Ledger: there's no .ledger.toml at ROOT","fix":"ledger setup"}}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.root = filepath.Join(l.root, ".ledger")

			_, stdout, stderr := l.run(t.Context(), dec(), tt.args...)

			if want := strings.ReplaceAll(tt.want, "ROOT", l.root); stdout != want || stderr != "" {
				t.Errorf("ledger %q: stdout %q, stderr %q; want %q and nothing", tt.args, stdout, stderr, want)
			}
		})
	}
}

func TestAnInterruptedRunSaysSo(t *testing.T) {
	l := newLedger(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	code, _, stderr := l.run(ctx, dec(), "add")

	if code != 130 || stderr != "ledger: interrupted\n" {
		t.Errorf("ledger add, interrupted = %d, stderr %q; want 130 and %q", code, stderr, "ledger: interrupted\n")
	}
}

func TestErrorsAreShownTheWayTheFlagsAsk(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantJSON bool
	}{
		{"no --json", []string{"show", "D1"}, false},
		{"--json", []string{"show", "--json", "D1"}, true},
		{"--json=true", []string{"show", "--json=true", "D1"}, true},
		{"--json=1", []string{"show", "D1", "--json=1"}, true},
		{"--json=false", []string{"show", "--json=false", "D1"}, false},
		{"the last --json given", []string{"show", "--json", "--json=false", "D1"}, false},
		{"--json with a value the parser refuses", []string{"show", "--json=maybe", "D1"}, false},
		{"--json, then a value the parser refuses", []string{"show", "--json", "--json=maybe", "D1"}, true},
		{"--json after --, which is an argument", []string{"show", "--", "--json"}, false},
		{"a flag that only starts --json", []string{"show", "--jsonl", "D1"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.root = filepath.Join(l.root, ".ledger") // not set up, so every run fails

			_, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if gotJSON := strings.HasPrefix(stdout, `{"error":`) && stderr == ""; gotJSON != tt.wantJSON {
				t.Errorf("ledger %q: stdout %q, stderr %q; want the error as JSON: %v", tt.args, stdout, stderr, tt.wantJSON)
			}
		})
	}
}

// A flag taking a value may take "--json" as it, so once the flags parse,
// they decide whether an error is shown as JSON.
func TestTheParsedFlagsSayWhetherAnErrorIsJSON(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantJSON bool
	}{
		{"--json as another flag's value", []string{"list", "--area", "--json"}, false},
		{"--json after another flag's value", []string{"list", "--area", "keys", "--json"}, true},
		{"--json=false after --json", []string{"list", "--json", "--json=false"}, false},
		{"--json before a flag that doesn't parse", []string{"list", "--json", "--bogus"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := &cobra.Command{Use: "ledger", SilenceErrors: true, SilenceUsage: true}
			list := &cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error { return errors.New("refused") }}
			list.Flags().String("area", "", "")
			list.Flags().Bool("json", false, "")
			root.AddCommand(list)
			var stdout, stderr bytes.Buffer

			cli.Execute(t.Context(), root, tt.args, &stdout, &stderr)

			if gotJSON := strings.HasPrefix(stdout.String(), `{"error":`) && stderr.Len() == 0; gotJSON != tt.wantJSON {
				t.Errorf("ledger %q: stdout %q, stderr %q; want the error as JSON: %v", tt.args, stdout.String(), stderr.String(), tt.wantJSON)
			}
		})
	}
}

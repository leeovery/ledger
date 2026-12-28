package cli_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddPrintsWhatItAdded(t *testing.T) {
	tests := []struct {
		name  string
		input string
		args  []string
		want  string
	}{
		{name: "the id an entry made", input: dec(), args: []string{"add"}, want: "D2\n"},
		{
			name:  "the type and ids of an entry that changes others",
			input: entry("retag", "by", q("Lee"), "ids", `["D1","Q1"]`, "area", q("keys"), "why", q("moved")),
			args:  []string{"add"},
			want:  "retag D1 Q1\n",
		},
		{
			name:  "the type and id of an entry that changes one",
			input: entry("note", "by", q("Claude"), "said", said, "id", q("Q1"), "text", q("leaning")),
			args:  []string{"add"},
			want:  "note Q1\n",
		},
		{
			name:  "the line the record holds, with --json",
			input: dec("relies_on", `["D1"]`),
			args:  []string{"add", "--json"},
			want: `{"entry":{"type":"decision","id":"D2","date":"2026-12-11","by":"p4tq8n","said":` + saidLine +
				`,"area":"ipad","title":"t","text":"x","relies_on":["D1"]}}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.add(dec(), entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")))

			code, stdout, stderr := l.run(t.Context(), tt.input, tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestAddAppendsTheLineTheRecordHolds(t *testing.T) {
	l := newLedger(t)

	l.add(dec(), dec("by", q("Dalia"), "replaces", `["D1"]`, "reason", q("changed-mind")))

	got, err := os.ReadFile(filepath.Join(l.root, ".ledger", "record.jsonl"))
	want := `{"type":"decision","id":"D1","date":"2026-12-11","by":"p4tq8n","said":` + saidLine + `,"area":"ipad","title":"t","text":"x"}` + "\n" +
		`{"type":"decision","id":"D2","date":"2026-12-11","by":"p7dxw2","said":` + saidLine + `,"area":"ipad","title":"t","text":"x","replaces":["D1"],"reason":"changed-mind"}` + "\n"
	if err != nil || string(got) != want {
		t.Errorf("record.jsonl = %q, %v;\nwant %q", got, err, want)
	}
}

func TestEveryCommandRefusesARecordOfANewerFormat(t *testing.T) {
	const refused = ".ledger.toml: the record is format 11, newer than this Ledger, which knows format 10 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\nfix: upgrade Ledger\n"
	tests := []struct {
		args []string
		says string // what the refusal names before the settings
	}{
		{args: []string{"add"}}, {args: []string{"show", "D1"}}, {args: []string{"overview"}}, {args: []string{"area", "ipad"}},
		{args: []string{"list"}}, {args: []string{"affected"}}, {args: []string{"search", "key"}}, {args: []string{"refs"}},
		{args: []string{"check"}}, {args: []string{"check", "--staged"}, says: "the index: "},
		{args: []string{"migrate"}}, {args: []string{"agent", "close"}},
	}
	for _, tt := range tests {
		args := tt.args
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := newLedger(t)
			l.add(dec())
			newer := "format = 11\nlenses = [\"x\"]\n"
			write(t, filepath.Join(l.root, ".ledger.toml"), newer)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), line("D1")+`{"type":"lens","id":"L1"}`+"\n")
			l.git.Index(map[string]string{".ledger.toml": newer, ".ledger/record.jsonl": line("D1")})
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), dec(), args...)

			if want := "ledger: " + tt.says + refused; code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 1, nothing and %q", args, code, stdout, stderr, want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger %q of a newer record changed the files", args)
			}
		})
	}
}

// A record at format 8 can't hold commits, though the field's rules are
// every format's: add refuses it as older, before it reads the entry.
func TestAddRefusesCommitsToAFormat8RecordUntilItsMigrated(t *testing.T) {
	l := newLedger(t)
	holdingCommits(l)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 8\n")
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), dec("commits", `["`+builtAt[:7]+`"]`), "add")

	want := "ledger: .ledger.toml: the record is format 8, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated\n" + migrateFix
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger add of commits to a format 8 record = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Error("ledger add refused changed the files")
	}
}

func TestAddSaysWhyItRefusedAnEntry(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "every problem with what it names",
			input: dec("relies_on", `["D7","Q9"]`),
			want:  "ledger: new entry: relies on D7, which does not exist\nledger: new entry: relies on Q9, which does not exist\n",
		},
		{
			name:  "a field the type doesn't take",
			input: dec("status", q("done")),
			want:  "ledger: new entry: unknown field status on a decision\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), tt.input, "add")

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger add = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestAddCallsInputThatIsNoJSONObjectAUsageError(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"nothing on stdin", " \n", "ledger: add reads one entry, a JSON object, on stdin, and stdin was empty\n"},
		{"text that isn't JSON", "decision: one key", "ledger: new entry: not JSON: invalid character 'd' at start of value, at byte 0\n"},
		{"a list", `["decision"]`, "ledger: new entry: not a JSON object\n"},
		{"two objects", dec() + dec(), "ledger: new entry: more than one JSON object: an entry is one\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), tt.input, "add")

			if code != 2 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger add = %d, stdout %q, stderr %q; want 2, nothing and %q", code, stdout, stderr, tt.want)
			}
		})
	}
}

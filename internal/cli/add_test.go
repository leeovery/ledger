package cli_test

import (
	"os"
	"path/filepath"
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
			input: entry("note", "by", q("Claude"), "said", q(said), "id", q("Q1"), "text", q("leaning")),
			args:  []string{"add"},
			want:  "note Q1\n",
		},
		{
			name:  "the line the record holds, with --json",
			input: dec("relies_on", `["D1"]`),
			args:  []string{"add", "--json"},
			want: `{"entry":{"type":"decision","id":"D2","date":"2026-12-11","by":"Lee","said":"` + said +
				`","area":"ipad","title":"t","text":"x","relies_on":["D1"]}}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.add(dec(), entry("question", "by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q("Which key?")))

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
	want := `{"type":"decision","id":"D1","date":"2026-12-11","by":"Lee","said":"` + said + `","area":"ipad","title":"t","text":"x"}` + "\n" +
		`{"type":"decision","id":"D2","date":"2026-12-11","by":"Dalia","said":"` + said + `","area":"ipad","title":"t","text":"x","replaces":["D1"],"reason":"changed-mind"}` + "\n"
	if err != nil || string(got) != want {
		t.Errorf("record.jsonl = %q, %v;\nwant %q", got, err, want)
	}
}

func TestAddRefusesARecordOfAnotherFormatWhichShowStillReads(t *testing.T) {
	l := newLedger(t)
	l.add(dec())
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 2\nowner = \"Lee\"\n")

	code, stdout, stderr := l.run(t.Context(), dec(), "add")

	want := "ledger: .ledger.toml: the record is format 2, newer than this Ledger, which writes format 1, so it can be read but not written\n" +
		"fix: upgrade Ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger add = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if code, stdout, _ := l.run(t.Context(), "", "show", "D1"); code != 0 || stdout == "" {
		t.Errorf("ledger show D1 = %d, stdout %q; want D1 shown", code, stdout)
	}
}

func TestAddSaysWhyItRefusedAnEntry(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "nothing on stdin",
			input: " \n",
			want:  "ledger: add reads one entry, a JSON object, on stdin, and stdin was empty\n",
		},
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

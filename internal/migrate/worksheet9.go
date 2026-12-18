package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// Worksheet9 is the worksheet of format 9's migration, from the repository's
// root: each thing in the log that needs judgement, for the project's own
// Claude to fill in, left uncommitted, and deleted once the migration is
// done.
const Worksheet9 = record.Dir + "/migrate-9.toml"

// Ask is what an item of the worksheet asks. It's written in the worksheet,
// so each value is its table's name there.
type Ask string

// What the worksheet asks.
const (
	// AskSignOff asks the commit of a sign-off or a scrapping the migration
	// couldn't find in its text: a decision naming specs whose title or text
	// says it signed one off or scrapped it, or one whose text gives where a
	// spec was last.
	AskSignOff Ask = "signoff"
	// AskNote asks the commits a note on a decision no spec cites names as
	// where the decision was built, or that it names none.
	AskNote Ask = "note"
	// AskEvidence asks whether a path evidence names outside .ledger/ is an
	// artefact, which stays, or code, which leaves evidence for commits.
	AskEvidence Ask = "evidence"
)

// Item is a thing the worksheet asks of one line of the log: what, the
// line, from 1, the entry on it, by its id, or for an entry that changes
// another, its type and the other's id, and for evidence, its path.
type Item struct {
	Ask   Ask
	Line  int
	Entry string
	Path  string
}

// Where names the line the item is on, and its entry.
func (i Item) Where() string {
	return fmt.Sprintf("%s:%d, %s", record.LogPath, i.Line, i.Entry)
}

// Question is what the item asks, as migrate says what is left.
func (i Item) Question() string {
	switch i.Ask {
	case AskSignOff:
		return "a sign-off or a scrapping, as its title or text says: commits, a commit holding its spec, the one it was agreed at or, " +
			"for a scrapping, the last that held it; or none = true where it signs off or scraps no spec"
	case AskNote:
		return "a note on a decision no spec cites: commits, where the decision was built, or none = true where it names no build"
	case AskEvidence:
		return "evidence " + i.Path + ": kind, artefact or code, and for code, its commits: the one the entry's text names, else the one suggested; " +
			"code not committed yet is an artefact"
	}
	return string(i.Ask)
}

// Kind is what a path evidence names is, as the worksheet says.
type Kind string

// The kinds of evidence.
const (
	KindArtefact Kind = "artefact" // a doc, a history or frozen file, data or an image: it stays in evidence
	KindCode     Kind = "code"     // code, config included: named by commits, never by a path (D8c446)
)

// answer is what the worksheet says of an item: the commits it gives, as
// given, that it has none, and for evidence, its kind.
type answer struct {
	commits []string
	none    bool
	kind    Kind
}

// filled reports whether a is the item's answer, whole; its error is one
// that can't be: both commits and none, or a kind that isn't one.
func (a answer) filled(i Item) (bool, error) {
	if i.Ask == AskEvidence {
		switch a.kind {
		case "":
			return false, nil
		case KindArtefact:
			return true, nil
		case KindCode:
			return len(a.commits) > 0, nil
		}
		return false, fmt.Errorf("%s: kind is %q: it is artefact or code", i.Where(), a.kind)
	}
	if len(a.commits) > 0 && a.none {
		return false, fmt.Errorf("%s: give its commits or none = true, not both", i.Where())
	}
	return len(a.commits) > 0 || a.none, nil
}

// gives are the commits a gives the line item is on: none for evidence
// that isn't code.
func (a answer) gives(i Item) []string {
	if i.Ask == AskEvidence && a.kind != KindCode {
		return nil
	}
	return a.commits
}

// sheetTOML is the worksheet as its file holds it.
type sheetTOML struct {
	SignOff  []answerTOML   `toml:"signoff,omitempty"`
	Note     []answerTOML   `toml:"note,omitempty"`
	Evidence []evidenceTOML `toml:"evidence,omitempty"`
}

type answerTOML struct {
	Line    int      `toml:"line"`
	Entry   string   `toml:"entry"`
	Commits []string `toml:"commits"`
	None    bool     `toml:"none"`
}

type evidenceTOML struct {
	Line    int      `toml:"line"`
	Entry   string   `toml:"entry"`
	Path    string   `toml:"path"`
	Kind    string   `toml:"kind"`
	Commits []string `toml:"commits"`
}

// worksheetHeader opens the worksheet: what it is, what to fill in, and that
// it is a one-off.
const worksheetHeader = `# The worksheet of Ledger's migration to format 9: a one-off.
#
# Rewriting the record's committed lines is never a feature of Ledger. Lee
# agreed it once, for format 9's migration, which rewrites the lines below in
# place. It is never to be used again once the migration is done: any later
# correction is a new entry.
#
# Each item names its line of .ledger/record.jsonl, and the entry on it: read
# the line, then fill the item in. Give each commit by its hash.
#
# - signoff: a decision naming a spec whose title or text says it signed
#   the spec off or scrapped it, as "Sign off specs/<name>.md" or
#   "specs/<name>.md is scrapped" do, whose commit wasn't found in its text.
#   commits = ["<hash>"], a commit holding the spec: the one it was agreed
#   at, or for a scrapping the last that held it. none = true, where the
#   decision neither signs a spec off nor scraps one.
# - note: a note on a decision no spec cites. commits, the commits on the
#   default branch where the decision was built, where the note says it was
#   built; or none = true, where it doesn't.
# - evidence: a path outside .ledger/ an entry gives as evidence. kind =
#   "artefact", for a doc, a history or frozen file, data or an image, which
#   stays in evidence; or kind = "code", config included, which leaves
#   evidence for commits. For code, give the commit the code was read at
#   where the entry's own text names it; else keep the suggestion, the
#   commit that recorded the entry's line. Code not committed yet stays a
#   path: give it kind = "artefact", as nothing is committed while the
#   migration waits.
#
# Then run ledger migrate again. Leave this file uncommitted: the migration
# deletes it.

`

// encodeWorksheet is the worksheet asking items, in order, each as answers
// answers it, where it does; else unfilled, an evidence item's commits
// suggested by suggest, which gives the commit that first held a line, by
// its number, or "".
func encodeWorksheet(items []Item, answers map[Item]answer, suggest func(line int) string) ([]byte, error) {
	var sheet sheetTOML
	for _, i := range items {
		a, ok := answers[i]
		if !ok && i.Ask == AskEvidence {
			if c := suggest(i.Line); c != "" {
				a.commits = []string{c}
			}
		}
		commits := append([]string{}, a.commits...)
		switch i.Ask {
		case AskSignOff:
			sheet.SignOff = append(sheet.SignOff, answerTOML{Line: i.Line, Entry: i.Entry, Commits: commits, None: a.none})
		case AskNote:
			sheet.Note = append(sheet.Note, answerTOML{Line: i.Line, Entry: i.Entry, Commits: commits, None: a.none})
		case AskEvidence:
			sheet.Evidence = append(sheet.Evidence, evidenceTOML{Line: i.Line, Entry: i.Entry, Path: i.Path, Kind: string(a.kind), Commits: commits})
		}
	}
	var out bytes.Buffer
	out.WriteString(worksheetHeader)
	enc := toml.NewEncoder(&out)
	enc.Indent = ""
	if err := enc.Encode(sheet); err != nil {
		return nil, fmt.Errorf("write %s: %w", Worksheet9, err)
	}
	return out.Bytes(), nil
}

// readWorksheet is what the worksheet, text, says of each item it holds.
// It refuses a key it doesn't know.
func readWorksheet(text []byte) (map[Item]answer, error) {
	var sheet sheetTOML
	md, err := toml.Decode(string(text), &sheet)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Worksheet9, err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		keys := make([]string, len(unknown))
		for i, k := range unknown {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("%s: unknown %s", Worksheet9, record.AndList(keys))
	}
	answers := make(map[Item]answer)
	add := func(i Item, a answer) error {
		if _, twice := answers[i]; twice {
			return fmt.Errorf("%s: %s is given twice", Worksheet9, i.Where())
		}
		answers[i] = a
		return nil
	}
	var errs []error
	for _, s := range sheet.SignOff {
		errs = append(errs, add(Item{Ask: AskSignOff, Line: s.Line, Entry: s.Entry}, answer{commits: s.Commits, none: s.None}))
	}
	for _, n := range sheet.Note {
		errs = append(errs, add(Item{Ask: AskNote, Line: n.Line, Entry: n.Entry}, answer{commits: n.Commits, none: n.None}))
	}
	for _, e := range sheet.Evidence {
		errs = append(errs, add(Item{Ask: AskEvidence, Line: e.Line, Entry: e.Entry, Path: e.Path}, answer{commits: e.Commits, kind: Kind(e.Kind)}))
	}
	return answers, errors.Join(errs...)
}

// worksheetStale is the error of a worksheet that no longer fits the
// record, why saying where.
func worksheetStale(why string) error {
	return fmt.Errorf("%s doesn't match the record: %s; delete it and run ledger migrate again, which writes it afresh", Worksheet9, why)
}

// byLine orders items by their line, then what they ask, then their path.
func byLine(a, b Item) int {
	if a.Line != b.Line {
		return a.Line - b.Line
	}
	return strings.Compare(string(a.Ask)+a.Path, string(b.Ask)+b.Path)
}

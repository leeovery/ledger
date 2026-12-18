package migrate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Worksheet9 is the worksheet of format 9's migration, from the repository's
// root: each thing in the log that needs judgement, for the project's own
// Claude to fill in, left uncommitted, and deleted once the migration is
// done.
const Worksheet9 = record.Dir + "/migrate-9.toml"

// LeftoverWorksheet is what is said of the worksheet where it is left over
// once the record is at format 9 or later.
const LeftoverWorksheet = "is left over from format 9's one-off migration, which is done: delete it"

// leftoverAt reports whether the project at root, whose record is at the
// format, holds the worksheet though the record is at format 9 or later.
func leftoverAt(root string, format int) (bool, error) {
	if project.Older(format, RewriteFormat) {
		return false, nil
	}
	_, err := os.Stat(at(root, Worksheet9))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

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
	Line        int      `toml:"line"`
	Entry       string   `toml:"entry"`
	Fingerprint string   `toml:"fingerprint"`
	Commits     []string `toml:"commits"`
	None        bool     `toml:"none"`
}

type evidenceTOML struct {
	Line        int      `toml:"line"`
	Entry       string   `toml:"entry"`
	Fingerprint string   `toml:"fingerprint"`
	Path        string   `toml:"path"`
	Kind        string   `toml:"kind"`
	Commits     []string `toml:"commits"`
}

// fingerprint is what ties an item to its line's text, text, wherever the
// line comes to stand: a hash of it, short enough to read.
func fingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// given is an item as the worksheet gives it: the item, as it was written,
// the fingerprint of its line's text, and its answer.
type given struct {
	item  Item
	print string
	a     answer
}

// key is what an item is known by, wherever its line stands: what it
// asks, its line's fingerprint, and for evidence, its path.
type key struct {
	ask         Ask
	print, path string
}

func (g given) key() key { return key{ask: g.item.Ask, print: g.print, path: g.item.Path} }

// worksheetHeader opens the worksheet: what it is, what to fill in, and that
// it is a one-off.
const worksheetHeader = `# The worksheet of Ledger's migration to format 9: a one-off.
#
# Rewriting the record's committed lines is never a feature of Ledger. It is
# a one-off made for format 9's migration alone, which rewrites the lines
# below in place. It is never to be used again once the migration is done:
# any later correction is a new entry.
#
# Each item names its line of .ledger/record.jsonl, and the entry on it: read
# the line, then fill the item in. Give each commit by its hash. Leave each
# fingerprint as it is: it ties the item to its line's text, so an answer
# follows the line where a pull moves it.
#
# - signoff: a decision naming a spec whose title or text says it signed
#   the spec off or scrapped it, as "Sign off specs/<name>.md" or
#   "specs/<name>.md is scrapped" do, whose commit wasn't found in its text.
#   commits = ["<hash>"], a commit holding the spec: the one it was agreed
#   at, or for a scrapping the last that held it. none = true, where the
#   decision neither signs a spec off nor scraps one.
# - note: a note on a decision no spec cites. commits, the commits on the
#   default branch where the decision was built, where the note says it was
#   built; or none = true, where it doesn't. Where the work was built on a
#   branch, give the commit where it merged into the default branch: a
#   commit on a branch deleted later is reported as one the repository
#   doesn't hold.
# - evidence: a path outside .ledger/ an entry gives as evidence. kind =
#   "artefact", for a doc, a history or frozen file, data or an image, which
#   stays in evidence; or kind = "code", config included, which leaves
#   evidence for commits. For code, give the commit the code was read at
#   where the entry's own text names it; else keep the suggestion, the
#   commit that recorded the entry's line. Where none is suggested, find
#   the commit that first held the line, as git log -S finds it given a
#   phrase of the line, or give the one the entry's text names. Code not
#   committed yet stays a path: give it kind = "artefact", as nothing is
#   committed while the migration waits.
#
# Then run ledger migrate again. Leave this file uncommitted: the migration
# deletes it.

`

// encodeWorksheet is the worksheet asking items, in order, each with the
// fingerprint of its line, as prints gives it by the line's number, and
// as answers answers it, where it does; else unfilled, an evidence item's
// commits suggested by suggest, which gives the commit that first held a
// line, by its number, or "".
func encodeWorksheet(items []Item, prints map[int]string, answers map[Item]answer, suggest func(line int) string) ([]byte, error) {
	var sheet sheetTOML
	for _, i := range items {
		a, ok := answers[i]
		if !ok && i.Ask == AskEvidence {
			if c := suggest(i.Line); c != "" {
				a.commits = []string{c}
			}
		}
		commits := append([]string{}, a.commits...)
		print := prints[i.Line]
		switch i.Ask {
		case AskSignOff:
			sheet.SignOff = append(sheet.SignOff, answerTOML{Line: i.Line, Entry: i.Entry, Fingerprint: print, Commits: commits, None: a.none})
		case AskNote:
			sheet.Note = append(sheet.Note, answerTOML{Line: i.Line, Entry: i.Entry, Fingerprint: print, Commits: commits, None: a.none})
		case AskEvidence:
			sheet.Evidence = append(sheet.Evidence, evidenceTOML{Line: i.Line, Entry: i.Entry, Fingerprint: print, Path: i.Path, Kind: string(a.kind), Commits: commits})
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

// readWorksheet is what the worksheet, text, says of each item it holds,
// in its order. It refuses a key it doesn't know, and an item given twice.
func readWorksheet(text []byte) ([]given, error) {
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
	var all []given
	seen := make(map[key]bool)
	var errs []error
	add := func(g given) {
		if seen[g.key()] {
			errs = append(errs, fmt.Errorf("%s: %s is given twice", Worksheet9, g.item.Where()))
		}
		seen[g.key()] = true
		all = append(all, g)
	}
	for _, s := range sheet.SignOff {
		add(given{item: Item{Ask: AskSignOff, Line: s.Line, Entry: s.Entry}, print: s.Fingerprint, a: answer{commits: s.Commits, none: s.None}})
	}
	for _, n := range sheet.Note {
		add(given{item: Item{Ask: AskNote, Line: n.Line, Entry: n.Entry}, print: n.Fingerprint, a: answer{commits: n.Commits, none: n.None}})
	}
	for _, e := range sheet.Evidence {
		add(given{item: Item{Ask: AskEvidence, Line: e.Line, Entry: e.Entry, Path: e.Path}, print: e.Fingerprint, a: answer{commits: e.Commits, kind: Kind(e.Kind)}})
	}
	return all, errors.Join(errs...)
}

// carried are the answers sheet, the worksheet's items, gives items, those
// the log asks now, each matched by its line's fingerprint, prints giving
// each line's by its number, whatever line it stands on now, as a pull
// with rebase moves a line on; and how many it matched to a line or an
// entry otherwise than as written. Its error is an answered item whose line
// the log no longer holds. One the log holds but no longer asks, as a note
// on a decision a spec now cites, is passed over.
func carried(sheet []given, items []Item, prints map[int]string) (map[Item]answer, int, error) {
	asked := make(map[key]Item, len(items))
	for _, i := range items {
		asked[key{ask: i.Ask, print: prints[i.Line], path: i.Path}] = i
	}
	held := make(map[string]bool, len(prints))
	for _, p := range prints {
		held[p] = true
	}
	answers := make(map[Item]answer)
	moved := 0
	for _, g := range sheet {
		i, ok := asked[g.key()]
		switch {
		case ok:
			answers[i] = g.a
			if i.Line != g.item.Line || i.Entry != g.item.Entry {
				moved++
			}
		case !held[g.print]:
			return nil, 0, worksheetStale("it answers " + g.item.Where() + ", a line the log no longer holds")
		}
	}
	return answers, moved, nil
}

// worksheetStale is the error of a worksheet that no longer fits the
// record, why saying where.
func worksheetStale(why string) error {
	return fmt.Errorf("%s doesn't match the record: %s; delete it and run ledger migrate again, which writes it afresh", Worksheet9, why)
}

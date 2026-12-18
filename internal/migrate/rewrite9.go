package migrate

import (
	"bytes"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// RewriteFormat is the format whose migration rewrote committed lines of the
// log in place. Rewriting committed lines is never a feature of Ledger: this
// was a one-off, by Lee's agreement, for format 9 alone (D55v7q).
const RewriteFormat = 9

// CrossesRewrite reports whether a commit whose record is at format to, on a
// parent at format from, moves the record across format 9's migration: from
// before format 9, to format 9 or later. Such a commit, and it alone, may
// rewrite committed lines as Rewrites allows.
func CrossesRewrite(from, to int) bool {
	return project.Older(from, RewriteFormat) && !project.Older(to, RewriteFormat)
}

// FormatChange is what a commit did to the format the settings name: the
// commit and its parents, the format it named before, From, 0 where it
// named none, and the format it names after, To.
type FormatChange struct {
	git.Parented
	From, To int
}

// Moved reports whether the commit moved the format from one to another,
// rather than first naming one.
func (c FormatChange) Moved() bool { return c.From != 0 && c.From != c.To }

// FormatChanges are the commits of edits, each a commit's edit to the
// settings, that set the format they name, in order: a merge, whose
// changes git shows none of, is never among them.
func FormatChanges(edits []git.Edit) []FormatChange {
	var changes []FormatChange
	for _, e := range edits {
		to, sets := formatIn(e.Added)
		if !sets {
			continue
		}
		from, _ := formatIn(e.Removed)
		changes = append(changes, FormatChange{Parented: e.Parented, From: from, To: to})
	}
	return changes
}

// formatIn is the format the first of lines, lines of the settings, to
// name one names, and whether one does.
func formatIn(lines []string) (int, bool) {
	for _, l := range lines {
		if format, ok := settings.FormatOf([]byte(l)); ok {
			return format, true
		}
	}
	return 0, false
}

// Rewrites reports whether now is old, a committed line of the log, as
// format 9's migration may rewrite it: gaining a commit, or losing a path
// from its evidence, or both, and differing by nothing else; the commits it
// held kept first, each path it loses outside .ledger/, as code is, the
// rest kept in order, and every other field, compared decoded, the same. A
// line written afresh with nothing gained or lost, its fields reordered or
// spaced otherwise, is no rewrite.
func Rewrites(old, now string, ks record.Kinds) bool {
	o, ok := parsedLine(old, ks)
	if !ok || old == now {
		return false
	}
	n, ok := parsedLine(now, ks)
	return ok && rewrites(o, n)
}

// RewrittenApart reports whether a and b, two lines of the log, are one
// entry rewritten two ways, as two branches that each ran format 9's
// migration leave it: every field but commits and evidence the same,
// compared decoded, and those differing, neither line a rewrite of the
// other, as Rewrites reads them.
func RewrittenApart(a, b string, ks record.Kinds) bool {
	x, ok := parsedLine(a, ks)
	if !ok {
		return false
	}
	y, ok := parsedLine(b, ks)
	return ok && apart(x, y)
}

// ApartFrom are the lines of some each mapped to the lines of others that
// hold its entry rewritten otherwise, as RewrittenApart reads two lines; a
// line of some with none is left out.
func ApartFrom(some, others []string, ks record.Kinds) map[string][]string {
	byRest := make(map[string][]rewritable)
	var ids []string
	for _, l := range some {
		if r, ok := parsedLine(l, ks); ok {
			byRest[r.rest] = append(byRest[r.rest], r)
			ids = append(ids, `"`+string(r.entry.ID)+`"`)
		}
	}
	out := make(map[string][]string)
	for _, l := range others {
		// A line of the entry names its id: a cheaper test than reading it.
		if !slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(l, id) }) {
			continue
		}
		o, ok := parsedLine(l, ks)
		if !ok {
			continue
		}
		for _, r := range byRest[o.rest] {
			if apart(r, o) {
				out[r.raw] = append(out[r.raw], l)
			}
		}
	}
	return out
}

// apart reports whether x and y are one entry rewritten two ways, as
// RewrittenApart says.
func apart(x, y rewritable) bool {
	return x.raw != y.raw && x.rest == y.rest && !rewrites(x, y) && !rewrites(y, x) &&
		(!slices.Equal(x.entry.Commits, y.entry.Commits) || !slices.Equal(x.entry.Evidence, y.entry.Evidence))
}

// Rewritten are the lines of old, a log, that now, the log after format 9's
// migration, holds rewritten, as Rewrites allows, each mapped to the line
// that took its place: each line of old now lacks, to a line of now that
// old lacks and rewrites it, the first. A line either can't read is none.
func Rewritten(old, now []byte, ks record.Kinds) map[string]string {
	oldHolds, nowHolds := lineSet(old), lineSet(now)
	byRest := make(map[string][]rewritable)
	for _, l := range record.LineTexts(now) {
		if r, ok := parsedLine(l, ks); ok && !oldHolds[l] {
			byRest[r.rest] = append(byRest[r.rest], r)
		}
	}
	out := make(map[string]string)
	for _, l := range record.LineTexts(old) {
		o, ok := parsedLine(l, ks)
		if !ok || nowHolds[l] {
			continue
		}
		if i := slices.IndexFunc(byRest[o.rest], func(n rewritable) bool { return rewrites(o, n) }); i >= 0 {
			out[l] = byRest[o.rest][i].raw
		}
	}
	return out
}

// lineSet are the lines of log, each once.
func lineSet(log []byte) map[string]bool {
	set := make(map[string]bool)
	for _, l := range record.LineTexts(log) {
		set[l] = true
	}
	return set
}

// Became is log with each of its lines that became maps, every copy, as
// git's union rule may leave a line twice, replaced by what it became,
// keeping its line break. Every other line keeps its bytes.
func Became(log []byte, became map[string]string) []byte {
	if len(became) == 0 {
		return log
	}
	var out bytes.Buffer
	for line := range bytes.Lines(log) {
		text := strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r") // as record.LineTexts reads it
		if now, ok := became[text]; ok {
			out.WriteString(now + string(line[len(text):]))
			continue
		}
		out.Write(line)
	}
	return out.Bytes()
}

// rewritable is a line of the log, read: as written, its entry, and the
// rest of it beside its commits and its evidence, as encoded.
type rewritable struct {
	raw   string
	entry record.Entry
	rest  string
}

// parsedLine is the line l read, and whether it reads as an entry.
func parsedLine(l string, ks record.Kinds) (rewritable, bool) {
	e, err := record.ParseLine([]byte(l), ks)
	if err != nil {
		return rewritable{}, false
	}
	rest := e
	rest.Commits, rest.Evidence = nil, nil
	encoded, err := record.Encode(rest)
	if err != nil {
		return rewritable{}, false
	}
	return rewritable{raw: l, entry: e, rest: string(encoded)}, true
}

// rewrites reports whether n is o as format 9's migration may rewrite it,
// as Rewrites says.
func rewrites(o, n rewritable) bool {
	gains := len(n.entry.Commits) > len(o.entry.Commits)
	loses := len(n.entry.Evidence) < len(o.entry.Evidence)
	return (gains || loses) && o.rest == n.rest &&
		len(n.entry.Commits) >= len(o.entry.Commits) && slices.Equal(n.entry.Commits[:len(o.entry.Commits)], o.entry.Commits) &&
		losesCodeAlone(o.entry.Evidence, n.entry.Evidence)
}

// losesCodeAlone reports whether now is old with only paths outside
// .ledger/ taken out, as code is named, the rest kept in order.
func losesCodeAlone(old, now []string) bool {
	at := 0
	for _, ev := range old {
		if at < len(now) && now[at] == ev {
			at++
			continue
		}
		if !outsideLedger(ev) {
			return false
		}
	}
	return at == len(now)
}

// outsideLedger reports whether evidence, a path from .ledger/, names a
// path in the repository outside .ledger/, as code is.
func outsideLedger(evidence string) bool {
	p, inRepo := record.EvidencePath(evidence)
	return inRepo && p != record.Dir && !strings.HasPrefix(p, record.Dir+"/")
}

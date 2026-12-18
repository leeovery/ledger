package migrate

import (
	"bytes"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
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

// Rewrites reports whether now is old, a committed line of the log, as
// format 9's migration may rewrite it: differing only by gaining commits,
// those it held kept first, and by losing paths from its evidence, each
// outside .ledger/, as code is, the rest kept in order; every other field,
// compared decoded, the same.
func Rewrites(old, now string, ks record.Kinds) bool {
	o, ok := parsedLine(old, ks)
	if !ok || old == now {
		return false
	}
	n, ok := parsedLine(now, ks)
	return ok && rewrites(o, n)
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
	return o.raw != n.raw && o.rest == n.rest &&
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

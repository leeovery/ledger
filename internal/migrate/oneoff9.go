package migrate

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// oneOff is format 9's migration of the log's committed lines, a one-off by
// Lee's agreement (D55v7q), read with git: repo, and commits, which asks it
// what commits hold, as a check asks; the log's kinds ks; and cited,
// whether a spec cites an entry.
type oneOff struct {
	repo    git.Repo
	commits record.Commits
	ks      record.Kinds
	cited   func(record.ID) bool
}

// rewrite is what the one-off makes of the log: rewritten, what it did,
// how many lines it rewrote, and whether it read a worksheet, to delete,
// once nothing is left to fill in; else the items left, and the worksheet
// to write, where it writes one, with how many items it adds to one
// written before, and how many of its items it moves to another line; and
// why each item left that was answered is no answer.
type rewrite struct {
	log     []byte
	did     string
	lines   int
	sheeted bool
	left    []Item
	why     map[Item]string
	sheet   []byte
	added   int
	moved   int
}

// plan is the one-off over log, the log as format 8 leaves it, given sheet,
// the worksheet's text, nil where there is none. With nothing needing
// judgement, or sheet answering all of it, the log is rewritten. Else the
// items left are named; and where the log asks an item sheet lacks, as
// where there is no worksheet, or the log has gained lines since it was
// written, or one of its items stands on another line now, the worksheet
// is written with every answer sheet gives kept, each matched to its line
// by the line's fingerprint, and each evidence item new to it suggesting
// the commit that first held its line, where HEAD holds the log at format
// 8, as read here. An item answered with a commit the rewrite can't take,
// as answered judges it, is left, saying why. Its error is a log that
// doesn't read, git failing, or a worksheet that doesn't read or answers an
// item whose line the log no longer holds.
func (o oneOff) plan(ctx context.Context, log, sheet []byte) (rewrite, error) {
	lines, err := record.ParseLog(log, o.ks)
	if err != nil {
		return rewrite{}, err
	}
	settled, err := o.settle(ctx, lines)
	if err != nil {
		return rewrite{}, err
	}
	prints := fingerprints(lines, log)
	items := o.items(lines, settled)
	answers, moved := map[Item]answer{}, 0
	if sheet != nil {
		given, err := readWorksheet(sheet)
		if err != nil {
			return rewrite{}, err
		}
		if answers, moved, err = carried(given, items, prints); err != nil {
			return rewrite{}, err
		}
	}
	full, why, err := o.answered(ctx, lines, items, answers)
	if err != nil {
		return rewrite{}, err
	}
	left, err := unfilled(items, answers, why)
	if err != nil {
		return rewrite{}, err
	}
	fresh := missing(items, answers)
	if len(fresh) > 0 || len(left) > 0 && moved > 0 {
		r := rewrite{left: left, why: why}
		if sheet != nil {
			r.added, r.moved = len(fresh), moved
		}
		r.sheet, err = o.sheetWith(ctx, lines, prints, items, answers)
		return r, err
	}
	if len(left) > 0 {
		return rewrite{left: left, why: why}, nil
	}
	edits, n := editsOf(lines, settled, items, answers, full)
	var rewritten []byte
	if rewritten, n.lines, err = rewriteLines(log, lines, edits, o.ks); err != nil {
		return rewrite{}, err
	}
	n.sheeted = sheet != nil
	return rewrite{log: rewritten, did: n.did(), lines: n.lines, sheeted: n.sheeted}, nil
}

// fingerprints are the fingerprints of the text of each of lines, those of
// log, by the line's number: each its own, as lines holds no text twice.
func fingerprints(lines []record.Line, log []byte) map[int]string {
	texts := record.LineTexts(log)
	prints := make(map[int]string, len(lines))
	for _, l := range lines {
		prints[l.Num] = fingerprint(texts[l.Num-1])
	}
	return prints
}

// sheetWith is the worksheet asking items, of lines, each by its line's
// fingerprint as prints gives it, with answers kept.
func (o oneOff) sheetWith(ctx context.Context, lines []record.Line, prints map[int]string, items []Item, answers map[Item]answer) ([]byte, error) {
	suggest, err := o.suggestions(ctx, lines)
	if err != nil {
		return nil, err
	}
	return encodeWorksheet(items, prints, answers, suggest)
}

// missing are the items of items answers holds none for, in order.
func missing(items []Item, answers map[Item]answer) []Item {
	var out []Item
	for _, i := range items {
		if _, ok := answers[i]; !ok {
			out = append(out, i)
		}
	}
	return out
}

// unfilled are the items of items answers leaves unfilled, or answers
// with what why says is no answer, in order.
func unfilled(items []Item, answers map[Item]answer, why map[Item]string) ([]Item, error) {
	var left []Item
	for _, i := range items {
		filled, err := answers[i].filled(i)
		if err != nil {
			return nil, err
		}
		if !filled || why[i] != "" {
			left = append(left, i)
		}
	}
	return left, nil
}

// claim is a commit a decision's text gives for its spec: a sign-off's,
// "at commit <hash>", for the specs it names; or a scrapping's,
// "specs/<name>.md was last at <hash>", for that spec.
type claim struct {
	hash  string
	specs []record.SpecName
}

var (
	signedAt = regexp.MustCompile(`\bat commit ([0-9a-f]{4,64})\b`)
	lastAt   = regexp.MustCompile(`\b(specs/\S+?\.md) was last at ([0-9a-f]{4,64})\b`)
)

// claimsOf are the commits e, a decision, gives for its specs in its text,
// in order: for a sign-off, only where it names specs.
func claimsOf(e record.Entry) []claim {
	var out []claim
	if len(e.Specs) > 0 {
		for _, m := range signedAt.FindAllStringSubmatch(e.Text, -1) {
			out = append(out, claim{hash: m[1], specs: e.Specs})
		}
	}
	for _, m := range lastAt.FindAllStringSubmatch(e.Text, -1) {
		if n, ok := record.SpecNameOf(m[1]); ok {
			out = append(out, claim{hash: m[2], specs: []record.SpecName{n}})
		}
	}
	return out
}

// byLineNum are the entries of lines, by their line's number.
func byLineNum(lines []record.Line) map[int]record.Entry {
	out := make(map[int]record.Entry, len(lines))
	for _, l := range lines {
		out[l.Num] = l.Entry
	}
	return out
}

// asksSignOff reports whether the migration asks of e as a sign-off or a
// scrapping: a net wider than the check's, as an extra question costs
// little and a missed one leaves a commit unrecorded. e is a decision that
// is a sign-off, as record.SignOff reads it; or whose title or text says it
// signs off or scraps one of the specs it names, as signOffWords reads it;
// or whose text gives where a spec was last, as a scrapping gave it before
// format 9.
func asksSignOff(e record.Entry) bool {
	if e.Type != record.TypeDecision {
		return false
	}
	if _, ok := record.SignOff(e); ok {
		return true
	}
	return slices.ContainsFunc(e.Specs, func(n record.SpecName) bool {
		says := signOffWords(n)
		return says.MatchString(e.Title) || says.MatchString(e.Text)
	}) || len(lastSpecs(e)) > 0
}

// signOffWords reads a title or a text that says the spec n was signed off
// or scrapped, the spec named by its path, as "signed off specs/<name>.md",
// "specs/<name>.md is signed off" and "specs/<name>.md is scrapped" do. A
// word alone, as "a sign-off gives its commit", is none.
func signOffWords(n record.SpecName) *regexp.Regexp {
	at := regexp.QuoteMeta(n.Live())
	return regexp.MustCompile(`(?is)\bsign(s|ed)?[ -]off ` + at + `\b|` + at + `\b.*\b(sign(s|ed)?[ -]off|scrap(s|ped))\b`)
}

// specsOf are the specs e, a decision, signs off or scraps: those it
// names, then those its text gives where they were last.
func specsOf(e record.Entry) []record.SpecName {
	return slices.Concat(e.Specs, lastSpecs(e))
}

// lastSpecs are the specs e's text gives where they were last, as a
// scrapping gave it before format 9.
func lastSpecs(e record.Entry) []record.SpecName {
	var out []record.SpecName
	for _, m := range lastAt.FindAllStringSubmatch(e.Text, -1) {
		if n, ok := record.SpecNameOf(m[1]); ok {
			out = append(out, n)
		}
	}
	return out
}

// settle is what the one-off settles itself (D798ts): the commits each
// decision of lines gains, by its line, each a commit its text gives for a
// spec, as claimsOf reads them, by its full hash, where git finds the
// commit, and finds it holds one of the specs, live or built. git is asked
// twice, however many there are.
func (o oneOff) settle(ctx context.Context, lines []record.Line) (map[int][]record.Commit, error) {
	type pending struct {
		line  int
		claim claim
	}
	var all []pending
	var hashes []string
	for _, l := range lines {
		if l.Entry.Type != record.TypeDecision {
			continue
		}
		for _, c := range claimsOf(l.Entry) {
			all = append(all, pending{line: l.Num, claim: c})
			hashes = append(hashes, c.hash)
		}
	}
	full, err := o.resolve(ctx, hashes)
	if err != nil {
		return nil, err
	}
	var asked []record.Object
	for _, p := range all {
		if c := full[p.claim.hash]; c != "" {
			asked = append(asked, record.SpecObjects(c, p.claim.specs)...)
		}
	}
	held, err := o.commits.Holds(ctx, asked)
	if err != nil {
		return nil, err
	}
	out := make(map[int][]record.Commit)
	for _, p := range all {
		c := full[p.claim.hash]
		if c != "" && record.HoldsASpec(c, p.claim.specs, held) && !slices.Contains(out[p.line], c) {
			out[p.line] = append(out[p.line], c)
		}
	}
	return out, nil
}

// resolve is the full hash of the commit each of hashes names, by the
// hash: "" for one naming none, asked of git once.
func (o oneOff) resolve(ctx context.Context, hashes []string) (map[string]record.Commit, error) {
	hashes = slices.Compact(slices.Sorted(slices.Values(hashes)))
	out := make(map[string]record.Commit, len(hashes))
	if len(hashes) == 0 {
		return out, nil
	}
	ids, err := o.repo.Commits(ctx, hashes)
	if err != nil {
		return nil, err
	}
	for i, h := range hashes {
		out[h] = record.Commit(ids[i])
	}
	return out, nil
}

// items are what of lines needs judgement, as the worksheet asks it: each
// sign-off or scrapping that settled, its commits by line, leaves without
// one; each note on a decision no spec cites; and each path outside
// .ledger/ that evidence names, on any entry, each once a line. Sign-offs
// come first, then notes, then evidence, each in the log's order.
func (o oneOff) items(lines []record.Line, settled map[int][]record.Commit) []Item {
	var signOffs, notes, evidence []Item
	for _, l := range lines {
		e := l.Entry
		if asksSignOff(e) && len(settled[l.Num]) == 0 {
			signOffs = append(signOffs, Item{Ask: AskSignOff, Line: l.Num, Entry: o.entryName(e)})
		}
		if e.Type == record.TypeNote && o.isDecision(e.ID) && !o.cited(e.ID) {
			notes = append(notes, Item{Ask: AskNote, Line: l.Num, Entry: o.entryName(e)})
		}
		for _, ev := range e.Evidence {
			i := Item{Ask: AskEvidence, Line: l.Num, Entry: o.entryName(e), Path: ev}
			if outsideLedger(ev) && !slices.Contains(evidence, i) {
				evidence = append(evidence, i)
			}
		}
	}
	return slices.Concat(signOffs, notes, evidence)
}

// isDecision reports whether id names a decision.
func (o oneOff) isDecision(id record.ID) bool {
	k, ok := o.ks.Of(id)
	return ok && k.MadeBy == record.TypeDecision
}

// entryName names e on a worksheet: by its id, where it makes one, else by
// its type and the id it is on, as "note on D105".
func (o oneOff) entryName(e record.Entry) string {
	if _, makes := o.ks.MadeBy(e.Type); makes {
		return string(e.ID)
	}
	return fmt.Sprintf("%s on %s", e.Type, e.ID)
}

// suggestions gives the commit that first held each line of lines, the
// log, by its number, as git blame reads HEAD, once: where HEAD holds the
// log at format 8, which the one-off reads, line for line; "" for every
// line otherwise, and for a line HEAD lacks. Blame looks past each commit
// that moved the record's format on, since a migration may have rewritten
// a line it never first held. A line blame still gives to one of them, one
// it added or one git can't match to an earlier line, has no suggestion,
// rather than a wrong one; nor has a line blame gives to a commit made
// before the day of the entry on it, as git matched a line a move added to
// an older one like it.
func (o oneOff) suggestions(ctx context.Context, lines []record.Line) (func(int) string, error) {
	none := func(int) string { return "" }
	head, ok, err := o.repo.Commit(ctx, "HEAD")
	if err != nil || !ok {
		return none, err
	}
	t, err := o.repo.CommitTree(ctx, head, []string{settings.File, record.LogPath}, func(f string) bool { return f == settings.File })
	if err != nil {
		return none, err
	}
	if format, _ := project.FormatIn(t); format != RewriteFormat-1 || !t.Holds(record.LogPath) {
		return none, nil
	}
	edits, err := o.repo.Edits(ctx, []string{head}, settings.File)
	if err != nil {
		return none, err
	}
	moves := formatMoves(edits)
	commits, err := o.repo.LineCommits(ctx, head, record.LogPath, moves)
	if err != nil {
		return none, err
	}
	days, err := o.repo.CommitDays(ctx, slices.Compact(slices.Sorted(slices.Values(commits))))
	if err != nil {
		return none, err
	}
	entries := byLineNum(lines)
	return func(line int) string {
		if line < 1 || line > len(commits) || slices.Contains(moves, commits[line-1]) {
			return ""
		}
		if c := commits[line-1]; record.Date(days[c]) >= entries[line].Date {
			return c
		}
		return ""
	}, nil
}

// formatMoves are the commits of edits, edits to the settings, that moved
// the record's format from one to another.
func formatMoves(edits []git.Edit) []string {
	var moves []string
	for _, c := range FormatChanges(edits) {
		if c.Moved() {
			moves = append(moves, c.Commit)
		}
	}
	return moves
}

// edit is what the one-off makes of a line: the commits it gains, in
// order, and the evidence it loses.
type edit struct {
	commits []record.Commit
	drop    []string
}

func (ed *edit) gain(commits ...record.Commit) {
	for _, c := range commits {
		if !slices.Contains(ed.commits, c) {
			ed.commits = append(ed.commits, c)
		}
	}
}

// tally is what the one-off rewrote: the lines, the sign-offs and
// scrappings given their commit from their text, those given it from the
// worksheet, the notes given their commits, and the code paths moved from
// evidence into commits; and whether it read a worksheet, to delete.
type tally struct {
	lines, settled, signOffs, notes, code int
	sheeted                               bool
}

// editsOf are what the one-off makes of each line of lines that changes, by
// its line: the commits settled gives first, then those answers gives each
// item, in the items' order, each by its full hash, as full gives them, as
// answered found every one; and what it made, counted.
func editsOf(lines []record.Line, settled map[int][]record.Commit, items []Item, answers map[Item]answer, full map[string]record.Commit) (map[int]*edit, tally) {
	edits := make(map[int]*edit)
	at := func(line int) *edit {
		if edits[line] == nil {
			edits[line] = &edit{}
		}
		return edits[line]
	}
	var n tally
	for _, l := range lines {
		if cs := settled[l.Num]; len(cs) > 0 {
			at(l.Num).gain(cs...)
			n.settled++
		}
	}
	for _, i := range items {
		given := answers[i].gives(i)
		if len(given) == 0 {
			continue
		}
		for _, g := range given {
			at(i.Line).gain(full[g])
		}
		switch i.Ask {
		case AskSignOff:
			n.signOffs++
		case AskNote:
			n.notes++
		case AskEvidence:
			at(i.Line).drop = append(at(i.Line).drop, i.Path)
			n.code++
		}
	}
	return edits, n
}

// answered judges each answer answers gives an item of items, as the
// rewrite takes it: full is each commit given, by its full hash; and why
// says what is wrong with an answer that is none, by its item: a commit the
// repository doesn't hold, or, given a sign-off or a scrapping, one holding
// none of the specs the decision on its line of lines signs off or scraps,
// live or built, as settle asks of a commit its text gives. git is asked
// twice, however many there are.
func (o oneOff) answered(ctx context.Context, lines []record.Line, items []Item, answers map[Item]answer) (map[string]record.Commit, map[Item]string, error) {
	var given []string
	for _, i := range items {
		given = append(given, answers[i].gives(i)...)
	}
	full, err := o.resolve(ctx, given)
	if err != nil {
		return nil, nil, err
	}
	why := make(map[Item]string)
	entries := byLineNum(lines)
	var signOffs []signOffGiven
	for _, i := range items {
		gives := answers[i].gives(i)
		if g := slices.IndexFunc(gives, func(g string) bool { return full[g] == "" }); g >= 0 {
			why[i] = fmt.Sprintf("names commit %s, which this repository doesn't hold: give one by its hash, long enough to name only it", gives[g])
			continue
		}
		for _, g := range gives {
			if i.Ask == AskSignOff {
				signOffs = append(signOffs, signOffGiven{item: i, hash: g, commit: full[g], specs: specsOf(entries[i.Line])})
			}
		}
	}
	held, err := o.holdTheirSpecs(ctx, signOffs)
	if err != nil {
		return nil, nil, err
	}
	maps.Copy(why, held)
	if len(why) == 0 {
		return full, nil, nil
	}
	return full, why, nil
}

// signOffGiven is a commit the worksheet gives a sign-off or a scrapping:
// its item, the hash as given, the commit it names, and the specs the
// decision signs off or scraps.
type signOffGiven struct {
	item   Item
	hash   string
	commit record.Commit
	specs  []record.SpecName
}

// holdTheirSpecs is why each commit of given is none of its item's, by the
// item, where one isn't: it holds none of the specs the decision signs off
// or scraps, live or built. git is asked once.
func (o oneOff) holdTheirSpecs(ctx context.Context, given []signOffGiven) (map[Item]string, error) {
	var asked []record.Object
	for _, g := range given {
		asked = append(asked, record.SpecObjects(g.commit, g.specs)...)
	}
	held, err := o.commits.Holds(ctx, asked)
	if err != nil {
		return nil, err
	}
	why := make(map[Item]string)
	for _, g := range given {
		if _, wrong := why[g.item]; wrong || record.HoldsASpec(g.commit, g.specs, held) {
			continue
		}
		paths := make([]string, len(g.specs))
		for n, spec := range g.specs {
			paths[n] = spec.Live()
		}
		why[g.item] = fmt.Sprintf("names commit %s, which holds none of %s, live or built: give the commit its spec was agreed at, or for a scrapping the last that held it",
			g.hash, record.AndList(paths))
	}
	return why, nil
}

// rewriteLines is log with each line of lines that edits changes
// rewritten, every copy of it, as git's union rule may leave a line twice,
// and how many lines it rewrote. A line it leaves as it was keeps its
// bytes.
func rewriteLines(log []byte, lines []record.Line, edits map[int]*edit, ks record.Kinds) ([]byte, int, error) {
	texts := record.LineTexts(log)
	became := make(map[string]string)
	for _, l := range lines {
		ed, ok := edits[l.Num]
		if !ok {
			continue
		}
		raw := texts[l.Num-1]
		now, err := ed.apply(l.Entry)
		if err != nil {
			return nil, 0, fmt.Errorf("%s:%d: %w", record.LogPath, l.Num, err)
		}
		if now == raw {
			continue
		}
		if !Rewrites(raw, now, ks) {
			return nil, 0, fmt.Errorf("%s:%d: the rewrite is more than format 9's migration may make of a committed line", record.LogPath, l.Num)
		}
		became[raw] = now
	}
	return Became(log, became), len(became), nil
}

// apply is e, the entry on a line, as ed makes it, encoded: its commits
// gained, after any it holds, and its evidence lost.
func (ed edit) apply(e record.Entry) (string, error) {
	for _, c := range ed.commits {
		if !slices.Contains(e.Commits, c) {
			e.Commits = append(e.Commits, c)
		}
	}
	e.Evidence = slices.DeleteFunc(slices.Clone(e.Evidence), func(ev string) bool { return slices.Contains(ed.drop, ev) })
	if len(e.Evidence) == 0 {
		e.Evidence = nil
	}
	line, err := record.Encode(e)
	return string(line), err
}

// did says what the one-off rewrote, and that it deleted the worksheet,
// where it read one.
func (n tally) did() string {
	deleted := ""
	if n.sheeted {
		deleted = ", and deleted " + Worksheet9
	}
	if n.lines == 0 {
		return "rewrote no committed line: nothing in the log needed it" + deleted
	}
	var made []string
	add := func(k int, one, many string) {
		if k > 0 {
			made = append(made, fmt.Sprintf("%d %s", k, plural(k, one, many)))
		}
	}
	add(n.settled, "sign-off or scrapping gained the commit its text gives", "sign-offs and scrappings gained the commit their text gives")
	add(n.signOffs, "more gained its commit from the worksheet", "more gained theirs from the worksheet")
	add(n.notes, "note gained the commits where its decision was built", "notes gained the commits where their decision was built")
	add(n.code, "code path left evidence for commits", "code paths left evidence for commits")
	return fmt.Sprintf("rewrote %d committed %s in place, a one-off made for format 9 alone: %s%s",
		n.lines, plural(n.lines, "line", "lines"), record.AndList(made), deleted)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

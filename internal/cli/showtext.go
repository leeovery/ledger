package cli

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// writeHistory shows an entry and its history as compact text: a line naming
// it and the area it is in now, a line for each of its fields, a line naming
// a question's parts where it has any, a blank line, then a line for each
// thing that has happened to it, each said as what happened, its date, and
// by whom, and last the specs citing it, where any do. Each person and
// contact is named by their current name in people, and each path from the
// repository's root: where it was said, each place it cites, each spec it
// names, as at says each lies now (D2raru), and its evidence. Its evidence
// and commits are each where at's moves say it is now, with where it was
// recorded beside it where a move changed it (D4rrfd, D9aa3p).
func writeHistory(w io.Writer, h record.History, specs []string, people record.People, at where) error {
	out := &lines{w: w, people: people, at: at}
	e := h.Entry
	out.say("%s %s, %s, by %s, in %s", e.ID, h.Kind.Name, e.Date, out.author(e), h.Area)
	fields, err := record.Fields(e)
	if err != nil {
		return err
	}
	for _, f := range fields {
		switch {
		case inHeader(f.Name), saidBelow(f.Name, h):
		case f.Name == "said":
			out.say("said: %s", out.at.said(e.Said))
		case f.Name == "cites":
			out.say("cites: %s", strings.Join(out.at.cites(e.Cites), "; "))
		case f.Name == "specs":
			out.say("specs: %s", strings.Join(out.at.specs(e.Specs), "; "))
		case f.Name == "evidence":
			out.say("evidence: %s", strings.Join(out.at.evidenceMoved(e.Evidence), "; "))
		case f.Name == "commits":
			out.say("commits: %s", strings.Join(out.at.commits(e.Commits), "; "))
		case namesPeople(f.Name):
			out.say("%s: %s", f.Name, out.names(f))
		default:
			out.say("%s: %s", f.Name, fieldText(f))
		}
	}
	if len(h.Parts) > 0 {
		out.say("parts: %s", strings.Join(ids(h.Parts), ", "))
	}
	out.say("")
	writeNotes(out, h.Notes)
	writeKeeps(out, h.Keeps)
	writeForce(out, h.Force)
	writeAgreement(out, h.Agreement)
	writeAnswering(out, h.Answering)
	writeTrial(out, h.Trial)
	writeWithdrawal(out, h.Withdrawal)
	from := e.Area
	for _, r := range h.Retags {
		out.event(fmt.Sprintf("moved from %s to %s", from, r.Area), r, r.Why)
		from = r.Area
	}
	if len(h.ReliedOnBy) > 0 {
		reliants := make([]string, len(h.ReliedOnBy))
		for i, r := range h.ReliedOnBy {
			reliants[i] = marked(r)
		}
		out.say("relied on by %s", strings.Join(reliants, ", "))
	}
	writeCitingSpecs(out, "", specs)
	return out.err
}

// writeCitingSpecs names the specs citing an entry, by their paths from the
// repository's root, after indent; nothing where none does.
func writeCitingSpecs(out *lines, indent string, specs []string) {
	if len(specs) > 0 {
		out.say("%scited by specs: %s", indent, strings.Join(specs, ", "))
	}
}

// writeNotes writes each note, and under it the commits it names, where it
// names any.
func writeNotes(out *lines, notes []record.Entry) {
	for _, n := range notes {
		out.event("note", n, n.Text)
		if len(n.Commits) > 0 {
			out.say("  commits: %s", strings.Join(out.at.commits(n.Commits), "; "))
		}
	}
}

func writeKeeps(out *lines, keeps []record.Entry) {
	for _, k := range keeps {
		out.event("kept", k, "now relies on "+strings.Join(ids(k.ReliesOn), ", "))
	}
}

func writeForce(out *lines, f *record.Force) {
	if f == nil {
		return
	}
	if by := f.ReplacedBy; by != nil {
		out.event("replaced by "+string(by.ID), *by, string(by.Reason))
	}
	for _, u := range f.UpdatedBy {
		out.say("updated by %s", u.ID)
	}
	switch {
	case f.InForce:
		out.say("in force")
	case f.ReplacedBy != nil:
		out.say("in force now: %s", f.Head)
	}
}

func writeAgreement(out *lines, a *record.Agreement) {
	if a == nil {
		return
	}
	if len(a.AgreedWhenMade) > 0 {
		named := make([]string, len(a.AgreedWhenMade))
		for i, p := range a.AgreedWhenMade {
			named[i] = out.name(string(p))
		}
		out.say("agreed by %s when made", record.AndList(named))
	}
	for _, agree := range a.Agrees {
		out.event("agreed", agree, "")
	}
	switch {
	case a.ClaudesCall && out.people.HasLeft(a.With):
		out.say("Claude's call, not yet agreed: %s, whose session made it, has left, so it waits on no one, and any of the people may agree it", out.people.Label(string(a.With)))
	case a.ClaudesCall && a.With != "":
		out.say("Claude's call, not yet agreed: it waits on %s, whose session made it", out.name(string(a.With)))
	case a.ClaudesCall:
		out.say("Claude's call, not yet agreed")
	}
}

// writeAnswering says whom a question is for, and whom they ask: in one line
// where nothing reassigned it, its fields left out above; otherwise in an
// event for each assign, its fields above saying whom it was for when made.
// Then its notes, and where it stands.
func writeAnswering(out *lines, a *record.Answering) {
	if a == nil {
		return
	}
	if len(a.Assigns) == 0 {
		out.say("%s", out.forWhom(a.For, a.Ask))
	}
	for _, assign := range a.Assigns {
		out.event("assigned", assign, out.forWhom(assign.For, assign.Ask))
	}
	writeNotes(out, a.Notes)
	if a.Open {
		out.say("open")
		return
	}
	if a.Answer == nil {
		return
	}
	if answer := *a.Answer; answer.Dropped != "" {
		out.event("dropped", answer, answer.Dropped)
	} else {
		out.event("answered", answer, strings.Join(ids(answer.Answered()), ", "))
	}
	if origin := a.Answer.Origin; len(origin) > 0 {
		out.say("  origin: %s", origin)
	}
}

// writeWithdrawal says who withdrew an entry, when and why, if anyone did.
func writeWithdrawal(out *lines, w *record.Entry) {
	if w != nil {
		out.event("withdrawn", *w, w.Why)
	}
}

func writeTrial(out *lines, t *record.Trial) {
	if t == nil {
		return
	}
	for _, p := range t.Progress {
		detail := p.Results
		if p.Why != "" {
			detail = strings.TrimPrefix(detail+"; "+p.Why, "; ")
		}
		out.event(cmp.Or(string(p.Status), "note"), p, detail)
		writeProgressLists(out, p)
	}
	out.say("status now: %s", t.Status)
}

// writeProgressLists writes the lists a progress entry adds, each under its
// line as show words a list field: its evidence, by its paths from the
// repository's root, its commits, its specs, by their paths, its sources and
// what it is related to.
func writeProgressLists(out *lines, p record.Entry) {
	lists := []struct {
		name  string
		items []string
	}{
		{"evidence", out.at.evidenceMoved(p.Evidence)}, {"commits", out.at.commits(p.Commits)},
		{"specs", out.at.specs(p.Specs)}, {"sources", ids(p.Sources)}, {"related", ids(p.Related)},
	}
	for _, l := range lists {
		if len(l.items) > 0 {
			out.say("  %s: %s", l.name, strings.Join(l.items, "; "))
		}
	}
}

// namesPeople reports whether the field names people or contacts, by id, so
// show words each by their name.
func namesPeople(field string) bool {
	switch field {
	case "with", "from", "for", "ask", "agreed":
		return true
	}
	return false
}

// saidBelow reports whether the history's lines below the fields say the
// field of h, so the fields don't: the for and ask of a question nothing
// reassigned, in the line naming whom it is for, and whom they ask; and a
// decision's agreed, in the line naming who agreed it when made.
func saidBelow(field string, h record.History) bool {
	switch field {
	case "for", "ask":
		return h.Answering != nil && len(h.Answering.Assigns) == 0
	case "agreed":
		return h.Agreement != nil
	}
	return false
}

// inHeader reports whether the history's first line shows the field, so the
// lines below it don't.
func inHeader(field string) bool {
	switch field {
	case "type", "id", "date", "by", "from", "area":
		return true
	}
	return false
}

// fieldText words a field's value: a string as it is, a list as its items
// joined by semicolons, anything else, such as an origin, as its JSON.
func fieldText(f record.Field) string {
	switch f.Value.Kind() {
	case '"':
		var s string
		if json.Unmarshal(f.Value, &s) == nil {
			return indented(s)
		}
	case '[':
		var list []string
		if json.Unmarshal(f.Value, &list) == nil {
			return indented(strings.Join(list, "; "))
		}
	}
	return string(f.Value)
}

// where says where what an entry names lies now, each by its path from the
// repository's root, as the summary gives a path: a section of a session
// file built from the layout, a spec, or a cites into one, live or built
// (D2raru, D69), and evidence, where moves says it is now. holds reports
// whether a path from .ledger/ is there; the zero where knows of no file,
// so gives each spec live, and of no move.
type where struct {
	holds func(string) bool
	moves record.Moves
}

// has reports whether the path from .ledger/, f, is there, as holds says.
func (at where) has(f string) bool {
	return at.holds != nil && at.holds(f)
}

// inWorkingTree is where, as p's working tree holds its files, and moves
// say evidence and commits have moved.
func inWorkingTree(p project.Project, moves record.Moves) where {
	tree := p.WorkingTree()
	return where{moves: moves, holds: func(f string) bool {
		_, err := fs.Stat(tree, path.Join(project.Dir, f))
		return err == nil
	}}
}

// said is where the section or heading a said names lies, and its heading.
func (at where) said(p record.Place) string {
	return fromRoot(p.PathNow("said", at.has))
}

// cites are where each place a cites names lies, and its heading.
func (at where) cites(places []record.Place) []string {
	out := make([]string, len(places))
	for i, p := range places {
		out[i] = fromRoot(p.PathNow("cites", at.has))
	}
	return out
}

// specs are where each spec named lies.
func (at where) specs(names []record.SpecName) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = fromRoot(n.PathNow(at.has))
	}
	return out
}

// evidence are the paths each evidence names now, as at's moves say, from
// the repository's root; evidence naming no path a commit can hold, as a
// web address, or moved to a research report, as it is. The record keeps
// evidence from .ledger/.
func (at where) evidence(list []string) []string {
	out := make([]string, len(list))
	for i, ev := range list {
		out[i] = evidenceShown(at.moves.Path(ev))
	}
	return out
}

// evidenceMoved are each evidence as evidence gives it, with the path it was
// recorded at beside it, as recorded, where a move changed it.
func (at where) evidenceMoved(list []string) []string {
	out := make([]string, len(list))
	for i, ev := range list {
		out[i] = record.Moved{Recorded: evidenceShown(ev), Now: evidenceShown(at.moves.Path(ev))}.String()
	}
	return out
}

// evidenceShown is ev, evidence, as show prints it: from the repository's
// root where it is a path a commit can hold, or else as it is.
func evidenceShown(ev string) string {
	if p, inRepo := record.EvidencePath(ev); inRepo && !record.IsReport(ev) {
		return p
	}
	return ev
}

// commits are each commit as it is now, as at's moves say, by its first 12
// characters, as show prints one, with the commit recorded beside it where
// a move changed it.
func (at where) commits(list []record.Commit) []string {
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = record.Moved{Recorded: c.Short(), Now: at.moves.Commit(c).Short()}.String()
	}
	return out
}

// moved are the evidence and commits h's entries name that a move has
// changed, each as recorded, keyed to where it is now, as show --json
// gives them: its own, and those of the entry that replaced it, its notes
// and its progress entries.
func (at where) moved(h record.History) map[string]string {
	entries := []record.Entry{h.Entry}
	entries = append(entries, h.Notes...)
	if f := h.Force; f != nil && f.ReplacedBy != nil {
		entries = append(entries, *f.ReplacedBy)
	}
	if a := h.Answering; a != nil {
		entries = append(entries, a.Notes...)
	}
	if t := h.Trial; t != nil {
		entries = append(entries, t.Progress...)
	}
	return at.moves.Changed(entries...)
}

// paths are where each said, cites, spec and evidence of h's entry lies, as
// show --json gives them beside its line, and those of each of its
// progress entries, in order, where it is an experiment.
func (at where) paths(h record.History) *ShowPaths {
	p := at.entryPaths(h.Entry)
	if t := h.Trial; t != nil {
		p.Progress = make([]ShowPaths, len(t.Progress))
		for i, e := range t.Progress {
			p.Progress[i] = at.entryPaths(e)
		}
	}
	return &p
}

// entryPaths are where each said, cites, spec and evidence of e lies.
func (at where) entryPaths(e record.Entry) ShowPaths {
	p := ShowPaths{Cites: at.cites(e.Cites), Specs: at.specs(e.Specs), Evidence: at.evidence(e.Evidence)}
	if !e.Said.IsZero() {
		p.Said = at.said(e.Said)
	}
	return p
}

// fromRoot is p, a path from .ledger/, from the repository's root.
func fromRoot(p string) string {
	return project.Dir + "/" + p
}

// marked is a reliant's id, with the mark of Claude's call after it where it
// is one.
func marked(r record.Reliant) string {
	if r.ClaudesCall {
		return string(r.ID) + " " + record.ClaudesCall
	}
	return string(r.ID)
}

// indented keeps text of several lines under the line it starts on.
func indented(text string) string {
	return strings.ReplaceAll(text, "\n", "\n  ")
}

// lines writes one line at a time, keeping the first error, naming each
// person and contact by their current name in people.
type lines struct {
	w      io.Writer
	err    error
	people record.People
	at     where // where what an entry names lies, for show
}

// handle is the word a printed command takes to name the person or contact
// with id, as people.Handle gives it, as one shell word.
func handle(people record.People, id string) string {
	return shellword.Quote(people.Handle(id))
}

// name is the current name of the person or contact with id, marked where
// they have left, as "Dana (left)".
func (l *lines) name(id string) string {
	return l.people.Name(id)
}

// names words a field naming people or contacts, a string or a list of
// them, each by their current name, a list's joined by semicolons.
func (l *lines) names(f record.Field) string {
	var one string
	if json.Unmarshal(f.Value, &one) == nil {
		return l.name(one)
	}
	var list []string
	if json.Unmarshal(f.Value, &list) != nil {
		return fieldText(f)
	}
	for i, id := range list {
		list[i] = l.name(id)
	}
	return strings.Join(list, "; ")
}

func (l *lines) say(format string, args ...any) {
	if l.err == nil {
		_, l.err = fmt.Fprintf(l.w, format+"\n", args...)
	}
}

// author is who made e, by their current name: its by, and the contact
// whose word it records, where it has from, as "Lee, from Dalia".
func (l *lines) author(e record.Entry) string {
	if e.From == "" {
		return l.name(string(e.By))
	}
	return l.name(string(e.By)) + ", from " + l.name(string(e.From))
}

// event is one thing that happened, by the entry that did it: what, its
// date, by whom, then any detail.
func (l *lines) event(what string, by record.Entry, detail string) {
	line := fmt.Sprintf("%s, %s, by %s", what, by.Date, l.author(by))
	if detail != "" {
		line += ": " + indented(detail)
	}
	l.say("%s", line)
}

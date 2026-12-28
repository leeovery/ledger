package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// newAgentCommand is ledger agent, its summary opening the project by deps,
// as it says the record's format itself, and the briefs it holds by reads.
func newAgentCommand(deps, reads Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Print where the record stands, then how to keep it: what Claude reads at each session's start",
		Long: "Print where the record stands: what to read first, whether today's session file is started, whether the git " +
			"hooks are off or Ledger's Claude Code setup incomplete, who is at the keyboard, or that they're still to join, who is waiting for access to an encrypted record, " +
			"what is in force and running, what waits on the person at the keyboard, with the first ten of their open " +
			"questions, and every live spec, each with its sign-off and the open questions it cites, then the pages past their limits, and a closing read of the whole record that is due. Then the practice: the talk comes first, who speaks, when to record, when to write a spec, the files, the pages and their sizes, whose decision it is, " +
			"reading and branches. Where the record doesn't load, or is at a format newer than this Ledger knows, it says why in place of " +
			"where it stands, and still prints the practice; where it is at an older format, it says only to run ledger migrate, then prints the practice, " +
			"unless the record is locked on this machine, which can't migrate it. " +
			"The session-start hook prints the summary and the practice's opening, The talk comes first, and sends Claude to ledger agent for the rest. ledger agent close prints the brief for the closing read, and ledger agent spec the practice of specs. " +
			"Five topics hold what the practice sends Claude to when it's needed: ledger agent entries, on the fields every entry takes and the shape of each kind, before the first entry of a sitting; " +
			"ledger agent merge, on what to do when a merge or rebase is refused; ledger agent people, on joining, access, contacts, leaving and names; ledger agent encryption, on turning encryption on and who holds access; " +
			"and ledger agent tidy, on organising a project's existing docs in one pass. " +
			"In a Claude Code conversation, it marks the guidance as read, in the person's cache folder: until it has, and again once an upgrade " +
			"changes the guidance, other commands say on stderr to run it, once in 2 minutes at most.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return writeBriefing(cmd.Context(), deps)
		},
	}
	cmd.AddCommand(newCloseCommand(reads), newSpecCommand(reads), newEntriesTopicCommand(reads), newMergeTopicCommand(reads), newPeopleTopicCommand(reads), newEncryptionTopicCommand(reads), newTidyTopicCommand(reads))
	return cmd
}

// writeBriefing prints what Claude reads at a session's start, for the
// project the working folder is in, as readBriefing reads it: where the
// record stands, listing the first firstListed of each list, then the
// practice, whole, which it marks the conversation as having read. Its error
// is a folder not set up for Ledger, or a failure to ask git or to write.
func writeBriefing(ctx context.Context, deps Deps) error {
	b, err := readBriefing(ctx, deps)
	if err != nil {
		return err
	}
	out := &lines{w: deps.Out}
	b.summary(out, firstListed)
	b.kept(out)
	if b.practice {
		writePractice(out, b.me)
	}
	if out.err == nil && b.practice {
		_ = deps.Conversation.MarkRead(agent.Guidance()) // unmarked, the conversation is at worst told to read it again
	}
	return out.err
}

// briefing is what Claude reads at a session's start, read once, to be
// written at whatever length its reader takes: the summary, listing the
// first of each list it is given; what is kept whole after it, however
// little of it fits; and, where the practice follows, whom it speaks to.
type briefing struct {
	summary  func(out *lines, first int)
	kept     func(out *lines)
	practice bool
	me       keyboard
}

// subject is the project a briefing is of: the lock on its record, asked
// for only where the record is at an older format; whether the practice
// follows, as it does wherever the settings read, or name a newer format;
// and how to say, where the summary would be, why a record at another
// format has none.
type subject struct {
	project  project.Project
	lock     project.Lock
	practice bool
	unsummed func(out *lines, err error)
}

// openSubject opens the project the working folder is in for a briefing.
// Its error is why there is no summary, where the practice may still follow.
func openSubject(ctx context.Context, deps Deps) (subject, error) {
	p, err := deps.Open(ctx)
	if newer, ok := errors.AsType[*project.NewerFormatError](err); ok {
		return subject{practice: true, unsummed: writeInstead}, newer
	}
	if err != nil {
		return subject{}, err
	}
	lock, err := lockIfOlder(ctx, deps, p)
	if err != nil {
		return subject{}, err
	}
	return subject{project: p, lock: lock, practice: true, unsummed: writeOlder}, p.Readable(lock)
}

// readBriefing reads what Claude reads at a session's start, for the
// project the working folder is in: where the record stands, then the
// practice. Where the record doesn't load, it says why in place of where it
// stands, and still gives the practice, so the session learns both; where
// the settings don't, there are no people to word the practice for, so it
// says why alone. Where the log holds lines from before format 7, it says
// so in place of where the record stands, as a check does. Where the
// record's format is newer than this Ledger knows, or older, it says so,
// and only that, in place of where the record stands, then gives the
// practice; but a record locked on this machine, which
// can't migrate it, is summed up as far as it opens, with no onboarding and
// no way to access but its migration, which it says after. Where git holds
// settings the working tree doesn't, it says so, and what to do, alone. Its
// error is a folder not set up for Ledger, or a failure to ask git.
func readBriefing(ctx context.Context, deps Deps) (briefing, error) {
	s, err := openSubject(ctx, deps)
	switch {
	case errors.Is(err, project.ErrNotSetUp):
		return briefing{}, err
	case errors.Is(err, project.ErrSettingsElsewhere):
		return settingsElsewhere(ctx, deps, err)
	case err != nil && s.practice:
		return unsummedBriefing(s.unsummed, err), nil
	case err != nil:
		return unreadableBriefing(err), nil
	}
	p, lock := s.project, s.lock
	repo := p.Git(deps.Git)
	hooks, err := githooks.Read(ctx, repo)
	if err != nil {
		return briefing{}, err
	}
	me, err := keyboardOf(ctx, deps, p)
	if err != nil {
		return briefing{}, err
	}
	b := briefing{kept: func(out *lines) { writeFormat(out, p, lock) }, practice: s.practice, me: me}
	if err := checker(deps, p).WorkingBeforeFormat7(ctx, p); err != nil {
		b.summary = summaryWithNoLists(func(out *lines) { writeUnreadable(out, err) })
	} else if st, err := readStanding(ctx, p, repo, keyring(deps, p), append(hooks.Reports(), claudesetup.Read(p.Root).Reports()...)); err != nil {
		rebasing := rebasingIn(ctx, repo)
		b.summary = summaryWithNoLists(func(out *lines) {
			writeUnreadable(out, err)
			if rebasing {
				writeRebasing(out)
			}
		})
	} else {
		st.me, st.asking, st.older = me, askingForAccess(deps, p, st.lock), p.Older()
		if st.lock.Locked() {
			st.mine = readMyAccess(ctx, deps, p, me)
		}
		today := record.DateOf(deps.Now())
		b.summary = func(out *lines, first int) { writeStanding(out, st, today, deps.Keys, first) }
		b.kept = func(out *lines) {
			writeUpkeep(out, st)
			writeFormat(out, p, lock)
		}
	}
	return b, nil
}

// unreadableBriefing is the briefing where the settings, or the lock on the
// record, can't be read: why, alone, as there are no people to word the
// practice for.
func unreadableBriefing(err error) briefing {
	return briefing{summary: summaryWithNoLists(func(out *lines) { writeUnreadable(out, err) }), kept: nothingKept}
}

// unsummedBriefing is the briefing where the record is at a format this Ledger
// doesn't read: why, as say words err, in place of the summary, then the
// practice, spoken to no one the record knows.
func unsummedBriefing(say func(out *lines, err error), err error) briefing {
	return briefing{summary: summaryWithNoLists(func(out *lines) { say(out, err) }), kept: nothingKept, practice: true}
}

// summaryWithNoLists is a summary holding no list, written the same whatever the first
// of each list it is given.
func summaryWithNoLists(write func(out *lines)) func(out *lines, first int) {
	return func(out *lines, _ int) { write(out) }
}

// nothingKept is what is kept after the summary of a briefing with nothing
// more to say of the record.
func nothingKept(*lines) {}

// keyboard is the machine's person: their id in git's config, "" for none,
// and whether they're one of the people; or, where git's config holds a
// ledger.person that isn't a person's id, the refusal of it, and no id.
type keyboard struct {
	id      record.Person
	known   bool
	people  record.People
	misread error
}

// name is the keyboard's person's current name, bare, as Claude speaks to
// them even where they have left, which the summary says; or how the
// practice names them where they're none of the people.
func (k keyboard) name() string {
	if !k.known {
		return agent.AtKeyboard
	}
	return k.people.Label(string(k.id))
}

// left reports whether the keyboard's person is one of the people who has
// left.
func (k keyboard) left() bool {
	return k.known && k.people.HasLeft(k.id)
}

// spoken is the name the practice speaks to the keyboard's person by, or
// "" where they're none of the people, whom it names by no name.
func (k keyboard) spoken() string {
	if !k.known {
		return ""
	}
	return k.name()
}

// waitsOn is whom what waits waits on: the keyboard's person, or no one
// where they aren't one of the people.
func (k keyboard) waitsOn() record.Person {
	if !k.known {
		return ""
	}
	return k.id
}

// handle is what a command takes to name the keyboard's person: their
// name, or their id where another shares it, as one shell word.
func (k keyboard) handle() string {
	return handle(k.people, string(k.id))
}

// keyboardOf is p's person at the machine's keyboard. A ledger.person in
// git's config that isn't a person's id it holds as misread, to say in
// place of the person.
func keyboardOf(ctx context.Context, deps Deps, p project.Project) (keyboard, error) {
	id, known, err := p.Keyboard(ctx, deps.Git)
	if _, misread := errors.AsType[*project.PersonSettingError](err); misread {
		return keyboard{people: p.Rules().People, misread: err}, nil
	}
	return keyboard{id: id, known: known, people: p.Rules().People}, err
}

// askingForAccess are the people of p whose access files ask for access to
// its encrypted record, where the record opens on this machine, so the
// person here can grant it; none otherwise. A file it can't read is left to
// the commands that change access, which say why.
func askingForAccess(deps Deps, p project.Project, lock project.Lock) []record.Person {
	if !p.Settings.Encrypt || lock.Locked() {
		return nil
	}
	asking, err := deps.Access.Waiting(p)
	if err != nil {
		return nil
	}
	return asking
}

// settingsElsewhere says where the record stands in a checkout whose
// working tree holds no settings, though git does, as on a branch from
// before Ledger was set up: there's no record here to mend, but the
// checkout to bring up to it. Mid-rebase, it says so too.
func settingsElsewhere(ctx context.Context, deps Deps, elsewhere error) (briefing, error) {
	p, err := deps.Locate(ctx)
	if err != nil {
		return briefing{}, err
	}
	rebasing := rebasingIn(ctx, p.Git(deps.Git))
	return briefing{summary: summaryWithNoLists(func(out *lines) {
		writeInstead(out, elsewhere)
		if rebasing {
			out.say("a rebase is under way: finish it, or abort it with git rebase --abort, then follow the fix above")
		}
	}), kept: nothingKept}, nil
}

// writeInstead says, where the summary would be, why the record can't be
// summed up from here, and what to do: the record at a format newer than
// this Ledger knows, or older, waiting on its migration, or the settings in
// git but not in the working tree.
func writeInstead(out *lines, err error) {
	out.say("# Where the record stands")
	out.say("%s", messageOf(err))
	out.say("fix: %s", fixOf(err))
}

// writeFormat says, where the record's format is older than the one this
// Ledger writes, as only a record locked on this machine, as lock says, is
// summed up at, that this machine can't migrate it, and how the record
// moves on.
func writeFormat(out *lines, p project.Project, lock project.Lock) {
	if err := p.WritableHere(lock); err != nil {
		out.say("%s", messageOf(err))
		out.say("fix: %s", fixOf(err))
	}
}

// writeOlder says, in place of the summary, that the record is at an older
// format, which waits on its migration, and to run ledger agent again once
// it is migrated, as the summary is no command to run again itself.
func writeOlder(out *lines, err error) {
	out.say("# Where the record stands")
	out.say("%s", messageOf(err))
	out.say("fix: %s, then run ledger agent again and reread the practice", project.MigrateNow)
}

// rebasingIn reports whether a rebase is under way in repo. Where git
// can't say, it reports none: the record's own error is said already.
func rebasingIn(ctx context.Context, repo git.Repo) bool {
	rebasing, err := repo.Rebasing(ctx)
	return err == nil && rebasing
}

// writeRebasing says a rebase is under way, and to finish it before
// mending the log, as ledger agent merge tells.
func writeRebasing(out *lines) {
	out.say("a rebase is under way: finish it, then mend the log as ledger agent merge says")
}

// standingView is what the summary shows: where the record is locked on
// this machine, if it is, the record replayed as far as the machine can read
// it, the session files, the live specs, the pages past their limits, and
// what's wrong with git's hooks, Ledger's Claude Code setup or the default
// branch, a line each.
type standingView struct {
	me        keyboard
	mine      myAccess        // where me's access file stands, where the record is locked here
	older     bool            // whether the record is at an older format, as only one locked here is summed up at
	asking    []record.Person // the people asking for access, which this machine can grant
	lock      project.Lock
	state     *record.State
	sessions  record.Sessions
	specs     project.Specs
	inFlight  string // the page of what is in flight, at the record's format
	pastLimit []check.PastLimit
	reports   []string
}

// readStanding finds where the project's record is locked on this machine,
// whose keys open as opener does, if it is; then, as far as those keys open
// the record, replays it and reads the live specs; and finds the session
// files and the pages past their limits. Reports are what's wrong
// with git's hooks, Ledger's Claude Code setup or the default branch.
func readStanding(ctx context.Context, p project.Project, repo git.Repo, opener project.Opener, reports []string) (standingView, error) {
	lock, err := p.LockOnDisk(ctx, opener)
	if err != nil {
		return standingView{}, err
	}
	p = p.WithKeys(opener)
	state, err := p.Loader().Load(ctx)
	if err != nil {
		return standingView{}, err
	}
	folder, err := p.WorkingSessions(ctx, repo.Runner)
	if err != nil {
		return standingView{}, err
	}
	specs, err := p.Specs(ctx)
	if err != nil {
		return standingView{}, err
	}
	past, err := check.PagesPastLimit(ctx, repo, p)
	if err != nil {
		return standingView{}, err
	}
	return standingView{
		lock: lock, state: state, sessions: folder.Sessions, specs: specs.Live(), inFlight: project.InFlight(p.Settings.Format), pastLimit: past, reports: reports,
	}, nil
}

// writeUnreadable says, where the summary would be, that the record or one
// of its pages can't be read: why, and the fix where the error gives one.
func writeUnreadable(out *lines, err error) {
	out.say("# Where the record stands")
	out.say("Ledger can't read the record or one of its pages, so mend what this names before anything else:")
	out.say("%s", messageOf(err))
	if fix := fixOf(err); fix != "" {
		out.say("fix: %s", fix)
	}
}

// writePractice prints the practice, spoken to me by name where they're one
// of the people, else to someone to onboard, after a blank line.
func writePractice(out *lines, me keyboard) {
	out.say("")
	out.say("%s", strings.TrimSuffix(agent.Practice(me.spoken()), "\n"))
}

// writeStanding shows where the record stands for a session starting on
// today: first who is at the keyboard, or, where the machine's person isn't
// one of the people, how to onboard them, unless the record is older, which
// no one joins; then where it is locked on this machine, if it is, and how
// access comes, naming the keys folder. A record locked here it sums up no
// further than what to read first and the reports, as what it holds, and
// so its counts, what waits and the specs' sign-offs, can't be read. Where
// the machine's person has left, it lists nothing waiting, on them or on
// anyone else who has left: nothing is recorded on their machine, and the
// others hand it on from theirs (D3nyz2). Of each list, it lists the first,
// by first.
func writeStanding(out *lines, st standingView, today record.Date, folder keys.Folder, first int) {
	out.people = st.state.Rules().People
	out.say("# Where the record stands")
	if st.me.known || !st.older {
		writeKeyboard(out, st.me)
	}
	if st.lock.Locked() {
		writeLocked(out, st, folder)
	}
	writeReadFirst(out, st.inFlight, st.sessions.ToRead(st.me.waitsOn()))
	writeToday(out, st, today)
	for _, report := range st.reports {
		out.say("%s", report)
	}
	if st.lock.Locked() {
		return
	}
	if !st.me.left() {
		writeAsking(out, st.asking)
	}
	out.say("in the record: %s", summaryCounts(st.state.Totals()))
	if !st.me.left() {
		questions := func(out *lines, w record.Waiting) { firstQuestionsListed(out, w, first) }
		writeWaiting(out, st.state.Waiting(st.me.waitsOn()), questions, "", first)
		writeLeftWaiting(out, st.state, first)
	}
	writeLiveSpecs(out, st.specs, st.state)
}

// writeUpkeep says what the record needs of Claude, a line each: the pages
// past their limits, then a closing read that is due, unless the machine's
// person has left, as nothing is recorded on their machine (D3nyz2). A
// record locked here can be read for neither.
func writeUpkeep(out *lines, st standingView) {
	if st.lock.Locked() {
		return
	}
	writePastLimit(out, st.pastLimit)
	if !st.me.left() {
		writeClosingRead(out, st.state)
	}
}

// writeClosingRead says a closing read of the whole record is due, and the
// command that prints its brief (D68mwt); while none is, it says nothing.
func writeClosingRead(out *lines, state *record.State) {
	due, ok := state.ClosingReadDue()
	if !ok {
		return
	}
	since := "since the last, on " + string(due.Since)
	if due.First {
		since = "and no closing read yet"
	}
	out.say("closing read due: %d decisions %s; ledger agent close --since %s prints its brief", due.Decisions, since, due.Since)
}

// writeAsking says, a line each, who is waiting for access, and how it is
// granted.
func writeAsking(out *lines, asking []record.Person) {
	for _, who := range asking {
		out.say("%s is waiting for access, to grant as ledger agent people says: ledger access add %s", out.name(string(who)), handle(out.people, string(who)))
	}
}

// writeLeftWaiting says what waits on each of the people who has left, a
// line each, so it is handed on: their open questions, each assigned to
// someone else, and Claude's calls from their sessions, each agreed by
// anyone, replaced or withdrawn (D3nyz2), listing the first of each, by
// first. Of one with nothing waiting, it says nothing.
func writeLeftWaiting(out *lines, state *record.State, first int) {
	for _, p := range out.people.Persons() {
		if !p.HasLeft() {
			continue
		}
		w := state.Waiting(p.ID)
		questions, calls := record.IDsOf(w.Questions), record.IDsOf(w.Calls)
		var waiting, handing []string
		if len(questions) > 0 {
			waiting = append(waiting, "open questions for them: "+firstIDs(questions, first, "ledger list --for "+handle(out.people, string(p.ID))))
			handing = append(handing, "assign each question")
		}
		if len(calls) > 0 {
			waiting = append(waiting, "Claude's calls from their sessions, not agreed: "+firstIDs(calls, first, "ledger list --unagreed"))
			handing = append(handing, "agree, replace or withdraw each call")
		}
		if len(waiting) > 0 {
			out.say("%s has left: %s; %s, as ledger agent people says", out.people.Label(string(p.ID)), strings.Join(waiting, "; "), strings.Join(handing, "; "))
		}
	}
}

// writeReadFirst says what to read first: the page of what is in flight,
// inFlight, then the session files r names, each by its path from the
// repository's root, another's with their name (D9wxqa).
func writeReadFirst(out *lines, inFlight string, r record.Reading) {
	others := make([]string, len(r.Others))
	for i, s := range r.Others {
		others[i] = fmt.Sprintf("%s (%s)", project.SessionFile(s), out.people.NameIn(string(s.Person)))
	}
	switch {
	case r.Own.IsZero() && len(others) == 0:
		out.say("read first: %s; there's no session file yet", inFlight)
	case r.Own.IsZero():
		out.say("read first: %s, then the latest session files: %s", inFlight, strings.Join(others, ", "))
	case len(others) == 0:
		out.say("read first: %s, then %s, %s's latest session file", inFlight, project.SessionFile(r.Own), out.people.Label(string(r.Own.Person)))
	default:
		out.say("read first: %s, then %s, %s's latest session file, then those others wrote since: %s",
			inFlight, project.SessionFile(r.Own), out.people.Label(string(r.Own.Person)), strings.Join(others, ", "))
	}
}

// writeToday names today's session file of the person at the keyboard, as
// st has them, its path built from the layout, and whether it is started,
// unless the record is locked here, where it can be neither read nor
// written, or they have left, and record nothing; or, where the machine's
// person isn't one of the people, that it waits on their joining, and, of
// a record at an older format, that joining waits on its migration.
func writeToday(out *lines, st standingView, today record.Date) {
	switch {
	case !st.me.known && st.older:
		out.say("today's session file: none until this machine's person joins, and %s", project.JoinWaits)
		return
	case !st.me.known:
		out.say("today's session file: none until this machine's person joins")
		return
	case st.lock.Locked(), st.me.left():
		return
	}
	s := record.Session{Day: today, Person: st.me.id}
	started := "not started"
	if st.sessions.Has(s) {
		started = "started"
	}
	out.say("today's session file: %s, %s", project.SessionFile(s), started)
}

// writeKeyboard names the person at the keyboard, and, where they have
// left, that nothing is recorded on this machine, with no fix: whether they
// come back is for the people still on the project (D3nyz2); or, where the
// machine's person isn't one of the people, says so first, and how Claude
// onboards them, offering the people listed (D3hvyr).
func writeKeyboard(out *lines, me keyboard) {
	switch {
	case me.known:
		out.say("at the keyboard: %s", me.name())
		if left := me.people.Joined(me.id); left != nil {
			out.say("%s", messageOf(left))
		}
		return
	case me.misread != nil:
		out.say("onboard first, as ledger agent people says: %s", messageOf(me.misread))
		out.say("fix: %s", fixOf(me.misread))
		return
	}
	why := "git's config names no ledger.person"
	if me.id != "" {
		why = fmt.Sprintf("git's config names %s, whom the project doesn't know", me.id)
	}
	offer := "ask their name"
	if names := personNames(me.people); len(names) > 0 {
		offer = "ask their name, offering " + record.OrList(names) + ", or someone new"
	}
	out.say("onboard first, as ledger agent people says: this machine's person isn't one of the project's people, as %s; %s, run ledger join --name NAME, commit and push if it says to, then run ledger agent again", why, offer)
}

// personNames are the names of the people still on the project, in the
// order listed: one who has left joins only once they are back (D3nyz2).
func personNames(people record.People) []string {
	var out []string
	for _, p := range people.Persons() {
		if !p.HasLeft() {
			out = append(out, p.Name)
		}
	}
	return out
}

// writePastLimit names each page past its limit, with its length and its
// limit, in one line; with none, it says nothing.
func writePastLimit(out *lines, past []check.PastLimit) {
	if len(past) == 0 {
		return
	}
	named := make([]string, len(past))
	for i, pl := range past {
		named[i] = fmt.Sprintf("%s (%d lines, limit %d)", pl.Page, pl.Lines, pl.Limit)
	}
	out.say("pages past their limit: %s", strings.Join(named, ", "))
}

// writeLiveSpecs counts the live specs, then lists every one, a line each:
// its path from the repository's root, the decision signing it off, and
// the open questions it cites.
func writeLiveSpecs(out *lines, specs project.Specs, state *record.State) {
	if len(specs) == 0 {
		out.say("live specs: none")
		return
	}
	out.say("live specs: %d, all below", len(specs))
	for _, s := range specs {
		out.say("- %s: %s", fromRoot(s.Path), specStanding(s, state))
	}
}

// specStanding words where a live spec stands: signed off and by which
// decision, or not, then the open questions it cites, if any.
func specStanding(s project.Spec, state *record.State) string {
	words := "not signed off"
	if id, ok := state.SignedOff(s.Path); ok {
		words = "signed off by " + string(id)
	}
	open := slices.DeleteFunc(slices.Clone(s.Cites), func(id record.ID) bool { return !state.Open(id) })
	if len(open) > 0 {
		words += "; cites open " + strings.Join(ids(open), ", ")
	}
	return words
}

// firstQuestionsListed counts the open questions for the person at the
// keyboard, then lists the first of them, id and text, and the contact each
// asks, if any, a line each; where it lists none of many, it names the
// command that lists them.
func firstQuestionsListed(out *lines, w record.Waiting, first int) {
	questions := w.Questions
	who := out.people.Label(string(w.On))
	switch {
	case len(questions) == 0:
		out.say("open questions for %s: none", who)
	case first == 0:
		out.say("open questions for %s: %d; ledger list question --open --for %s lists them all", who, len(questions), handle(out.people, string(w.On)))
		questions = nil
	case len(questions) > first:
		out.say("open questions for %s: %s below", who, firstOf(len(questions), first))
		questions = questions[:first]
	default:
		out.say("open questions for %s: %d, all below", who, len(questions))
	}
	for _, q := range questions {
		ask := ""
		if q.Answering != nil && q.Answering.Ask != "" {
			ask = " (ask " + out.name(string(q.Answering.Ask)) + ")"
		}
		out.say("- %s%s: %s", q.Entry.ID, ask, oneLine(q.Entry.Label()))
	}
}

func newCloseCommand(deps Deps) *cobra.Command {
	var area, since string
	cmd := &cobra.Command{
		Use:   "close [--area A | --since DATE]",
		Short: "Print the brief for a fresh agent to read the record against the session files",
		Long: "Print the brief for the closing read: a fresh agent reads the session files, and the person's own messages where this machine has the conversations, against the record, and returns " +
			"what was settled but never recorded, points to offer that were agreed and never locked in, entries that misstate what was said, questions the talk answered, " +
			"product.md out of step, and entries that contradict each other or were overtaken, writing nothing itself. It covers every session file; with --since, those dated DATE " +
			"or later; with --area, those where an entry of the area was said, or that one cites.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("area") && cmd.Flags().Changed("since") {
				return usageError{errors.New("agent close takes --area or --since, not both")}
			}
			if cmd.Flags().Changed("area") && area == "" {
				return usageError{errors.New("--area takes an area's name")}
			}
			c := agent.Close{Area: record.Area(area)}
			if cmd.Flags().Changed("since") {
				d, err := record.ParseDate(since)
				if err != nil {
					return usageError{fmt.Errorf("--since: %w", err)}
				}
				c.Since = d
			}
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			sessions, err := closeSessions(cmd.Context(), p, deps.Git, c)
			if err != nil {
				return err
			}
			people := p.Rules().People
			for _, s := range sessions {
				c.Files = append(c.Files, agent.File{Path: project.SessionFile(s), Person: people.Name(string(s.Person))})
			}
			out := &lines{w: deps.Out}
			out.say("%s", strings.TrimSuffix(agent.Brief(c), "\n"))
			return out.err
		},
	}
	cmd.Flags().StringVar(&area, "area", "", "read the session files where an entry of the area was said, or that one cites")
	cmd.Flags().StringVar(&since, "since", "", "read the session files dated DATE, such as 2026-12-11, or later")
	return cmd
}

// closeSessions are the session files the closing read covers: those the
// area's entries name, where it has one, else each from its Since on.
func closeSessions(ctx context.Context, p project.Project, r git.Runner, c agent.Close) (record.Sessions, error) {
	if c.Area != "" {
		state, err := p.Loader().Load(ctx)
		if err != nil {
			return nil, err
		}
		return state.AreaSessions(c.Area)
	}
	folder, err := p.WorkingSessions(ctx, r)
	// Dates written as 2026-12-11 sort as the days do.
	return slices.DeleteFunc(folder.Sessions, func(s record.Session) bool { return s.Day < c.Since }), err
}

func newSpecCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "spec", toPerson(agent.Spec),
		"Print how a spec is audited, written, signed off, built and scrapped",
		"Print the practice of specs, which Claude reads when the person at the keyboard agrees to build or a spec is live: the audit "+
			"of the areas a spec touches before it is written, with the brief for the fresh agent that does it; writing a "+
			"spec; the check of it against the decisions before sign-off, with its own brief; its sign-off; building it, the audit again "+
			"on the code as built, and moving it into specs/built/; and scrapping a piece of work.")
}

func newEntriesTopicCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "entries", agent.Entries,
		"Print the fields every entry takes and the shape of each kind",
		"Print what Claude reads before the first entry of a sitting: the fields every entry takes, and what goes in each; "+
			"when an entry replaces, updates, withdraws or keeps another; and, for each type of entry, the fields it takes, "+
			"with an example ledger add accepts.")
}

func newMergeTopicCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "merge", toPerson(agent.Merge),
		"Print what Claude does when a merge or rebase is refused",
		"Print what Claude reads when a merge or rebase leaves ledger check or a git hook refusing: two entries with one id, "+
			"and how to mend them by hand; a clash the default branch already holds; and a section of a session file repeated.")
}

func newPeopleTopicCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "people", toPerson(agent.People),
		"Print how Claude brings people on and off the project, and adds contacts",
		"Print what Claude reads in the rare session that changes who works on the project: onboarding the person at the "+
			"keyboard; a second machine, and a key held on another; access asked for and granted; contacts, with ask and from; "+
			"someone leaving, with ledger leave; and changing a name by hand in .ledger/people.toml.")
}

func newEncryptionTopicCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "encryption", toPerson(agent.Encryption),
		"Print how Claude turns encryption on and changes who holds access",
		"Print what Claude reads when the person at the keyboard asks to encrypt the record or change who holds access: "+
			"what encryption does, and the keys; turning it on; granting, removing and rotating access; a record locked on "+
			"this machine, and what its fix lines mean; LEDGER_KEY for a cloud session; the filter in the git config; and what "+
			"never goes in the repository or on a command line.")
}

func newTidyTopicCommand(deps Deps) *cobra.Command {
	return newTopicCommand(deps, "tidy", toPerson(agent.Tidy),
		"Print how Claude organises a project's existing docs in one pass",
		"Print what Claude reads when the person at the keyboard asks to tidy or organise the project's existing docs: "+
			"the question of each file, and where each answer goes; the steps, from listing everything to repointing references, "+
			"with each doc checked against the code before anything moves; moving, never copying; the history folder, and "+
			"changing a frozen file on purpose; work in progress, its spec one file; and moved entries.")
}

// topicText is a topic's text, spoken to person, with entries of kinds.
type topicText func(person string, kinds record.Kinds) string

// toPerson is a topic's text that says nothing of the kinds of entry.
func toPerson(text func(person string) string) topicText {
	return func(person string, _ record.Kinds) string { return text(person) }
}

// newTopicCommand is ledger agent use, printing text spoken to the person
// at the keyboard of the project deps opens, with the project's kinds of
// entry.
func newTopicCommand(deps Deps, use string, text topicText, short, long string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			me, err := keyboardOf(cmd.Context(), deps, p)
			if err != nil {
				return err
			}
			out := &lines{w: deps.Out}
			out.say("%s", strings.TrimSuffix(text(me.spoken(), p.Rules().Kinds), "\n"))
			return out.err
		},
	}
}

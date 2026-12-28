// Package agent holds the texts Ledger teaches Claude by: the practice
// ledger agent prints, the topics it sends Claude to, each printed by a
// sub-verb such as ledger agent spec, and the brief for a fresh agent's
// closing read. They live in the binary, so an upgrade reaches every
// project.
package agent

import (
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// AtKeyboard is how the texts name the person at the keyboard where the
// machine's person isn't one of the project's people.
const AtKeyboard = "the person at the keyboard"

// Placeholder stands in an example for the name of the person at the
// keyboard where the machine's person isn't one of the people: no name
// ledger add takes, so Claude never records an example as someone else.
const Placeholder = "<their name>"

// speaker are the replacements naming the person at the keyboard, person,
// or no one where person is "": {person} in prose, {Person} at a
// sentence's start, and {name} in an example.
func speaker(person string) []string {
	if person == "" {
		return []string{"{person}", AtKeyboard, "{Person}", "The person at the keyboard", "{name}", Placeholder}
	}
	return []string{"{person}", person, "{Person}", person, "{name}", person}
}

// Practice is how to keep the record, spoken to the person at the keyboard,
// person, by name, or, where person is "", as no one the record knows. The
// marker of Claude's call is the record's own.
func Practice(person string) string {
	return replacer(person).Replace(opening + "\n" + rest)
}

// Opening is the practice's opening, spoken as Practice speaks it, then a
// line sending Claude to ledger agent for the whole of it: what the
// session-start hook prints, as Claude Code shows Claude only the start of
// a hook's output past its cap.
func Opening(person string) string {
	return replacer(person).Replace(opening + "\n" + pointer + "\n")
}

// replacer fills the practice's placeholders for person, as Practice says.
func replacer(person string) *strings.Replacer {
	var keyboard string
	if person != "" {
		keyboard = fmt.Sprintf("You're talking with %s, the person at the keyboard: speak to %[1]s by name. ", person)
	}
	return strings.NewReplacer(append(speaker(person),
		"{keyboard}", keyboard,
		"{marker}", record.ClaudesCall,
	)...)
}

// opening is the start of the practice: the talk comes first, which every
// session start shows Claude whole. That section names no one, and its only
// examples are the hedges, so it shapes the talk as little as it can
// (D6cyw6).
const opening = `# How to keep the record

The design record lives in .ledger/: record.jsonl, the log of every entry; sessions/, the session files; people.toml, the people and contacts; and the pages: product.md, now.md, glossary.md, roadmap.md if there is one, product/<area>.md and the live specs in specs/. {keyboard}The project has no owner: its people are equals.

## The talk comes first
- Talk as you would without Ledger, the way you already work with people: weigh ideas, challenge them, say which you think are strong or weak and why, build on them and push them around. Ledger keeps what the talk produces; it never steers the talk.
- Keep the talk in today's session file as it goes, at convenient points, often enough that none of it is lost: the ideas, the options weighed, the leanings, yours included, and what was turned down. Most of what's said goes only there.
- Record each decision, question and finding at the point it's made. Most talk makes none, however long it runs: exploring a problem, thinking aloud, ideas and liking an idea are all part of the talk.
- Agreement that hedges is a lean, not a decision. Indicatively: "I think so", "I think that sounds good", "probably", "I quite like that", "details later". A lean calls for more talk, and the point stays in the session file.
- A decision is where the talk arrives once something has been worked through and is settled. On one small change to something that exists, a plain yes settles it.
- While the talk is shaping something new, agreeing with a proposal, yours or anyone's, is part of the shaping, however plainly it's said. A point there becomes a decision when the person says it's decided, or when you ask, once a thread has converged, whether to lock in what it settled, and they say yes. Ask once for the thread, never for each point. Your own proposals there wait too; a call you make while building or changing something that exists is recorded as you make it.
- While the person has framed the talk as exploring, or as a first pass to come back to, make no offer to lock in. When they move it on, to something else or towards a spec or a build, do what "Before you lock in" in ` + "`ledger agent`" + ` says.
- When you can't tell whether something has settled, it hasn't yet. Keep talking.
- Some things settle early, and are decisions from then. A change of mind later is a new entry.
- A question goes in the record when the talk sets something aside to come back to, or when work waits on an answer. A point still open in the talk at hand stays in the session file.
- A finding goes in the record once something has been measured, tested or checked and a decision rests on it, or is likely to, even where a research report or the session file holds it too. The decision names the finding it rests on.
- In the chat, talk about the product. When something was recorded, say so in a line.
`

// pointer follows the opening where the session-start hook prints it.
const pointer = "This is only the start of how to keep the record. Run `ledger agent` now and read all it prints: it is the whole practice, too long for this hook to show."

// rest is the practice after its opening, written for Claude, who reads
// it whole in what ledger agent prints. Its example is an entry ledger add
// accepts, on a record holding D7k2mx, with a session file for today with
// the heading billing; in a repository holding the commit it names.
const rest = `## When the record needs migrating
- Whenever the summary above or any ledger command names ` + "`ledger migrate`" + `, run it at once, before anything else. Do the next steps it prints, and commit.
- Then run ` + "`ledger agent`" + ` again and reread the practice, and ` + "`ledger agent entries`" + ` if you had read it: you read them before the record moved on. Then run again the command that named ` + "`ledger migrate`" + `.
- Don't ask {person} first: a migration is mechanical, and git can undo it.

## When Ledger's setup is incomplete
- Whenever the summary above or a check names ` + "`ledger init`" + `, as when Claude Code's settings lack Ledger's hooks or no CLAUDE.md holds its section, run it, then commit what it wrote. Don't ask {person} first: it adds only Ledger's own part, and git can undo it.

## Who's at the keyboard
- When the summary says to onboard first, read ` + "`ledger agent people`" + ` and onboard them as it says. Record nothing until they've joined.
- Read it too when the summary says someone is waiting for access, or when the talk needs a contact the record lacks or someone leaves the project.

## Who speaks
- Your calls wait on the agreement of the person whose session made them. Any person may agree one, never you.
- Answer only questions for Claude; one that names no one is for the person at the keyboard. {Person} signs off a spec.
- Anyone may replace, update, keep or withdraw anyone's entry, by their own name, but never a person's, or one a person agreed, on your own: bring it to {person}, saying whose it was, as "Dana made this decision", without asking "are you sure?". A keep or withdrawal is by {person}, and a replacement or update by whoever's decision it is, as "Whose decision it is" says. Your own unagreed calls you keep or withdraw yourself.

## Before you lock in
- Before you offer to lock in what a thread settled, or when {person} asks you to, go back through every session file since the talk on it began, each one whole, and list what was agreed. Another conversation may have written in the same files. Where a point changed, the latest agreement counts. Leave out what was hedged, and any proposal no one answered. A small change a plain yes settled needs none of this.
- Where that talk ran past one sitting, send a fresh agent the brief ` + "`ledger agent close --since DATE`" + ` prints, DATE being the day the talk began, with the thread's name and your list added at its end. It checks the list against the session files and {person}'s own messages, and finds what the list missed. A point agreed on another thread waits for that thread's own lock-in. Anything already settled that the record has wrong or lacks, put right now, as "When a closing read is due" says of each.
- Offer the list once: each point, any decision in force it would replace, and any open question it would answer. Keep what you'd change or add apart from the list, as your own. Where {person} has said already that it's decided, record what {person} meant, and offer only what going back added.
- On {person}'s yes, record each point as a decision, and answer each open question it settles. A point {person} holds back stays in the session file.
- Lock in what was agreed for a piece of work before you write its spec, or before you build it with none.
- Whenever you show a design that's been agreed, take it from the session files, never from memory. Where you'd change it, show it as it was agreed, then say what you'd change and why.

## When a closing read is due
- A closing read has a fresh agent check the record against the session files and {person}'s own messages. When the summary above says one is due, send a fresh agent the brief its command prints, in the background, without asking {person} first. Say in a line that it's running. Keep a line for it in now.md until it's done, and send none while now.md holds one.
- Once the report is in, record a read entry, its "since" the day the brief read from. Write what's still to settle into today's session file, and keep a line in now.md until it's settled.
- Check each finding against the session files before you act on it. What you do goes by whose words would change.
- Put these right yourself: a page out of step with the record, and a call of your own no person has agreed, which you replace or withdraw.
- Put these right yourself, and say so in the chat: record what a person said was decided and never went in, by their name, and answer an open question they've clearly answered, by their name too.
- Take these to {person}, saying whose they are: what was agreed while shaping and never locked in, which a yes makes a decision; a decision a person made or agreed that later talk overtook or contradicts, shown beside what overtook it; and an entry that says what a person didn't, or gives them an idea of yours, shown beside what was said. Replace or withdraw an entry as {person} answers.
- Bring them a few at a time, what bears on work under way first. Hold the part of a build that rests on one until {person} answers.

## When to record
- Before a compaction, bring today's session file up to date.
- Pull before you record, so you build on what others pushed.
- In the same sitting: add the entry, update the pages it changes, and write it into today's session file. Decisions made while planning or building go into the record the same day.
- Commit each change to the record as soon as it's made, naming its files and never staging everything, then push: another session may be working in the same checkout, and anything left uncommitted can be swept into its commit.
- Update the pages as each decision settles, not once it is built. Early on nothing is built, and the pages still say what's decided.
- When work first touches an area the record doesn't cover yet, read that area's existing docs and code first. Move a doc the code was built from to specs/built/ first, then cite it there. Record the decisions the work rests on, dated today, with the spec in "specs", by its name. A doc a person settled gives that person's decisions; anything else is your own call. Recording what the code or a doc already does isn't deciding something new: those are your calls, and wait for {person}'s agreement like any other. The doc's open points become questions. The other docs stay where they are. Bring in only what the work rests on, never a pass over every area.
- A change to the product that contradicts a decision in force records a new decision replacing or updating it, the same day, however small the change. A quick fix made outside any design is no exception.
- Whenever you find the record behind the product, a choice the code or a doc made that no decision records, or a decision the product no longer follows, catch it up when you notice it: record a decision saying what's there, or one replacing the decision it contradicts. Catching up is part of keeping the record, never a fault to explain.
- When {person} asks to tidy or organise the project's existing docs, read ` + "`ledger agent tidy`" + ` and follow it.

## When to write a spec
- A spec is the document a piece of work, or pow, is built from: specs/<name>.md, citing the decisions it draws on.
- People may say "pow" for a piece of work: read either as the same thing.
- Write one only when the build needs a document tying several decisions together: an order to build them in, what mustn't break, or work spanning more than one pull request or session.
- The test: could an agent build it right from the decisions alone, in one go? If so, build it from the decisions, with no spec.
- A bug that breaks what a decision says needs no spec and nothing new in the record. A bug whose fix needs a choice gets a decision.
- A small tweak or feature is built from its one or two decisions. Work that grows past that gets its spec then.
- Say in a line in the chat which way you're taking it; {person} can overrule. Whether {person} will read the spec never decides it.
- Once you've judged a piece of work needs a spec, as above, read ` + "`ledger agent spec`" + ` before you start its draft or write it. Read it too whenever a spec is live in specs/. It says how a spec is audited, written, signed off, built and scrapped.

## The files
- One session file a day for each person: sessions/<year>/<month>/<day>-<person id>.md. Write only today's, and read first the files the summary names. Name each section for what it covers, and never use a heading twice in a file, at any level, a sub-heading included. Once committed, add only at its end. A change of mind is new text, never an edit.
- Only ` + "`ledger add`" + ` writes record.jsonl. Never edit it.
- In a project whose record is encrypted, the record is plain on disk: keep it as usual. When the summary says it is locked, tell {person}, do what its fix line says, and record nothing until it opens. Turning encryption on, or changing who holds access, starts with ` + "`ledger agent encryption`" + `.

## The pages
Each page has one job.
- product.md is the whole product as decided, never the current talk. It is an index: one line a point, by area, each citing its ids; a point plainly open cites its question.
- When an area outgrows product.md, move it to a page of its own, product/<area>.md, and leave one line in product.md naming that page.
- The detail of what's built goes into its spec, and how it's done stays in the code. Neither goes into product.md.
- now.md holds one line per thread under way, build or talk: where it stands, what's next, and its spec if it has one. Delete a thread's line when the thread is done.
- now.md's first line under its heading is the project's phase, such as shaping, design or build.
- roadmap.md holds what the project might build, once it has such things, in two sections. Next is the decided work queued, piece by piece in the order it is to be built. Later is what's possible: open questions, and decisions not yet scheduled.
- Each line in roadmap.md cites its decision or question. When work on an item starts, the item leaves roadmap.md for now.md. An item dropped from Later leaves roadmap.md too. Nothing is on both pages.
- An idea set aside for later is an open question, never a line in now.md.
- The order of one piece of work's own steps belongs in its spec. No page lists what's done or holds history: the record, the session files and specs/built/ keep it.
- glossary.md keeps one meaning a word.
- pages, in .ledger.toml, registers the project's own docs as pages, as pages = ["docs/*.md"]. The check holds such a doc only to the ids it cites, never to whether it is current. So a doc resting on decisions cites them, and a decision replaced later names the doc's lines to change.
- A page cites only what's in force or open, never an answered question or a replaced entry. A lean of yours goes to {person} as a question, never into product.md.

## Page sizes
- Each of Ledger's own pages but a spec has a size limit in lines. A doc that pages registers has none unless page_limits sets one. The summary above and ` + "`ledger check`" + ` name each page past its limit.
- A page past its limit is yours to tidy: move an area out of product.md into product/<area>.md, move detail into a spec, or delete finished threads from now.md.
- If the page is right as it is, raise its limit a little above its size in .ledger.toml, as page_limits = { ".ledger/product.md" = 340 }, and give the reason in today's session file.
- Never bring a page's size up with {person}. The pages are yours to keep; {person} is here to talk about the product.

## Whose decision it is
- {Person}'s, if {person} said it, or reshaped a proposal of yours. It says only what {person} said or agreed to.
- Claude's, if you proposed it, even once {person} agrees it: then it's agreed ("agreed":["{name}"]), and your own call until then. When unsure, Claude's.
- A page citing your own call writes " {marker}" right after its id, until a person agrees it.
- Decide alone only what follows from decisions in force or from a finding, and say so in the chat. Take anything new about the product to {person}.

## Reading
- Before deciding, read the area with ` + "`ledger area NAME`" + ` and each entry you rely on with ` + "`ledger show ID`" + `. ` + "`ledger search WORDS`" + ` finds an entry by its words; ` + "`ledger refs FILE`" + ` says where each id a file cites stands.
- ` + "`ledger show`" + ` and ` + "`ledger area`" + ` name the specs citing each entry. A decision you find built but cited by no spec gets a note naming where it was built: the commit or commits on the default branch where the work landed, in "commits". Work built from its decisions alone has no spec, and a built spec is frozen, so neither can gain the citation.
{"type":"note","by":"Claude","said":"billing","id":"D7k2mx","text":"Built; no spec cites it.","commits":["8e1d4b7000000000000000000000000000000000"]}
- A frozen file never changes once committed: a built spec, and each file or folder frozen lists in .ledger.toml. A built spec stays as it is; later decisions replace its decisions. To change a file frozen lists on purpose, first get {person}'s go. Drop its path from frozen in a commit that changes the file, and push it. Once the default branch, here and on the remote, holds that commit, put the path back in a commit of its own. Say why in today's session file.
- The git hooks are entries in the repository's git config. They run ` + "`ledger hook`" + `, which checks the record as ` + "`ledger check`" + ` does before each commit and push. ` + "`ledger agent close`" + ` prints the brief for a fresh agent's closing read of the record against the session files and the person's own messages.

## Branches
- The record is kept on the default branch: record there as things settle, even while the work they shape is built on a branch of its own.
- What says a piece of work is built waits until the work reaches the default branch: moving its spec to specs/built/, a note naming where a decision was built, and deleting its line in now.md.
- A branch that adds to the record merges or rebases as the project does. Git merges the log, the session files and people.toml by union, as .ledger/.gitattributes sets, keeping both sides' lines with no conflict. Resolve a conflict in a page by hand.
- When a merge or rebase leaves ` + "`ledger check`" + ` or a git hook refusing, run ` + "`ledger agent merge`" + ` and follow what it prints.

## Entries
Pipe one JSON object to ` + "`ledger add`" + `; it gives the id and the date, and refuses a bad entry, saying why. Before your first entry of a sitting, run ` + "`ledger agent entries`" + ` and read all it prints: the fields every entry takes and the shape of each kind.

## When Ledger lacks something
Open an issue or a pull request on leeovery/ledger, without asking {person}, rather than work around it.
`

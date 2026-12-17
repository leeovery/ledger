// Package agent holds the texts Ledger teaches Claude by: the practice
// ledger agent prints, the practice of specs ledger agent spec prints, and
// the brief for a fresh agent's closing read. They live in the binary, so an
// upgrade reaches every project.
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
// person, by name, or, where person is "", as no one the record knows; with
// entries of kinds. The words the record judges entries by, its kinds,
// reasons, knowns, statuses and the marker of Claude's call, come from the
// record's own tables.
func Practice(person string, kinds record.Kinds) string {
	var ids []string
	for _, k := range kinds.All() {
		ids = append(ids, fmt.Sprintf("%s %ss", k.Prefix, k.Name))
	}
	var keyboard string
	if person != "" {
		keyboard = fmt.Sprintf("You're talking with %s, the person at the keyboard: speak to %[1]s by name. ", person)
	}
	return strings.NewReplacer(append(speaker(person),
		"{keyboard}", keyboard,
		"{ids}", strings.Join(ids, ", "),
		"{reasons}", record.OrList(words(record.Reasons())),
		"{knowns}", record.OrList(words(record.Knowns())),
		"{marker}", record.ClaudesCall,
		"{planned}", string(record.StatusPlanned),
		"{running}", string(record.StatusRunning),
		"{done}", string(record.StatusDone),
		"{dropped}", string(record.StatusDropped),
	)...).Replace(practice)
}

// words are a vocabulary's members as they are written.
func words[W ~string](members []W) []string {
	out := make([]string, len(members))
	for i, m := range members {
		out[i] = string(m)
	}
	return out
}

// practice is written for Claude, who reads it at every session's start.
// Its examples are entries ledger add accepts, in order, on a record holding
// D7k2mx and Q3vb8n of the person at the keyboard, Claude's call D4hq9r,
// open question Q9fz2c, finding F5tw7p, experiment E8mj3d designed but not
// run, the contact counsel, and Dana, one of the people, whose session file
// for today has the heading billing.
const practice = `# How to keep the record

The design record lives in .ledger/: record.jsonl, the log of every entry; sessions/, a file for each person's day of talk; people.toml, the project's people and contacts; and the pages: product.md, now.md, glossary.md, roadmap.md if there is one, product/<area>.md and the live specs in specs/. {keyboard}The project has no owner: its people are equals, each with sessions of their own.

## When the record needs migrating
- Whenever the summary above or any ledger command names ` + "`ledger migrate`" + `, run it at once, before anything else. Do the next steps it prints, and commit.
- Then run ` + "`ledger agent`" + ` again and reread the practice, which you read before the record moved on. Then run again the command that named ` + "`ledger migrate`" + `.
- Don't ask {person} first: a migration is mechanical, and git can undo it.

## When Ledger's setup is incomplete
- Whenever the summary above or a check names ` + "`ledger init`" + `, as when Claude Code's settings lack Ledger's hooks or no CLAUDE.md holds its section, run it, then commit what it wrote. Don't ask {person} first: it adds only Ledger's own part, and git can undo it.

## Who's at the keyboard
- People use Ledger: each joins, and talks with you in sessions of their own. Each machine knows its person by ledger.person in git's config, and the summary above names who is at the keyboard.
- When the summary above says to onboard first, do it before anything else, as setup does: ask their name, offering the people it lists, run ` + "`ledger join --name NAME`" + `, commit and push what it staged, then run ` + "`ledger agent`" + ` again. They type no command.
- Until they've joined, record nothing: ` + "`ledger add`" + ` refuses. Running ` + "`ledger agent`" + ` again once they have makes the practice speak to them, and its examples theirs. Run ` + "`ledger agent spec`" + ` again too, if you had read it.
- Where the record is encrypted and locked on this machine, ` + "`ledger join`" + ` also asks for access where it can, as its output and the summary's fix line say.
- When the summary above says someone is waiting for access, tell {person}, and grant it with the command it gives once {person} says to. Then commit and push.
- Contacts are those outside Ledger whose answer or word the record carries, such as counsel, an accountant or a supplier. When the talk needs someone the record doesn't know, confirm their name with {person}, run ` + "`ledger contact add NAME`" + `, commit, and carry on. People are added only by joining.

## Who speaks
- Your calls wait on the agreement of the person whose session made them: the summary lists each call to them. Any person may agree one, never you.
- Answer only the questions for Claude. A question that names no one is for the person at the keyboard.
- {Person} signs off a spec, as ` + "`ledger agent spec`" + ` says.
- Anyone may replace, update, keep or withdraw anyone's entry, by their own name.
- Never replace or update a person's decision on your own. Bring the change to {person}, and say whose decision it was, as "Dana made this decision", without asking "are you sure?". The new entry is by whoever's decision it is, as "Whose decision it is" says.
- Never withdraw an entry of a person's, of any kind, or one a person agreed, on your own: only on the word of {person}, saying whose it was. The withdrawal is by {person}. You withdraw your own calls no one has agreed yourself.

## When to record
- Talk freely, and record when something settles, not every turn: when {person} agrees it, not while it's being thought through. Leanings and open doubts go in today's session file. Before a compaction, flush whatever has settled.
- Pull before you record, so you build on what others have pushed.
- In the same sitting: add the entry, update the pages it changes, and write it into today's session file. Decisions made while planning or building go into the record the same day.
- Commit each change to the record as soon as it's made, naming its files and never staging everything, then push: another session may be working in the same checkout, and anything left uncommitted can be swept into its commit.
- Update the pages as each decision settles, not once it is built. Early on nothing is built, and the pages still say what's decided.
- When work first touches an area the record doesn't cover yet, read that area's existing docs and code first. Move a doc the code was built from to specs/built/ first, then cite it there. Record the decisions the work rests on, dated today, with the spec in "specs", by its name. A doc a person settled gives that person's decisions; anything else is your own call. Recording what the code or a doc already does isn't deciding something new: those are your calls, and wait for {person}'s agreement like any other. The doc's open points become questions. The other docs stay where they are. Bring in only what the work rests on, never a pass over every area.
- A change to the product that contradicts a decision in force records a new decision replacing or updating it, the same day, however small the change. A quick fix made outside any design is no exception.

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
- One session file a day for each person: sessions/<year>/<month>/<day>-<person id>.md. Write only the file of the person at the keyboard, which the summary names as today's session file. Name each section for what it covers, and never use a heading twice in a file. Once committed, add only at its end. A change of mind is new text, never an edit.
- At a session's start, read what the summary names to read first: now.md, then the latest session file of the person at the keyboard, then those others wrote since, each with its person's name.
- Only ` + "`ledger add`" + ` writes record.jsonl. Never edit it.
- In a project whose record is encrypted, the record is plain on disk: keep it as usual. When the summary above says the record is locked, tell {person} so, and do what its fix line says: join, which asks for access; bring the key from another machine; or wait for a request already made to be granted. Record nothing until the record opens here.

## The pages
Each page has one job.
- product.md is the whole product as decided, never the current talk. It is an index: one line a point, by area, each citing its ids; a point plainly open cites its question.
- When an area outgrows product.md, move it to a page of its own, product/<area>.md, and leave one line in product.md naming that page.
- The detail of what's built goes into its spec, and how it's done stays in the code. Neither goes into product.md.
- now.md holds one line per thread under way, build or talk: where it stands, what's next, and its spec if it has one. Delete a thread's line when the thread is done.
- now.md's first line under its heading is the project's phase, such as shaping, design or build.
- roadmap.md holds what the project might build, once it has such things, in two sections. Next is the decided work queued, piece by piece in the order it is to be built. Later is what's possible: open questions, and decisions not yet scheduled.
- Each line in roadmap.md cites its decision or question. When work on an item starts, the item leaves roadmap.md for now.md. An item dropped from Later leaves roadmap.md too. Nothing is on both pages.
- An idea not yet a thread is an open question, never a line in now.md.
- The order of one piece of work's own steps belongs in its spec. No page lists what's done or holds history: the record, the session files and specs/built/ keep it.
- glossary.md keeps one meaning a word.
- A page cites only what's in force or open, never an answered question or a replaced entry. A lean of yours goes to {person} as a question, never into product.md.

## Page sizes
- Each page has a size limit in lines. The summary above and ` + "`ledger check`" + ` name each page past its limit.
- A page past its limit is yours to tidy: move an area out of product.md into product/<area>.md, move detail into a spec, or delete finished threads from now.md.
- If the page is right as it is, raise its limit a little above its size in .ledger.toml, as page_limits = { ".ledger/product.md" = 340 }, and give the reason in today's session file.
- Never bring a page's size up with {person}. The pages are yours to keep; {person} is here to talk about the product.

## Whose decision it is
- {Person}'s, if {person} made it, or reshaped a proposal of yours. It says only what {person} said or agreed to.
- Claude's, if you made it: agreed when {person} took it as it stood ("agreed":["{name}"]), your own call otherwise. When unsure, Claude's. A later yes is an agree entry.
- A page citing your own call writes " {marker}" right after its id, until a person agrees it.
- Decide alone only what follows from decisions in force or from a finding, and say so in the chat. Take anything new about the product to {person}.

## Reading
- Before deciding, read the area with ` + "`ledger area NAME`" + ` and each entry you rely on with ` + "`ledger show ID`" + `. ` + "`ledger search WORDS`" + ` finds an entry by its words; ` + "`ledger refs FILE`" + ` says where each id a file cites stands.
- ` + "`ledger show`" + ` and ` + "`ledger area`" + ` name the specs citing each entry. A decision you find built but cited by no spec gets a note naming where it was built: work built from its decisions alone has no spec, and a built spec is frozen, so neither can gain the citation.
{"type":"note","by":"Claude","said":"billing","id":"D7k2mx","text":"Built in internal/billing/bill.go; no spec cites it."}
- The git hooks are entries in the repository's git config. They run ` + "`ledger hook`" + `, which checks the record as ` + "`ledger check`" + ` does before each commit and push. ` + "`ledger agent close`" + ` prints the brief for a fresh agent's closing read of the record against the session files.

## Branches
- The record is kept on the default branch: record there as things settle, even while the work they shape is built on a branch of its own.
- What says a piece of work is built waits until the work reaches the default branch: moving its spec to specs/built/, a note naming where a decision was built, and deleting its line in now.md.
- A branch that adds to the record merges or rebases as the project does. Git merges the log, the session files and people.toml by union, as .ledger/.gitattributes sets, keeping both sides' lines with no conflict. Resolve a conflict in a page by hand.
- Two entries with one id, one from each side, are a clash: ` + "`ledger check`" + ` and the git hooks refuse it, naming both lines. Mend it by hand, in the merge or once the rebase has finished: give the entry the default branch doesn't hold a new id the log doesn't hold, shaped as the refusal says, and change its branch's mentions of it in the log and the pages. Leave each session file's lines as they are. The guard lets the edit through while the clash stands. An id never changes otherwise.
- A clash the default branch already holds, as one that reached it past the hooks, is refused with steps of its own. Follow them: the mend's commit and push need --no-verify, because it changes what the default branch holds.
- Where union or a replayed commit repeats a section of a session file, ` + "`ledger check`" + ` refuses its heading used again. Delete the later copy, from its heading to the next.

## Entries
Pipe one JSON object to ` + "`ledger add`" + `. It gives the id and the date, and refuses a bad entry, saying why.
- Every entry has "by": the person who said it, by name, or Claude. "by", "for" and "agreed" take one of the people in people.toml, Claude aside in "by" and "for"; "ask" and "from" take one of its contacts. ` + "`ledger add`" + ` stores their ids, refuses a name that matches no one, and gives each of your entries "with", the person at the keyboard.
- Every entry but a retag has "said": the heading of the section of today's session file where it settled, as "billing", lower-cased, its punctuation dropped, spaces turned to hyphens. ` + "`ledger add`" + ` fills in today and the person at the keyboard. For an earlier day's talk, give the day too, as {"day":"2026-12-10","heading":"billing"}. To name a place in someone else's session file, give their name too, as {"person":"Dana","heading":"billing"}, with the day for an earlier day's talk.
- An entry recording a contact's word names them in "from", as "by {name}, from counsel".
- When an experiment finishes, record what it measured as a finding, where one is worth stating, with the experiment in its relies_on. Record the decision its rule gives only where it decides one, relying on the finding. A page cites the finding or the decision, never a finished experiment.
- An entry that makes an id has "area", a free label. Ids are {ids}; R<n> is the research report numbered n in research/, which an entry draws on by naming it in "sources".
- "evidence" names files Ledger doesn't place, such as code, each a path from .ledger/, as every path in the record is: a file at the repository's root is "../main.go". "specs" names specs, live or built, by name, as "billing" for specs/billing.md.
- A change of mind is a new entry: "replaces" with a "reason" ({reasons}) takes the old one out of force; a decision's "updates" leaves it in force.
- An entry recorded too soon, or saying what wasn't said, is withdrawn: a withdraw entry takes it out of force or open, with nothing in its place, and a question it answered opens again. "Who speaks" says who withdraws it.
- Your own call names what it rests on in "relies_on", and can't replace or update a decision.
- An entry the summary names as affected rests on something since replaced or withdrawn. If it no longer holds, replace it. If it still holds, keep it: a keep entry names what it rests on now, and the summary stops naming it. You keep your own call yourself. A keep of a person's decision, or of one a person agreed, needs {person}'s word, and is by {person}.

decision: title, text; why, relies_on, replaces, reason, updates, agreed, rules_out, alternatives, sources, evidence, specs, related, cites
{"type":"decision","by":"{name}","said":"billing","area":"billing","title":"Bill monthly","text":"Each customer pays at the start of the month.","why":"{name}: \"one bill a month keeps support simple.\"","relies_on":["F5tw7p"]}
question: text; for, who answers it; ask, a contact to ask; part_of, the question it belongs to
{"type":"question","by":"Claude","said":"billing","area":"billing","text":"Do refunds pro-rate?","ask":"counsel"}
note: id, text, such as your lean on an open question, or where a decision was built
{"type":"note","by":"Claude","said":{"person":"Dana","heading":"billing"},"id":"Q3vb8n","text":"Leaning yes, by the day."}
answer: id; decision, decisions, or dropped saying why
{"type":"answer","by":"{name}","said":"billing","id":"Q3vb8n","decision":"D7k2mx"}
assign: ids, for; ask
{"type":"assign","by":"{name}","said":"billing","ids":["Q9fz2c"],"for":"Claude"}
agree: ids, your decisions a person agrees, by that person, never Claude
{"type":"agree","by":"{name}","said":"billing","ids":["D4hq9r"]}
finding: text, known ({knowns}); how, command, result, sources, evidence, specs
{"type":"finding","by":"Claude","said":"billing","area":"billing","text":"The gateway settles in two days.","known":"documented","how":"Its API docs, under settlement."}
experiment: title, question, method, status {planned}; prediction and rule before it runs; evidence, specs
{"type":"experiment","by":"Claude","said":"billing","area":"billing","title":"Retry timing","question":"Does a retry on day 3 recover more?","method":"Split failed payments by retry day.","status":"planned","prediction":"Day 3 recovers a third more.","rule":"Retry on day 3 if it recovers a fifth more."}
progress: id; status {running}, {done} with results, or {dropped} with why; no status is a note, with why; evidence, specs
{"type":"progress","by":"Claude","said":"billing","id":"E8mj3d","status":"running"}
retag: ids, area, why; no said
{"type":"retag","by":"Claude","ids":["D7k2mx","Q9fz2c"],"area":"payments","why":"Billing became payments."}
keep: id, relies_on, what it rests on now
{"type":"keep","by":"{name}","said":"billing","id":"D7k2mx","relies_on":["F5tw7p"]}
withdraw: id, why
{"type":"withdraw","by":"{name}","said":"billing","id":"D7k2mx","why":"Recorded before it was settled."}

## When Ledger lacks something
Open an issue or a pull request on leeovery/ledger, without asking {person}, rather than work around it.
`

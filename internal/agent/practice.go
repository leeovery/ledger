// Package agent holds the texts Ledger teaches Claude by: the practice
// ledger agent prints, the guide to setting Ledger up that ledger setup
// prints, and the brief for a fresh agent's closing read. They live in the
// binary, so an upgrade reaches every project.
package agent

import (
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Practice is how to keep the record, worded for a project whose owner is
// owner and whose entries are of kinds. The words the record judges entries
// by, its kinds, reasons, knowns, statuses and the marker of Claude's call,
// come from the record's own tables.
func Practice(owner string, kinds record.Kinds) string {
	var ids []string
	for _, k := range kinds.All() {
		ids = append(ids, fmt.Sprintf("%s %ss", k.Prefix, k.Name))
	}
	return strings.NewReplacer(
		"{owner}", owner,
		"{ids}", strings.Join(ids, ", "),
		"{reasons}", record.OrList(words(record.Reasons())),
		"{knowns}", record.OrList(words(record.Knowns())),
		"{marker}", record.ClaudesCall,
		"{planned}", string(record.StatusPlanned),
		"{running}", string(record.StatusRunning),
		"{done}", string(record.StatusDone),
		"{dropped}", string(record.StatusDropped),
	).Replace(practice)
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
// D1 and Q1 of the owner's, Claude's call D2, open question Q2, finding F1
// and experiment E1 designed but not run.
const practice = `# How to keep the record

The design record lives in .ledger/: record.jsonl, the log of every entry; sessions/<date>.md, a file for each day of talk; product.md, plan.md and glossary.md, the current picture. {owner} is the owner: your calls wait on {owner}'s agreement, and questions go to {owner} unless they say otherwise.

## When to record
- Talk freely, and record when something settles, not every turn. Before a compaction, flush whatever has settled.
- In the same sitting: add the entry, update product.md and plan.md, and write it into today's session file. Decisions made while planning or building go into the record the same day.

## The files
- One session file a day: sessions/<YYYY-MM-DD>.md. Name each section for what it covers, and never use a heading twice in a file. Once committed, add only at its end. A change of mind is new text, never an edit.
- product.md holds what's decided, or plainly open, each point citing its ids. A page cites only what's in force or open, never an answered question or a replaced entry. A lean of yours goes to {owner} as a question, never into product.md.
- plan.md: rewrite "where we are" in place; never append to it.
- Only ` + "`ledger add`" + ` writes record.jsonl. Never edit it.

## Whose decision it is
- {owner}'s, if {owner} made it, or reshaped a proposal of yours.
- Claude's, if you made it: agreed when {owner} took it as it stood ("agreed":["{owner}"]), your own call otherwise. When unsure, Claude's. A later yes is an agree entry.
- A page citing your own call writes " {marker}" right after its id, until {owner} agrees it.
- A hedge ("perhaps", "maybe", "I wonder") leaves a point open: a question, with a note. "I think" before a clear position is still a position.
- Decide alone only what follows from decisions in force or from a finding, and say so in the chat. Take anything new about the product to {owner}.

## Reading
- Before deciding, read the area with ` + "`ledger area NAME`" + ` and each entry you rely on with ` + "`ledger show ID`" + `. ` + "`ledger search WORDS`" + ` finds an entry by its words; ` + "`ledger refs FILE`" + ` says where each id a file cites stands.
- The git hooks run ` + "`ledger hook`" + `, which checks the record as ` + "`ledger check`" + ` does before each commit and push. ` + "`ledger agent close`" + ` prints the brief for a fresh agent's closing read of the record against the session files.

## Branches
- Rebase a design branch onto the default branch once, just before it lands.
- While rebasing, resolve a conflict in the log by keeping the default branch's lines first, then the branch's; in a session file both sides started, the same way, leaving out the branch's copy of a heading the default branch's text already has. Resolve a conflict in a page by hand.
- Once the rebase has finished, ` + "`ledger renumber`" + ` gives the branch's own entries free ids in the log, and asks about each line the branch wrote in a page or session file that mentions a moved id: fix a page's line where it means the branch's entry, and leave a session file's line as it is, noting the moves at the end of today's session file. Commit the renumbering, as until then renumber and check repeat its moves and questions. Then land the branch as the project does.

## Entries
Pipe one JSON object to ` + "`ledger add`" + `. It gives the id and the date, and refuses a bad entry, saying why.
- Every entry has "by": {owner}, Claude, or one of the people in .ledger.toml. Every entry but a retag has "said": the session file's heading where it settled, "sessions/<date>.md#<slug>", the heading lower-cased, its punctuation dropped, spaces turned to hyphens.
- An entry that makes an id has "area", a free label. Ids are {ids}; R<n> is the research report numbered n in research/, which an entry draws on by naming it in "sources".
- "evidence" names files, each a path from .ledger/, as every path in the record is: a file at the repository's root is "../main.go".
- A change of mind is a new entry: "replaces" with a "reason" ({reasons}) takes the old one out of force; a decision's "updates" leaves it in force.
- Your own call names what it rests on in "relies_on", and can't replace or update a decision.

decision: title, text; why, relies_on, replaces, reason, updates, agreed, rules_out, alternatives, sources, evidence, related, cites
{"type":"decision","by":"{owner}","said":"sessions/2026-12-11.md#billing","area":"billing","title":"Bill monthly","text":"Each customer pays at the start of the month.","why":"{owner}: \"one bill a month keeps support simple.\"","relies_on":["F1"]}
question: text; for, who answers it, {owner} unless given; part_of, the question it belongs to
{"type":"question","by":"Claude","said":"sessions/2026-12-11.md#billing","area":"billing","text":"Do refunds pro-rate?"}
note: id, text, such as your lean on an open question
{"type":"note","by":"Claude","said":"sessions/2026-12-11.md#billing","id":"Q1","text":"Leaning yes, by the day."}
answer: id; decision, decisions, or dropped saying why
{"type":"answer","by":"{owner}","said":"sessions/2026-12-11.md#billing","id":"Q1","decision":"D1"}
assign: ids, for
{"type":"assign","by":"{owner}","said":"sessions/2026-12-11.md#billing","ids":["Q2"],"for":"Claude"}
agree: ids, your decisions {owner} agrees, by {owner} alone
{"type":"agree","by":"{owner}","said":"sessions/2026-12-11.md#billing","ids":["D2"]}
finding: text, known ({knowns}); how, command, result, sources, evidence
{"type":"finding","by":"Claude","said":"sessions/2026-12-11.md#billing","area":"billing","text":"The gateway settles in two days.","known":"documented","how":"Its API docs, under settlement."}
experiment: title, question, method, status {planned}; prediction and rule before it runs
{"type":"experiment","by":"Claude","said":"sessions/2026-12-11.md#billing","area":"billing","title":"Retry timing","question":"Does a retry on day 3 recover more?","method":"Split failed payments by retry day.","status":"planned","prediction":"Day 3 recovers a third more.","rule":"Retry on day 3 if it recovers a fifth more."}
progress: id; status {running}, {done} with results, or {dropped} with why; no status is a note, with why
{"type":"progress","by":"Claude","said":"sessions/2026-12-11.md#billing","id":"E1","status":"running"}
retag: ids, area, why; no said
{"type":"retag","by":"Claude","ids":["D1","Q2"],"area":"payments","why":"Billing became payments."}

## When Ledger lacks something
Open an issue or a pull request on leeovery/ledger, without asking {owner}, rather than work around it.
`

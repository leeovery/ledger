package agent

import "strings"

// Spec is how a spec is audited, written, signed off, built and scrapped,
// worded for a project whose owner is owner, as ledger agent spec prints it.
func Spec(owner string) string {
	return strings.ReplaceAll(spec, "{owner}", owner)
}

// spec is written for Claude, who reads it once it judges a piece of work
// needs a spec, and whenever one is live. Its examples are entries ledger add
// accepts, in order, on a record holding the owner's D1 and D2 of the billing
// work, D3 of another area, open question Q1, and the file specs/billing.md:
// the sign-off is D4, which the scrapping replaces.
const spec = `# Specs

This is for a piece of work that needs a spec, as "When to write a spec" in ` + "`ledger agent`" + ` judges. Work built from its decisions alone needs none of it.

A spec is the document a piece of work is built from: .ledger/specs/<name>.md, citing the decisions it draws on. {owner} is the owner. Ledger stops at the signed-off spec: how it is cut into tasks and built is {owner}'s choice, outside Ledger.

## The audit first
- Before you write a spec, or start its draft, send a fresh agent to read the decisions in force in each area the spec touches against the code. It reports only where they disagree.
- A decision the code doesn't carry out yet is not a disagreement. Early on most decisions are unbuilt, and building them is the build's work, not the audit's.
- Settle each disagreement it reports, where the code does otherwise than a decision says, before you write the spec: by a new decision, or by a fix to the code.
- Send it the brief below, with the areas the spec touches in place of AREAS.

` + "```" + `
# Audit before a spec

You are a fresh reader, sent to check this project's design record against its code before a spec is written. Read only: run no ` + "`ledger add`" + `, and edit no file.

## Read
The areas: AREAS.
For each area, ` + "`ledger area NAME`" + ` lists its decisions in force. Read each one whole with ` + "`ledger show ID`" + `, then read the code it governs.

## Report
Only where a decision and the code disagree. A decision the code doesn't carry out yet is not a disagreement: report only code that does otherwise than a decision says. For each disagreement:
- the decision, by id;
- what the decision says;
- what the code does instead;
- where, as file:line.
Confirm each one in the code before you report it: open the file and read the lines. Report nothing that agrees, and nothing you haven't confirmed. If you find no disagreement, say so.
` + "```" + `

## Writing a spec
- Once you've judged the work needs a spec, write specs/<name>.md when {owner} agrees to build. When the piece of work is plain, you may start it earlier as a draft. Run the audit first either way.
- Give it a name no spec in specs/built/ has. A sign-off names its spec by path, and that path follows the spec into specs/built/.
- Cite each decision it draws on by id. A live spec is a page, so ` + "`ledger check`" + ` refuses it if it cites a replaced decision or an answered question.
- Name the spec in its thread's line in now.md.

## Sign-off
- A spec is signed off by a decision whose "evidence" names the spec, as specs/<name>.md, and whose text gives the commit the spec was agreed at.
- Commit the spec first, then sign it off at that commit. A draft written in the same sitting has no commit until you make one.
- The sign-off is {owner}'s decision whenever {owner} says to go ahead: having read the spec, or having said it needs no reading. Its text says which.
- It is your own call only when you go ahead with no word from {owner}.
- Its evidence keeps the live path, specs/<name>.md, after the spec moves into specs/built/: Ledger follows the path there.
- The summary ` + "`ledger agent`" + ` prints lists each live spec, the decision signing it off, and the open questions it cites.
{"type":"decision","by":"{owner}","said":"sessions/2026-12-11.md#billing","area":"billing","title":"Sign off specs/billing.md","text":"{owner} signed off specs/billing.md at commit 3f2a9c1, having read it.","evidence":["specs/billing.md"]}

## Building and built
- A call made while building is recorded the same day, as any decision is, and the spec is rewritten to follow it.
- Once the work is built, move the spec with git mv .ledger/specs/<name>.md .ledger/specs/built/<name>.md, and delete its thread's line in now.md.
- A built spec is frozen: once committed, a change to it is refused. Later decisions replace its decisions without touching it.
- ` + "`ledger show`" + ` and ` + "`ledger area`" + ` name the specs citing each entry. A decision you find built but cited by no spec gets a note naming where it was built, since a built spec is frozen and can't gain the citation.
- Here D3 is a decision of another area, built from its decision alone:
{"type":"note","by":"Claude","said":"sessions/2026-12-11.md#billing","id":"D3","text":"Built in internal/accounts/signin.go; no spec cites it."}

## Scrapping
- If the work has a live spec, first find the last commit that holds it, with git log -1 --format=%h -- .ledger/specs/<name>.md.
- To scrap the work, record one decision that replaces each of its decisions in force, its spec's sign-off among them, with a reason.
- That decision's text names the commit, as "specs/<name>.md was last at <commit>", so git show <commit>:.ledger/specs/<name>.md brings the spec back.
- Then remove the live spec with git rm .ledger/specs/<name>.md.
- Never remove a built spec: it is frozen, and later decisions replace its decisions without touching it.
- ` + "`ledger check`" + ` then names each page line still citing a replaced decision. Take each one out.
- Answer each of the work's open questions dropped, saying why.
- Delete the work's line in now.md. The session files and the log keep its history.
- Here D1 and D2 are the billing work's decisions, and D4 the sign-off above:
{"type":"decision","by":"{owner}","said":"sessions/2026-12-11.md#billing","area":"billing","title":"No billing","text":"The product is free; nothing is billed. specs/billing.md was last at 3f2a9c1.","replaces":["D1","D2","D4"],"reason":"changed-mind"}
{"type":"answer","by":"{owner}","said":"sessions/2026-12-11.md#billing","id":"Q1","dropped":"Billing is scrapped."}
`

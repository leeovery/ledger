# Ledger

Ledger is a Go command-line tool that keeps a project's design record: the decisions, questions, findings and experiments a product is shaped by, a session file for each day of talk, and the current picture of the product and the plan (D7). One installed tool, which each project sets up and makes its own (D1). It covers discussion and design, and stops before planning (D5).

It replaces the copies of the design record in f8x, Ferry, Tempus, Nod and Fumi (R1), and the old Ledger, which is Workflows again (D2).

Ledger is being shaped, not yet built. Its own design is recorded in `design/`, on a copy of Fumi's record script, until Ledger can record itself (D19).

This file is re-read after every compaction. Nothing else is, so the map of where things are lives here.

## Where things are

- **`design/product.md`**: Ledger as it stands, by area. Each point names the decisions behind it, and an open point names its question. Rewritten in place whenever a decision changes what it says. Holds what's decided, Lee's or agreed; Claude's own calls, each only with its marker; and points plainly marked open. Never a lean of Claude's: that goes to Lee as a question, with the lean as a note.
- **`design/glossary.md`**: Ledger's own words, one meaning each.
- **`design/spec.md`**: what Claude builds, from the record, for Claude and its agents. Rewritten as decisions change; its citations are checked.
- **`design/plan.md`**: the stages, where we are, and what's still to come. "Where we are" is rewritten in place, never appended to.
- **`design/record/`**: the record, in the format of Fumi's script: `decisions.jsonl`, `questions.jsonl`, `findings.jsonl` and `experiments.jsonl`, written only by `bin/record add`. Questions here still take Fumi's codes, B for Lee and C for Claude, which Ledger itself replaces with Q (D11).
- **`design/sessions/<date>.md`**: one file per day Ledger is talked about. Only ever added to, at the end; once committed, it never changes. No heading repeats within a file. An entry's `said` links its section.
- **`design/research/`**: research reports, R1 up, numbered `01-` up. R1 is the survey of the five copies.
- **`design/bin/record`**: the script that writes and reads the record, copied from Fumi on 11 Dec. Run from `design/`. Its tests: `python3 bin/test_record.py`. `bin/record --help` lists its commands.
- **`docs/`**: the user docs, written as "Writing the docs" says; `docs/glossary.md` defines their terms.
- **`.githooks/`**: `pre-commit` and `pre-merge-commit` run `bin/record check --staged`; `pre-push` runs `bin/record check --commit` on each pushed tip. Turned on with `git config core.hooksPath .githooks`.
- **`.claude/skills/go-*`**: Lee's Go skills, installed with agntc. Every implementer and reviewer reads and follows them.

Paths inside the record and the design documents are relative to `design/`.

## The areas

**what-ledger-is**, **the-record**, **checks**, **commands**, **agent-surface** (how Claude learns Ledger), **moving-across** (bringing projects onto it) and **plan**. A new area forms when the talk keeps returning to ground no area covers. Moving entries is one `retag` entry, never an edit.

## What to read when

- **At the start of a day, or after a compaction:** `design/plan.md`, the latest file in `design/sessions/`, and `bin/record overview`.
- **Before deciding anything:** the area's section of `product.md`, and `bin/record area <name>`. Read the decision itself (`bin/record show D10`) before relying on it.
- **Looking for something:** this file, then `product.md`, then `bin/record show`, `area`, `questions` or `findings`, then a search of `design/`.

## Recording

- **Talk freely; record at convergence,** not every turn. When something settles, in the same sitting: add the entry with `bin/record add`, update `product.md` (and `plan.md` if it changes), and write it into today's session file. Before a compaction, flush whatever has settled.
- **Adding an entry:** pipe one JSON object to `bin/record add`; it gives the id and the date and refuses a bad entry. A decision: `{"type": "decision", "by": "Lee", "said": "sessions/<date>.md#<section>", "area": "the-record", "title": "...", "text": "...", "why": "..."}`. A question gives `"code": "B"` or `"code": "C"`. A finding gives `text`, `known` (read, documented, measured or spike) and `how`.
- **Whose decision:** `by` is whose it is, by who first put its substance forward. Lee's if Lee made it, or reshaped a proposal of Claude's. Claude's if Claude made it: a proposal Lee agreed as it stood, with `"agreed": ["Lee"]`, or Claude's own call, without. When unsure, Claude's. Every page that cites a Claude call Lee hasn't agreed puts " (Claude's call)" after its id. A later yes is an `agree` entry.
- **When Claude decides alone:** only when the answer follows from decisions in force or from a finding. Anything new about what Ledger is goes to Lee first. Claude's leans go in a session file or as a note on a question.
- **Lee's hedges:** "perhaps", "maybe" or "I wonder" leave a point open: a question, with a note. A conversational "I think" in front of a clear position is still his position.
- **`bin/record check --staged` must pass** before a commit; the hooks run it.
- **Commit in batches, and push.** The repository is `leeovery/ledger`, private until it's complete.

## Building

- Lee (11 Dec): "this tool is for you to spec and build. invoke orchastrate skill once youre ready to build". No spec review: Claude writes `design/spec.md` and builds from it.
- Build through the orchestrate skill, from this main checkout on main, every agent in a worktree of its own. Lee's Go skills govern the code.
- Pull requests: Lee (11 Dec, merging the first): "merge and keep going. either merge as you go or stack. its your call". Claude merges each build pull request once it's reviewed, the full suite has passed and it's marked ready, then pulls main and cleans up.

## Releasing with mint

This repo releases with mint: `./release` runs `mint release` with the
flags you pass. Run `mint agent release` before releasing or suggesting a
release, and `mint agent` for mint's other guides.

The person releases this repo. When changes worth releasing have landed, say so and hand over
the release command. Release only when the person asks you to.

## Writing the design

- British English, plain, no em dashes. One idea a sentence; three or more items make a list. Invent nothing; say when something is unknown.
- "Lee" in the design files, by name.

## Writing the docs

The README and `docs/` are for people shaping a product with Claude Code across many sessions, following Lee's readme-and-docs skill. A file in `docs/` is a "doc", or named by its title: "page" is Ledger's term for a file that cites the record. Every doc keeps these rules, and a reviewer checks them:

1. **One idea a sentence.** Fewer than 5% of a doc's sentences run over 25 words.
2. **One topic a paragraph,** its point first, 3 to 5 sentences, 100 words at most.
3. **Example first, rule after.** Show the command and what it prints, then explain.
4. **No fact-chains.** Three or more items make a list. Conditions make an if-then table.
5. **Name the thing.** At most one "its" a sentence, and only for the subject. Repeat the noun rather than leave a pronoun to work out.
6. **No possessive chains.** One possessive a noun phrase, under 1.5 per 100 words on a doc. A natural possessive ("the owner's agreement") beats "the agreement of the owner"; a verb beats both. Never drop the verb from a second clause.
7. **Plain words in their usual sense:** "if", not "where"; "only", not "alone"; "because" and "for example", not "as".
8. **One term, one meaning,** defined once in `docs/glossary.md`.
9. **Headings that inform,** the first two words carrying it. H3 at most.
10. **The main path on the doc.** Edge cases go one level down, behind a clear link.
11. **Link to whole docs,** never to a heading in another file: the GitHub phone app opens such a link at the top of the page.
12. **Benefits first, and specific:** a number or something you'll see, never praise.
13. **"You" and the active voice.** A condition comes before the instruction it governs.

On every doc:

- British English, no em dashes, and no forced line breaks or `<br>`.
- Code lines run 52 columns at most, each comment on its own line above its command.
- Output a tool prints goes in a `console` or `text` fence.
- Tables run 4 columns at most.
- Nothing personal: the owner is a placeholder such as Sam, and no account, email, machine or other project of Lee's is named.
- Measure it with `python3 -I ~/.claude/skills/readme-and-docs/scripts/measure.py --root . <doc>`, and fix what it flags in the prose.

A feature doc runs 300 to 700 words, headings H2 at most, in this order:

- **Title:** the benefit in the reader's words, its first two words carrying it.
- **Opening:** 40 to 60 words on what it does for you and when you'd want it. A reader who stops here has the point.
- **The moment:** one still with a one-line caption, once one exists in `art/`.
- **Try it:** two to four commands, or what you say to Claude, before any rule, a comment above each command.
- **What happens:** 3 to 6 one-sentence bullets on what you'll notice.
- **Good to know:** 2 to 4 bullets of limits, costs and objections.
- **Reference:** a table of 8 rows at most, or links to the reference docs.
- **Related:** 2 or 3 links to other docs.

## The structure changes with us

None of this is fixed. When something is hard to find or doesn't fit, change the structure, then this file and the script to match, and say why in the session file.

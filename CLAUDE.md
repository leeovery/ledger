# Ledger

Ledger is a Go command-line tool that keeps a project's design record: the decisions, questions, findings and experiments a product is shaped by, a session file for each day of talk, and the current picture of the product and the plan (D7). One installed tool, which each project sets up and makes its own (D1). It covers discussion and design, and stops before planning (D5).

It replaces the copies of the design record in f8x, Ferry, Tempus, Nod and Fumi (R1), and the old Ledger, which is Workflows again (D2).

Ledger is built and released (0.1.0, 12 Dec). It records its own design in `.ledger/`, with itself, since the same day.

This file is re-read after every compaction, and the session-start hook prints where the record stands and sends Claude to `ledger agent`, which teaches how to keep the record. So the map of where things are lives here, and the practice doesn't.

## Where things are

- **`.ledger/product.md`**: Ledger as it stands, by area. Each point names the decisions behind it, and an open point names its question. Rewritten in place whenever a decision changes what it says.
- **`.ledger/glossary.md`**: Ledger's own words, one meaning each.
- **`.ledger/specs/`**: one spec per piece of work, what Claude builds, citing the decisions it draws on; a page while live. Once built it moves to `specs/built/`, frozen: `first-build.md` is the spec Ledger itself was first built from.
- **`.ledger/now.md`**: what's in flight, one line per thread, deleted when done; never history.
- **`.ledger/record.jsonl`**: the record, written only by `ledger add`. Questions moved from Fumi's B and C codes to Q on 12 Dec, each keeping its old id in `origin.was`.
- **`.ledger/sessions/<year>/<month>/<day>-<person id>.md`**: one file for each person each day Ledger is talked about.
- **`.ledger/people.toml`**: the people, each by id with their name as a label, and the contacts. Someone who leaves keeps their line, marked `left`.
- **`.ledger/research/`**: research reports, R1 up, numbered `01-` up. R1 is the survey of the five copies.
- **`docs/`**: the user docs, written as "Writing the docs" says; `docs/glossary.md` defines their terms.
- **`.claude/skills/go-*`**: Lee's Go skills, installed with agntc. Every implementer and reviewer reads and follows them.
- **The git hooks** are Ledger's own, entries in the repository's git config (`hook.ledger-*`), written by `ledger init`.

## The areas

**what-ledger-is**, **the-record**, **checks**, **commands**, **agent-surface** (how Claude learns Ledger), **moving-across** (bringing projects onto it) and **plan**. A new area forms when the talk keeps returning to ground no area covers. Moving entries is one `retag` entry, never an edit.

## What to read when

- **At the start of a day, or after a compaction:** what `ledger agent` prints, then what it says to read first.
- **Before deciding anything:** the area's section of `product.md`, and `ledger area <name>`. Read the decision itself (`ledger show D10`) before relying on it.
- **Looking for something:** this file, then `product.md`, then `ledger search`, `show` or `area`, then a search of `.ledger/`.

## Recording

`ledger agent` holds the practice. One line of it is for other projects: this repository's own session never opens an issue on `leeovery/ledger`, and records a fault or a gap here instead (D6yj9k). The repository is `leeovery/ledger`, public since 12 Dec (D39). Its design record has been encrypted since 16 Dec (D105), and what was committed before then stays readable.

## Building

- Lee (11 Dec): "this tool is for you to spec and build. invoke orchastrate skill once youre ready to build". Claude writes each spec in `.ledger/specs/` and builds from it once Lee signs it off, read or not.
- Build through the build skill, usually at grade 1; Lee sets another grade for any build. Lee's Go skills govern the code.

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
- Nothing personal: a person is a placeholder such as Sam, and no account, email, machine or other project of Lee's is named.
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

## The design record

The design record is kept with Ledger, in `.ledger/`.

- `ledger agent` prints how to keep it. The session-start hook prints where the record stands at each start and after each compaction, and sends Claude to `ledger agent` for the rest.
- Only `ledger add` writes the record. Never edit `.ledger/record.jsonl`.

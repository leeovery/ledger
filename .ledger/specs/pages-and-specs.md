# Pages and specs

What this builds: Ledger's side of handing off a signed-off spec, and pages that each keep to one job and stay small. Ledger hands off the spec and stops there; cutting it into tasks and building it are the owner's choice (D45). A piece of work lives in Ledger only as its spec, which cites the decisions it draws on; no entry names a piece of work (D54).

Written for Claude and its agents. Build it as `.ledger/specs/built/first-build.md` says the code is built: Lee's Go skills, the repo's gates, the full suite once per pull request.

## What changes

1. Spec and area folders are pages, and built specs frozen, by default (D60).
2. `now.md` replaces `plan.md` as a page every project has (D55).
3. Format 2: a migration renames `plan.md` and moves `page_limit` (D60, D59).
4. Each page has its own size limit, reported to Claude alone (D59).
5. The session-start summary lists live specs (D46, D56).
6. `ledger show` and `ledger area` name the specs citing each entry (D57).
7. `ledger agent` teaches the pages, sizes and when a spec is written (D67), and a new `ledger agent spec` teaches specs, the audit before one and sign-off (D66).
8. The views draw the tree of questions (D21).
9. The docs follow.

## 1. Default pages and frozen folders

- The pages every project has, by path from the repository's root: `.ledger/product.md`, `.ledger/now.md`, `.ledger/glossary.md`, and the patterns `.ledger/product/*.md` and `.ledger/specs/*.md` (D48, D60).
- A default pattern that matches no file is fine. Only a settings `pages` entry that matches nothing is refused, as now.
- `.ledger/specs/built/` is frozen in every project, beside the settings' `frozen` (D46). A file under it is not a page, so its citations aren't checked; a change to it once committed is refused, as for any frozen file.
- A project whose settings also name these is not refused, even once a pattern matches nothing: each file is checked once, as now.
- A path in `evidence` or `cites` naming `specs/<name>.md` finds the file at `specs/built/<name>.md` once it has moved, so a sign-off still points at its spec (D69 (Claude's call)).
- `init` creates no `product/` or `specs/` folder. Each appears with its first file.

## 2. now.md

- `now.md` replaces `plan.md` among the pages every project has. `init` writes `.ledger/now.md`, holding `# Now`, where it wrote `plan.md` (D55).
- `ledger agent`'s summary names `now.md` first in "read first", then the latest session file.
- Everything in the code, the help and the practice that names `plan.md` names `now.md`.

## 3. Format 2

The first migration moves a project from format 1 to format 2.

- It renames `.ledger/plan.md` to `.ledger/now.md`, its text unchanged. With no `plan.md`, there's nothing to rename. With both files, it stops and names them, writing nothing.
- It moves an explicit `page_limit = N` in `.ledger.toml` into `page_limits = { ".ledger/product.md" = N }` (D59).
- Its line says what it did, and tells Claude to trim `now.md` to what's in flight and to fix any page or `CLAUDE.md` line that names `plan.md`. It rewrites no prose itself.
- The migration framework gains what this needs: a migration may read and rewrite `.ledger.toml` beyond its format line, and may remove a file it was given. Everything is still written together under the log's lock, or nothing.
- After it, format 2 settings refuse `page_limit`, with a fix naming `page_limits`.

## 4. Page size limits

- `page_limits` in `.ledger.toml` is a table: a page's path from the repository's root, then its limit in lines, 1 or more. A limit on a path that isn't a page does nothing.
- The defaults: `.ledger/now.md` 40 lines; a spec in `.ledger/specs/` none; every other page 300 lines, `product.md`, the glossary and `product/*.md` among them (D59).
- A page past its limit never refuses a commit. `check` reports it, as now, and `ledger agent`'s summary gives it a line: `pages past their limit: .ledger/product.md (340 lines, limit 300)`.
- These reports are for Claude alone. The practice tells Claude to act on them without raising them with the owner (D59, D27).

## 5. Live specs in the summary

- `ledger agent`'s summary lists each spec in `.ledger/specs/`, not `specs/built/`, one line each: its path from `.ledger/`, whether it's signed off and by which decision, and the open questions it cites. For example: `specs/pages-and-specs.md: signed off by D61` or `specs/billing.md: not signed off; cites open Q7`.
- Signed off means a decision in force names the spec in its `evidence`. The decision's own words give the commit and whether the owner read it (D56); Ledger reads neither.
- At most ten specs, then a count of the rest, as the open questions are. With none, the line says so.

## 6. Reads name the specs citing an entry

- `ledger show ID` adds a line naming every spec, live or built, that cites the id: `cited by specs: specs/pages-and-specs.md, specs/built/first-build.md`. With none, the line is left out.
- `ledger area NAME` adds the same to each entry it lists.
- Their JSON gains a `specs` list on each entry, empty when none.
- A spec cites an id as a page does: the same rules for fenced code and code spans (D57).

## 7. The practice

`ledger agent` is as long as it needs to be for Ledger to be used correctly (D66). Its top level keeps what every session uses; what's used at one moment sits behind a sub-verb the top level names where it applies: `ledger agent close`, as now, and a new `ledger agent spec`. Each part keeps its own plain style.

The top level gains:

- **When a spec is written (D67):** only when the build needs a document tying several decisions together: an order, what mustn't break, or more than one pull request or session. A bug that breaks what a decision says, or a small tweak one or two decisions describe, is built from its decisions. Say in a line which way you're taking it; the owner can overrule.
- **The pages, each with one job (D55):** `product.md` is the whole product as decided, an index, one line a point by area, each citing its ids; an area that outgrows it gets `product/<area>.md` and leaves one line (D48). `now.md` holds one line per thread being talked about or built: where it stands, what's next, its spec; a line goes when its thread is done, and it never holds history. The glossary keeps one meaning a word.
- **Pages follow decisions as they settle, not the build (D58).** A change that contradicts a decision in force records a new decision the same day, however small, a quick fix outside any design included (D49). Neither is taught today.
- **Sizes (D59):** a page past its limit is yours to tidy: move an area out, move detail into a spec, delete finished threads, or, if the page is right, raise its limit in `page_limits` a little above its size, with the reason in today's session file. Never raise it with the owner.
- **A line on specs:** when the owner agrees to build, or a spec is live, read `ledger agent spec`.

`ledger agent spec` prints:

- **Specs (D46):** write `specs/<name>.md` when the owner agrees to build, or start it earlier as a draft when the piece of work is plain. It cites the decisions it draws on.
- **The audit first (D50):** before writing a spec, a fresh agent reads the decisions in force in the areas it touches against the code and reports where they disagree; each disagreement is settled, by a new decision or a fix, before the spec is written. Then the brief to give that agent, as `close` gives the closing read's: read only, the areas, the commands to read them, report only disagreements with file and line, confirmed in the code.
- **Sign-off (D56):** a decision naming the spec in `evidence` and the commit it was agreed at; the owner's whenever the owner says to go ahead, having read it or not, saying which; Claude's call only when Claude goes ahead with no word.
- **Building and built:** a call made while building is recorded the same day and the spec follows it. Once built, `git mv` the spec into `specs/built/` and delete its `now.md` line. A decision found built but cited by no spec gets a note saying where it was built (D57).
- **Scrapping (D58):** one decision replaces the work's decisions; the check then names each page line to take out; open questions are answered dropped; the `now.md` line goes. A live spec's sign-off is replaced with the rest, and the spec is removed with `git rm`, and the scrapping decision names the last commit that held it; a built spec stays (D70, D72). `ledger check` looks for the files an entry's evidence names only while the entry is in force, so the replaced sign-off's evidence goes unchecked (D71).
- **A decision built but cited by no spec (D57):** it gets a note naming where it was built. `ledger add` accepts a note on a decision, and `ledger show` lists a decision's notes.

## 8. The tree of questions

A question that is part of another names it in `part_of`, and the views draw the tree (D21):

- `ledger show Q` names the question's parts, as `parts: Q8, Q9`, beside the `part_of` it shows now.
- `ledger area NAME` lists each part under its parent, indented, in the order made. A part whose parent is in another area, or answered, is listed at the top level.
- Their JSON gains a `parts` list on each question.

## 9. The docs

- Every doc that names `plan.md`, `page_limit`, the pages, `show` or `area` follows the change. `docs/glossary.md` defines `now.md`, spec, built spec and sign-off.
- A new feature doc, `docs/specs.md`, on handing off a signed-off spec, written as `CLAUDE.md`'s "Writing the docs" says, linked from `docs/README.md`.

## Tests

- Each behaviour above tested as the repo tests its neighbours: the defaults, both halves of the migration and its refusal, the limits and their defaults, the summary's lines, the reads' text and JSON, the tree, and `ledger agent spec`'s text.
- The migration on a copy of a real format 1 record, `page_limit` set and not.

## Not in this build

- Tasks, phases and building, which live outside Ledger (D45).
- Audits beyond the one before each spec, still open (Q7).
- Any field or entry naming a piece of work (D54).
- Checking the commit a sign-off names, or comparing a spec with it.

## This record, by Claude, not the build

- `spec.md` moved to `specs/built/first-build.md`, and `.ledger.toml` lists `specs/*.md` and freezes `specs/built/` until the defaults land.
- Once released and installed, `ledger migrate` here and in each project on Ledger, then `now.md` trimmed and the settings entries the defaults make needless removed.

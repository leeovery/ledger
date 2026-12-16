# Ledger

Ledger as it stands, by area. Each point names the decisions behind it, and an open point names its question; the detail and the reasons stay in the record.

## What Ledger is

- A tool that keeps a project's design record: the decisions, questions, findings and experiments a product is shaped by, a session file for each day of talk, and the current picture of the product and the plan (D7).
- One installed tool, not a base each project copies in; each project keeps its own record, its few settings and its own CLAUDE.md (D1).
- A Go command-line tool, installed through Homebrew and released with mint; it ships no skills (D3).
- Called Ledger. The old Ledger is Workflows again, and nothing is built on it (D2).
- A light touch: places for Claude to record, not a procedure. It surfaces problems for Claude to settle or bring to Lee, and fixes none (D4).
- Everything it writes and prints is for Claude: its output, markdown, log and code. Lee works through Claude and review surfaces (D27).
- It covers discussion and design, and stops before planning (D5). What it hands off is the spec, signed off: one or many, each citing its decisions. Cutting it into a plan and building it are the owner's choice, from asking Claude to build it to a fuller build practice (D45).
- From old Ledger it takes the guard on the record's files, relies_on and affected, reasons on replacements, findings that say how they're known, experiments designed before they run, the closing read, and migrations (D8). It leaves out phases and gates, the trust arithmetic, search by meaning, the state branch, the inbox and roadmap, and boot (D9).
- An affected entry that still holds is settled by a keep entry, naming what it rests on now; affected reads the latest grounds (D78). It comes with format 3, which adds nothing else (D79).
- No plugins until a project needs one; a project script reads Ledger's JSON output instead (D15).
- The README leads with the structure Ledger gives Claude: its headline is "A light, opinionated structure for everything you and Claude decide.", and "Why Ledger?" opens on how Claude writes things down without it, with the benefits in Lee's order (D37). Its only art is the logo, a grid of squares filling from the diagonal, since nothing Ledger prints is for a person to look at (D35).

## The record

- Entries already in the record keep whoever made them, though since taken out of people; only a new entry must name someone the settings know now (D90).
- In `.ledger/` at each project's root, always under that name (D6).
- Four kinds of entry: decisions, questions, findings and experiments (D7).
- One log for every entry, in the order made, `.ledger/record.jsonl` (D10, D26).
- Ids numbered by kind with fixed prefixes: D decisions, Q questions, F findings, E experiments, R research reports. No question letters: a question's subject is its area, and who answers it is its `for` (D11).
- Ids stay linear: a sub-question names its parent in `part_of` (D21).
- A project can't add its own kind yet, but kinds are a table inside Ledger, which takes their fields when one comes (D64).
- Design branches rebase onto main; `ledger renumber` gives a branch's own entries the next free ids in the log after a rebase, and prints the lines of pages and session files to fix by hand (D63).
- No one-way doors: who made a decision is its `by` (D16).
- An entry recorded too soon, or saying what wasn't said, is withdrawn: it leaves force with nothing in its place, and a question it answered opens again. The log stays append-only, and only the owner withdraws the owner's decisions (D98).
- `product.md` stays one line a point. An area that outgrows it gets a page of its own; the detail of what's built goes into specs; product-level documents, such as an architecture, are pages too (D48).
- Each page has one job: `product.md` is the whole product as decided, an index; `now.md` holds one line per thread in flight, deleted when done; the glossary keeps one meaning a word (D55). By time: `now.md` is every thread under way, its first line the project's phase; an optional `roadmap.md` holds Next and Later, each line citing its decision or question; no page lists what's done (D74).
- Decisions belong to the product and name no piece of work. A piece of work lives in Ledger only as its spec, which cites the decisions it draws on, written when the owner agrees to build or started earlier as a draft (D54).
- The settings live in `.ledger.toml` at the repository's root: the owner, the people beyond the owner, pages to check beyond the usual, and paths that never change (D17, D25).
- A project can encrypt its record in place, each line on its own, through Ledger's own git filter; plain on disk wherever a key opens it, with no lock or unlock; names, messages and the shape of each file stay readable (D100).
- Each project has its own key, with a locked copy for each person who can read it; each person's private keys sit in a keys folder, and one can open every project (D101). Removing someone or changing a key works forward (D102); only keys from the default branch, or made on the machine, seal new lines (D108).
- One command turns encryption on and off, refusing to turn it off where the record is still encrypted on disk (D103). Without the key, the record is locked and no plain line can be committed to it (D104).
- Open: a history rewrite after a leaked key (Q10); how several people work on one project (Q12).

## Specs

- A spec is written only when the build needs a document tying several decisions together; a bug or a small tweak is built from its decisions. Claude says which, and the owner can overrule (D67).
- One spec per piece of work, in `.ledger/specs/`, checked as a page while it's live; once built it moves to `.ledger/specs/built/`, frozen and out of the citation check (D46).
- A spec is signed off by a decision naming it and the commit it was agreed at: the owner's whenever the owner says to go ahead, read or not, saying which; Claude's call only when Claude goes ahead with no word. The review happens in a review surface, never in Ledger (D56).
- `ledger show` and `ledger area` name the specs citing each entry; a decision built but uncited gets a note naming where (D57).

## Checks

- A check blocks a commit only for the record's own integrity, for the pages citing only what's in force or open, and for a repeated session heading, a session file changed before its end, or a changed frozen file (D106). Everything else it reports, a missing heading, report or evidence file among it (D62), evidence only while its entry is in force (D71), such as a page grown past a set size (D26).
- Where git ignores a file of the record that it doesn't track, or the `.ledger/` folder, `check` reports it, for the files Ledger reads only (D89), with the rule and where it's set, `init` stops on it, and `migrate` says so (D87).
- A `core.hooksPath` naming git's own hooks folder counts as unset: init writes Ledger's hooks there (D88).
- Whether Ledger registers its git hooks through git's config-based hooks, instead of files in `.git/hooks`, is open (Q15).
- Where git runs the project's own hooks, Ledger can't confirm they check the record, and says so in the summary and in `ledger check` run by hand, never judging the hooks by their text; a git hook's own run leaves the line out, since it proves that hook calls Ledger (D111).
- Where `core.hooksPath` names a folder that isn't there, `check`, the summary and init say plainly that git runs no hooks at all, so nothing checks the record, and to put the folder back or unset it and run `ledger init` (D113).
- Each git hook passes with a warning where Ledger is no longer installed; Ledger has no uninstall command (D91).
- Hooks an older Ledger wrote, in git's own hooks folder, are rewritten in the current form by the next commit or push; where they can't be, the commit goes on and the report stays (D92).
- Each page has its own size limit, 300 lines for `product.md` and an area's page, 40 for `now.md`, none for a spec, overridable per page in `.ledger.toml`. Passing one never blocks and is for Claude alone: the summary tells Claude, who splits, moves or deletes, or raises the limit as its word that the page is right (D59).

## Commands

- `setup`, `init`, `migrate`; `add`, the only writer, under a lock; `overview`, `area`, `show`, `list`, `affected`, `search`, `refs`; `check`, `renumber`; `agent`, `agent close`, `hook` (D26).
- `ledger refs` takes a file or piped text and says where each id in it stands, never blocking (D13).
- `show` and `search` find an entry by the old id an import kept, such as B22; a current id always wins (D85).
- `ledger setup` prints the guide Claude follows to set a project up for the owner, and nothing else, looking at no repository; `ledger init` does the setting up; `ledger agent` prints the practice once it's set up, and where it isn't, points to `ledger setup` (D65).
- A product already under way starts from where it is: nothing is backdated, and its past comes in by area, when work first touches it, from that area's docs and code (D83).
- Ledger's section goes in the CLAUDE.md the project already uses, `.claude/CLAUDE.md` when it's the only one (D84).
- `ledger init` in a repository already set up also adds whatever of Ledger's Claude Code setup is missing, its hooks in `.claude/settings.json` and its section in CLAUDE.md, keeping everything else; `check`, the git hooks and the summary report either missing, without blocking, naming `ledger init` (D109).
- Output is compact plain text, with `--json` on every read command (D28).

## How Claude learns it

- The README gives one line to paste into Claude Code: install Ledger, then run `ledger setup` and follow it. The guide has Claude confirm the owner, run `ledger init`, put any fault right with the owner, run `ledger check`, commit, say it's done, then run `ledger agent` and carry on with the conversation; the owner needn't learn any of it (D65).
- A session-start hook runs `ledger agent` at startup and after each compaction; CLAUDE.md keeps a few lines (D65).
- The summary says what to read first, whether today's session file is started, what's in force and running, what waits on the owner, the first ten open questions for the owner, at most ten of Claude's unagreed calls and of affected entries with the command listing the rest (D86), the live specs and the pages past their limit. It's as long as it needs to be, with what's used at one moment behind a sub-verb it names (D66).
- When the summary or any command names `ledger migrate`, the project's own Claude migrates the record at once, follows the steps it prints, commits and runs the command again, without asking the owner: a writer refuses an older record and a reader goes on with a notice, so a session heals at its next command (D73, D81). Migrating ends with what the new format brings and has Claude reread the practice; Ledger never migrates by itself (D82).
- When the summary or a check names `ledger init` for a missing Claude Code setup, Claude runs it and commits, without asking the owner (D109).
- The record is kept on the default branch, even while the work it shapes is built on a branch of its own; what says the work is built waits until the work reaches the default branch (D110).
- Each change to the record is committed as soon as it's made, by path, never staging everything, and pushed, since another session may share the checkout (D112).
- The practice reads "pow" as a piece of work, and the glossaries define it (D80).
- The practice says to record when the owner agrees something, not while it's being thought through, with leanings and open doubts in the session file (D96). A decision of the owner's says only what the owner said or agreed to (D97).
- The practice says a change that contradicts a decision in force records a new decision the same day, however small the change (D49), and that before each new spec in an area a fresh agent reads the area's decisions against the code (D50).
- Pages follow decisions as they settle, not the build. Scrapping a piece of work is one decision replacing its decisions; the check then names each page line to take out (D58). A live spec goes with its sign-off, the scrapping naming the last commit that held it; a built spec stays (D70, D72).
- `ledger agent` tells a session that finds Ledger lacking to open an issue or a pull request on Ledger's repository, without asking Lee; what comes in decides plugins and the core (D23).

## Moving projects across

- A project moves by a throwaway script, never part of the tool (D18).
- Ledger knows nothing of Workflows. `ledger init` stops on a `.ledger/` already there: "already set up" if `.ledger.toml` is at the root, mending only Ledger's own hooks and setup (D109), otherwise exit 1 with a clash. It keeps no per-machine state, adds its own hooks beside any others, and installs as `leeovery/tools/ledger`, since Homebrew's core has an accounting tool called `ledger` (D31).
- `session-label` recognises Workflows by its own worktree, so it labels sessions in projects on Ledger (F14).

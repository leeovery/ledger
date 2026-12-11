# Ledger

Ledger as it stands, by area. Each point names the decisions behind it, and an open point names its question; the detail and the reasons stay in the record.

## What Ledger is

- A tool that keeps a project's design record: the decisions, questions, findings and experiments a product is shaped by, a session file for each day of talk, and the current picture of the product and the plan (D7).
- One installed tool, not a base each project copies in; each project keeps its own record, its few settings and its own CLAUDE.md (D1).
- A Go command-line tool, installed through Homebrew and released with mint; it ships no skills (D3).
- Called Ledger. The old Ledger goes back to being Agentic Workflows, untouched (D2).
- A light touch: places for Claude to record, not a procedure. It surfaces problems for Claude to settle or bring to Lee, and fixes none (D4).
- It covers discussion and design, and stops before planning. Planning from the record is Claude's, with whatever the project uses; building is the project's (D5).
- From old Ledger it takes the guard on the record's files, relies_on and affected, reasons on replacements, findings that say how they're known, experiments designed before they run, the closing read, and migrations (D8). It leaves out phases and gates, the trust arithmetic, search by meaning, the state branch, the inbox and roadmap, and boot (D9).
- No plugins until a project needs one; a project script reads Ledger's JSON output instead (D15).

## The record

- In `.ledger/` at each project's root, always under that name (D6).
- Four kinds of entry: decisions, questions, findings and experiments (D7).
- One log for every entry, in the order made (D10).
- Ids numbered by kind with fixed prefixes: D decisions, Q questions, F findings, E experiments, R research reports. No question letters: a question's subject is its area, and who answers it is its `for` (D11).
- Ids stay linear: a sub-question names its parent in `part_of` (D21).
- A project can't add its own kind yet, but kinds are a table inside Ledger, so one can come later as a setting (D22).
- How numbered ids work when two branches add entries is open (B3).
- No one-way doors: who made a decision is its `by` (D16).
- A project's settings: its people, pages to check beyond the usual, and paths that never change (D17).

## Checks

- A check blocks a commit only for the record's own integrity, and for `product.md`, `plan.md` and the glossary citing only what's in force or open. Everything else it reports (D12).

## Commands

- `ledger refs` takes a file or piped text and says where each id in it stands, never blocking (D13).
- `ledger init` sets a project up; `ledger agent` prints the practice (D14).

## How Claude learns it

- A session-start hook runs `ledger agent` at startup and after each compaction, with where things stand; CLAUDE.md keeps a few lines; there's no `setup` (D14).
- `ledger agent` tells a session that finds Ledger lacking to open an issue or a pull request on Ledger's repository, without asking Lee; what comes in decides plugins and the core (D23).
- How `session-label` tells old Ledger's `.ledger/` from the new one's is open (C1).

## Moving projects across

- By local scripts that are thrown away once used, never part of the tool (D18).
- Tempus first, then Ferry and Fumi, then f8x and Nod, then the projects on old Ledger (D20).

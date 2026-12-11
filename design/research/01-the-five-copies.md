# The five copies of the design record

A survey of the projects that keep a copy of the design record, written on 11 Dec 2026 from their code, their records and their CLAUDE.md files. It is the ground the first decisions stand on.

## Where the copies came from

```
f8x (26 Nov) ─┬─ Nod (28 Nov): a copy of f8x's first day, unchanged since
              └─ f8x went on alone: who answers, whose decision,
                 Dalia's one-way doors, stricter checks (to 3 Dec)
                   └─ Ferry (3 Dec): rewritten, adds experiments
                        ├─ Tempus (4 Dec): Ferry as it stood that day
                        └─ Fumi (9 Dec): Ferry plus findings, relies_on,
                                         frozen history, the import from old Ledger
```

| Project | Script lines | Tests | Entries | Session files | Kinds beyond decisions and questions |
|---|---|---|---|---|---|
| f8x | 723 | 50 | 478 | 11 | one-way doors, outside parties |
| Ferry | 784 | 70 | 541 | 14 | experiments |
| Tempus | 744 | 67 | 54 | 1 | experiments, an older version |
| Nod | 390 | 18 | 79 | 6 | none |
| Fumi | 1,053 | 95 | 2,503 | 3 | experiments, findings, history |

All five passed their own check and their tests on 11 Dec.

## What they share

- **The folder:** `product.md`, the current picture, rewritten in place and citing ids; `plan.md`, with "where we are" rewritten in place; `glossary.md`; `sessions/<date>.md`, a day's log, only added to; `record/*.jsonl`, only added to; `research/NN-*.md`, cited as R ids; `bin/record` and its tests; `.githooks`.
- **The rules:** entries are only added. A change of mind is a new decision that replaces or updates the old one. A question closes with an answer naming a decision, or with a reason it was dropped. An area changes by a retag. Every entry's `said` links a heading in a session file.
- **The check refuses:** committed or pushed text changed in a log or a session file; a `said` that names no heading; a page citing an id that's replaced or answered; id ranges; a missing "(Claude's call)" marker; fields a kind doesn't take.
- **CLAUDE.md:** the same six sections everywhere, from "Where things are" to "The structure changes with us".

## The drift

**On purpose, as each project made it its own:**

- f8x: Dalia signs off one-way doors; some questions go to counsel, the accountant or Stripe.
- Ferry: experiments as a kind of their own, since Ferry runs on measurements; the top notes of its history files are checked.
- Fumi: findings; a frozen `history/` folder; entries that keep where they came from in old Ledger; `affected`.
- Tempus: everything in the design kept generic.

**By accident, in the engine:**

- Nod is f8x as it was on 26 Nov. Its hook checks the working tree, not what's staged; it has no pre-merge or pre-push hook, no field checks, no rules for whose decision it is, and no Claude's-call marker.
- Tempus is Ferry as it stood on 4 Dec. Ferry later added notes on experiments and evidence outside `design/`; Tempus never got them.
- f8x never got Ferry's rewrite: the check for a conflicted index, CLAUDE.md as a checked page, argument checks, `builds_on`.
- Ferry and Tempus lost f8x's parsing of fenced code. Theirs flips on any line starting with three backticks or tildes, so a nested fence miscounts headings. Fumi put the proper version back.

**One idea, three names.** A decision that leans on others without changing them: prose only in f8x; `builds_on` in Ferry, Claude's calls and decisions only, beside a separate `experiments` field; `relies_on` in Fumi, any entry by anyone, with `affected` listing what rests on something replaced.

**Question letters mean different things.** f8x (L A P I F B) and Nod (P S I T F B) use them for subjects. Ferry, Tempus and Fumi use B for judgement, Lee's, and C for checks, Claude's, which repeats what `for` says. F is a fact to check in f8x and Nod, and a finding in Fumi. Ferry chose C over F because F7 is a key it talks about.

**Smaller:**

- `check --rev` in f8x, `check --commit` everywhere else.
- `origin/main` is hard-coded in every copy: on another default branch, half the append-only check is skipped without a word.
- Fumi committed its `__pycache__` file, since the copies bring no `.gitignore`.
- Every CLAUDE.md restates the format and the check in prose, 40 to 60 lines each, which drifts apart from the code. Ferry's CLAUDE.md runs to 228 lines.

**How the logs are split.** Each project keeps a file per subject, and each file is already a mixed log: questions with their notes, answers and assigns; decisions with their agreements. Ferry and Fumi replay the files in a fixed order, experiments first and questions last, so an answer can name a decision recorded after it in time. Fumi refuses a retag naming two kinds at once, and every retag carries the file it belongs to.

## Signals beyond the code

- **Calls not yet agreed:** Ferry has 85 of Claude's calls Lee hasn't agreed, and Fumi 990, most of them imported from old Ledger. Fumi agrees a section of `product.md` at a time, in one `agree` entry naming every call it cites.
- **Doors:** across f8x's 478 entries, one decision and one question carry a door, and nothing has waited on Dalia's sign-off.
- **Size:** Switchboard's `docs/design.md`, written with no record, runs to 13,871 lines with replaced decisions nobody tracked. Fumi's `product.md` already runs to 2,585.

## Old Ledger, still in use

agntc, mint, portal, tick and nod-ledger install old Ledger with agntc from `leeovery/ledger`, pinned to `^0.9`. Folio runs it too, with 540 entries. Portal's log holds 5,095 entries in one file. Old Ledger keeps its state on an orphan branch, `ledger-state`, checked out as a gitignored worktree at `.ledger/`.

## Verdict

The idea held up: five projects and about 3,650 entries, every check passing, and the copies arrived at the same core without coordinating. Drift in what each project added is the system working. Drift in the engine is the problem: every improvement lands in one copy, and the projects copied earlier never see it.

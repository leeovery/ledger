# The record: every decision kept, with who and why

Ledger keeps your design in `.ledger/`, a folder in your repository. As you talk with Claude Code, Claude adds each decision, open question and finding as an entry. Every entry says who made it and when, and a decision says why. A change of mind is a new entry, so nothing is lost. You'd want Ledger once a design runs across more sessions than you can hold in your head.

## Try it

You run `ledger init` once. Claude runs the rest as things settle, and you can run them yourself to see the shape. Sam is the owner: you, in your own project. Use today's date in place of 2026-12-12.

```sh
# Set up the record, owned by Sam
ledger init --owner Sam

# Start today's session file, with a section
printf '## Billing\n' \
  > .ledger/sessions/2026-12-12.md

# Record a decision Sam made today.
# Ledger prints its id: D1.
ledger add <<'EOF'
{"type": "decision", "by": "Sam",
 "said": "sessions/2026-12-12.md#billing",
 "area": "billing",
 "title": "Bill monthly",
 "text": "Each customer pays on the 1st.",
 "why": "One bill a month keeps support simple."}
EOF

# Sam changes their mind. Ledger prints D2.
ledger add <<'EOF'
{"type": "decision", "by": "Sam",
 "said": "sessions/2026-12-12.md#billing",
 "area": "billing",
 "title": "Bill yearly",
 "text": "Each customer pays once a year.",
 "why": "Customers asked for one bill a year.",
 "replaces": ["D1"], "reason": "changed-mind"}
EOF

# See D1 and what became of it
ledger show D1
```

`ledger show D1` prints the decision, then its history:

```text
D1 decision, 2026-12-12, by Sam, in billing
said: sessions/2026-12-12.md#billing
title: Bill monthly
text: Each customer pays on the 1st.
why: One bill a month keeps support simple.

replaced by D2, 2026-12-12, by Sam: changed-mind
in force now: D2
```

## What happens

- Each entry becomes one line at the end of `.ledger/record.jsonl`, the log. Only `ledger add` adds to the log.
- `ledger add` gives each entry its id and today's date. Ids count up within each kind.
- D1 stays in the log, out of force. Anyone reading it later sees what replaced it, when, and why.
- An entry names in `said` the section of a session file where it settled. Ledger refuses an entry whose section doesn't exist yet.
- In the same sitting, Claude updates `product.md` to cite the new ids. Before a commit, Ledger refuses a page that still cites D1.

## Four kinds of entry

| Id | Kind | What it holds |
|---|---|---|
| D1 | Decision | A choice, with who made it and why |
| Q1 | Question | Something not yet settled, and who answers it |
| F1 | Finding | A fact the design rests on, and how it's known |
| E1 | Experiment | A test planned before it runs, with a prediction |

Other entries change these four. For example, an answer closes a question, and an agree entry agrees a Claude's call.

## Good to know

- Claude can't edit the log through its edit tools, such as Edit and Write. The guard, one of the two Claude Code hooks in `.claude/settings.json`, refuses them.
- Once committed, the log and the session files are only added to. See [Checks: a broken record never reaches a commit](checks.md).
- A decision Claude makes stays a Claude's call until the owner agrees it. See [Claude's calls: see what Claude decided without you](claudes-calls.md).
- On a branch, new ids can clash with ones added on the default branch. See [Branches: design apart, land with no clashing ids](branches.md).

## Reference

The files `ledger init` makes for the record:

| Path | Holds |
|---|---|
| `.ledger.toml` | The settings, such as the owner and the format |
| `.ledger/record.jsonl` | The log: every entry, one a line |
| `.ledger/sessions/` | One file a day of talk, such as `2026-12-12.md` |
| `.ledger/product.md` | The product as it stands, citing ids |
| `.ledger/now.md` | The phase, then one line a thread in flight |
| `.ledger/glossary.md` | Your project's words, one meaning each |
| `.ledger/research/` | Research reports, numbered from `01-` |

Two folders and a page appear once they're needed:

- `.ledger/product/` holds a page for an area that outgrows `product.md`.
- `.ledger/specs/` holds a spec for each piece of work, as [Specs: build from a document you signed off](specs.md) says.
- `.ledger/roadmap.md` holds what you might build. Next lists decided pieces of work in the order they're to be built, and Later lists what's possible.

To look something up:

- [Entries: every field `ledger add` takes](entries.md)
- [`ledger add`: append one entry to the log](commands/add.md)
- [`ledger show`: one entry and what became of it](commands/show.md)
- [`ledger init`: set a repository up for Ledger](commands/init.md)
- [Settings: what `.ledger.toml` holds](settings.md)
- [Glossary](glossary.md)

## Related

- [Recording: what settles today is written down today](recording.md)
- [Session start: Claude begins where you left off](session-start.md)
- [Checks: a broken record never reaches a commit](checks.md)

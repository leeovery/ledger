# Tidying: every doc in its place, in one pass

A project that kept docs before Ledger often has them spread across plans, notes and old designs. Ask Claude for a tidy, and Claude checks each doc against the code, proposes a home for every file, and records what the docs settled. Nothing moves until you agree. You'd want one as a project comes onto Ledger, or later.

## Try it

You say to Claude, in your project:

```text
Tidy up the project's docs.
```

Claude runs `ledger agent tidy` and follows the topic it prints. First Claude lists every file that holds what the project knows, files git doesn't track among them. A fresh agent then reads each doc against the code. Then Claude puts a proposal to you, such as this:

```text
notes/refunds.md: how refunds work today.
  Move to docs/refunds.md, registered in pages.
notes/survey.md: payment providers weighed.
  Move to research report R1.
plans/: replaced by the current design.
  Move to .ledger/history/plans/, frozen.
downloads/: scans you can fetch again. Delete?
Record: the open point in docs/refunds.md on
partial months, as a question for you.
```

A doc registered in `pages`, a setting in `.ledger.toml`, is checked like a page. Each doc in `pages` cites the decisions it rests on, so replacing one names the lines to change.

You reply:

```text
Go ahead, but keep the scans.
```

Claude moves every file in one pass and records what the docs settled. Sam is you, at the keyboard. Here D48gpz, a decision Sam recorded before the tidy, cited three of the files that moved. `ledger show` now gives each at its new home:

```sh
# See where the evidence of a decision went
ledger show D48gpz
```

```text
D48gpz decision, 2026-12-18, by Sam, in billing
said: .ledger/sessions/2026/12/18-p545sb.md#refunds
title: Refunds pro-rate by the day
text: A refund pays back the unused days.
why: Customers asked for fair refunds.
evidence: docs/refunds.md (moved from notes/refunds.md); R1 (moved from notes/survey.md); .ledger/history/plans/v1.md (moved from plans/v1.md)

in force
```

## What happens

- Each doc is checked against the code, and a stale section is corrected or becomes a question, never filed as current.
- Nothing moves until you agree the proposal, and Claude asks again before deleting anything.
- Every file moves in one pass, and each entry citing a moved file follows it to the new home.
- Choices someone settled become their decisions, and the rest become Claude's calls, waiting on your agreement.
- Open points become questions, and someone the docs name becomes a contact only if an entry records their word or a question asks them.
- `product.md`, `now.md` and the roadmap fill in, and today's session file says what went where, and why.

## Good to know

- Claude moves a file, never copies it, unless git doesn't track it and it needs a copy. Claude deletes only raw material that can be made again, such as downloads and logs, and exact copies of files git holds.
- A doc that a newer one replaced goes to a history folder, such as `.ledger/history/`, listed in `frozen`. Nobody takes it for current, and the check refuses a change to it, or its deletion. [Settings: what `.ledger.toml` holds](settings.md) says how to change a frozen file on purpose.
- A tidy is never part of setting up. Without one, your docs come into the record area by area, as work first reaches each one.
- A fresh agent reads every doc, section by section, against the code. On a project with many docs, expect the tidy to fill a long session.

## Reference

| What | Where it's covered |
|---|---|
| `ledger agent tidy` | [`ledger agent`: what Claude reads at each session start](commands/agent.md) |
| The moved entry | [Entries: every field `ledger add` takes](entries.md) |
| `pages` and `frozen` | [Settings: what `.ledger.toml` holds](settings.md) |
| Research reports | [`ledger list`: entries filtered by what you need](commands/list.md) |

## Related

- [`ledger setup`: Claude sets your project up for Ledger](commands/setup.md)
- [Recording: what settles today is written down today](recording.md)
- [Specs: build from a document you signed off](specs.md)

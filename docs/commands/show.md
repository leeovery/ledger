# `ledger show`: one entry and what became of it

`ledger show` prints a decision, question, finding or experiment, then its history. Claude reads an entry this way before relying on it. Given a research report, such as R1, it shows what draws on the report.

## Example

```sh
# Show a question, with its note
ledger show Q3arcf
```

```text
Q3arcf question, 2026-12-16, by Claude, in billing
with: Sam
said: .ledger/sessions/2026/12/16-p545sb.md#refunds
text: Do refunds pro-rate?
parts: Q8a6mx

for Sam
note, 2026-12-16, by Claude: Leaning yes, by the day.
open
cited by specs: .ledger/specs/billing.md
```

It prints the entry as recorded, then a blank line, then what has happened to it since. Here Q8a6mx names Q3arcf in `part_of`, so `parts` lists Q8a6mx, and the spec `.ledger/specs/billing.md` cites Q3arcf.

People and contacts show by their current names. `with` names the person whose session Claude made it in. `said` gives the session file from the root of the repository, with the heading after `#`.

## Moved files and commits

A moved entry can move a file or a commit that an entry names. `ledger show` then prints where it is now, with the recorded one after `moved from`:

```text
evidence: docs/refunds.md (moved from notes/refunds.md); R1 (moved from notes/survey.md)
```

With `--json`, the entry keeps `evidence` and `commits` as recorded. A `moved` field maps each recorded value a move changed to where it is now, such as `{"../notes/refunds.md":"../docs/refunds.md"}`. With no move, `moved` is empty. [Entries: every field `ledger add` takes](../entries.md) shows the moved entry.

## Research reports

```sh
# Show a research report, and what draws on it
ledger show R1
```

```text
R1 research report, .ledger/research/01-payment-providers.md
title: Payment providers compared

drawn on by:
  D48gpz 2026-12-18, billing, in force: Refunds pro-rate by the day
```

The title is the first heading of the report. `drawn on by` lists each entry naming the report in `sources`, or whose evidence a move took to it. `cited by specs` lists each spec citing it. With `--json`, it prints `id`, `title`, `path`, `drawn_on_by` and `specs`. Each entry in `drawn_on_by` is given as `ledger show` gives it, without `paths` and `specs`. `ledger list research` lists every report.

## Old ids from an import

If no entry has the id you give, `ledger show` looks for it as an old id. An import keeps the old id as `was` in the `origin` of the entry. Session files and research reports from before a move cite these ids.

```text
B22 is the old id of Q4dum2
Q4dum2 question, 2026-12-16, by Sam, in billing
```

The first line says the id was an old one, then the entry follows as usual. If several entries carry the old id, `ledger show` prints each, a blank line between. An id the record has now always wins over an old id. With `--json`, it prints `old_id` and an `entries` list.

## Usage

```text
ledger show ID [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the entry and its history as JSON |
| `--help` | Prints the help |

## What the history holds

After the blank line comes:

- what replaced or updated it, and what is in force now;
- who agreed it, when made or after, and, for a decision Claude made, whether it still waits on agreement;
- whom a question is for, and whom they ask, or each assign that changed it, the entry above keeping whom it was first for;
- the notes, for a decision or a question, each with any commits it names;
- the answer, for a question;
- each keep, and what it rests on now;
- each move of the status and each note, for an experiment, with any evidence, sources and related ids on lines below;
- the withdrawal of a withdrawn entry, with who withdrew it and why;
- each move to another area;
- what relies on it;
- every spec citing it, live or built, after `cited by specs:`.

A question that other questions name in `part_of` lists them after `parts:`, beside the entry. With `--json`, each entry has a `specs` list, and a question has a `parts` list. Each list is empty when there are none. A withdrawn entry also has a `withdrawal`, which holds the withdraw entry itself. A question has `answering.assigns`, each assign entry naming it.

With `--json`, a decision someone agreed, or one Claude made, has an `agreement`. Its `agreed_when_made` lists who agreed it when made, by id, and `agrees` holds each agree entry after. A decision Claude made also has `with`, whose session made it, and `claudes_call`.

If Claude finds a decision built but cited by no spec, Claude adds a note to the decision. The note gives, in `commits`, the commits where the work landed. Work built from its decisions alone has no spec, and a built spec is frozen, so neither can gain the citation. [Specs: build from a document you signed off](../specs.md) covers specs.

## Exit codes

| Code | When |
|---|---|
| 0 | Shown |
| 1 | No such entry or research report, or a log or `.ledger.toml` it can't read |
| 2 | No id given, or a flag it can't read |

## Related

- [The record: every decision kept, with who and why](../the-record.md)
- [`ledger area`: what stands in one area](area.md)
- [`ledger search`: find an entry by its words](search.md)

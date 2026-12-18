# `ledger list`: entries filtered by what you need

`ledger list` prints entries of one kind, or of every kind, narrowed by the filters you give. Each filter you add narrows the list further. `ledger list research` lists the research reports instead.

## Example

```sh
# The decisions still in force
ledger list decision --open
```

```text
D5qmcp 2026-12-16, billing, in force: Bill yearly
D89cwm (Claude's call) 2026-12-16, billing, in force: Invoices as PDF
```

It prints one line for each entry, or `no entries match`. A withdrawn entry is never listed.

## Usage

```text
ledger list [KIND] [flags]
```

`KIND` is `decision`, `question`, `finding` or `experiment`. Without it, `ledger list` prints every kind. A `KIND` of `research` or `R` lists the research reports instead. A filter given with it is refused, such as `--area filters entries, not research reports`.

| Flag | What it does |
|---|---|
| `--area NAME` | Keeps entries in that area |
| `--open` | Keeps what's in force or open: decisions and findings in force, open questions, and experiments planned or running |
| `--for NAME` | Keeps questions that person, or Claude, answers, by name or id, someone who has left among them |
| `--ask NAME` | Keeps questions whose person asks that contact, by name or id |
| `--status S` | Keeps experiments at that status: `planned`, `running`, `done` or `dropped` |
| `--unagreed` | Keeps Claude's calls in force that no one has agreed |
| `--json` | Prints the entries, or the research reports, as JSON |
| `--help` | Prints the help |

## What a line holds

Each line gives, in order:

- the id, with " (Claude's call)" after a decision Claude made that no one has agreed;
- the date;
- the area;
- where it stands: for example `in force`, `replaced by D5qmcp`, `open` or `answered by D7jdby`, or the status of an experiment;
- for an open question, who answers it, and any contact they ask: for example `for Sam, ask counsel`;
- the title, or the text if it has no title.

## Research reports

```sh
# Every research report, by number
ledger list research
```

```text
R1 .ledger/research/01-payment-providers.md: Payment providers compared
R2 .ledger/research/02-card-fees.md: Card fees
```

Each line gives the id and the path of a report, then the title, which is its first heading. With `--json`, it prints a `reports` list, each with `id`, `title` and `path`. `ledger show R1` shows what draws on one report, as [`ledger show`: one entry and what became of it](show.md) says.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if nothing matched |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | An unknown kind, status, person or contact, a filter given with `research`, or a flag it can't read |

## Related

- [`ledger search`: find an entry by its words](search.md)
- [`ledger area`: what stands in one area](area.md)
- [Glossary](../glossary.md)

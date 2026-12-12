# `ledger show`: one entry and what became of it

`ledger show` prints a decision, question, finding or experiment, then its history. Claude reads an entry this way before relying on it.

## Example

```sh
# Show a question, with its note
ledger show Q1
```

```text
Q1 question, 2026-12-12, by Claude, in billing
said: sessions/2026-12-12.md#billing
text: Do refunds pro-rate?

for Sam
note, 2026-12-12, by Claude: Leaning yes, by the day.
open
```

It prints the entry as recorded, then a blank line, then what has happened to it since.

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
- whether the owner has agreed it, for a decision Claude made;
- the notes and the answer, for a question;
- each move of the status, for an experiment;
- each move to another area;
- what relies on it.

## Exit codes

| Code | When |
|---|---|
| 0 | Shown |
| 1 | No such entry, or a log or `.ledger.toml` it can't read |
| 2 | No id given, or a flag it can't read |

## Related

- [The record: every decision kept, with who and why](../the-record.md)
- [`ledger area`: what stands in one area](area.md)
- [`ledger search`: find an entry by its words](search.md)

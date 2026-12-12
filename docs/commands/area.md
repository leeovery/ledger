# `ledger area`: what stands in one area

`ledger area` lists what's in force and open in one area. Claude reads the area this way before deciding anything in it.

## Example

```sh
# Read the billing area
ledger area billing
```

```text
decisions in force:
D2 2026-12-12: Bill yearly
D3 (Claude's call) 2026-12-12: Invoices as PDF

questions open:
Q1 2026-12-12, for Sam: Do refunds pro-rate?

findings in force:
F2 2026-12-12: The gateway settles in three days.

experiments at any status:
E1 2026-12-12, running: Retry timing
```

It prints up to four lists, leaving out any that would be empty.

## Usage

```text
ledger area NAME [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the area as JSON |
| `--help` | Prints the help |

## The four lists

- decisions in force, each Claude's call marked;
- open questions, each with who answers it;
- findings in force;
- experiments at any status, each with the status now.

An area is a free label on each entry. A retag entry moves entries to another area.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed |
| 1 | No entry in that area, or a log or `.ledger.toml` it can't read |
| 2 | No name given, or a flag it can't read |

## Related

- [`ledger overview`: every area at a glance](overview.md)
- [`ledger show`: one entry and what became of it](show.md)
- [Entries: every field `ledger add` takes](../entries.md)

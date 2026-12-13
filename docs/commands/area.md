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
  cited by specs: specs/billing.md
D3 (Claude's call) 2026-12-12: Invoices as PDF
  cited by specs: specs/billing.md
D4 2026-12-12: Sign off specs/billing.md

questions open:
Q1 2026-12-12, for Sam: Do refunds pro-rate?
  cited by specs: specs/billing.md
  Q2 2026-12-12, for Sam: Is a refund paid back to the card?

findings in force:
F2 2026-12-12: The gateway settles in three days.

experiments at any status:
E1 2026-12-12, running: Retry timing
```

It prints up to four lists, leaving out any that would be empty. Under an entry, `cited by specs:` names every spec citing it, live or built. D4 has no such line, because no spec cites D4: D4 is the sign-off, naming the spec in `evidence`.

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
- open questions, each with who answers it, and each part indented under the question it's part of;
- findings in force;
- experiments at any status, each with the status now.

A part whose parent question is answered, or in another area, is listed at the top level. An area is a free label on each entry. A retag entry moves entries to another area.

## The JSON

With `--json`, the top-level `parts` holds the four lists, each with its kind and its entries. An entry in a list carries these two lists:

| Key | On | Holds |
|---|---|---|
| `specs` | Every entry | The specs citing it, empty if none |
| `parts` | A question | The ids of its parts, empty if none |

So `parts` means the four lists at the top level, and the parts of a question on a question. A part is listed in its own right too, as Q2 is.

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

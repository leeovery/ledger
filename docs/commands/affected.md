# `ledger affected`: what rests on a replaced or withdrawn entry

`ledger affected` lists the entries still in force or open that rely on something since replaced or withdrawn. Run it after a change of mind, to see what may need another look.

## Example

```sh
# F2 replaced F1, and E1 relies on F1
ledger affected
```

```text
E1 2026-12-12, billing, running: Retry timing
  relies on F1, replaced by F2
```

Under each affected entry, an indented line names the replaced entry it relies on, and what replaced it. For an entry since withdrawn, the line says `withdrawn` instead.

## Usage

```text
ledger affected [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints what's affected as JSON |
| `--help` | Prints the help |

## Settling an affected entry

An entry names what it rests on in `relies_on`. Ledger never changes an affected entry. You and Claude settle it in one of two ways:

| If the entry | Add |
|---|---|
| Still holds | A keep entry, naming what it rests on now |
| No longer holds | A new entry that replaces it |

A new entry that relies on the replacement doesn't settle it. The old entry stays affected until it's kept or replaced.

```sh
# E1 still holds, resting on F2 now
ledger add <<'EOF'
{"type": "keep", "by": "Sam",
 "said": "sessions/2026-12-13.md#retries",
 "id": "E1", "relies_on": ["F2"]}
EOF
```

```text
keep E1
```

Ledger now reads E1 as resting on F2, so `ledger affected` and the summary stop naming it. Nothing else about E1 changes, and `ledger show E1` lists the keep. A later keep overrides an earlier one.

Claude keeps its own calls. A keep of your decision, or of one you agreed, is yours to make.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if nothing is affected |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | A flag or argument it can't read |

## Related

- [`ledger overview`: every area at a glance](overview.md)
- [Entries: every field `ledger add` takes](../entries.md)

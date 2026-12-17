# `ledger affected`: what rests on a replaced or withdrawn entry

`ledger affected` lists the entries still in force or open that rely on something since replaced or withdrawn. Run it after a change of mind, to see what may need another look.

## Example

```sh
# E8493a relies on F8pyr6, which
# F6qmwc has since replaced
ledger affected
```

```text
E8493a 2026-12-16, billing, running: Retry timing
  relies on F8pyr6, replaced by F6qmwc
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
# E8493a still holds, resting on F6qmwc now
ledger add <<'EOF'
{"type": "keep", "by": "Sam",
 "said": "retries",
 "id": "E8493a", "relies_on": ["F6qmwc"]}
EOF
```

```text
keep E8493a
```

Ledger now reads E8493a as resting on F6qmwc, so `ledger affected` and the summary stop naming it. Nothing else about E8493a changes, and `ledger show E8493a` lists the keep. A later keep overrides an earlier one.

Claude keeps its own calls. A keep of a person's decision, or of a call a person agreed, is for a person to make, never Claude.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if nothing is affected |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | A flag or argument it can't read |

## Related

- [`ledger overview`: every area at a glance](overview.md)
- [Entries: every field `ledger add` takes](../entries.md)

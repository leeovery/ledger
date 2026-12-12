# `ledger affected`: what rests on a replaced entry

`ledger affected` lists the entries still in force or open that rely on something since replaced. Run it after a change of mind, to see what may need another look.

## Example

```sh
# F2 replaced F1, and E1 relies on F1
ledger affected
```

```text
E1 2026-12-12, billing, running: Retry timing
  relies on F1, replaced by F2
```

Under each affected entry, an indented line names the replaced entry it relies on, and what replaced it.

## Usage

```text
ledger affected [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints what's affected as JSON |
| `--help` | Prints the help |

## Settling an affected entry

An entry names what it rests on in `relies_on`. Ledger never changes an affected entry. You and Claude settle it in one of three ways:

- keep it as it is;
- replace it;
- add an entry that relies on the new one.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if nothing is affected |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | A flag or argument it can't read |

## Related

- [`ledger overview`: every area at a glance](overview.md)
- [Entries: every field `ledger add` takes](../entries.md)

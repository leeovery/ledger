# `ledger overview`: every area at a glance

`ledger overview` prints one line for each area, then what waits on the person at the keyboard. Run it to see how much of the design is settled and what needs your word.

## Example

```sh
# Count what's in force, open and running
ledger overview
```

```text
billing: 2 decisions in force, 1 question open, 1 finding in force, 1 experiment running

waiting on Sam:
open questions for Sam: Q3arcf
Claude's calls from their sessions, not agreed: D89cwm
affected: E8493a
```

Each area line counts what's in force, open and running there, and the lists after it wait on Sam, at the keyboard. If this machine's person hasn't joined, the lists wait on no one, and the overview names `ledger join`.

## Usage

```text
ledger overview [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the overview as JSON. `waiting.person` is the id of whom the lists wait on, `owner` before format 7 |
| `--help` | Prints the help |

## What waits on the person at the keyboard

The overview names three lists:

- open questions for the person at the keyboard;
- calls Claude made in their sessions that no one has agreed;
- entries affected, because they rely on something since replaced or withdrawn.

If more than ten decisions wait on agreement, the line gives the count, the first ten ids, and `ledger list --unagreed`, which lists them all. The affected line does the same, naming `ledger affected`.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | A flag or argument it can't read |

## Related

- [`ledger area`: what stands in one area](area.md)
- [`ledger affected`: what rests on a replaced or withdrawn entry](affected.md)
- [Claude's calls: see what Claude decided without you](../claudes-calls.md)

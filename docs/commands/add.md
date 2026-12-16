# `ledger add`: append one entry to the log

`ledger add` is the only way an entry gets into the log. Claude runs it each time something settles, and you can run it yourself.

## Example

```sh
# Claude asks a question for Sam.
# Ledger prints its id.
ledger add <<'EOF'
{"type": "question", "by": "Claude",
 "said": "sessions/2026-12-16.md#billing",
 "area": "billing",
 "text": "Do refunds pro-rate?"}
EOF
```

```text
Q3arcf
```

It prints the new id. For an entry that changes another, it prints the type and the ids named instead, such as `note Q3arcf`.

## Usage

```text
ledger add [--json] < entry.json
```

| Flag | What it does |
|---|---|
| `--json` | Prints the entry as the log holds it, as JSON |
| `--help` | Prints the help |

## What it does

`ledger add` reads one JSON object on standard input. It then:

1. gives the entry the date, and gives a decision, question, finding or experiment a random id the log doesn't hold;
2. checks the entry against every rule, with the whole log before it;
3. checks that the section its `said` names exists;
4. appends the entry as one line at the end of `.ledger/record.jsonl`.

If the entry breaks a rule, `ledger add` refuses it and writes nothing. The message says why:

```text
ledger: new entry: id is given, but add gives it
```

It also refuses an entry the log already holds word for word. Union can leave a line twice, so Ledger reads two identical lines as one entry. A note made twice on one day is such an entry:

```text
ledger: new entry: line 17 of the log is this line already, and a line written twice is read as one entry
fix: tell this entry apart by different wording in its text
```

The fix names the wording the entry holds, its `text` or its `why`. An entry with neither, such as an assign or an agree, goes under a new heading of the session file instead.

[Entries: every field `ledger add` takes](../entries.md) lists every field each type takes.

## Exit codes

| Code | When |
|---|---|
| 0 | Appended |
| 1 | Refused: a bad entry, or a log or `.ledger.toml` it can't read |
| 2 | Nothing on standard input, or a flag it can't read |

## Related

- [Recording: what settles today is written down today](../recording.md)
- [Entries: every field `ledger add` takes](../entries.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

# The guard refuses an edit of the log

If Claude tries to edit `.ledger/record.jsonl` with Edit, Write or another edit tool, Claude Code blocks the edit and shows Claude this:

```text
ledger: the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit .ledger/record.jsonl
```

If the message goes on to say `newer than this Ledger`, the record is at a newer format. Upgrade Ledger first, as [The record is at a newer format](newer-format.md) says:

```text
ledger: the record is written only by ledger add, never by editing .ledger/record.jsonl, and it is format 6, newer than this Ledger, which can't add to it: upgrade Ledger, then use ledger add
```

## Cause: only ledger add writes the log

`ledger init` adds two Claude Code hooks to `.claude/settings.json`. One of them, `ledger hook guard`, runs before each edit tool and refuses any edit of the log. `ledger add` checks each entry against the whole record before it appends one line. An edit by hand would skip those checks.

## Fix: record a change as a new entry

What you meant to do decides the entry:

| You meant to | Add |
|---|---|
| Record something new | The entry, through `ledger add` |
| Change a decision or finding | A new one that names it in `replaces`, with a reason |
| Add to a question | A note |
| Move entries to another area | A retag |
| Say an affected entry still holds | A keep |
| Take back an entry recorded too soon | A withdraw |

A mistake stays in the log, and the entry that replaces it says it `was-wrong`. Anyone reading later sees both.

## When the guard lets an edit through

The guard steps aside while the log is being mended:

- a rebase, merge, cherry-pick or revert is under way;
- the log is unmerged in the index;
- the log doesn't load, for a reason other than two entries with one id.

Two entries with one id are mended by `ledger renumber`, not by hand. See [Two entries with one id after a rebase](duplicate-ids.md).

## Related

- [Recording: what settles today is written down today](../recording.md)
- [Entries: every field `ledger add` takes](../entries.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

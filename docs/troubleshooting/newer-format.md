# The record is at a newer format

Every command that reads or writes the record refuses, `ledger check` and `ledger agent close` included:

```console
$ ledger overview
ledger: .ledger.toml: the record is format 11, newer than this Ledger, which knows format 10 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it
fix: upgrade Ledger
```

Every commit and push stops too, whatever it holds:

```console
$ git commit -m "Notes"
ledger: the index: .ledger.toml: the record is format 11, newer than this Ledger, which knows format 10 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it
fix: upgrade Ledger
```

`ledger agent` and the session-start hook still run, and exit 0. Both print the same words in place of where the record stands. Then `ledger agent` prints the whole practice, and the hook prints only its opening and a line sending Claude to `ledger agent`. The guard still refuses an edit of the log.

## Cause: someone migrated with a newer Ledger

Someone upgraded Ledger, ran `ledger migrate`, and committed the result. The `format` in `.ledger.toml` is now higher than your Ledger knows. Your Ledger can't tell whether it would read the newer layout right, so it reads nothing.

## Fix: upgrade Ledger

```sh
# If Homebrew installed Ledger
brew upgrade ledger

# Then check the record
ledger check
```

Everyone working on the record needs the newer Ledger once it's migrated. If the upgrade changed the guidance, Ledger tells a Claude Code conversation still open to read it again. [`ledger agent`: what Claude reads at each session start](../commands/agent.md) shows how.

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [The record is at an older format](older-format.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

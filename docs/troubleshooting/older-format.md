# The record is at an older format

Every command that writes, such as `ledger add`, refuses with this message:

```text
ledger: .ledger.toml: the record is format 1, older than this Ledger, which writes format 2, so it can be read but not written until it's migrated
fix: ledger migrate
```

The format numbers here show the shape only, because no format 2 exists yet. The summary at each session start says the same, after where the record stands.

## Cause: you upgraded Ledger

The Ledger you now run writes a later format than the record is in. It reads the record as it stands, so every command that reads still works. It won't write until the record is in its own format.

## Fix: run ledger migrate

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it changed
git add -A && git commit -m "Migrate the record"
```

Once you commit, everyone working on the record needs the newer Ledger too. Until they upgrade, their Ledger refuses the record, as [The record is at a newer format](newer-format.md) says.

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [The record is at a newer format](newer-format.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

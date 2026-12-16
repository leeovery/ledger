# The record is at an older format

Every command that writes, such as `ledger add`, refuses:

```console
$ ledger add < entry.json
ledger: .ledger.toml: the record is format 5, older than this Ledger, which writes format 6, so it can be read but not written until it's migrated
fix: run ledger migrate now, do the steps it prints, and commit, then run this command again
```

Every command that reads, such as `ledger show`, goes on. It prints what you asked for, with one line on stderr first:

```console
$ ledger show D1
ledger: the record is format 5, older than this Ledger, which writes format 6: run ledger migrate now, do the steps it prints, and commit, then run this command again
```

The git hooks print the line too, once a run, without "then run this command again", because the commit or push goes on. They pass or refuse it as before. The summary at each session start says the same, after where the record stands.

## Cause: you upgraded Ledger

The Ledger you now run writes a later format than the record is in. Homebrew upgrades Ledger for every project at once, so any project can be a format behind. The reader's notice goes on stderr only, so `--json` output and exit codes stay as they were. No command writes until the record is in this Ledger's format.

## Fix: run ledger migrate

Claude migrates at the first command that names `ledger migrate`, whichever command it is, without asking you. Claude then:

1. runs `ledger migrate` at once, before anything else;
2. follows the next steps the migration prints;
3. commits;
4. runs `ledger agent` again, and rereads the practice;
5. runs the command that named it again.

You can also run it yourself:

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it changed
git add -A && git commit -m "Migrate the record"
```

From format 5, the migration writes the union lines into `.ledger/.gitattributes`, and rewrites nothing else. Land or rebase your design branches first, because a branch made earlier conflicts once when it merges the default branch. From formats 2, 3 and 4, the migration changes only the `format` line. From format 1, it first renames `plan.md` to `now.md`, and moves `page_limit` into `page_limits`. [`ledger migrate`: bring the record to this format](../commands/migrate.md) says what to do if it stops.

Once you commit, everyone working on the record needs the newer Ledger too. Until they upgrade, their Ledger refuses the record, as [The record is at a newer format](newer-format.md) says.

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [The record is at a newer format](newer-format.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

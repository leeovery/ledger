# `ledger migrate`: bring the record to this format

`ledger migrate` moves the record to the format this Ledger writes. You'd run it after an upgrade, if Ledger tells you the record needs it.

## Example

```sh
# Move the record to the current format
ledger migrate
```

```text
format 6: wrote the union lines into .ledger/.gitattributes; next, a branch made before this conflicts once, in the log and the session files, when it merges the default branch, because git reads the union lines from the branch checked out: keep both sides' lines, or rebase the branch instead
migrated the record from format 5 to format 6
format 6 brings random ids, such as D7k2mx, which never clash between branches, and the log and session files merged by git's union rule, so a branch merges or rebases as the project does, with nothing renumbered
next: stage and commit .ledger/.gitattributes and .ledger.toml
once the steps above are done, run ledger agent again and reread the practice before going on, because this session read it before the record moved on
```

The output comes in six parts:

1. a line for each migration it applies, with any next steps;
2. the formats it moved between;
3. what each format applied brings, in a line or two for Claude;
4. a `report:` line for each file of the record that git ignores, if any;
5. a `next:` line naming the files it wrote or removed, to stage and commit;
6. one line telling Claude to run `ledger agent` again, and reread the practice.

Claude reads the practice once, at the session start. A session that started before you upgraded holds the old practice until it rereads it.

Run again, it prints `nothing to migrate: the record is format 6, the format this Ledger writes`.

## Usage

```text
ledger migrate [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the formats before and after, and each migration applied with what its format brings, as JSON |
| `--help` | Prints the help |

## The move to format 6

The migration to format 6 writes two union lines into `.ledger/.gitattributes`, beside any lines there, and rewrites nothing else. Numbered ids stay valid. Format 6 brings random ids, which a Ledger from before it can't read. So that Ledger now asks you to upgrade, instead of calling the log broken.

Land or rebase your design branches first. Git reads the union lines from the branch checked out, so a branch made earlier conflicts once when it merges the default branch. Keep both sides' lines, or rebase it instead.

## The move to format 5

A record at format 4 moves to format 5 first. The migration to format 5 changes only the `format` line. Format 5 adds the `encrypt` setting, which a Ledger from before it doesn't know. So that Ledger now asks you to upgrade, instead of refusing a setting it doesn't know.

## The move to format 4

A record at format 3 moves to format 4 first. The migration to format 4 changes only the `format` line. Format 4 adds the withdraw entry, which a Ledger from before it can't read. So that Ledger now asks you to upgrade, instead of calling the log broken.

## The move to format 3

A record at format 2 moves to format 3 first. The migration to format 3 changes only the `format` line. Format 3 adds the keep entry, which a Ledger from before it can't read. So that Ledger now asks you to upgrade, instead of calling the log broken.

## The move to format 2

A record at format 1 moves to format 2 first. The migration to format 2 does two things, and rewrites no prose:

- it renames `.ledger/plan.md` to `.ledger/now.md`, its text unchanged;
- it moves `page_limit = N` in `.ledger.toml` into `page_limits = { ".ledger/product.md" = N }`.

If either is missing, it skips that half, and its line says what it found. If both `plan.md` and `now.md` exist, it stops and writes nothing:

```text
ledger: the migration to format 2 failed: .ledger/plan.md and .ledger/now.md both exist, so plan.md can't be renamed to now.md; nothing was written
fix: the two are the same, byte for byte, as a migration cut short leaves them, so deleting .ledger/plan.md is safe; then run ledger migrate again
```

The fix depends on the two files:

| If the fix says | Then |
|---|---|
| `the two are the same, byte for byte` | Delete `plan.md`, then run `ledger migrate` again |
| `delete one, keeping in the other what's current` | Keep what's current in one file, delete the other, then run it again |

## How a migration runs

`ledger migrate` runs each numbered migration in turn. It starts from the format in `.ledger.toml`, and ends at the one this Ledger writes. Until you run it, every command that reads or writes the record names it:

| If the command | Then |
|---|---|
| Writes, such as `ledger add` | It refuses, and its fix says to migrate now, then run it again |
| Reads, such as `ledger show` | It prints what you asked, with a notice on stderr to migrate now |

Claude runs `ledger migrate` at once when any command names it, without asking you. [The record is at an older format](../troubleshooting/older-format.md) shows both messages.

A migration writes all or nothing:

- it runs the migrations in memory first, and the log they leave must load;
- it then writes every file it changed together, the `format` line of `.ledger.toml` last;
- if any step fails, it writes nothing, and names the migration and why.

It prints a line for each migration it applies, the formats it moved between, and what each format brings. With `--json`, each migration applied has `format`, `did` and `brings`. A `reports` list holds each report, if there are any.

A record at a newer format than this Ledger knows is refused. Upgrade Ledger instead.

## Exit codes

| Code | When |
|---|---|
| 0 | Migrated, or nothing to migrate |
| 1 | A migration failed, or the record is at a newer format |
| 2 | A flag or argument it can't read |

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [Settings: what `.ledger.toml` holds](../settings.md)

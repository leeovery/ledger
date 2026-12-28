# `ledger migrate`: bring the record to this format

`ledger migrate` moves the record to the format this Ledger writes. You'd run it after an upgrade, if Ledger tells you the record needs it.

## Example

```sh
# Move the record to the current format
ledger migrate
```

```text
format 7: gave Sam the person's id p8nbdy, in .ledger/people.toml, and made each of the people beyond them, and each other name the log uses, a contact: Dana c36vfx; moved 1 session file into .ledger/sessions/<year>/<month>/<day>-p8nbdy.md, as Sam's; rewrote 3 lines of the log to name the people by id, the sections of session files and the specs by name, and the session files evidence names by the paths they moved to
format 8: added an empty list of services to .ledger/people.toml
format 9: rewrote no committed line: nothing in the log needed it
format 10: moved the format on, and changed nothing else
migrated the record from format 6 to format 10
format 7 brings people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, and each of Claude's calls waits on the person whose session made it; contacts, outside Ledger, whom a question asks, or whose word an entry records; and a session file for each person each day, at sessions/<year>/<month>/<day>-<person id>.md, a said naming its heading, and specs named in specs by name
format 8 brings services: holders of access that aren't people, such as a check on GitHub, each listed in .ledger/people.toml under services, with an access file of its own, given with ledger service add NAME KEY and taken with ledger service remove NAME
format 9 brings the commits field, on a decision, a finding, an experiment, a progress entry and a note: code, config included, is named by its commits there, never by a path in evidence, each given by its hash, short or full, and stored in full; and the moved entry, which records that a path evidence names, a folder's or a file's, moved to another or became a research report, or that a commit was rewritten as another, so every read follows it there
format 10 brings the read entry, which records that a closing read of the whole record ran, and in since the day it read from, so the summary says when the next one is due
staged .ledger/.gitattributes, .ledger/people.toml, .ledger/record.jsonl, .ledger/sessions/2026/12/16-p8nbdy.md, .ledger/sessions/2026-12-16.md and .ledger.toml; next: commit them
then each branch made before this commit runs ledger migrate, and commits it, before it merges, so its lines merge as one
then each person joins at their first session after this, as the summary says, this machine's among them, as git's config names no ledger.person
once the steps above are done, run ledger agent again and reread the practice before going on, and ledger agent entries if this session had read it, because it read them before the record moved on
```

The output comes in ten parts:

1. a line for each migration it applies, with any next steps;
2. the formats it moved between;
3. what each format applied brings, in a line or two for Claude;
4. a `report:` line for each file of the record that git ignores, if any;
5. if the check on GitHub is on, a line saying it rewrote `.github/workflows/ledger.yml` to install this Ledger;
6. the files it staged, which you then commit;
7. a line saying what each branch made before this commit does before it merges;
8. on the move to format 7, a line saying who joins, by whether this machine has a person yet;
9. on a move across format 9, if it rewrote lines, a line saying the rewrite is a one-off;
10. one line telling Claude to run `ledger agent` again and reread the practice, and `ledger agent entries` if it had read it.

A run that waits on the format 9 worksheet prints the items still to fill in instead. The section on the move to format 9, below, shows how.

Claude reads the practice once, at the session start. A session that started before you upgraded holds the old practice until it rereads it. If the upgrade changed the practice, Ledger tells that session to, at its next command.

Run again, it prints `nothing to migrate: the record is format 10, the format this Ledger writes`.

## Usage

```text
ledger migrate [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the formats, each migration applied, the reports and the workflow rewritten, as JSON |
| `--help` | Prints the help |

## The move to format 10

The migration to format 10 changes only the `format` line. Format 10 adds the read entry, which says a closing read of the whole record ran. A Ledger from before it can't read one. So that Ledger now asks you to upgrade, instead of calling the log broken.

A record at format 9 moves in one run, and none of its lines is rewritten.

## The move to format 9

The move to format 9 rewrites committed lines of the log in place, a one-off that Ledger never does again. It gives old sign-offs, scrappings, notes on decisions no spec cites, and code evidence the `commits` field. If anything needs judgement, it runs in two steps:

1. The first run settles each sign-off and scrapping whose text gives its commit. It writes the rest to `.ledger/migrate-9.toml`, a worksheet git ignores, and stops at format 8.
2. Claude fills in the worksheet and runs `ledger migrate` again. That run rewrites the lines, moves the record on and deletes the worksheet.

A record where nothing needs judgement moves in one run, with no worksheet.

Until the second run, every commit is refused. With `--json`, the first run, which waits on the worksheet, prints a `one_off` object. It holds the worksheet, each item still to fill in, as `left`, and the `next` step. [Formats: the record keeps up with Ledger](../formats.md) shows both runs, the worksheet, and what branches made before format 9 do.

## The move to format 8

The migration to format 8 adds an empty `services` list to `.ledger/people.toml`, after the people and the contacts, and changes nothing else. Format 8 brings services, which hold access without being people, as [`ledger service`: give a service its own access](service.md) shows. A Ledger from before it reads `people.toml` strictly, so it can't read a service's line. At format 8, that Ledger asks you to upgrade instead.

A record with no `people.toml` is left as it is.

## The move to format 7

The migration to format 7 names people by id, and drops the owner. In the example above, Sam was the owner, Dana was in `people`, and the log held a question for Dana and a finding by Dana. The migration:

- gives Sam a person's id, and Dana a contact's id, each made from the name, so every machine makes the same one;
- writes them into `.ledger/people.toml`, and takes `owner` and `people` out of `.ledger.toml`;
- makes a contact of any other name the log uses, such as someone since removed;
- rewrites each log line that named a person by name to name them by id;
- turns a question for Dana into Sam's, asking Dana, and an entry by Dana into Sam's, from Dana;
- gives each of Claude's entries Sam in `with`, and each question for no one Sam in `for`;
- rewrites each `said` into its day, Sam and its heading, and each spec path in `evidence` into `specs`;
- moves each session file, with `git mv`, to `sessions/<year>/<month>/<day>-<Sam's id>.md`;
- renames a live spec that has a built spec's name, such as `specs/keys.md` beside `specs/built/keys.md`, to the first free name, `keys-2`;
- names `CLAUDE.md` and each page that still names a session file the old way, such as `sessions/<date>.md`, for you to bring up to date.

In an encrypted record, the migration names Sam's access file by Sam's id too. It refuses any other access file before changing anything, saying how to mend it by hand. The migration joins no machine to the project: at the first session after it, Claude onboards whoever is at the keyboard, offering the people listed.

If Dana uses Ledger later, `ledger join --name Dana` is refused, because Dana is a contact's name:

```text
ledger: Dana is a contact's name, as c36vfx, and a person, a contact and a service never share a name
fix: join under a name of your own, such as your full name
```

Dana joins under a name of their own instead, such as `Dana Reed`. The contact Dana keeps the words recorded before, such as the finding now `by Sam, from Dana`.

Each branch made before the migration runs `ledger migrate` itself, and commits, before it merges. Every machine rewrites the log the same way, so the branch then merges as one. Migrate the default branch before you merge a migrated branch into it. [The record is at an older format](../troubleshooting/older-format.md) shows what is refused until then.

## The move to format 6

The migration to format 6 writes two union lines into `.ledger/.gitattributes`, beside any lines there, and rewrites nothing else. Numbered ids stay valid. Format 6 brings random ids, which a Ledger from before it can't read. So that Ledger now asks you to upgrade, instead of calling the log broken.

A branch made before format 6 migrates itself to the format this Ledger writes before it merges, like any branch made before format 7.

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

`ledger migrate` runs each numbered migration in turn. It starts from the format in `.ledger.toml`, and ends at the one this Ledger writes.

Until you run it, every command that reads or writes the record refuses, naming it, and the git hooks refuse every commit. The summary says only to migrate, and the filter runs as before. [The record is at an older format](../troubleshooting/older-format.md) lists what still runs. A record locked on this machine is the one exception, because this machine can't migrate it.

Claude runs `ledger migrate` at once when any command names it, without asking you. [The record is at an older format](../troubleshooting/older-format.md) shows the messages.

A migration writes all or nothing:

- it runs the migrations in memory first, and the log and settings they leave must load;
- it then writes every file it changed and removes every file it removed together, `.ledger.toml` last;
- if any step fails, it writes nothing, and names the migration and why.

It prints a line for each migration it applies, the formats it moved between, and what each format brings. With `--json`, each migration applied has `format`, `did` and `brings`. A `reports` list holds each report, if there are any. A `workflow` field names `.github/workflows/ledger.yml`, if it rewrote the workflow.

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

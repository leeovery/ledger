# Formats: the record keeps up with Ledger

A newer Ledger may change how the record is laid out. The format number in `.ledger.toml` says which layout your record is in, so Ledger never misreads it. You'd look here if a command told you to upgrade Ledger or to run `ledger migrate`.

## Format in the settings

`ledger init` writes the format into `.ledger.toml`, beside the owner:

```toml
format = 6
owner = "Sam"
```

Ledger reads `format` before any other setting, and compares it with the format it writes itself. The answer decides what Ledger will do:

| The record is | Reads | Writes | The fix |
|---|---|---|---|
| The format this Ledger writes | Yes | Yes | None |
| Newer than this Ledger knows | No | No | Upgrade Ledger: see [The record is at a newer format](troubleshooting/newer-format.md) |
| Older than this Ledger writes | Yes | No | Run `ledger migrate`: see [The record is at an older format](troubleshooting/older-format.md) |

This Ledger writes format 6. A record set up by an earlier Ledger is at a format from 1 to 5 until you migrate it.

## Newer format: nothing reads it

If a teammate migrates the record with a newer Ledger, your Ledger stops:

- `ledger agent` and the session-start hook print the reason in place of the summary, then the practice, and exit 0;
- the guard still refuses an edit of the log;
- every commit and push stops, whatever it holds;
- every other command but `ledger setup` and `ledger init` refuses, reads and `ledger check` included.

Your Ledger can't tell whether it would read the newer layout right, so it reads nothing. Upgrading Ledger is the only fix.

## Older format: reads go on

If you upgrade Ledger and the new one writes a later format, every command that reads still works on the record as it stands. Each one prints a notice on stderr to run `ledger migrate` now, and so do the git hooks. Every command that writes refuses until you run it. The summary at each session start says so too, after where the record stands.

## Running ledger migrate

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it changed
git add -A && git commit -m "Migrate the record"
```

A migration writes all or nothing, and [`ledger migrate`: bring the record to this format](commands/migrate.md) says how it runs.

## Format 6: random ids and merging by union

The move from format 5 to format 6 writes two lines into `.ledger/.gitattributes`, and rewrites nothing else. They set git's union rule for the log and the session files, so a branch merges or rebases as your project does. Format 6 also brings random ids, such as `D7k2mx`, which a Ledger from before it can't read. At format 6, that Ledger asks you to upgrade, instead of calling the log broken. Numbered ids stay valid.

## Branches made before format 6

Land your design branches before you migrate. Git reads the union lines from the branch checked out, so a branch made earlier lacks them. If it merges the default branch, it conflicts once, in the log and the session files. To get past it:

- rebase the branch onto the default branch instead, because a rebase checks out the default branch, which holds the union lines;
- or keep both sides' lines in each conflict, then commit the merge.

## Format 5: the encrypt setting

The move from format 4 to format 5 rewrites nothing but the `format` line. Format 5 adds the `encrypt` setting, which keeps the record encrypted in git. A Ledger from before it doesn't know that setting. At format 5, that Ledger asks you to upgrade, instead of refusing a setting it doesn't know. `ledger encrypt on` needs the format this Ledger writes, so run `ledger migrate` first.

## Format 4: the withdraw entry

The move from format 3 to format 4 rewrites nothing but the `format` line. Format 4 adds the withdraw entry, which takes back an entry recorded too soon. A Ledger from before it can't read a withdraw entry. At format 4, that Ledger asks you to upgrade, instead of calling the log broken.

## Format 3: the keep entry

The move from format 2 to format 3 rewrites nothing but the `format` line. Format 3 adds the keep entry, which says an affected entry still holds. A Ledger from before it can't read a keep entry. At format 3, that Ledger asks you to upgrade, instead of calling the log broken.

## Format 2: now.md and page limits

The move from format 1 to format 2 changes two things:

- `.ledger/plan.md` becomes `.ledger/now.md`, its text unchanged;
- one `page_limit` for every page becomes `page_limits`, a limit for each page, starting with `product.md`.

`ledger migrate` rewrites no prose. Its line tells Claude to trim `now.md` to what's in flight, and to fix any page or `CLAUDE.md` line that names `plan.md`.

Only `ledger migrate` changes a line already in the log. The one exception is a clash mended by hand, as [Branches: design apart, then merge as usual](branches.md) shows.

## Related

- [Settings: what `.ledger.toml` holds](settings.md)
- [`ledger migrate`: bring the record to this format](commands/migrate.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)

# Formats: the record keeps up with Ledger

A newer Ledger may change how the record is laid out. The format number in `.ledger.toml` says which layout your record is in, so Ledger never misreads it. You'd look here if a command told you to upgrade Ledger or to run `ledger migrate`.

## Format in the settings

`ledger init` writes the format into `.ledger.toml`:

```toml
format = 9
```

Ledger reads `format` before any other setting, and compares it with the format it writes itself. The answer decides what Ledger will do:

| The record is | Reads | Writes | The fix |
|---|---|---|---|
| The format this Ledger writes | Yes | Yes | None |
| Newer than this Ledger knows | No | No | Upgrade Ledger: see [The record is at a newer format](troubleshooting/newer-format.md) |
| Older than this Ledger writes | No | No | Run `ledger migrate`: see [The record is at an older format](troubleshooting/older-format.md) |

This Ledger writes format 9. A record set up by an earlier Ledger is at a format from 1 to 8 until you migrate it.

## Newer format: nothing reads it

If a teammate migrates the record with a newer Ledger, your Ledger stops:

- `ledger agent` and the session-start hook print the reason in place of the summary, then the practice, and exit 0;
- the guard still refuses an edit of the log;
- every commit and push stops, whatever it holds;
- every other command but `ledger setup` and `ledger init` refuses, reads and `ledger check` included.

Your Ledger can't tell whether it would read the newer layout right, so it reads nothing. Upgrading Ledger is the only fix.

## Older format: migrate first

If you upgrade Ledger and the new one writes a later format, every command that reads or writes the record refuses. Each names `ledger migrate`, and stops until you run it. The git hooks refuse every commit too, even one of code only. The summary at each session start says only to migrate, and Claude does it at once. A record locked on this machine is the exception: it can't migrate here, so it waits on someone with access.

## Running ledger migrate

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it staged
git commit -m "Migrate the record"
```

A migration writes all or nothing, and [`ledger migrate`: bring the record to this format](commands/migrate.md) says how it runs.

## Format 9: commits and moves

Format 9 keeps what the record points to accurate. It brings two things:

- the `commits` field, on a decision, finding, experiment, progress entry or note, which names code by its commits, never by a path;
- the moved entry, which says where a file that entries cite went, or what a rewritten commit became.

A Ledger from before format 9 can't read either. At format 9, that Ledger asks you to upgrade, instead of calling the log broken. [Entries: every field `ledger add` takes](entries.md) shows both.

## Moving to format 9 rewrites lines, once

The move to format 9 rewrites committed lines of the log in place. Ledger never does that otherwise: the log is only ever added to. This rewrite is a one-off for format 9, agreed for this move alone, and never used again once the migration is done. Any later correction is a new entry.

The rewrite gives old entries the `commits` field that format 9 brings. Some of that is mechanical, and some takes judgement, so the migration runs twice, with a worksheet between.

### The first run settles what it can

```console
$ ledger migrate
format 9 waits on its one-off rewrite of committed lines: wrote .ledger/migrate-9.toml, left uncommitted, asking 3 things of the log for you to judge
left: .ledger/record.jsonl:4, note on D8j3q3: a note on a decision no spec cites: commits, where the decision was built, or none = true where it names no build
left: .ledger/record.jsonl:2, D8j3q3: evidence ../billing.md: kind, artefact or code, and for code, its commits: the one the entry's text names, else the one suggested; code not committed yet is an artefact
left: .ledger/record.jsonl:3, F4f67f: evidence ../main.go: kind, artefact or code, and for code, its commits: the one the entry's text names, else the one suggested; code not committed yet is an artefact
next: fill in each item .ledger/migrate-9.toml asks, reading the line it names, then run ledger migrate again; until then the record stays at format 8, commit nothing, and every other command says to run ledger migrate
this rewrite of committed lines is a one-off made for format 9 alone, never to be used again once the migration is done: any later correction is a new entry
```

The first run settles a sign-off or a scrapping whose text gives its commit, once git finds that the commit holds the spec:

| If the text says | The decision gains |
|---|---|
| `at commit <hash>`, naming a spec in `specs` | That commit in `commits` |
| `specs/<name>.md was last at <hash>` | That commit in `commits` |

The text keeps its words. Everything else that needs a commit goes to the worksheet.

### The worksheet Claude fills in

The first run writes `.ledger/migrate-9.toml`. Claude fills it in, reading the line of the log each item names:

```toml
[[note]]
line = 4
entry = "note on D8j3q3"
fingerprint = "1da76dfff3b9443d"
commits = ["e1f40b2"]
none = false

[[evidence]]
line = 3
entry = "F4f67f"
fingerprint = "a691fe5105c6a672"
path = "../main.go"
kind = "code"
commits = ["f8c4d03"]
```

The worksheet asks three things:

| Item | Asked of | Claude gives |
|---|---|---|
| `signoff` | A sign-off or scrapping the first run couldn't settle | `commits`, or `none = true` if it signs off no spec |
| `note` | A note on a decision no spec cites | `commits` where it landed on the default branch, or `none = true` |
| `evidence` | Each evidence path outside `.ledger/` | `kind`: `artefact` stays, `code` gives `commits` |

For code, the worksheet suggests the commit that first held the line of the entry. Claude keeps the suggestion, or gives the commit the text of the entry names. Code not committed yet is an artefact. For work built on a branch, Claude gives the commit where the branch merged into the default branch. A deleted branch takes its own commits with it.

Git ignores the worksheet: a rule in the repository's own exclude file, which no commit holds, keeps it out until the migration finishes. Each item carries a fingerprint of its line. If a pull moves the line, the next run follows it there and keeps the answer.

### Nothing commits until it's done

Until the worksheet is filled in, the record stays at format 8. Every commit is refused, and every other command names `ledger migrate`. Each run of `ledger migrate` lists what is still left to fill in. An answer it can't take stays in the worksheet, left, with the reason:

```text
left: .ledger/record.jsonl:4, note on D8j3q3: names commit 5555555, which this repository doesn't hold: give one by its hash, long enough to name only it
```

If the log gained lines since the worksheet was written, the run adds them and keeps every answer given.

### The second run rewrites the lines

```console
$ ledger migrate
format 9: rewrote 3 committed lines in place, a one-off made for format 9 alone: 1 sign-off or scrapping gained the commit its text gives, 1 note gained the commits where its decision was built and 1 code path left evidence for commits, and deleted .ledger/migrate-9.toml
migrated the record from format 8 to format 9
```

The second run reads the finished worksheet and rewrites each line in place. Notes and entries gain `commits`, and code paths leave `evidence`. It then moves `.ledger.toml` to format 9, deletes the worksheet and its exclude rule, and stages the log and the settings for you to commit. The hooks allow the rewrite only in the commit that moves the record to format 9, and refuse it in any other.

If a pull brings in the migration while your own worksheet is still there, `ledger check` reports it as left over, to delete.

## Branches made before format 9

If the migration rewrote lines, merge the migrated default branch into each branch made before it, before that branch merges back. Never run `ledger migrate` on such a branch: two branches that each rewrote lines can't merge.

The merge can keep one entry twice, as it was and as rewritten. The check names the older line and says which to keep:

```text
.ledger/record.jsonl:3: is F4f67f as it was before format 9's one-off migration rewrote it, as line 6 holds it: a merge or a rebase across the migration kept both; move line 6 here, in place of this line, so the rewritten line stands where the older stood
.ledger/record.jsonl:4: is the note on D8j3q3 as it was before format 9's one-off migration rewrote it, as line 7 holds it: a merge or a rebase across the migration kept both; move line 7 here, in place of this line, so the rewritten line stands where the older stood
```

If the migration rewrote no line, each branch runs `ledger migrate` itself before it merges, as for format 7 below.

## Format 8: services

The move from format 7 to format 8 adds an empty `services` list to `.ledger/people.toml`, and changes nothing else. Format 8 brings services, such as a check on GitHub, which hold access without being people. A Ledger from before it reads `people.toml` strictly, so it can't read the line of a service. At format 8, that Ledger asks you to upgrade instead. [`ledger service`: give a service its own access](commands/service.md) shows how to add one.

A branch made before format 8 migrates itself before it merges, as a branch made before format 7 does, below.

## Format 7: people by id, and no owner

The move from format 6 to format 7 rewrites the record to name people by id:

- the owner becomes the first person, with an id such as `p8nbdy`, in `.ledger/people.toml`;
- each other name in `people`, or in the log, becomes a contact;
- the log names each of them by id, and each `said` by its day, person and heading;
- each session file moves to `.ledger/sessions/<year>/<month>/<day>-<person id>.md`.

Someone the migration made a contact, such as Dana, joins later under a name of their own, such as `Dana Reed`. A person and a contact never share a name. The contact keeps the words recorded before. There is no owner from format 7: the people are equals, as [Several people: one record, each with sessions of their own](people.md) shows. Each machine joins at its first session after the migration. [`ledger migrate`: bring the record to this format](commands/migrate.md) lists each step.

From format 7, a person's line never leaves `people.toml`. Someone who leaves keeps it, with `left` and the day they left, as [`ledger leave`: mark someone as having left the project](commands/leave.md) shows.

## Branches made before format 7

Each branch made before the migration runs `ledger migrate` itself, and commits, before it merges or is pushed. Every machine rewrites the log the same way, so the branch then merges with the default branch as one. If the default branch hasn't migrated yet, migrate it before you merge a migrated branch into it.

Until then, a push of the branch is refused. So are lines from before format 7 that a merge, rebase or popped stash brings in, even through a merge made without the hooks. [The record is at an older format](troubleshooting/older-format.md) shows each refusal and its undo.

## Format 6: random ids and merging by union

The move from format 5 to format 6 writes two lines into `.ledger/.gitattributes`, and rewrites nothing else. They set git's union rule for the log and the session files, so a branch merges or rebases as your project does. Format 6 also brings random ids, such as `D7k2mx`, which a Ledger from before it can't read. At format 6, that Ledger asks you to upgrade, instead of calling the log broken. Numbered ids stay valid.

## Branches made before format 6

A branch made before format 6 was made before format 7 too, so it runs `ledger migrate` itself before it merges, as the section above says. Its own migration writes the union lines, so git keeps both sides' lines when it merges. Rebasing it, or keeping both sides' lines by hand, would bring back lines from before format 7, which Ledger refuses.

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

# The record is at an older format

Every command that reads or writes the record refuses, `ledger show` included:

```console
$ ledger add < entry.json
ledger: .ledger.toml: the record is format 6, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated
fix: run ledger migrate now, do the steps it prints, and commit, then run this command again
```

The git hooks refuse every commit, even one that holds only code:

```console
$ git commit -m "Fix the invoice total"
.ledger.toml: the record is format 6, older than this Ledger, which writes format 10, so the commit is refused: run ledger migrate now, do the steps it prints, and commit
```

A few things still run:

- `ledger agent`, which prints that refusal in place of where the record stands, then the whole practice;
- the session-start hook, which prints the refusal, then the opening of the practice and a line sending Claude to `ledger agent`;
- `ledger migrate`, `ledger init`, `ledger setup` and `ledger key`, as before;
- the filter, so git still reads and stores an encrypted record.

## Cause: you upgraded Ledger

The Ledger you now run writes a later format than the record is in. Homebrew upgrades Ledger for every project at once, so any project can be a format behind. Each format changes what the record's files hold, so a record in an older one can't be read right until it moves.

## Fix: run ledger migrate

Claude migrates at the first command that names `ledger migrate`, whichever command it is, without asking you. Claude then:

1. runs `ledger migrate` at once, before anything else;
2. follows the next steps the migration prints;
3. commits;
4. runs `ledger agent` again and rereads the practice, and `ledger agent entries` if it had read it;
5. runs the command that named it again.

You can also run it yourself:

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it staged
git commit -m "Migrate the record"
```

What the migration does depends on the format it starts from:

| If the record is at | The migration |
|---|---|
| Format 9 | Changes only the `format` line |
| Format 8 | Gives old entries `commits`, as [Formats: the record keeps up with Ledger](../formats.md) shows, then goes on as from format 9 |
| Format 7 | Adds an empty `services` list to `people.toml`, then goes on as from format 8 |
| Format 6 | Gives each person an id, moves the session files, and names people by id in the log, then goes on as from format 7 |
| Format 5 | Writes the union lines into `.ledger/.gitattributes`, then goes on as from format 6 |
| Format 2, 3 or 4 | Changes only the `format` line up to format 5, then goes on as from format 5 |
| Format 1 | Renames `plan.md` to `now.md` and moves `page_limit` into `page_limits`, then goes on as from format 2 |

[`ledger migrate`: bring the record to this format](../commands/migrate.md) says what each move does, and what to do if it stops. Once you commit, everyone working on the record needs the newer Ledger too. Until they upgrade, their Ledger refuses the record, as [The record is at a newer format](newer-format.md) says.

## A branch made before the migration

Each branch migrates itself before it merges. A push of a branch that hasn't is refused:

```text
.ledger.toml: the branch old-branch is at format 6, older than this Ledger, which writes format 10: check it out, run ledger migrate and commit, then push it; or, where origin may hold it since you last fetched, run git fetch origin first
```

If a merge brings in lines from before format 7, the hooks and `ledger check` refuse them once, saying how to undo it:

```text
.ledger/record.jsonl: holds lines from before format 7, which came in from old-branch, a branch that hadn't migrated: undo the merge with git merge --abort; then run ledger migrate on old-branch and commit, and merge it again
```

A rebase, a cherry-pick, a squash or a popped stash is refused the same way, with an undo of its own. Every machine migrates a branch the same way, so the migrated branch then merges as one.

A merge made without the hooks, such as one made with `git merge --no-verify`, is refused at the next check, commit or push. The undo resets to before the merge, so it works only before you push it:

```text
.ledger/record.jsonl: holds lines from before format 7, this branch's own, as it was at format 6, not yet migrated, when a merge made without Ledger's hooks joined main, which had migrated: undo the merge before it's pushed, keeping what isn't committed, with git reset --keep HEAD^; then run ledger migrate here and commit, and merge main again
```

To avoid it, migrate the branch you merge into before you merge a migrated branch into it.

## A record locked on this machine

If the record is encrypted and no key here opens it, this machine can't migrate it. Commands that read show what they can, and say the migration waits:

```text
ledger: the record is format 6, older than this Ledger, which writes format 10, and locked on this machine, so its migration waits on someone with access: once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access
```

The git hooks let your commits through meanwhile. [The record is locked on this machine](record-locked.md) covers the rest.

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [The record is at a newer format](newer-format.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

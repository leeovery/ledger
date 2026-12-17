# `ledger check`: hold the record to its rules

`ledger check` checks the log, the session files and the pages, and exits 1 if anything is broken. The git hooks run the same check before each commit, merge and push.

## Example

```sh
# Check the working tree
ledger check
```

```text
.ledger/product.md:6: cites D3, Claude's call, without " (Claude's call)" right after it
```

Each problem names its file and line. If everything passes, `ledger check` prints nothing and exits 0.

## Usage

```text
ledger check [--staged | --commit REV [--since BASE]] [--json]
```

| Flag | What it checks |
|---|---|
| none | The working tree |
| `--staged` | What the next commit holds |
| `--commit REV` | What the commit `REV` holds |
| `--since BASE` | With `--commit`, every commit since `BASE` too |
| `--json` | Prints the problems and reports as JSON |
| `--help` | Prints the help |

`--staged` and `--commit` each read `.ledger.toml` from what they check. A commit holding no `.ledger.toml` passes.

`--since BASE` judges every commit that `REV` holds and `BASE` doesn't, as pre-push judges the commits it sends. On an encrypted record, it refuses a commit that stored a line plain, and a merge whose sides both changed access with no rotate. A `BASE` of all zeros, as GitHub gives for a new branch, judges `REV` alone. So does a `BASE` the clone doesn't hold, as after a forced push, with a notice saying so. The check on GitHub runs it, as [`ledger github`](github.md) shows.

## What it refuses

It refuses, among others:

- a log line that isn't JSON, or an entry that breaks a rule;
- two entries with one id, a clash, naming the line to rename;
- committed text in the log or a session file, changed or removed;
- a page citing an id that doesn't exist, is replaced or is answered;
- a page that cites a Claude's call without the marker right after the id;
- in an encrypted record, a file that git stored with a plain line.

Some things it only reports, on lines starting `report:`, and still exits 0. These include:

- a page past its limit;
- git hooks not turned on, except on GitHub Actions;
- Claude Code hooks or the `CLAUDE.md` section from Ledger gone missing;
- a file of the record that git ignores, as [Git ignores a file of the record](../troubleshooting/record-ignored.md) explains.

[Checks: a broken record never reaches a commit](../checks.md) has the whole list.

## Exit codes

| Code | When |
|---|---|
| 0 | Nothing refused, though there may be reports |
| 1 | A problem found |
| 2 | A flag or argument it can't read |

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
- [`ledger hook`: what Ledger's git and Claude Code hooks run](hook.md)

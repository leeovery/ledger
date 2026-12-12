# `ledger renumber`: free ids after a rebase

`ledger renumber` mends ids that clash after you rebase a design branch. If both the branch and the default branch added a D4, the D4 from the branch takes the next free id.

## Example

```sh
# Once the rebase has finished
ledger renumber
```

```text
D4 is now D5
.ledger/record.jsonl:5: rewritten: D4 is now D5
.ledger/product.md:13: does D4 here mean the branch's entry, now D5? if so, fix the line by hand
```

It prints each id it moves, each log line it rewrites, then each line it asks about.

## Usage

```text
ledger renumber [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints each id moved, line rewritten and line asked about as JSON |
| `--help` | Prints the help |

## What it rewrites

The output comes in three parts:

1. each id it moves;
2. each line of the log it rewrites, so every mention follows the move;
3. each line the branch wrote in a page or session file that mentions a moved id.

`ledger renumber` rewrites only the log. It can't tell what an id in prose means, so it asks. If a line in a page means the entry from the branch, fix the line by hand. A session file stays as it is, and you note the moves at the end of today's session file.

Until you commit the renumbering, each run prints the same moves and questions again. If nothing clashes, it prints `nothing to renumber` and exits 0.

## Exit codes

| Code | When |
|---|---|
| 0 | Renumbered, or nothing to renumber |
| 1 | Refused, such as mid-rebase, or with no default branch: see [Ledger can't find the default branch](../troubleshooting/no-default-branch.md) |
| 2 | A flag or argument it can't read |

## Related

- [Branches: design apart, land with no clashing ids](../branches.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Two entries with one id after a rebase](../troubleshooting/duplicate-ids.md)
- [Renumber says a rebase replayed an earlier renumbering](../troubleshooting/renumber-replayed.md)

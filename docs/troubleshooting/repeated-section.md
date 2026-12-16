# A session file repeats a section

After a rebase, a commit or push is refused, and so is `ledger check`:

```console
$ ledger check
.ledger/sessions/2026-12-16.md:40: heading "shipping" is used again, first on line 29: a said names a session file's heading by its slug, so each is used once; where union or a replayed commit repeated the section, delete this later copy, from line 40 to the next heading; delete several from the bottom up, or check again after each, because deleting one moves the lines below it
```

## Cause: git replayed a section the default branch holds

A pull request was squash-merged on GitHub, and a branch stacked on it was then rebased onto the default branch. The rebase can replay the squashed branch's commits. Git merges the session files by union, so it keeps both copies of the section, one after the other.

## Fix: delete the later copy

The refusal names the line that starts the later copy.

1. Delete that copy, from its heading down to the next heading.
2. If several sections repeat, start with the one lowest in the file. Deleting one moves the lines below it.
3. Run `ledger check`, then commit the session file.

Every entry names a heading in `said`, which is why each heading is used once in a file. The first copy stays, so each entry still finds its section.

## Related

- [Branches: design apart, then merge as usual](../branches.md)
- [`ledger check`: hold the record to its rules](../commands/check.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

# A session file repeats a section

After a rebase, Ledger refuses the next commit or push, and `ledger check` says why:

```console
$ ledger check
.ledger/sessions/2026/12/17-p545sb.md:9: heading "shipping" is used again, first on line 5: a said names a session file's heading by its slug, so each is used once; where union or a replayed commit repeated the section, delete this later copy, from line 9 to the next heading; delete several from the bottom up, or check again after each, because deleting one moves the lines below it
```

## Cause: git replayed a section the default branch holds

A pull request was squash-merged on GitHub, and a branch stacked on it was then rebased onto the default branch. The rebase can replay the squashed branch's commits. Git merges the session files by union, so it keeps both copies of the section, one after the other.

## Fix: delete the later copy

The refusal names the line that starts the later copy.

1. Delete that copy, from its heading down to the next heading.
2. If several sections repeat, start with the one lowest in the file. Deleting one moves the lines below it.
3. Run `ledger check`, then commit the session file.

Every entry names the section where it settled, which is why each heading is used once in a file. The first copy stays, so each entry still finds its section.

## Two sections under one heading

You can write a section with the same heading on one day on two branches, such as `## Pricing`, with different text. The merge then holds two sections under one heading, and the refusal is the same. Deleting the later one would lose what it says. Two people never meet this way, because each writes their own session file.

To get past it, rename the later heading, such as to `## Pricing with VAT`. The rename changes a line the branch committed, which the hooks refuse, so commit it past them:

```sh
# Commit the merge with the heading renamed
git add .ledger
git commit --no-edit --no-verify
```

An entry from the branch still names the first section. Its words are in the renamed one, directly below.

## Related

- [Branches: design apart, then merge as usual](../branches.md)
- [`ledger check`: hold the record to its rules](../commands/check.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

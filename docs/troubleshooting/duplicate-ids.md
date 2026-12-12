# Two entries with one id after a rebase

After you rebase a design branch onto the default branch, a commit is refused:

```console
$ git commit -m "Refunds"
.ledger/record.jsonl:5: D4 is already the id of line 4; after a rebase, ledger renumber gives the branch's own entries the next free ids
```

While the rebase is still under way, `ledger check` reports it without refusing:

```text
report: .ledger/record.jsonl:5: D4 is already the id of line 4: a rebase is under way, and once it has finished, ledger renumber gives the branch's own entries the next free ids
```

## Cause: both branches took the next id

Each branch has its own log. While Sam worked on the branch `refunds`, someone added a different D4 on the default branch. After the rebase, the log holds both, one after the other.

## Fix: run ledger renumber once the rebase has finished

Finish the rebase, then run `ledger renumber`. It gives the D4 from your branch the next free id, D5, and asks about each line that cites it. Mid-rebase, `ledger renumber` refuses.

[Branches: design apart, land with no clashing ids](../branches.md) has the steps: how to resolve each conflict while rebasing, then how to renumber and commit.

## Related

- [Branches: design apart, land with no clashing ids](../branches.md)
- [`ledger renumber`: free ids after a rebase](../commands/renumber.md)
- [Renumber says a rebase replayed an earlier renumbering](renumber-replayed.md)
- [Ledger can't find the default branch](no-default-branch.md)

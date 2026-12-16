# `ledger encrypt on` is refused after turning it off

`ledger encrypt on` refuses straight after `ledger encrypt off`, before you commit:

```console
$ ledger encrypt on
ledger: turning encryption off isn't committed: HEAD's .ledger.toml sets encrypt = true
fix: commit what ledger encrypt off staged, then ledger encrypt on; or put encryption back as it was: git restore --source=HEAD --staged --worktree .ledger/.gitattributes .ledger/access .ledger.toml && git add --renormalize .ledger
```

## Cause: turning it off is staged, not committed

`ledger encrypt off` stages the record plain, and cuts each access file to its public key. Turning encryption on again makes a new ring. The last commit still holds the record sealed under the old project keys, and git would keep those sealed lines as they are. No access file would open them, because the new ring lacks the old keys. So Ledger refuses.

## Fix: commit, or put it back

What you want decides the fix:

| If you want | Then |
|---|---|
| A new project key | Commit what `ledger encrypt off` staged, then run `ledger encrypt on` |
| Encryption as it was | Run the `git restore` command the fix prints |

Putting it back takes the settings, `.ledger/.gitattributes` and the access files from the last commit. It then stages the record again through the filter, so `git status` shows nothing to commit:

```sh
# Put encryption back as the last commit had it
git restore --source=HEAD --staged \
  --worktree .ledger/.gitattributes \
  .ledger/access .ledger.toml
git add --renormalize .ledger
```

## Related

- [`ledger encrypt`: keep the record encrypted in git](../commands/encrypt.md)
- [Encryption: a private record in a public repository](../encryption.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

# A plain line is refused at commit or push

In an encrypted record, the pre-commit hook refuses a file that git staged with a plain line:

```text
.ledger/now.md:3: stored plain in a record kept encrypted, as git ran without Ledger's filter: run any ledger command, which sets the filter up, then git add --renormalize .ledger, and commit
```

The pre-push hook refuses a commit the push sends that stored such a line. The message names the commit, and the command that rewrites it:

```text
.ledger/now.md:1: stored plain by commit 60961413e1b7e11bd0b7cd34a92fa7fd4c71ede4, in a record kept encrypted, as git ran without Ledger's filter: run any ledger command, which sets the filter up, then rewrite it: git add --renormalize .ledger && git commit --amend --no-edit
pre-push: pushing refs/heads/main (60961413e1b7e11bd0b7cd34a92fa7fd4c71ede4) to refs/heads/main fails ledger check
```

## Cause: git ran without Ledger's filter

Git sealed nothing, because the global git config lacked Ledger's filter when the file was staged. This happens in two ways:

- Ledger never ran on the machine, so the filter was never set up;
- a git command ran with another global config, such as in a script or a container.

A machine without Ledger has no hooks either, so its commits reach the remote unchecked. The next machine with Ledger finds the plain lines when it commits on top of them.

## Fix: store the record again, sealed

First run a command that reads or writes the record, such as `ledger list`, which sets the filter up. `ledger key list` and `ledger setup` don't. Then follow the fix the message prints.

| If the fix says | Then |
|---|---|
| `git add --renormalize .ledger, and commit` | Run that, then commit |
| `rewrite it: git add --renormalize .ledger && git commit --amend --no-edit` | Run that, then push again |
| `rewrite it and the commits after it: git rebase -X renormalize ...` | Run the whole command it prints, then push again |
| `rewrite main from that commit` | Rewrite that branch yourself, storing `.ledger/` again in each commit, then push |

A new commit that seals the lines isn't enough before a push. History keeps the plain lines in the commit that stored them, and anyone who fetches it can read them. So the push stays refused until that commit is rewritten.

If the plain commit reached the remote already, the plain lines stay in its history there. Ledger can't rewrite that history for you.

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

# Git LFS installed after Ledger

If your repository uses Git LFS and you install git-lfs after `ledger init`, `ledger check` reports this:

```text
report: Git LFS is used here, but .git/hooks/pre-push doesn't run it, so a push sends no LFS objects; run ledger init
```

And `git lfs install` refuses to replace the pre-push hook:

```console
$ git lfs install
Hook already exists: pre-push

	#!/bin/sh
	ledger='/opt/homebrew/bin/ledger'
	[ -x "$ledger" ] && exec "$ledger" hook pre-push "$@"
	printf '%s\n' "ledger: not installed at $ledger, so the record isn't checked" >&2

To resolve this, either:
  1: run `git lfs update --manual` for instructions on how to merge hooks.
  2: run `git lfs update --force` to overwrite your hook.
```

That refusal is harmless. `git lfs install` sets up its filters before it stops over the hook, so new files are still stored in LFS. Take neither of the options it offers: the fix below does it for you.

## Cause: one pre-push, two tools

Git runs one pre-push hook, and both Ledger and Git LFS need it. If git-lfs is installed when you run `ledger init`, Ledger writes a pre-push that runs its own check, then `git lfs pre-push`. Without git-lfs, it writes a plain pre-push, so a push sends no LFS objects.

Ledger counts a repository as using Git LFS if the root `.gitattributes` names `filter=lfs`, or `.git/hooks/` holds the stock hooks of Git LFS.

## Fix: run ledger init again

```sh
# Rewrite pre-push to run Git LFS too
ledger init
```

`ledger init` says what it changed:

```text
rewrote .git/hooks/pre-push: Ledger's, to run Git LFS's too; git lfs install will now say the pre-push hook already exists, which is expected
```

From then on, `git lfs install` keeps saying the hook exists. That's expected, and needs no fix.

## Other messages about Git LFS

If git-lfs isn't installed at all, a push stops before it sends anything:

```console
$ git push
report: .git/hooks/pre-push runs Git LFS's pre-push, but git-lfs isn't installed, so every push stops; install git-lfs
pre-push: this repository uses Git LFS, but git-lfs isn't installed, so the push stops rather than leave its objects behind; install git-lfs, or, where the repository no longer uses Git LFS, remove git's pre-push hook, then ledger init
error: failed to push some refs to 'https://example.com/sam/shop.git'
```

Each message has its fix:

| The message says | Fix |
|---|---|
| `git-lfs isn't installed, so a push sends no LFS objects` | Install git-lfs, run `git lfs install --skip-repo`, then `ledger init` |
| `git-lfs isn't installed, so every push stops` | The same as above |
| `pre-push: this repository uses Git LFS` | The same; or, if the repository no longer uses Git LFS, remove `.git/hooks/pre-push`, then `ledger init` |
| `pre-push is Git LFS's alone` | `ledger init` |

`git lfs install --skip-repo` sets up the filters that store files in LFS, and leaves the hooks alone. Without the filters, a tracked file is committed whole, and a push uploads nothing to LFS.

The last row follows `git lfs update --force`, which puts the stock hook of Git LFS in place of the one Ledger wrote. `ledger init` puts back a pre-push that runs both.

## Related

- [The git hooks are off](hooks-off.md)
- [Ledger can't confirm the hooks](hooks-not-confirmed.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

# Ledger's git hooks in git's config

Ledger's git hooks become entries in the repository's own git config, never files in git's hooks folder (D114). Git runs them beside any hook manager's hooks, in every worktree, whatever `core.hooksPath` says (F17). Everything Ledger does today to share the hooks folder with other tools goes.

## What changes

Today Ledger writes three files, `pre-commit`, `pre-merge-commit` and `pre-push`, into git's own hooks folder. Every hook manager wants that folder:
- husky and Vite+ point `core.hooksPath` at a folder of their own, which hides Ledger's files;
- lefthook and simple-git-hooks write into the same folder, where they and Ledger overwrite each other;
- Git LFS has its own `pre-push`, which Ledger replaces with one that runs it.

So Ledger carries workarounds: the Git LFS variant of its `pre-push`, advice for husky and lefthook users on what their hooks must run, lines saying it can't confirm a project's own hooks, and the handling of `core.hooksPath`.

After this build, `ledger init` writes three entries into the repository's git config and removes Ledger's old files. Git runs the entries, and any tool's own hooks beside them. None of the workarounds is needed.

## 1. The entries

- The names are fixed: `hook.ledger-pre-commit`, `hook.ledger-pre-merge-commit` and `hook.ledger-pre-push`.
- Each has an `event`, `pre-commit`, `pre-merge-commit` or `pre-push`, and a `command`.
- They're written with `git config --local`, into the repository's own config, which every worktree shares. Never into the global config, and never per worktree.
- Git appends its arguments to the end of a config hook's command (F18). So the command is a shell function, called last, which takes them as its own:

```sh
ledger_hook() { if [ -x '/opt/homebrew/bin/ledger' ]; then exec '/opt/homebrew/bin/ledger' hook pre-push "$@"; else printf '%s\n' "ledger: not installed at /opt/homebrew/bin/ledger, so the record isn't checked" >&2; fi; }; ledger_hook
```

- It names the ledger by the whole path init finds it at on the PATH, as the hook files do now, so a Git client started from the Dock, without Homebrew on its PATH, still runs it.
- Where that ledger is gone, the hook passes with a one-line warning, as now (D91).
- `pre-push` passes on git's arguments and its stdin, which git gives each pre-push hook whole (F18). The other two take none.
- Ledger reads an entry as its own and current only as Ledger writes it, exactly. Anything else under one of Ledger's names, init writes again.

## 2. Which git

- Ledger asks the git on the PATH whether it runs config hooks: inside the repository, `git -c hook.ledger-probe.event=pre-commit -c hook.ledger-probe.command=true hook list pre-commit` lists `ledger-probe` on a git that does (F18).
- On a git that doesn't, init refuses and writes nothing, saying the git on the PATH runs no config hooks, with the fix: upgrade git, then run `ledger init`.
- `ledger check`, the git hooks and the summary report it, in the same words.
- There's no fallback to hook files (D114).

## 3. Whether the hooks are on

The hooks are on where:
- the git on the PATH runs config hooks;
- each of the three entries is there, as Ledger writes it now;
- none has `enabled` set to false;
- the ledger each names is there and runnable.

Otherwise one report says what's wrong and what to do:
- **An entry missing or out of date:** run `ledger init`.
- **An entry disabled:** name the setting, `hook.ledger-pre-commit.enabled`, and to unset it. Init never changes it, since someone set it on purpose.
- **The ledger gone, or another first on the PATH:** run `ledger init` as the ledger on the PATH, as now.
- **Ledger's old hook files still in git's hooks folder:** they'd run the checks twice; run `ledger init`. The next hook run moves them across anyway (section 5).

githooks stays the one owner of these words, and init, `ledger check`, the git hooks and the summary use them (D109 keeps the Claude Code setup's reports beside them). Ledger no longer reads `core.hooksPath`, a project's own hooks, or any hook manager's files.

## 4. Init

- It asks git as section 2 says, and refuses on a git without config hooks.
- It refuses where no ledger is on the PATH, or another one comes first, as now.
- It writes each entry that is missing or not current, then removes Ledger's own hook files from git's own hooks folder, in that order, so there's never a moment with neither. Where a config write fails, it refuses and removes nothing.
- It recognises Ledger's files as it does now: any form a Ledger wrote, older or current, plain or running Git LFS's. Any other file there is a tool's own, and init leaves it.
- Where the `pre-push` it removes ran Git LFS's, it puts Git LFS's own back with `git lfs update`, which writes LFS's missing hooks and leaves the rest. Where git-lfs isn't installed, it says LFS's `pre-push` is gone until `git lfs install` runs. The build checks `git lfs update` does this on the git-lfs in use; F18 confirmed only `--force`, which also overwrites hooks that aren't LFS's, so the build never uses it.
- It never sets, unsets or reads `core.hooksPath`.
- In a repository already set up, this is the first stage of init's two (D109): the git hooks, then the Claude Code setup.
- It says what it did a line each, such as "wrote git config hook.ledger-pre-commit" and "removed .git/hooks/pre-commit: Ledger's old hook".

## 5. Moving across

- Each run of `ledger hook` looks for Ledger's old hook files, as Ledger's older hooks are rewritten now (D92). Finding any, it writes the entries, removes the files, puts Git LFS's `pre-push` back where the old one ran it, and says so in one line. Then it checks as before.
- Where it can't write, the commit or push goes on, and the report of old files stays, as now.
- A hook can change git's hooks folder partway through a commit, even removing the file running it (F15). Git reads the list of hooks when the event starts, so the new entries first run at the next commit or push.
- An old Git LFS variant calls `ledger hook pre-push --lfs`. The flag stays, hidden from help, so a file not yet moved across still runs Git LFS's pre-push.

## 6. What goes

- Writing hook files, and the scripts for them. Reading the old forms stays, to recognise and remove them.
- Putting Ledger's `pre-push` in place of Git LFS's, and running Git LFS's from it, but for the hidden flag.
- Locating git's hooks folder to write into, and everything about `core.hooksPath`.
- The advice to husky and lefthook users on what their hooks must run, including the setup guide's step 6.
- Every line saying Ledger can't confirm git's hooks, the line about Ledger's hooks in a folder in the working tree, and the line about an empty `core.hooksPath`.
- The hook runs leaving out the can't-confirm line, which has nothing left to leave out.

## 7. The practice and the docs

- The practice's line that the git hooks run `ledger hook` stays true. It says they're entries in the repository's git config.
- `docs/commands/init.md`, `docs/commands/hook.md`, `docs/checks.md` and the troubleshooting docs on hooks that are off, Ledger not on the PATH and Git LFS are rewritten for the entries. The troubleshooting doc on hooks Ledger can't confirm goes, with any link to it.
- `ledger init`'s and `ledger hook`'s help say the same.

## Order

1. **The entries and the status:** section 1, section 2's question to git, and section 3, in githooks, with their tests.
2. **Init and moving across:** sections 4 and 5, with the integration tests.
3. **What goes, and the docs:** sections 6 and 7.

The encryption build is changing `ledger hook pre-push` and internal/check now. This build starts once that slice has landed.

## Tests

- **Unit:**
  - each entry's text, and reading one back as Ledger's and current, or not;
  - the status for each case in section 3;
  - a git that runs no config hooks, through a fake git runner.
- **With real git:**
  - init writes the entries, and a commit with a broken record is refused;
  - `pre-push` gets git's arguments and stdin;
  - a linked worktree runs the entries;
  - with `core.hooksPath` naming husky's folder, or a folder that isn't there, Ledger's checks still run;
  - in a repository using Git LFS, after moving across, Git LFS's own `pre-push` is back, and both run on a push;
  - each old form of Ledger's files moves itself across at the next commit;
  - with the ledger gone, a commit passes with the warning;
  - init run twice changes nothing the second time.
- Where Apple's git is on the machine, the integration tests run with it as well as the git on the PATH.

## Known limits

- A git without config hooks skips Ledger's checks without a word: a desktop Git app bundling an older git, or a CI image. Ledger can only ask the git on the PATH.
- Someone can disable an entry with `enabled = false`. Ledger reports it and never overrides it.
- An older Ledger running `ledger init` on the same clone writes hook files again. The checks then run twice, harmlessly, until the next hook run of this Ledger moves them across.

## Not in this build

- Hooks in the global config, or per worktree.
- Names that can be configured.

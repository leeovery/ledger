# Git ignores a file of the record

`ledger check`, the git hooks and `ledger migrate` report this:

```text
report: git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:7, so no commit holds a file added there; remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml
```

`ledger init` refuses on the same words, and writes nothing:

```text
ledger: git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:7, so no commit holds a file added there
fix: remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml, then ledger init
```

Until you mend it, a page such as `now.md` can stay out of every commit, and git says nothing.

## Cause: a rule in an ignore file

Git skips any file it doesn't track that a rule ignores. The report names the rule, then the file and line that set it. That file is one of these:

- a `.gitignore`, at the root or in a folder;
- `.git/info/exclude`, which stays on your machine;
- your own excludes file, which git's `core.excludesFile` names.

Ledger names only what it reads, and only what git doesn't track:

- the `.ledger/` folder, even if git tracks the files in it, because git skips the next file added there;
- `.ledger.toml`, the log, and the Markdown files in `.ledger/`;
- for `ledger init`, each file and folder it is about to write.

Any other file in `.ledger/` is your own, so Ledger says nothing of it. That includes any file whose name starts with a dot, such as a `.DS_Store` or an editor's `.#now.md`. If one rule ignores several files, the report counts them and names one.

## Fix: remove or narrow the rule

Open the file the report names, at the line it gives. Delete the rule, or change it so it matches nothing in `.ledger/` or `.ledger.toml`.

```sh
# Show the rule, and where it is set
git check-ignore -v .ledger/
```

```text
.git/info/exclude:7:/.ledger/	.ledger/
```

Then run `ledger check` again. Once the rule is gone, the report goes too. If `ledger init` refused, run it again.

Don't force the file in with `git add -f`. The rule stays, so git skips the next file added there all the same.

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [`ledger check`: hold the record to its rules](../commands/check.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

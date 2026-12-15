# A pages entry matches no file

Each check reports an entry in `pages` that matches no file, and the commit still goes through:

```console
$ git commit -m "Check the design doc"
report: .ledger.toml: pages entry "docs/design.md" matches no file, so it checks nothing: name a file there is, or take the entry out
```

## Cause: the entry names nothing to check

`pages` in `.ledger.toml` lists further files to check, beyond the pages every project has in `.ledger/`. An entry is a path, or a pattern whose `*` matches files in one folder, not below it:

```toml
pages = ["CLAUDE.md", "docs/*.md"]
```

An entry that matches no file would turn the check off without a word. So Ledger reports it at every check until you fix it. A commit is checked by what it holds, not by the working tree.

## Fix: match the file, or take the entry out

If the file exists but isn't staged, the report says so and names the command:

```text
report: .ledger.toml: pages entry "docs/design.md" matches no file in the index, though it matches docs/design.md in the working tree: git add docs/design.md
```

The report names its reason after the entry:

| The report says | Fix |
|---|---|
| `matches no file in the index, though` | `git add` the files it names |
| `is ignored by git` | Stop ignoring the file, or take the entry out |
| `lies through a linked folder, where git doesn't look` | Name the file by its real path |
| `lies inside a submodule, where git doesn't look` | Take the entry out; Ledger checks no submodule |
| `holds nothing git would commit` | Add a file to the folder, or name a file |
| `matches no file, so it checks nothing` | Fix the path, or take the entry out |

An entry may name files under `.ledger/`, such as `.ledger/architecture.md`. It can't name `.ledger.toml` or the log.

## Related

- [Settings: what `.ledger.toml` holds](../settings.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)

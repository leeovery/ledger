# Settings: what `.ledger.toml` holds

`.ledger.toml` sits at the root of your repository and holds six settings. Only `format` and `owner` are required, and `ledger init` writes both. You add the rest by hand if you need them.

```toml
format = 1
owner = "Sam"
people = ["Dana"]
pages = ["CLAUDE.md", "docs/*.md"]
frozen = [".ledger/history/"]
page_limit = 500
```

With this file, `ledger check` holds `CLAUDE.md` and each Markdown file in `docs/` to the record, beside the three pages every project has. Dana can make decisions and answer questions. The files in `.ledger/history/` never change once committed.

## Every key

| Key | What it holds | Default |
|---|---|---|
| `format` | The format the record is in, a whole number from 1. `ledger migrate` moves it on | Required |
| `owner` | The person whose agreement Claude's calls wait on, and who answers questions | Required |
| `people` | Others who decide or answer. Claude is always one, unnamed | None |
| `pages` | Further pages to check, each a path or a pattern | None |
| `frozen` | Files, or folders of them, that never change once committed | None |
| `page_limit` | The lines a page may run to before `ledger check` reports it | `800` |

`ledger init` writes `owner` from `--owner`. Without that flag, it takes the first word of your `user.name` in git. Paths in `.ledger.toml` start at the root of the repository. Paths inside the record start inside `.ledger/`, which [Entries: every field `ledger add` takes](entries.md) covers.

## Who may decide

Every entry names in `by` the owner, Claude, or one of `people`. If you take a name out of `people`, `ledger check` refuses each entry by that person. Whose decision an entry is, and who agrees one, are set out in two docs:

- [Recording: what settles today is written down today](recording.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)

## Pages and patterns

`.ledger/product.md`, `plan.md` and `glossary.md` are always pages. Each entry in `pages` adds more:

- a path names one file, such as `CLAUDE.md`;
- a `*` stands for any run of characters within one name, so `docs/*.md` matches `docs/billing.md` but not `docs/old/billing.md`;
- there is no `**`, and a pattern never crosses a `/`;
- an entry may name files under `.ledger/`, such as `.ledger/spec.md`;
- a file two entries reach is checked once.

An entry that matches no file is refused, because it would turn a check off without a word:

```text
.ledger.toml: pages entry "notes/*.md" matches no file, so it checks nothing: name a file there is, or take the entry out
```

## Linked pages

A page can be a symbolic link, such as `CLAUDE.md` linked to `AGENTS.md`. Ledger reads it through its target, following a chain of links as git stores them. It follows a link only to a file held in what it checks: the working tree, the next commit, or the commit you name. Any other link is reported and not checked:

```text
report: docs/readme.md: links to README.md, which isn't there, so it isn't checked
```

A link never refuses a commit. Ledger reports a link that leads:

- to a file not yet added;
- into a submodule, or through a linked folder;
- to a folder;
- outside the repository;
- nowhere;
- through a chain of more than eight links.

## Frozen files

A frozen file is one you keep for its history, such as notes brought over from before Ledger. Once committed, `ledger check` refuses any change to it. An entry can name a heading in a frozen file in `said`, if the file is under `.ledger/`. [Entries: every field `ledger add` takes](entries.md) shows the form.

## What's refused

Ledger reads `.ledger.toml` before anything else, and refuses to run if a setting is wrong. It names every problem at once, one a line.

| If `.ledger.toml` has | Then |
|---|---|
| A key not in the table above | Refused as an unknown setting |
| No `format`, or one below 1 | Refused |
| A `format` newer than this Ledger | Refused, with the fix to upgrade Ledger |
| No `owner`, or an empty one | Refused |
| An empty name in `people` | Refused |
| A path in `pages` or `frozen` outside the repository, or absolute | Refused |
| A `page_limit` below 1 | Refused |
| `.ledger.toml` or the log in `pages` | Refused: neither is a page |
| A `pages` entry matching no file | Refused by `ledger check` |

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [Formats: the record keeps up with Ledger](formats.md)

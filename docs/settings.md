# Settings: what `.ledger.toml` holds

`.ledger.toml` sits at the root of your repository and holds five settings. Only `format` is required, and `ledger init` writes it. `ledger encrypt on` writes `encrypt`. You add the rest by hand if you need them. The people, contacts and services live apart, in `.ledger/people.toml`.

```toml
format = 10
pages = ["CLAUDE.md", "docs/*.md"]
frozen = [".ledger/history/"]
page_limits = { ".ledger/product.md" = 340 }
```

With this file, `ledger check` holds `CLAUDE.md` and each Markdown file in `docs/` to the record, beside the pages every project has. The files in `.ledger/history/` never change once committed. `product.md` may run to 340 lines before Ledger reports it.

## Every key

| Key | What it holds | Default |
|---|---|---|
| `format` | The format the record is in, a whole number from 1. `ledger migrate` moves it on | Required |
| `pages` | Further pages to check, each a path or a pattern | None |
| `frozen` | Files, or folders of them, that never change once committed | None |
| `page_limits` | The lines a page may run to before Ledger reports it, by page | `now.md` 40, other pages Ledger keeps 300, the rest none |
| `encrypt` | Whether git keeps the record encrypted, each line on its own, from format 5 | `false` |

Paths in `.ledger.toml` start at the root of the repository. Paths inside the record start inside `.ledger/`, which [Entries: every field `ledger add` takes](entries.md) covers.

## People in people.toml

`.ledger/people.toml` lists three kinds of name, each with an id, on a line of its own with a blank line after it:

- the people, who use Ledger;
- the contacts, who don't;
- the services, such as a check on GitHub, which hold access to an encrypted record without being people.

```toml
people = [
  { id = "p545sb", name = "Sam" },

  { id = "p57dyh", name = "Dana" },

]

contacts = [
  { id = "c5ax4c", name = "counsel" },

]

services = [
  { id = "s52nvw", name = "Nightly audit" },

]
```

`ledger init` writes the first person, `ledger join` adds each person after, and `ledger contact add` adds a contact. `ledger service add` adds a service. A name belongs to one line only: a person, a contact and a service never share one. The file stays plain in an encrypted record, so a machine with no key can still join. To rename someone, change their name: Ledger prints the current name everywhere, history included.

A person who has left keeps their line, with one more field, `left`, the day they left. `ledger leave` writes it, as `left = 2026-12-17`, a TOML date with no quotes. Ledger then prints them as `Dana (left)`. Only people leave, so a contact with `left` is refused. [`ledger leave`: mark someone as having left the project](commands/leave.md) covers the rest.

A service taken out keeps its line too, with `removed`, the day it was taken out. `ledger service remove` writes it, as `removed = 2026-12-17`. `ledger service add` with its name brings the line back, with the same id, and takes `removed` off. Only services are removed, so a person or a contact with `removed` is refused, and so is a service with `left`. [`ledger service`: give a service its own access](commands/service.md) covers the rest.

Git merges `people.toml` by union, as it does the log. The blank lines keep each change whole, so two joins on one day both stay, and so do two renames, or a rename and a join. Every write Ledger makes to the file writes all of it in this layout. Union has three edges:

- One person changed on two branches, such as renamed two ways, is listed twice. Every command refuses it until you keep the line with the name they go by now:

```text
ledger: .ledger/people.toml: p545sb is listed twice, as Sammy and Samira: keep the line with the name they go by now
```

- If either line carries `left`, keep one line holding both: the name they go by now, and `left` with the earlier day. A rename on one branch and a leaving on another give this, and so do two leavings on different days. Dropping `left` would undo the leaving. A service with `removed` gets the same mend:

```text
ledger: .ledger/people.toml: p57dyh is listed twice, as Dana and Danielle: keep one line, with the name they go by now and left = 2026-12-17, the earlier day they left
```

- Two lines added on two branches sit together, with no blank line between, until Ledger next writes the file, such as at the next join or contact. A rename of each of them on two more branches in that time lists both twice.

No line ever leaves `people.toml`, because a line taken out would come back in a merge by union. `ledger check` refuses any id the record uses that the file doesn't list, wherever the record uses it. Its fix is to put the line back as it was, with `left` if they had left. If they hadn't, run `ledger leave` with their id once it is back. [Several people: one record, each with sessions of their own](people.md) shows how people join and leave.

## Pages and patterns

Every project has these pages, with no setting:

- `.ledger/product.md`, `now.md` and `glossary.md`;
- `.ledger/roadmap.md`, if there is one;
- each Markdown file in `.ledger/product/`, a page for each area that outgrows `product.md`;
- each Markdown file in `.ledger/specs/`, a live spec.

`.ledger/specs/built/` is frozen in every project, so a built spec isn't a page. Each entry in `pages` adds more pages:

- a path names one file, such as `CLAUDE.md`;
- a `*` stands for any run of characters within one name, so `docs/*.md` matches `docs/billing.md` but not `docs/old/billing.md`;
- there is no `**`, and a pattern never crosses a `/`;
- an entry may name files under `.ledger/`, such as `.ledger/architecture.md`;
- a file two entries reach is checked once.

The check holds a doc in `pages` only to the ids it cites, never to whether it is current. So a doc resting on decisions cites them. If a decision is replaced later, the check names the lines of the doc that cite it.

An entry that matches no file is reported at every check, because it would turn a check off without a word:

```text
report: .ledger.toml: pages entry "notes/*.md" matches no file, so it checks nothing: name a file there is, or take the entry out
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

## Page limits

Each page Ledger keeps has a limit in lines, so none grows too long for Claude to read whole:

| Page | Default limit |
|---|---|
| `.ledger/now.md` | 40 lines |
| `product.md`, `glossary.md`, `roadmap.md` and each area page | 300 lines |
| A live spec | None |
| A doc that `pages` registers | None |

A doc of your own has no limit, because its shape is yours. `page_limits` sets a limit for any page, by its path from the root of the repository:

```toml
page_limits = { ".ledger/now.md" = 60 }
```

A page past its limit is reported, never refused. The report is for Claude, who shortens the page or raises its limit, and never raises it with you. A limit on a file that isn't a page does nothing.

Format 1 had one `page_limit` for every page. `ledger migrate` moves it into `page_limits`, as the limit of `product.md`. From format 2, `page_limit` is refused.

## Frozen files

A frozen file is one you keep for its history, such as notes brought over from before Ledger. Once committed, `ledger check` refuses any change to it, or its deletion. An entry can name a heading in a frozen file in `said`, if the file is under `.ledger/`. [Entries: every field `ledger add` takes](entries.md) shows the form.

A tidy moves the docs a newer one replaced into a history folder, and lists the folder in `frozen`. [Tidying: every doc in its place, in one pass](tidying.md) shows how.

### Changing a frozen file on purpose

Sometimes a frozen file needs changing, such as a doc filed in history by mistake. A commit that changes one is refused, and the refusal points to the way through:

```text
.ledger/history/plans/v1.md:2: changes what HEAD holds: a frozen file never changes once committed; put HEAD's text back; to change it on purpose, with the person's go, see ledger agent
```

Claude does it only once you agree, in three steps:

1. In one commit, change the file and drop its path from `frozen`, then push.
2. Once the default branch holds that commit, here and on the remote, put the path back in a commit of its own.
3. Say why in the session file of the day.

The path waits for the default branch because the check also compares a frozen file with the copy on the default branch. If the path goes back any sooner, the commit is refused.

These steps don't reach a built spec: Ledger freezes it whatever `frozen` says, so it never changes, and later decisions replace its decisions.

## Encrypting the record

With `encrypt = true`, git stores every line of the record encrypted, and any machine with a key keeps it plain on disk. You turn it on with `ledger encrypt on`, never by hand, because the command does more than set the line:

- it makes the record's project key;
- it encrypts that key for your own key, in `.ledger/access/`;
- it adds lines to `.ledger/.gitattributes` that send the record through Ledger's filter;
- it stages the record again, encrypted, for you to commit.

`encrypt` needs the format this Ledger writes. If the record is at an older format, run `ledger migrate` first. `ledger encrypt off` sets it back to `false`. [Encryption: a private record in a public repository](encryption.md) shows the whole path, from your first key to giving a teammate access.

## What's refused

Ledger reads `.ledger.toml` before anything else, and refuses to run if a setting is wrong. It names every problem at once, one a line.

| If `.ledger.toml` has | Then |
|---|---|
| A key not in the table above | Refused as an unknown setting |
| No `format`, or one below 1 | Refused |
| A `format` newer than this Ledger | Refused, with the fix to upgrade Ledger |
| `owner` or `people`, from format 7 | Refused: `people.toml` lists them |
| A path in `pages`, `frozen` or `page_limits` outside the repository, or absolute | Refused |
| A limit in `page_limits` below 1 | Refused |
| `page_limit`, from format 2 | Refused, with the fix to use `page_limits` |
| `.ledger.toml` or the log in `pages` | Refused: neither is a page |
| A `pages` entry matching no file | Reported by `ledger check`, never refused |

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [Formats: the record keeps up with Ledger](formats.md)

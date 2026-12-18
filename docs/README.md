# Ledger's docs

Each doc covers one job. Start with setting up and the record, then read the feature you need, and look the details up in the reference.

## Start here

- [`ledger setup`: Claude sets your project up for Ledger](commands/setup.md): the prompt you paste into Claude Code, and what Claude does with it.
- [The record: every decision kept, with who and why](the-record.md): the four kinds of entry, and the files Ledger keeps them in.
- [Recording: what settles today is written down today](recording.md): how Claude records each point as it settles, and whose decision it is.

## The features

- [Claude's calls: see what Claude decided without you](claudes-calls.md): which decisions Claude made by itself, and how you agree them.
- [Session start: Claude begins where you left off](session-start.md): what Claude reads before your first word, and what it tells Claude.
- [Checks: a broken record never reaches a commit](checks.md): what Ledger refuses before a commit, merge or push, and what it only reports.
- [Branches: design apart, then merge as usual](branches.md): how a design branch merges or rebases, and how to mend a clash.
- [Pull requests: checked on GitHub as on your machine](pull-requests.md): how GitHub runs the same check on each pull request, encrypted record or not.
- [Specs: build from a document you signed off](specs.md): when Claude writes a spec, how you sign it off, and where it goes once built.
- [Several people: one record, each with sessions of their own](people.md): how a teammate joins, who is at the keyboard, and contacts outside Ledger.
- [Encryption: a private record in a public repository](encryption.md): how to keep the record encrypted in git, and give a teammate access.
- [Tidying: every doc in its place, in one pass](tidying.md): how Claude sorts a project's existing docs, and what you agree before anything moves.

## Reference

- [Commands: every `ledger` command, by job](commands.md): the 22 commands, each with a doc of its own.
- [Settings: what `.ledger.toml` holds](settings.md): the five settings, the one that's required, and the people in `people.toml`.
- [Entries: every field `ledger add` takes](entries.md): the fields of each entry type, and what `ledger add` refuses.
- [Formats: the record keeps up with Ledger](formats.md): what the format number means, and when to run `ledger migrate`.

## Look things up

- [Troubleshooting: what a refusal or report means](troubleshooting.md): each refusal and report, with a doc on how to clear it.
- [Glossary](glossary.md): each of Ledger's terms, defined once.

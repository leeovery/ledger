# Commands: every `ledger` command, by job

Ledger has 22 commands. Claude runs most of them as you talk, and you can run any of them yourself. Each links to a short doc with its flags, exit codes and an example.

```sh
# List the commands
ledger --help

# Show one command's flags
ledger list --help
```

## Recording

- [`ledger add`: append one entry to the log](commands/add.md)

## Reading

- [`ledger show`: one entry and what became of it](commands/show.md)
- [`ledger overview`: every area at a glance](commands/overview.md)
- [`ledger area`: what stands in one area](commands/area.md)
- [`ledger list`: entries filtered by what you need](commands/list.md)
- [`ledger search`: find an entry by its words](commands/search.md)
- [`ledger affected`: what rests on a replaced or withdrawn entry](commands/affected.md)
- [`ledger refs`: where each cited id stands](commands/refs.md)

## Checking

- [`ledger check`: hold the record to its rules](commands/check.md)
- [`ledger github`: check each pull request on GitHub](commands/github.md)

## Setting up

You paste the setup prompt into Claude Code, and Claude follows `ledger setup`, which has it run `ledger init`. You run `ledger init` yourself only to set up by hand.

- [`ledger setup`: Claude sets your project up for Ledger](commands/setup.md)
- [`ledger init`: set a repository up for Ledger](commands/init.md)
- [`ledger migrate`: bring the record to this format](commands/migrate.md)

## People

Claude runs `ledger join` for you at your first session in a project someone else set up, and `ledger contact add` once you confirm a name. `ledger leave` marks someone who stops working on the design.

- [`ledger join`: join a project as the person at the keyboard](commands/join.md)
- [`ledger contact`: add someone outside Ledger](commands/contact.md)
- [`ledger leave`: mark someone as having left the project](commands/leave.md)

## Encrypting

- [`ledger key`: make the key that opens encrypted records](commands/key.md)
- [`ledger encrypt`: keep the record encrypted in git](commands/encrypt.md)
- [`ledger access`: choose who can read the record](commands/access.md)
- [`ledger service`: give a service its own access](commands/service.md)

Git runs one more, `ledger filter`, to seal and open the lines of an encrypted record. You never run it yourself, so it has no doc, and `ledger --help` leaves it out.

## Claude's side

- [`ledger agent`: what Claude reads at each session start](commands/agent.md)
- [`ledger hook`: what Ledger's git and Claude Code hooks run](commands/hook.md)

## Exit codes and errors

Every command exits with one of these codes:

| Code | Means |
|---|---|
| 0 | Done |
| 1 | Failed or refused |
| 2 | A command line it can't act on, such as an unknown kind, or the guard blocked a tool |
| 130 | Interrupted |

Without `--json`, an error goes to standard error. Each line of it starts `ledger:`, then any fix follows on a line starting `fix:`. Here `.ledger.toml` names a format newer than this Ledger knows:

```text
ledger: .ledger.toml: the record is format 11, newer than this Ledger, which knows format 10 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it
fix: upgrade Ledger
```

In a Claude Code conversation that hasn't read the guidance as it now stands, a command ends with a line on standard error telling Claude to run `ledger agent`. [`ledger agent`: what Claude reads at each session start](commands/agent.md) says when.

Every read command prints plain text, or JSON with `--json`. If a command fails with `--json`, it prints the error as JSON on standard output.

In a git repository not set up for Ledger, most commands say so and exit 1, with `ledger setup` as the fix. Only `ledger setup`, `ledger init` and `ledger hook` run there. A hook there has nothing to check, so it passes without a word.

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Entries: every field `ledger add` takes](entries.md)
- [Settings: what `.ledger.toml` holds](settings.md)

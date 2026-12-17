# `ledger service`: give a service its own access

`ledger service add` gives a service, such as a check on GitHub, a key of its own to an encrypted record. A service holds access as a person does, and does nothing else that a person does. Use it when something other than a person needs to read the record.

## Example

```sh
# List the service, and give its public key
# access: KEY holds the public key
ledger service add "GitHub checks" "$KEY"

# Commit what it staged, and share it
git commit -m "Give GitHub checks access"
git push
```

```text
listed GitHub checks among the services in .ledger/people.toml, as s52nvw, and staged it
locked the ring for GitHub checks, in .ledger/access/s52nvw, and staged it
next: commit .ledger/people.toml and .ledger/access/s52nvw, and push
the service opens the record with its private key in LEDGER_KEY, kept wherever it keeps its secrets
```

The command gives the service a new id, such as `s52nvw`, and adds a line for it to `.ledger/people.toml`. It locks the ring for `KEY` in the access file named by that id. It stages both files, and commits nothing.

## Usage

```text
ledger service add NAME KEY
ledger service remove NAME
```

| Command | What it does |
|---|---|
| `add NAME KEY` | Lists the service `NAME`, and encrypts the ring for the public key `KEY` in its access file |
| `remove NAME` | Deletes the access file of `NAME`, adds a new project key, and takes its line out of `people.toml` |

`NAME` is the service, by name or by id. `KEY` is an age post-quantum public key, as `ledger key new` prints it.

| Flag | What it does |
|---|---|
| `--help` | Prints the help of each |

## Making the service's key

The service needs a key of its own, made in a keys folder that no one uses for anything else:

```sh
# Make the key in a folder of its own
XDG_CONFIG_HOME=/tmp/ci ledger key new github
```

The third line it prints is the public key, for `ledger service add`. Store the key file, `/tmp/ci/ledger/keys/github`, whole where the service keeps its secrets. Then delete the folder, so no copy stays on your machine.

## Reading the record as the service

The service sets `LEDGER_KEY` to the whole key file, clones the repository, and runs any `ledger` command. The first one sets up Ledger's filter, and checks the record out again, plain:

```text
ledger: set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/now.md, .ledger/product.md
```

`ledger check` then reads every entry, as on your own machine. [`ledger key`: make the key that opens encrypted records](key.md) covers `LEDGER_KEY`.

## Taking a service out

```sh
# Take the service and its access out
ledger service remove "GitHub checks"
```

```text
removed .ledger/access/s52nvw, the access file of GitHub checks
made the project key ecd8e47f, and locked the ring again for Sam
staged .ledger/access/
took GitHub checks out of the services in .ledger/people.toml, and staged it
next: commit .ledger/people.toml and .ledger/access/, and push
new lines seal with ecd8e47f here at once, and on other machines once it reaches the default branch
```

The new project key leaves the service's key opening nothing recorded after. That key still opens every line sealed before, as a person's does. A service is named in no entry, so its line leaves `people.toml`, unlike a person's. On a record kept plain, the command takes the access file that `ledger encrypt off` kept, and makes no key.

## How a service differs from a person

A service holds access in the same way as a person, and does nothing else:

- `ledger access list` shows it as `GitHub checks (service)`.
- Each command that makes a new project key locks it for the service too, a rotate in a merge among them.
- A service added on one branch while another rotates is a change of access, so the merge waits on a rotate, as a grant does.
- No entry names it, so `ledger add` refuses it in every field that names someone.
- It never joins or leaves, and `ledger.person` holding its id is refused.
- `ledger access add` and `ledger access remove` refuse it, because its access comes and goes with it.

## What it refuses

`ledger service add` refuses before it writes anything:

| If | Then |
|---|---|
| The record isn't encrypted | Refused: a service is there only to hold access |
| The record is locked on this machine | Refused |
| `NAME` is a service already | Refused |
| `NAME` is one of the people or a contact | Refused: a person, a contact and a service never share a name |
| `NAME` is shaped as an id, or is Claude | Refused: no one goes by either |
| `KEY` isn't an age post-quantum public key | Refused |

`ledger service remove` refuses a name or id that no service has. If the name is one of the people, a contact or Claude, it says so. On an encrypted record, it also refuses as `ledger access remove` does: a record locked on this machine, and the last access file.

## Exit codes

| Code | When |
|---|---|
| 0 | Done, and staged |
| 1 | Refused |
| 2 | No name or key given, or a flag it can't read |

## Related

- [`ledger access`: choose who can read the record](access.md)
- [`ledger key`: make the key that opens encrypted records](key.md)
- [Encryption: a private record in a public repository](../encryption.md)

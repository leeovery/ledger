# `ledger service`: give a service its own access

`ledger service add` gives a service, such as a check on GitHub, a key of its own to an encrypted record. A service holds access as a person does, and does nothing else that a person does. Use it when something other than a person needs to read the record.

## Example

```sh
# List the service, and give its public key
# access: KEY holds the public key
ledger service add "Nightly audit" "$KEY"

# Commit what it staged, and share it
git commit -m "Give Nightly audit access"
git push
```

```text
listed Nightly audit among the services in .ledger/people.toml, as s77puk, and staged it
locked the ring for Nightly audit, in .ledger/access/s77puk, and staged it
next: commit .ledger/people.toml and .ledger/access/s77puk, and push
the service opens the record with its private key in LEDGER_KEY, kept wherever it keeps its secrets
```

The command gives the service a new id, such as `s77puk`, and adds a line for it to `.ledger/people.toml`. It locks the ring for `KEY` in the access file named by that id. It stages both files, and commits nothing.

## Usage

```text
ledger service add NAME KEY
ledger service remove NAME
```

| Command | What it does |
|---|---|
| `add NAME KEY` | Lists the service `NAME`, and encrypts the ring for the public key `KEY` in its access file |
| `remove NAME` | Deletes the access file of `NAME`, adds a new project key, and marks its line `removed` |

`NAME` is the service, by name or by id. `KEY` is an age post-quantum public key, as `ledger key new` prints it.

| Flag | What it does |
|---|---|
| `--help` | Prints the help of each |

## Making the service's key

The service needs a key of its own, made in a keys folder that no one uses for anything else:

```sh
# Make the key in a folder of its own
XDG_CONFIG_HOME=/tmp/ci ledger key new audit
```

The third line it prints is the public key, for `ledger service add`. Store the key file, `/tmp/ci/ledger/keys/audit`, whole where the service keeps its secrets. Then delete the folder, so no copy stays on your machine.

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
ledger service remove "Nightly audit"
```

```text
removed .ledger/access/s77puk, the access file of Nightly audit
made the project key 027f6831, and locked the ring again for Sam
staged .ledger/access/
marked Nightly audit as removed, on 2026-12-17, in .ledger/people.toml, and staged it
next: commit .ledger/people.toml and .ledger/access/, and push
new lines seal with 027f6831 here at once, and on other machines once it reaches the default branch
```

The new project key leaves the service's key opening nothing recorded after. Lines sealed before still open for that key, through the old access file in the git history, as for a person. A fresh clone with only that key is locked, because no access file there is for it. On a record kept plain, the command takes the access file that `ledger encrypt off` kept, and makes no key.

A service's line stays in `people.toml`, marked `removed = 2026-12-17`, as a person's line is marked `left` when they leave. The line stays because a line taken out would come back in a merge by union. `ledger check` refuses an access file of a removed service, which a branch cut before the removal can bring back. A rotate in the merge takes that file out.

## Bringing a service back

```sh
# Give the removed service a new key
ledger service add "Nightly audit" "$KEY"
```

```text
brought Nightly audit back among the services in .ledger/people.toml, as s77puk, and staged it
locked the ring for Nightly audit, in .ledger/access/s77puk, and staged it
next: commit .ledger/people.toml and .ledger/access/s77puk, and push
the service opens the record with its private key in LEDGER_KEY, kept wherever it keeps its secrets
```

The service keeps its id, and `removed` comes off the line. While the service stays removed, `ledger service remove` refuses it:

```text
ledger: Nightly audit was removed already, on 2026-12-17
fix: to bring it back, give it a key again with ledger service add 'Nightly audit' KEY
```

## How a service differs from a person

A service holds access in the same way as a person, and does nothing else:

- `ledger access list` shows it as `Nightly audit (service)`. If a merge brings back the access file of a removed service, the list shows `(service, removed)` until it is taken out.
- Every command that makes a new project key locks the key for the service too. So does a rotate in a merge.
- A service added on one branch while another rotates is a change of access, so the merge waits on a rotate, as a grant does.
- No entry names it, so `ledger add` refuses it in every field that names someone.
- It never joins or leaves. `ledger join` refuses a machine whose keys open the access of services only, and `ledger.person` holding its id is refused.
- `ledger access add` and `ledger access remove` refuse it, because its access comes and goes with it. For a removed service, `ledger access add` says to bring it back.
- A service's access file never counts as the last, because the key may live where no one can read it back. `ledger access remove`, `ledger leave` and a rotate in a merge each refuse to leave the people without one.

## What it refuses

`ledger service add` refuses before it writes anything:

| If | Then |
|---|---|
| The record isn't encrypted | Refused: a service is there only to hold access |
| The record is locked on this machine | Refused |
| The person of this machine has left | Refused: they record nothing |
| `NAME` is a service still listed | Refused |
| `NAME` is a removed service | Brought back, with its id |
| `NAME` is one of the people or a contact | Refused: a person, a contact and a service never share a name |
| `NAME` is shaped as an id, or is Claude | Refused: no one goes by either |
| `KEY` isn't an age post-quantum public key | Refused |

`ledger service remove` refuses a name or id that no service has. If the name is one of the people, a contact or Claude, it says so. It refuses a service removed already, and a machine whose person has left. On an encrypted record, it also refuses as `ledger access remove` does:

- a record locked on this machine;
- taking away an access file, if no person would hold one after.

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

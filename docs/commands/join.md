# `ledger join`: join a project as the person at the keyboard

`ledger join` adds you to the people of a project someone else set up, so Claude knows whose session it is. Claude runs it for you at your first session, once the summary says to onboard you.

## Example

```sh
# Claude runs this for Dana, in a fresh clone
ledger join --name Dana
```

```text
added Dana to the people in .ledger/people.toml, as p57dyh, and staged it
next: commit .ledger/people.toml, and push
```

Dana's machine already knew them as `p57dyh`, from another project, so Dana joins under that id. On a machine with no person yet, `ledger join` makes a new id. It then prints a line saying it set `ledger.person` in your global git config. It stages what it wrote and commits nothing. Claude then commits `.ledger/people.toml`, pushes, and runs `ledger agent` again.

## Usage

```text
ledger join --name NAME [--key KEY]
```

| Flag | What it does |
|---|---|
| `--name NAME` | The name you go by, or the id of the person you are. Required |
| `--key KEY` | The key in your keys folder to ask for access with, if it holds several |
| `--help` | Prints the help |

## What it does

Your machine knows you by `ledger.person` in git's config. What `ledger join` does turns on that id:

| If `ledger.person` | And `NAME` | Then |
|---|---|---|
| Isn't set | Is one of the people | The machine takes their id |
| Isn't set | Is someone new | A new person, with a new id the machine takes |
| Is an id the project doesn't know | Is someone new | A new person, with the machine's id |
| Is an id the project doesn't know | Is one of the people | Refused, with the fix |
| Is one of the people | Anything | Says so, and changes nothing |

It sets `ledger.person` in your global git config if none is set there, even if this repository's own git config names you. It never changes one set. A repository's own git config can set another id, which wins in that repository.

If `NAME` is a person already, under another id, `ledger join` refuses:

```text
ledger: Dana is one of the people already, as p57dyh, and this machine's person is p6kmrt, whom the project doesn't know
fix: where you're Dana, run git config ledger.person p57dyh in this repository, so this project knows you by that id; else join under a name of your own
```

It also refuses a name that a contact goes by, because a person, a contact and a service never share a name. It refuses a service by name or id, because a service is never the person at the keyboard. It refuses a name no one can go by, such as Claude, or one shaped as an id. An id is taken only as the id of one of the people:

```text
ledger: p6kmrt is a person's id, and no one of the project's people has it
fix: join with the name you go by, or with your id as .ledger/people.toml lists it
```

## Joining an encrypted record

If the record is encrypted and no key on this machine opens it, `ledger join` also asks for access. It writes a request, `.ledger/access/<your id>.request`, holding the public key of your key. Without a key, it makes one first and prints the public half. Someone with access then grants the request, and the record opens for you once you pull. [Encryption: a private record in a public repository](../encryption.md) shows the whole path.

On a second machine of yours, your access file or request holds the key on your first. `ledger join` sets `ledger.person` here, then refuses until you bring that key:

```text
ledger: Dana has asked for access already, from another machine: .ledger/access/p57dyh.request holds the public key of a key there, and no key here is it
fix: bring that key to this machine, into your keys folder, as each person keeps one key; ledger key list on the other machine names it; this machine knows you as Dana, by ledger.person = p57dyh in git's config, so once the key is here, carry on: the record opens
```

Once the key is in your keys folder, the summary names you at the keyboard, and the record opens.

## Exit codes

| Code | When |
|---|---|
| 0 | Joined, or joined already |
| 1 | Refused |
| 2 | No `--name`, or a flag or argument it can't read |

## Related

- [Several people: one record, each with sessions of their own](../people.md)
- [`ledger contact`: add someone outside Ledger](contact.md)
- [`ledger access`: choose who can read the record](access.md)

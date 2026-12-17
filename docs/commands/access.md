# `ledger access`: choose who can read the record

`ledger access` grants a request for access to an encrypted record, takes access away, and changes the project key. Each command stages what it changed in `.ledger/access/` and commits nothing. Once you commit and push, the change reaches everyone who pulls it.

## Example

Dana cloned the repository and ran `ledger join --name Dana`, which wrote a request holding the public key of Dana's key. Once you pull it, the summary names Dana:

```text
Dana is waiting for access, to grant as ledger agent people says: ledger access add Dana
```

```sh
# Grant Dana's request
ledger access add Dana

# Commit the access file, and share it
git commit -m "Give Dana access" && git push
```

```text
granted Dana's request: renamed .ledger/access/p57dyh.request to .ledger/access/p57dyh, locking the ring for its key, and staged it
next: commit .ledger/access/, and push it: once Dana pulls it, their key opens the record
```

Once Dana pulls the commit, `ledger list` or any command that reads the record opens it on Dana's machine.

## Usage

```text
ledger access add NAME
ledger access add NAME KEY
ledger access remove NAME
ledger access rotate
ledger access list [--json]
```

| Command | What it does |
|---|---|
| `add NAME` | Grants the request of `NAME`: renames it to their access file, and encrypts the ring for its public key |
| `add NAME KEY` | Encrypts the ring for the public key `KEY`, in the access file of `NAME`, who has no request |
| `remove NAME` | Deletes the access file of `NAME`, adds a new project key, and encrypts the ring again for everyone left |
| `rotate` | Adds a new project key, and encrypts the ring again for each access file |
| `list` | Prints each access file and request by name, with its public key |

`NAME` is one of the people, by name, or by id if two people share the name. Each access file is named by that id, and each request by the id and `.request`. A service holds an access file too, named by the id of the service. [`ledger service`: give a service its own access](service.md) adds and removes one.

| Flag | What it does |
|---|---|
| `--json` | With `list`, prints each file's name, public key and `locks_ring` as JSON. `locks_ring` is false for a request, which holds its public key alone |
| `--help` | Prints the help of each |

## Taking access away for a lost key

If someone loses their key, or it leaks, take its access away:

```sh
# Take away the access of Dana's lost key
ledger access remove Dana
```

```text
removed .ledger/access/p57dyh, Dana's access file
made the project key 8bf3616a, and locked the ring again for Sam
staged .ledger/access/
next: if Dana is leaving the project, mark them as having left with ledger leave Dana; then commit .ledger/people.toml and .ledger/access/, and push
new lines seal with 8bf3616a here at once, and on other machines once it reaches the default branch
```

Nothing is encrypted again. Each line keeps the project key it was sealed with until the line changes. So Dana's key still opens every line it opened before. `ledger access rotate` adds a new project key the same way, removing no one.

New lines seal with the new key on your machine at once. On other machines, they do so once the commit reaches the default branch, and they have fetched it.

## Access changed on two branches

If both sides of a merge changed the access files, Ledger refuses the merge until a new project key is made in it. Here, Pat was given access on a branch while Dana left on `main`:

```text
both sides of this merge changed the access files in .ledger/access since they parted, and .ledger/access/p9b2h2 and .ledger/access/p9wpum are as one side holds them, so no ledger access rotate has run in it: without one, someone who has left, or whose access was taken away, can keep the newest project key, and someone given access on one side lacks the other side's; run ledger access rotate, which locks both sides' rings and a new project key for each of the people still on the project, and each service still listed, then commit the merge
```

Run `ledger access rotate`, then commit the merge:

```text
made the project key ea3798f7, and locked it, with both sides' rings, for Sam, Pat
staged .ledger/access/
next: commit the merge, and push
new lines seal with ea3798f7 here at once, and on other machines once it reaches the default branch
```

- The rotate reads both sides from git, so it works even if git stopped on a conflict in the access files.
- Both rings stay, so every line sealed on either side still opens.
- Anyone who left, or whose access was taken, on either side, gets no file and no new key.
- A request gives no access, so it counts on neither side. Two people joining on two branches at once merge as usual.

Merge a branch that changes access with `git merge`, on a machine with Ledger's hooks, one branch at a time. A push of a merge made past the hooks is refused, with how to undo it. A merge made with the merge button on GitHub is caught too, if the check on GitHub is on and required, with branches up to date. [Pull requests: checked on GitHub as on your machine](../pull-requests.md) sets it up.

Ledger doesn't catch these, which most often lock out someone given access, and more rarely leave someone who has left holding the newest key:

- a rebase or a cherry-pick;
- a squash merge of a branch that wasn't up to date;
- a merge made on a host with no check required.

## Pull access changes with a merge

If you committed a change of access and the remote has moved on, bring your branch up to date with a merge, never a rebase:

```sh
# Merge what the remote holds into your branch
git pull --no-rebase
```

A rebase replays your change on top of the remote's. A grant replayed onto a rotate locks the ring from before the rotate, so the person granted can't open what the new key seals. Their summary and `ledger add` say so:

```text
fix: your access opens here, but lacks key 67965541, added on another branch: someone with access runs ledger access rotate, which locks every key they hold for you; once you pull that, the record opens here
```

Anyone with access then runs `ledger access rotate`, commits and pushes. The rotate locks every key in their ring for each person, the missing key included.

## Someone leaving the project

If someone leaves the project, run `ledger leave Dana` instead. It takes their access file and their request, and makes a new project key, as `ledger access remove` does. It also marks their line in `.ledger/people.toml` as having left, so their name stays on what they made. [`ledger leave`: mark someone as having left the project](leave.md) shows it.

Someone who has left holds no access file and no request. If a grant merged from an older branch brings one back, `ledger check` and every command here refuse it. `ledger access remove Dana` then takes it, and a request of theirs too, even on a record kept plain:

```text
removed .ledger/access/p57dyh, Dana's access file
made the project key 7f5a65fc, and locked the ring again for Sam
staged .ledger/access/
next: commit .ledger/access/, and push
new lines seal with 7f5a65fc here at once, and on other machines once it reaches the default branch
```

A line is never taken out of `people.toml` by hand. If one is, every command here refuses the access file still named by their id:

```text
ledger: .ledger/access/p57dyh is an access file of p57dyh, whom .ledger/people.toml doesn't list, and a person's line never leaves it
fix: put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p57dyh; then run the command again
```

## Requests give no access

A request holds a public key and no ring, so it opens nothing. Only `ledger access add NAME` makes it an access file. `ledger access list` marks each request:

```text
Sam age1pq1…
Dana age1pq1… (a request for access, which only ledger access add NAME grants)
```

`ledger access rotate`, `ledger encrypt off` and `ledger encrypt on` leave each request as it is. `ledger access remove NAME` leaves each request but the one of `NAME`, which it takes out. To turn a request down, take it out with `git rm`.

A request beside its person's access file asks for nothing. It can happen if access by key and a join cross on two branches. Every command passes over it, and `ledger check` reports it:

```text
report: .ledger/access/p57dyh.request: asks for access for Dana, who has it in .ledger/access/p57dyh, so it asks for nothing, and is passed over; take the request out with git rm .ledger/access/p57dyh.request
```

`ledger access remove` takes it out with the access file:

```text
removed .ledger/access/p57dyh, Dana's access file, and .ledger/access/p57dyh.request, the request beside it, answered
```

That covers only the request in your checkout. If Dana asked on another branch, that request arrives when the branch merges. Dana then shows as waiting again, until you grant it or take it out with `git rm`.

## Services hold access too

A service, such as a check on GitHub, holds access in an access file named by its id. `ledger access list` marks each one:

```text
Sam age1pq1…
Nightly audit (service) age1pq1…
```

Every new project key is locked for each service too, as for each person. A removed service holds no access. If a merge brings its access file back, the list marks it `(service, removed)` until it is taken out. A service added on one branch while another rotates is a change of access, as a grant is. `ledger access add` and `ledger access remove` refuse a service, because its access comes and goes with it:

```text
ledger: Nightly audit is a service, whose access comes and goes with it
fix: ledger service add NAME KEY lists a service and gives it access, and ledger service remove 'Nightly audit' takes it out, access and all
```

## What it refuses

Every `ledger access` command refuses if the record isn't encrypted, apart from `ledger access remove` of someone who has left. Each also refuses:

- a file in `.ledger/access/` named as no one's access file or request, and a request holding a ring. Such a file may lock the ring for a key, so its fix takes the file out with `git rm`, then makes a new project key with `ledger access rotate`.
- an access file or request named by an id `people.toml` doesn't list, as above.

Those that change access also refuse if the record is locked on this machine:

```text
ledger: the record is locked on this machine: no key here opens an access file in .ledger/access
fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder
```

Access goes only to one of the people. `ledger access add` refuses anyone else, who joins first:

```text
ledger: Pat isn't one of the people, and access is given only to one of them
fix: Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME
```

`ledger access add` refuses these too:

- Claude, a contact or a service;
- someone who has left the project;
- someone with an access file already, because a person keeps one;
- with `KEY`, someone who has asked already, whose request you grant instead;
- without `KEY`, someone who hasn't asked.

`ledger access remove` refuses someone still on the project with no access file, and someone who has left holding neither file. It refuses the people's last access file too, because no one could read the record without it. Neither a request nor a service's access file counts, because a service's key may live where no one can read it back:

```text
ledger: Sam holds the only access file, and taking it away would lock everyone out of the record
fix: give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY
```

## Exit codes

| Code | When |
|---|---|
| 0 | Done, and staged |
| 1 | Refused |
| 2 | A flag or argument it can't read |

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger key`: make the key that opens encrypted records](key.md)
- [`ledger encrypt`: keep the record encrypted in git](encrypt.md)

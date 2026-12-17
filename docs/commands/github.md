# `ledger github`: check each pull request on GitHub

`ledger github on` sets up a check on GitHub that runs `ledger check` on each pull request, and on each push to the default branch. A merge made with the merge button on GitHub is then judged as a merge on your machine is. Use it once a second person joins, and changes come in through pull requests.

## Example

```sh
# Set the check up
ledger github on

# Commit what it staged, and share it
git commit -m "Check pull requests"
git push
```

On an encrypted record, it prints:

```text
listed GitHub checks among the services in .ledger/people.toml, as s5v8tp, and staged it
locked the ring for GitHub checks, in .ledger/access/s5v8tp, and staged it
set the LEDGER_KEY secret of acme/shop to the private key of GitHub checks, which no file holds
wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 0.9.0, and staged it
next: commit .ledger/people.toml, .ledger/access/s5v8tp and .github/workflows/ledger.yml, and push
then make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main requiring the status check ledger
```

The command writes the workflow, `.github/workflows/ledger.yml`, and stages it. On an encrypted record, it also gives the check a key of its own: it lists the service GitHub checks, gives its key access, and stores the key as the repository secret `LEDGER_KEY`. On a plain record, it writes the workflow alone. It commits nothing.

## Usage

```text
ledger github on
ledger github off
```

| Command | What it does |
|---|---|
| `on` | Writes the workflow, and on an encrypted record gives the check a key |
| `off` | Takes the workflow out, removes the service and deletes its secret |

| Flag | What it does |
|---|---|
| `--help` | Prints the help of each |

## What the workflow does

The workflow runs on each pull request, and on each push to the default branch. A pull request is checked at the commit that merging it would make. Each run:

1. checks out the whole history;
2. installs Go, then builds Ledger with `go install`, at the version the workflow names;
3. runs `ledger check --commit HEAD`, with `LEDGER_KEY` from the repository secrets.

The version is named once, on one line:

```yaml
env:
  LEDGER_VERSION: v0.9.0
```

`ledger migrate` rewrites that line to the Ledger that migrated the record, so the check reads the format the record is at.

## Where the key lives

The check keeps its private key only as the repository secret `LEDGER_KEY`:

- `ledger github on` makes the key in memory, and never writes it to a file.
- It hands the key to `gh secret set` on standard input, never on a command line.
- GitHub never shows a secret again, so the key can't be read back.
- Your machine keeps no copy: you open the record with your own key.

So `on` needs the GitHub command line, `gh`, signed in to an account that can change the repository settings.

## Making the check required

A check that isn't required only shows on the pull request. To make GitHub refuse a merge the check fails:

1. Open the repository settings on GitHub, then Rules, then Rulesets.
2. Add a branch ruleset for the default branch.
3. Turn on "Require status checks to pass", and add the check `ledger`.

If GitHub doesn't offer `ledger` to add, let the workflow run once first.

## Running it again

With GitHub checks listed, `ledger github on` rewrites the workflow alone, at this Ledger's version:

```text
wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 0.9.0, and staged it
left GitHub checks and the LEDGER_KEY secret of acme/shop as they are; to give it a new key, run ledger github off, then ledger github on
next: commit .github/workflows/ledger.yml, and push
then make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main requiring the status check ledger
```

To give the check a new key, run `ledger github off`, then `ledger github on`. The new project key that `off` makes leaves the old key opening nothing recorded after. `on` then brings GitHub checks back, with its id kept.

## Turning it off

```sh
# Take the check away
ledger github off
```

```text
took .github/workflows/ledger.yml out, and staged it
removed .ledger/access/s5v8tp, the access file of GitHub checks
made the project key e4aea56f, and locked the ring again for Sam
staged .ledger/access/
marked GitHub checks as removed, on 2026-12-17, in .ledger/people.toml, and staged it
deleted the LEDGER_KEY secret of acme/shop
next: commit .github/workflows/ledger.yml, .ledger/people.toml and .ledger/access/, and push
new lines seal with e4aea56f here at once, and on other machines once it reaches the default branch
```

The service is removed as `ledger service remove` removes it: its line stays, marked `removed`. On a plain record, `off` takes the workflow out alone.

## Pull requests from a fork

GitHub gives a pull request from a fork no secrets, so its check runs with no key. The check reads no entries, and judges only what stays plain:

```text
ledger: the record is locked on this machine, so the check read no entries, and judged only what stays plain: the people file, the access files, the names of the record's files, and access changed on both sides of a merge; .ledger/glossary.md:1 is sealed with key 87c89aaf, which no key here opens
```

It passes if what stays plain passes. An encrypted record checked with no service set up reads the same way.

## What it refuses

Both commands refuse before they write anything:

| If | Then |
|---|---|
| This Ledger is a development build | `on` refuses: no workflow can install it |
| The remote, `origin`, isn't on GitHub | Refused |
| `gh` is missing or not signed in | Refused, if a secret is to be set or deleted |
| The record is locked on this machine | Refused, if the service is to change |
| There's no workflow and no service | `off` refuses: the check is off already |

If GitHub refuses the secret, `on` takes the access it gave back, and writes nothing:

```text
ledger: can't set the LEDGER_KEY secret of acme/shop: gh secret set: HTTP 403: Resource not accessible by integration; so took the access given to GitHub checks back, and nothing is written
fix: check gh can set the repository's secrets, as gh secret list --repo acme/shop shows, then run ledger github on again
```

## Exit codes

| Code | When |
|---|---|
| 0 | Done, and staged |
| 1 | Refused |
| 2 | A flag it can't read |

## Related

- [Pull requests: checked on GitHub as on your machine](../pull-requests.md)
- [`ledger service`: give a service its own access](service.md)
- [`ledger check`: hold the record to its rules](check.md)

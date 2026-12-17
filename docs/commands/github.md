# `ledger github`: check each pull request on GitHub

`ledger github on` sets up a check on GitHub that runs `ledger check` on each pull request, and on each push to the default branch. The check judges every commit each brings. With the check required, a merge commit made with the merge button on GitHub is judged as a merge on your machine is. Use it once a second person joins, and on an encrypted record once they have access.

## Example

```sh
# Set the check up
ledger github on

# Commit what it staged
git commit -m "Check pull requests"

# Share it
git push
```

On an encrypted record, it prints:

```text
listed GitHub checks among the services in .ledger/people.toml, as s5v8tp, and staged it
locked the ring for GitHub checks, in .ledger/access/s5v8tp, and staged it
set the LEDGER_KEY secret of acme/shop to the private key of GitHub checks, which no file holds
wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 0.9.0, and staged it
next: commit .github/workflows/ledger.yml, .ledger/access/s5v8tp and .ledger/people.toml, and push
then, if it isn't required yet, make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main that requires the status check ledger to pass, with branches up to date before merging
```

The command writes the workflow, `.github/workflows/ledger.yml`, and stages it. On an encrypted record, it also gives the check a key of its own:

- it lists the service GitHub checks in `.ledger/people.toml`;
- it gives the key of GitHub checks access;
- it stores the private key as the repository secret `LEDGER_KEY`.

On a plain record, it writes the workflow alone. It commits nothing. The commit line names what is staged under `.ledger/`, and the workflow, as git lists them. If nothing is staged there, it gives no commit line.

If you turn encryption on after setting the check up, `ledger encrypt on` says to run `ledger github on` again. Until then, the check has no key, and reads no entries.

## Usage

```text
ledger github on [--repo OWNER/NAME]
ledger github off [--repo OWNER/NAME]
```

| Command | What it does |
|---|---|
| `on` | Writes the workflow, and on an encrypted record gives the check a key |
| `off` | Takes the workflow out, removes the service and deletes its secret |

| Flag | What it does |
|---|---|
| `--repo OWNER/NAME` | Names the repository on GitHub, if `origin` doesn't |
| `--help` | Prints the help of each |

Both commands read the repository from the remote `origin`, as it is set and as git reads it. Ledger takes whichever reading names GitHub, over https, http or ssh. If `origin` reaches GitHub through an ssh host alias, such as `git@github-work:acme/shop.git`, name the repository with `--repo acme/shop`. If `--repo` names another repository than `origin` does on GitHub, the first line says so.

The workflow checks pushes to the branch that the `origin` HEAD names, if this clone holds that branch. Otherwise `on` asks `origin`. So if GitHub renamed `master` to `main`, the workflow checks `main`.

## What the workflow does

The workflow runs on each pull request, and on each push to the default branch. A pull request is checked at the commit that merging it would make. Each run:

1. checks out the whole history, keeping no credentials;
2. installs Go with no cache, then builds Ledger with `go install` at the version the workflow names;
3. runs `ledger check --commit HEAD --since BASE`, with `LEDGER_KEY` from the repository secrets.

On a pull request, `BASE` is `HEAD^1`: the commit GitHub merged the pull request onto. On a push, it is the commit the push replaced. So the check judges every commit the pull request or the push brings, as pre-push does on your machine. The workflow reads the repository and changes nothing in it.

If the clone doesn't hold `BASE`, as after a push forced over the default branch, the check judges `HEAD` alone. It says so in a notice, and exits by what it finds at `HEAD`.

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

So `on` needs the GitHub command line, `gh`, signed in as someone who can set the repository secrets. On an encrypted record, it also needs a machine whose key opens the record, because it changes access.

## Making the check required

A check that isn't required only shows on the pull request. To make GitHub refuse a merge the check fails:

1. Open the repository settings on GitHub, then Rules, then Rulesets.
2. Add a branch ruleset for the default branch.
3. Turn on "Require status checks to pass", and add the check `ledger`.
4. Turn on "Require branches to be up to date before merging".

If GitHub doesn't offer `ledger` to add, let the workflow run once first.

A squash merge or a rebase merge on GitHub makes a commit the check never judged. With branches up to date, each branch takes in the default branch first, and the check judges that merge.

On GitHub Free, rulesets and protected branches reach only public repositories, as the GitHub docs on rulesets say. A private repository needs GitHub Pro, Team or Enterprise Cloud for the check to be required.

## Running it again

With GitHub checks listed, `ledger github on` rewrites the workflow alone, at the version of this Ledger. If nothing changed, nothing is staged:

```text
wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 0.9.0, and staged it
left GitHub checks and the LEDGER_KEY secret of acme/shop as they are; to give it a new key, run ledger github off, then ledger github on
if it isn't required yet, make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main that requires the status check ledger to pass, with branches up to date before merging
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
next: commit .github/workflows/ledger.yml, .ledger/access/p8nbdy, .ledger/access/s5v8tp and .ledger/people.toml, and push
new lines seal with e4aea56f here at once, and on other machines once it reaches the default branch
then, if it is required, take the check out: on GitHub, in the settings of acme/shop, under Rules, take the status check ledger out of the ruleset for main, or every pull request after waits on a check that never reports
```

The service is removed as `ledger service remove` removes it: its line stays, marked `removed`. If that leaves `.github/workflows/` empty, `off` removes it, and `.github/` too if that is empty. Last, take `ledger` out of the required checks on GitHub, as the last line of the output says.

On a plain record, `off` takes the workflow out alone. It needs no `origin` on GitHub then: if `origin` names none, the last line names no repository.

GitHub answers a secret already deleted as it answers a repository `gh` can't see. So `off` then lists the secrets of the repository. If that works, the secret counts as deleted. If not, `off` says the repository can't be seen, naming `--repo` and `gh auth status` in the fix.

## Pull requests from a fork

GitHub gives a pull request from a fork no secrets, so its check runs with no key. The check reads no entries, and judges only what stays plain:

```text
ledger: the record is locked on this machine, so the check read no entries, and judged only what stays plain: the people file, the access files, the names of the record's files, plain lines, and access changed on both sides of a merge; .ledger/glossary.md:1 is sealed with key 87c89aaf, which no key here opens
```

It passes if what stays plain passes. An encrypted record checked with no service set up reads the same way.

## What it refuses

Both commands refuse these before they write anything:

| If | Then |
|---|---|
| This Ledger is a development build | `on` refuses: no workflow can install it |
| The remote, `origin`, isn't on GitHub | `on` refuses, and `off` if it removes the service |
| No branch is known as the default | `on` refuses, naming `git remote set-head` |
| `gh` is missing or not signed in | Refused, if a secret is to be set or deleted |
| No key here opens the record | Refused, if the service is to change |
| There's no workflow and no service | `off` refuses: the check is off already |

The fix for an `origin` off GitHub names `git remote set-url` and `--repo`. If `origin` can't be asked for its default branch, as when offline, the fix names `git remote set-head origin BRANCH`.

If GitHub refuses the secret, `on` takes back the access it gave, and writes nothing:

```text
ledger: can't set the LEDGER_KEY secret of acme/shop: gh secret set: HTTP 403: Resource not accessible by integration; so took the access given to GitHub checks back, and nothing is written
fix: check gh can set the repository's secrets, as gh secret list --repo acme/shop shows, then run ledger github on again
```

If you stop `on` while it sets the secret, with Ctrl-C or a signal to stop, it takes the access back too:

```text
ledger: interrupted while giving GitHub checks access and setting its secret; so took the access given to GitHub checks back, and nothing is written
fix: run ledger github on again
```

If GitHub refuses to delete the secret, `off` has already taken the workflow out and removed the service. It prints what it did, then the refusal, and exits 1. The fix names `gh secret delete`, and where to delete the secret in the repository settings.

## Exit codes

| Code | When |
|---|---|
| 0 | Done, and staged |
| 1 | Refused, or `off` couldn't delete the secret |
| 2 | A flag it can't read |

## Related

- [Pull requests: checked on GitHub as on your machine](../pull-requests.md)
- [`ledger service`: give a service its own access](service.md)
- [`ledger check`: hold the record to its rules](check.md)

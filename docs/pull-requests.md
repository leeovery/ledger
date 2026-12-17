# Pull requests: checked on GitHub as on your machine

Once a second person joins, changes to the record come in through pull requests, and GitHub merges them with no hooks. `ledger github on` has GitHub run `ledger check` on each pull request, and on each push to the default branch. A merge made with the merge button on GitHub is then judged as one made on your machine.

## Try it

Sam sets the check up once, in a repository whose remote is on GitHub:

```sh
# Write the workflow, and on an encrypted
# record give the check a key of its own
ledger github on

# Commit what it staged, and share it
git commit -m "Check pull requests"
git push
```

On a plain record, `ledger github on` writes the workflow alone:

```text
wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 0.9.0, and staged it
next: commit .github/workflows/ledger.yml, and push
then make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main requiring the status check ledger
```

Then Sam makes the check required, in the repository settings on GitHub, as the last line says. From then on, GitHub refuses a merge that the check fails.

## What happens

- Each pull request shows a check named `ledger`, run on the commit that merging it would make.
- The check refuses what a hook on your machine refuses, such as a rewritten log line or access changed on both sides of a merge.
- A push to the default branch is checked too, so a merge made on GitHub is judged once it lands.
- On an encrypted record, the check opens the record with a key of its own, kept only as the repository secret `LEDGER_KEY`.
- `ledger migrate` keeps the workflow at the Ledger that migrated the record, so the check reads its format.
- `ledger github off` takes the workflow out, removes the service, and deletes the secret.

## Good to know

- Anyone who can change the repository's workflows can use the secret to read the record.
- A pull request from a fork gets no secrets, so its check reads no entries. It judges only what stays plain, such as `.ledger/people.toml`, the access files and the names of the record's files.
- A squash merge made on GitHub is judged when it reaches the default branch, after it is made, not before.
- Each run installs Go and builds Ledger before it checks.

## Reference

| Command | Does |
|---|---|
| `ledger github on` | Writes the workflow, and gives the check a key on an encrypted record |
| `ledger github off` | Takes the workflow, the service and its secret away |
| `ledger check --commit HEAD` | What the workflow runs |

- [`ledger github`: check each pull request on GitHub](commands/github.md)
- [`ledger service`: give a service its own access](commands/service.md)

## Related

- [Checks: a broken record never reaches a commit](checks.md)
- [Branches: design apart, then merge as usual](branches.md)
- [Encryption: a private record in a public repository](encryption.md)

# Pull requests: checked on GitHub as on your machine

Once a second person joins, changes to the record come in through pull requests, and GitHub merges them with no hooks. `ledger github on` has GitHub run `ledger check` on each pull request, and on each push to the default branch. The check judges every commit each brings, so a merge made on GitHub is judged as one made on your machine.

## Try it

You set the check up once, in a repository whose remote is on GitHub:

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
then, if it isn't required yet, make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main that requires the status check ledger to pass, with branches up to date before merging
```

Then you make the check required in the repository settings on GitHub, as the last line says. From then on, GitHub refuses a merge that the check fails.

If the record is encrypted, you run `ledger github on` once the second person has access. You need `gh` signed in as someone who can set the repository secrets.

## What happens

- Each pull request shows a check named `ledger`, run on the commit that merging it would make.
- The check judges every commit the pull request brings. A plain line committed, then taken out again, is still refused.
- It refuses what a hook on your machine refuses, such as a rewritten log line or access changed on both sides of a merge.
- A push to the default branch is checked too, with every commit it brings.
- On an encrypted record, the check opens the record with a key of its own, kept only as the repository secret `LEDGER_KEY`.
- `ledger migrate` keeps the workflow at the Ledger that migrated the record, so the check reads its format.

## Good to know

- On GitHub Free, GitHub makes a check required only in a public repository. A private one needs GitHub Pro, Team or Enterprise Cloud, as the GitHub docs on rulesets say. Without that, the check shows on each pull request, but never blocks a merge.
- A squash merge or a rebase merge makes a commit the check never judged. Requiring branches to be up to date has each branch take in the default branch first, and the check judges that merge. Update a branch with a merge, never a rebase.
- Anyone who can change the repository workflows can use the secret to read the record.
- A pull request from a fork gets no secrets, so its check reads no entries. [`ledger github`](commands/github.md) lists what it still judges.

## Reference

| Command | Does |
|---|---|
| `ledger github on` | Writes the workflow, and gives the check a key on an encrypted record |
| `ledger github off` | Takes the workflow, the service and its secret away |
| `ledger check --commit HEAD --since BASE` | What the workflow runs |

- [`ledger github`: check each pull request on GitHub](commands/github.md)
- [`ledger service`: give a service its own access](commands/service.md)

## Related

- [Checks: a broken record never reaches a commit](checks.md)
- [Branches: design apart, then merge as usual](branches.md)
- [Encryption: a private record in a public repository](encryption.md)

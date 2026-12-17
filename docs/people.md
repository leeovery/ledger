# Several people: one record, each with sessions of their own

Several people can shape one design with Ledger, each in their own Claude Code sessions, as equals. Claude knows who is at the keyboard and talks to them by name. Before anyone changes a decision, Claude says whose it was. You'd want this once a co-founder, a teammate or a client joins the design.

## Try it

Sam set the project up, so Sam is its first person. Dana clones it, and pastes the setup prompt from the README into Claude Code. Dana has used Ledger on another project, so their machine knows them as `p57dyh`. Claude runs `ledger init`, which writes the git hooks a clone lacks. The summary then tells Claude to onboard Dana:

```text
onboard first, as ledger agent people says: this machine's person isn't one of the project's people, as git's config names p57dyh, whom the project doesn't know; ask their name, offering Sam, or someone new, run ledger join --name NAME, commit and push if it says to, then run ledger agent again
```

Claude asks Dana's name, then joins them:

```sh
# Claude runs this for Dana, then commits
# .ledger/people.toml and pushes
ledger join --name Dana
```

```text
added Dana to the people in .ledger/people.toml, as p57dyh, and staged it
next: commit .ledger/people.toml, and push
```

Dana's id stays `p57dyh`, the one their machine already had. On a machine with no person yet, `ledger join` makes a new id, and sets `ledger.person` in the global git config. Dana talks refunds through with Claude, and pushes. Once Sam pulls, the summary at Sam's next session names Dana's file to read:

```text
at the keyboard: Sam
read first: .ledger/now.md, then .ledger/sessions/2026/12/16-p545sb.md, Sam's latest session file, then those others wrote since: .ledger/sessions/2026/12/17-p57dyh.md (Dana)
```

## What happens

- Each person has an id, such as `p57dyh`, with their name as a label that Ledger prints wherever it names them.
- Your machine knows you by `ledger.person` in your global git config, so you keep one id in every project.
- Each person writes a session file of their own each day, `.ledger/sessions/<year>/<month>/<day>-<person id>.md`, so two people's sections never meet.
- The summary lists what waits on the person at the keyboard: the questions for them, and the calls Claude made in their sessions.
- Anyone may change anyone's decision, but Claude brings the change to you first, saying whose it was, such as "Sam made this decision".
- There is no owner, so any person may agree a Claude's call, and the person at the keyboard signs off a spec.
- Claude reads its guidance on joining, access, contacts and leaving in `ledger agent people`, only in a session that needs it.

## Contacts: someone outside Ledger

A contact is someone whose answer or word the record carries but who never uses Ledger, such as counsel or a supplier. When the talk needs one the record doesn't know, Claude confirms the name with you, then runs `ledger contact add counsel`. A question can name a contact to ask, and `ledger list --ask counsel` lists what waits on them:

```text
Q2auf3 2026-12-16, billing, open, for Sam, ask counsel: Must a refund show VAT?
```

An entry recording what counsel said names them in `from`, and `ledger show` prints it as `by Sam, from counsel`.

## Leaving: their name stays on what they made

When someone stops working on the design, `ledger leave Dana` marks their line in `.ledger/people.toml` with the day they left. Ledger then prints them as `Dana (left)`, so every entry they made still names them. No new entry names them, and the summary lists what waits on them, for someone to hand on.

On an encrypted record, `ledger leave` takes their access in the same step, with a new project key. A line is never taken out by hand: `ledger check` refuses every id the record uses that `people.toml` doesn't list. To rename someone, change their name in `people.toml`.

## Good to know

- `.ledger/people.toml` lists each person and contact on a line of their own. Git merges it by union, so two joins on one day both stay, and so do a rename and a join.
- Two lines added on two branches sit together, with no blank line between, until Ledger next writes the file. A rename of each of them on two more branches in that time lists both twice.
- One person renamed two ways on two branches is listed twice. Every command refuses that until you keep the line with the name they go by now.
- In an encrypted record, `ledger join` asks for access.

## Reference

- [`ledger join`: join a project as the person at the keyboard](commands/join.md)
- [`ledger contact`: add someone outside Ledger](commands/contact.md)
- [`ledger leave`: mark someone as having left the project](commands/leave.md)
- [Settings: what `.ledger.toml` holds](settings.md): the people in `people.toml`.
- [Glossary](glossary.md): person, contact and the person at the keyboard.

## Related

- [Recording: what settles today is written down today](recording.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)
- [Encryption: a private record in a public repository](encryption.md)

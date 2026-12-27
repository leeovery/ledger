# Specs: build from a document you signed off

Claude writes a spec when work needs more than its decisions. You sign it off, read or not, and Claude builds from it. Until the work is built, Ledger refuses a commit if the spec cites a decision you've since replaced, so the spec never builds on a changed mind. Each session start shows whether the spec is signed off.

## Try it

This carries on from [Claude's calls: see what Claude decided without you](claudes-calls.md), after the steps in [Recording: what settles today is written down today](recording.md). D5qmcp and D89cwm are in force, Sam has agreed D89cwm, and Q3arcf is open. Sam says to Claude:

```text
Let's build billing.
```

Claude says in a line that billing needs a spec, because it runs across two pull requests. After a fresh agent checks the billing decisions against the code, Claude writes `.ledger/specs/billing.md`:

```markdown
# Billing

One bill a year (D5qmcp), sent as a PDF (D89cwm).

Open: do refunds pro-rate? (Q3arcf)
```

A second fresh agent checks the spec against the decisions and the code. It reports nothing, and Claude says there is nothing to list. Sam replies:

```text
Go ahead, I won't read it.
```

Claude commits the spec, then records the sign-off as D3yg8y. D3yg8y is a decision by Sam that names the spec `billing` in `specs` and gives the commit in `commits`. `ledger agent spec` holds the steps Claude follows.

```sh
# See the live specs, as Claude does at each start
ledger agent | grep -A1 '^live specs'
```

```text
live specs: 1, all below
- .ledger/specs/billing.md: signed off by D3yg8y; cites open Q3arcf
```

Before D3yg8y, the same line read `not signed off`.

```sh
# See which specs cite D5qmcp
ledger show D5qmcp
```

```text
D5qmcp decision, 2026-12-16, by Sam, in billing
said: .ledger/sessions/2026/12/16-p545sb.md#billing
title: Bill yearly
text: Each customer pays once a year.
why: Customers asked for one bill a year.
replaces: D7hdmh
reason: changed-mind

in force
relied on by D89cwm
cited by specs: .ledger/specs/billing.md
```

## What happens

- Before Claude writes a spec, it locks in what you agreed for the work. A fresh agent then reads the decisions in force in each area the spec touches against the code. Each place the code does otherwise is settled first, by a new decision or a fix. A decision not yet built is no disagreement.
- A live spec sits in `.ledger/specs/` and is a page, so a commit is refused while it cites a replaced decision.
- Before you sign off, a fresh agent checks the spec against the decisions and the code. With the spec you get one short list, which your sign-off agrees. If you turn a point down, Claude changes the spec first. The list holds:
  - each decision in force the spec would replace;
  - each thing the product does today that would go;
  - each call Claude made in the spec.
- `ledger show` and `ledger area` name every spec citing an entry, so a decision no spec cites stands out. If Claude finds such a decision built, Claude adds a note giving the commits where the work landed.
- Before the work reaches the default branch, a fresh agent checks the built code against the decisions again. For the last part to land, a decision the spec cites and the code doesn't carry out counts too.
- Once the work is built, Claude moves the spec into `.ledger/specs/built/` with `git mv`. A built spec is frozen, and the sign-off still finds it there.

## Good to know

- Small work, such as a bug fix or a small tweak, gets no spec. The test is whether an agent could build it right from the decisions alone, in one go. Claude says in a line which way it's taking the work, and you can overrule it. Claude writes a spec only if the build needs one of these:
  - an order to build in;
  - what mustn't break;
  - more than one pull request or session.
- Ledger stops at the signed-off spec. How you cut it into tasks and build it is up to you, from "Claude, build this" to a build process of your own.
- If you scrap the work, one decision replaces its decisions and the sign-off. Claude answers each of the work's open questions as dropped, and deletes the line for the work in `now.md`. Claude deletes a live spec, and the scrapping decision gives the last commit that held it, so you can bring it back. A built spec stays.
- A sign-off is a Claude's call only if Claude goes ahead with no word from you.

## Reference

- [`ledger agent`: what Claude reads at each session start](commands/agent.md): the live specs line, and `ledger agent spec`.
- [`ledger show`: one entry and what became of it](commands/show.md)
- [`ledger area`: what stands in one area](commands/area.md)
- [Settings: what `.ledger.toml` holds](settings.md): the pages every project has.
- [Glossary](glossary.md): spec, live spec, built spec and sign-off.

## Related

- [Recording: what settles today is written down today](recording.md)
- [Session start: Claude begins where you left off](session-start.md)
- [Checks: a broken record never reaches a commit](checks.md)

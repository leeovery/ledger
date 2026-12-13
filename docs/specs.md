# Specs: build from a document you signed off

When a piece of work needs more than its decisions, Claude writes a spec that ties them together and cites each by id. You sign it off, read or not, and Ledger hands off that spec. You'd want one when work runs in an order, or across more than one pull request.

## Try it

You tell Claude to build billing, and Claude says in a line that billing needs a spec. This carries on from [Claude's calls: see what Claude decided without you](claudes-calls.md), after the steps in [Recording: what settles today is written down today](recording.md). The log holds D2, Q1 and D3, agreed.

```sh
# Claude writes the spec, citing what it builds
mkdir -p .ledger/specs
cat > .ledger/specs/billing.md <<'EOF'
# Billing

One bill a year (D2), sent as a PDF (D3).

Open: do refunds pro-rate? (Q1)
EOF

# Claude commits it, with a section for today
printf '\n## Billing spec\n' \
  >> .ledger/sessions/2026-12-12.md
git add -A && git commit -m "Billing spec"

# Sam says go ahead, unread. Ledger prints D4.
C=$(git rev-parse --short HEAD)
ledger add <<EOF
{"type": "decision", "by": "Sam",
 "said": "sessions/2026-12-12.md#billing-spec",
 "area": "billing",
 "title": "Sign off specs/billing.md",
 "text": "Agreed at $C, unread.",
 "evidence": ["specs/billing.md"]}
EOF

# See the live specs, as Claude does at each start
ledger agent | grep -A1 '^live specs'
```

```text
live specs: 1, all below
- specs/billing.md: signed off by D4; cites open Q1
```

Before D4, the same line read `not signed off`. To see which specs cite a decision, run `ledger show D2`. Its history now ends:

```text
in force
relied on by D3
cited by specs: specs/billing.md
```

## What happens

- Before Claude writes a spec, a fresh agent reads the decisions in force in each area the spec touches against the code. Each place the code does otherwise is settled first, by a new decision or a fix. A decision not yet built is no disagreement.
- A live spec sits in `.ledger/specs/` and is a page, so a commit is refused while it cites a replaced decision.
- The sign-off is a decision naming the spec in `evidence`, and the commit it was agreed at. It is yours whenever you say go ahead, read or not.
- At each session start, the summary lists each live spec, the decision signing it off, and the open questions it cites.
- `ledger show` and `ledger area` name every spec citing an entry, so a decision no spec cites stands out.
- Once the work is built, Claude moves the spec into `.ledger/specs/built/` with `git mv`. A built spec is frozen, and the sign-off still finds it there.

## Good to know

- Small work gets no spec. Claude builds a bug fix or a small tweak from its one or two decisions, and says so in a line. You can overrule it either way.
- Ledger stops at the signed-off spec. How you cut it into tasks and build it is up to you, from "Claude, build this" to a build process of your own.
- If you scrap the work, one decision replaces its decisions and the sign-off. Claude removes a live spec with `git rm`, and a built spec stays.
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

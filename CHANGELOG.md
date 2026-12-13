# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.0] - 2026-12-13

Settle an affected entry that still holds with a new keep entry, instead of replacing it.

✨ Added
- Keep entries — record that an affected entry still holds and name what it rests on now, and `ledger affected` and the summary stop naming it.
- `ledger show` lists each keep on an entry, and `--json` output includes a `keeps` field.
- "pow" is read as short for piece of work in Claude's practice.

🔧 Changed
- `ledger migrate` now prints what each new format brings and tells Claude to rerun `ledger agent` and reread the practice, and `--json` adds a `brings` field to each migration applied.
- Commands that read a record at an older format now print a notice on stderr to run `ledger migrate`, and the refusal on writes says to migrate now and rerun the command.
- Claude now runs `ledger migrate` as soon as any command names it, then rereads the practice and reruns that command.
- The record format is now 3, and `ledger migrate` moves a format 2 record up by changing only the `format` line.

🐛 Fixed
- `ledger renumber` now refuses a record at an older format up front, before it looks at git.

## [0.2.1] - 2026-12-13

✨ Added
- Optional roadmap page (`.ledger/roadmap.md`) for what you might build, with decided work queued under Next and open possibilities under Later — Ledger checks its citations before each commit like any other page.
- `now.md` now opens with the project's phase, such as shaping, design or build, ahead of its thread lines.

🔧 Changed
- Claude's record-keeping guidance now covers the roadmap and the phase line, and keeps ideas that aren't yet threads out of `now.md`.

## [0.2.0] - 2026-12-13

Specs: Claude writes a spec for larger work, you sign it off, and it is built from that document.

💥 Breaking
- `page_limit` in `.ledger.toml` is refused from format 2 — run `ledger migrate`, which moves it into `page_limits` as the limit of `product.md`.
- `.ledger/plan.md` is now `.ledger/now.md`, and the record moves to format 2 — run `ledger migrate` before anything else can write; it renames the page and names any page or `CLAUDE.md` line still mentioning `plan.md`.

✨ Added
- Specs in `.ledger/specs/` — Claude writes one only when decisions alone aren't enough, you sign it off with a decision naming it in `evidence`, and Ledger refuses a commit while a live spec cites a replaced decision.
- Built specs move into `.ledger/specs/built/` and are frozen — a committed change to one is refused, and a sign-off still finds its spec there.
- `ledger agent spec` prints how Claude audits, writes, signs off, builds and scrapes a spec.
- The session-start summary lists live specs (first ten) with their sign-off and the open questions they cite, and names any pages past their limit.
- `ledger show` and `ledger area` name the specs citing each entry (`cited by specs:`), and their `--json` output gains `specs` and `parts`.
- Open questions that are parts of a larger question are listed under it in `ledger area` and under `parts:` in `ledger show`.
- Notes can now be added to decisions — such as where one was built — and `ledger show` and `ledger search` include them.
- Each Markdown file in `.ledger/product/` and `.ledger/specs/` is now a page checked against the record, so a large area can have a page of its own.
- `page_limits` in `.ledger.toml` sets a limit per page, with defaults of 40 lines for `now.md`, 300 for other pages, and none for live specs.
- `ledger migrate` can now rename and remove files, and checks that the migrated settings still read.

🔧 Changed
- Pages past their limit are reported to Claude to tidy, never raised with you, and the report now reads `past its limit of N`.
- `ledger check` reports a missing `evidence` path only for entries in force — a replaced entry's evidence is history.
- The practice Claude reads at session start now covers migrating, when to write a spec, what each page is for, and page sizes.
- The `ledger setup` guide is rewritten as eleven steps that speak to the person you're working with.
- `ledger init` creates `now.md` instead of `plan.md`, and the default page limit of 800 is gone.

## [0.1.0] - 2026-12-12

Initial release.

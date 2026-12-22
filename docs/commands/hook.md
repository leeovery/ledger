# `ledger hook`: what Ledger's git and Claude Code hooks run

`ledger hook` holds what the three git hooks and the two Claude Code hooks run. The checks live in the binary, so an upgrade reaches every project. You rarely run it yourself: `ledger init` sets up each hook to call it.

## Example

```sh
# Claude Code sends this before an Edit
f="$PWD/.ledger/record.jsonl"
printf '{"tool_name": "Edit",
 "tool_input": {"file_path": "%s"}}' "$f" \
  | ledger hook guard
```

```text
ledger: the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit .ledger/record.jsonl
```

The guard exits 2, which Claude Code reads as a block on the tool, so Claude sees the message and uses `ledger add` instead.

## Usage

```text
ledger hook pre-commit
ledger hook pre-merge-commit
ledger hook pre-push REMOTE URL
ledger hook session-start
ledger hook guard
```

| Flag | What it does |
|---|---|
| `--help` | Prints the help |

## The git hooks

`ledger init` writes each git hook as a config entry in the repository's git config, such as `hook.ledger-pre-push`. Git runs each config entry beside any other hook for that event. If the `ledger` a config entry calls is gone, the hook prints a one-line warning and lets git go on.

| Subcommand | Run by git | What it does |
|---|---|---|
| `pre-commit` | Before a commit | Checks what the next commit holds, as `ledger check --staged` does |
| `pre-merge-commit` | Before a merge commit | The same check |
| `pre-push` | Before a push | Checks each pushed tip, read from standard input, as `ledger check --commit` does |

After an upgrade, a git hook may also print a line telling Claude to read the guidance again. The line stops nothing. [`ledger agent`: what Claude reads at each session start](agent.md) shows the line.

In an encrypted record, the pre-push check also reads every commit the push sends that the remote lacks. A commit that stored a file of the record with a plain line is refused. A later commit that seals the line doesn't help, because history keeps it. The refusal names the first such commit, and how to rewrite it. For the branch you have checked out, it gives the command.

[A plain line is refused at commit or push](../troubleshooting/plain-line-refused.md) has the fix for each case.

The pre-push check also guards the default branch. It refuses a push there that changes text the remote already holds in the log, a session file or a frozen file. So a forced push can't rewrite the record. [Checks: a broken record never reaches a commit](../checks.md) covers the git hooks in full.

## The Claude Code hooks

| Subcommand | Run by Claude Code | What it does |
|---|---|---|
| `session-start` | At each new session, after a `/clear` and after a compaction | Prints the summary and the opening of the practice, then sends Claude to `ledger agent` |
| `guard` | Before Edit, Write, MultiEdit and NotebookEdit | Refuses a tool that would write `.ledger/record.jsonl` |

The guard lets an edit through while the log is being mended by hand: during a rebase or a merge, or while two entries hold one id. In a git repository not set up for Ledger, `session-start` prints nothing.

## Exit codes

| Code | When |
|---|---|
| 0 | Passed, or nothing to check |
| 1 | A git hook found a problem, so git stops |
| 2 | The guard blocked the tool, or an argument is missing |

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [Session start: Claude begins where you left off](../session-start.md)
- [`ledger check`: hold the record to its rules](check.md)
- [The guard refuses an edit of the log](../troubleshooting/guard-refuses-edit.md)

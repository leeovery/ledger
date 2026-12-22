package agent

// Merge is how Claude mends what a merge or rebase left Ledger refusing,
// spoken to the person at the keyboard, person, or, where person is "", as
// no one the record knows, as ledger agent merge prints it.
func Merge(person string) string { return spoken(merge, person) }

// merge is written for Claude, who reads it only when ledger check or a git
// hook refuses what a merge or rebase left, as the practice says.
const merge = `# When a merge or rebase is refused

- Two entries with one id, one from each side, are a clash: ` + "`ledger check`" + ` and the git hooks refuse it, naming both lines. Mend it by hand, in the merge or once the rebase has finished: give the entry the default branch doesn't hold a new id the log doesn't hold, shaped as the refusal says, and change its branch's mentions of it in the log and the pages. Leave each session file's lines as they are. The guard lets the edit through while the clash stands. An id never changes otherwise.
- A clash the default branch already holds, as one that reached it past the hooks, is refused with steps of its own. Follow them: the mend's commit and push need --no-verify, because it changes what the default branch holds.
- Where git's union merge or a replayed commit repeats a section of a session file, ` + "`ledger check`" + ` refuses its heading used again. Delete the later copy, from its heading to the next.
`

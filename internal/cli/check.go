package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/project"
)

// errRefused is a check that found a problem, which it has already shown.
var errRefused = errors.New("the check found a problem")

func newCheckCommand(deps Deps) *cobra.Command {
	var (
		flags  checkFlags
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "check [--staged | --commit REV [--since BASE]]",
		Short: "Check the record, its session files and its pages",
		Long: "Check the record: the log replays, nothing committed is changed or removed, each id named exists, and the " +
			"pages cite only what is in force or open. It checks the working tree; with --staged, what the next commit " +
			"holds; with --commit, a commit, each by the .ledger.toml it holds, and passing one that holds none. The working tree " +
			"or the index at a format older than this Ledger writes is refused, saying to run ledger migrate, unless the record is locked on this machine; " +
			"a commit at an older format, and each commit a check keeps, is read through the migrations, in memory, and never refused as older. " +
			"Lines of the log from before format 7, which name a person by name, in by, for, agreed or a session file's section, a question for no one, " +
			"Claude's entry with no one in with, a session file's heading by its path, or a spec or a session file by its path in evidence, are refused once wherever they sit, " +
			"as a merge, a squash, a rebase, a cherry-pick or a stash of a branch that never migrated brings them, saying how to undo what brought them " +
			"and bring them in again once migrated; every other command that reads the log, and ledger add, refuses them the same way. Where that " +
			".ledger.toml keeps the record encrypted, it refuses a file under .ledger/ that git stored with a line left plain, " +
			"as a machine without Ledger's filter stores it. With --since, it checks too every commit REV holds that BASE doesn't, as pre-push checks the commits it sends: " +
			"on an encrypted record, it refuses the first that stored a line plain, and the first merge among them, REV aside, whose sides both changed the access files with no rotate run in it; " +
			"a BASE of zeros, as GitHub gives for a branch pushed new, checks REV alone. Where the record is locked on this machine, as on a check run with no key, it reads no entries, " +
			"and says so, naming the first line no key here opens, and judges only what stays plain: the people file, the access files and requests, the names of the record's files, " +
			"plain lines, and access changed on both sides of a merge. Where GITHUB_ACTIONS is true, it reports no git hooks off, as GitHub runs none. It prints " +
			"each problem and exits 1 if there is one, and reports without failing a page past its limit, a heading, " +
			"the evidence path of an entry in force or a research report the log names that isn't there, which ledger add " +
			"refuses as a line is written (evidence is looked for where the record's moved entries say it is now, and where git saw " +
			"its file renamed, the report names the new path and the moved entry to add), a research report a page cites that isn't there, a pages entry in .ledger.toml " +
			"that matches no file, the log, a Markdown file of the record, .ledger.toml or the .ledger/ folder that git ignores, once for each rule, and git hooks not turned on, but on GitHub Actions. A replaced entry's evidence is history, so its files may go.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags.commitGiven = cmd.Flags().Changed("commit")
			flags.sinceGiven = cmd.Flags().Changed("since")
			subject, err := flags.subject()
			if err != nil {
				return usageError{err}
			}
			open := deps.Open
			if subject.FromGit() {
				open = deps.Locate
			}
			p, err := open(cmd.Context())
			if err != nil {
				return err
			}
			result, err := checker(deps, p).Check(cmd.Context(), p, subject)
			if err != nil {
				return err
			}
			if result.Lock.Locked() {
				sayNotice(deps.Err, olderLocked(p))
				sayNotice(deps.Err, checkedLocked(result.Lock))
			}
			if result.UnheldBase != "" {
				sayNotice(deps.Err, fmt.Sprintf("--since %s names no commit this clone holds, as after a push forced over it, so the commits before %s weren't judged one by one; the check judged %s alone",
					result.UnheldBase, flags.commit, flags.commit))
			}
			if asJSON {
				err = writeJSON(deps.Out, checkResult(result))
			} else {
				err = writeCheck(deps.Out, result)
			}
			if err != nil {
				return err
			}
			if result.Refused() {
				return shownError{errRefused}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&flags.staged, "staged", false, "check what the next commit holds")
	cmd.Flags().StringVar(&flags.commit, "commit", "", "check what the commit REV holds")
	cmd.Flags().StringVar(&flags.since, "since", "", "with --commit, check too every commit it holds that the commit BASE doesn't, as pre-push checks what it sends")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the problems and reports as JSON")
	return cmd
}

// checker is the check of p's record for this process, opening what it reads
// of an encrypted record with the machine's keys.
func checker(deps Deps, p project.Project) check.Checker {
	c := deps.Checker
	c.Keys = keyring(deps, p)
	return c
}

// checkFlags are check's flags as given.
type checkFlags struct {
	staged      bool
	commit      string
	commitGiven bool
	since       string
	sinceGiven  bool
}

// subject is what the flags ask the check to judge.
func (f checkFlags) subject() (check.Subject, error) {
	switch {
	case f.staged && f.commitGiven:
		return check.Subject{}, errors.New("check takes --staged or --commit, not both")
	case f.commitGiven && f.commit == "":
		return check.Subject{}, errors.New("--commit takes a revision, such as HEAD")
	case f.sinceGiven && !f.commitGiven:
		return check.Subject{}, errors.New("--since takes --commit too, naming the commit it checks since")
	case f.sinceGiven && f.since == "":
		return check.Subject{}, errors.New("--since takes a revision, such as main")
	case f.sinceGiven:
		return check.Since(f.commit, f.since), nil
	case f.commitGiven:
		return check.Commit(f.commit), nil
	case f.staged:
		return check.Index(), nil
	}
	return check.WorkingTree(), nil
}

// writeCheck prints each problem, then each report, a line each: where,
// then what. A report starts "report: ".
func writeCheck(w io.Writer, r check.Result) error {
	out := &lines{w: w}
	for _, f := range r.Problems {
		out.say("%s", findingText(f))
	}
	for _, f := range r.Reports {
		out.say("report: %s", findingText(f))
	}
	return out.err
}

// findingText is a finding as "file:line, through page: what", leaving
// out the parts it lacks.
func findingText(f check.Finding) string {
	where := f.File
	switch {
	case f.File == "":
		return f.Text
	case f.Line > 0:
		where = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	if f.Through != "" {
		where += ", through " + f.Through
	}
	return where + ": " + f.Text
}

// CheckResult is what ledger check --json shows: the problems, which refuse,
// and the reports, which don't.
type CheckResult struct {
	Problems []CheckFinding `json:"problems"`
	Reports  []CheckFinding `json:"reports"`
}

// CheckFinding is one thing a check found: the file, from the repository's
// root, its line, and the page, a link, it was read through, where it has
// them, and what.
type CheckFinding struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitzero"`
	Through string `json:"through,omitempty"`
	Message string `json:"message"`
}

// checkResult maps what a check found into what check --json shows.
func checkResult(r check.Result) CheckResult {
	return CheckResult{Problems: checkFindings(r.Problems), Reports: checkFindings(r.Reports)}
}

func checkFindings(list []check.Finding) []CheckFinding {
	out := make([]CheckFinding, len(list))
	for i, f := range list {
		out[i] = CheckFinding{File: f.File, Line: f.Line, Through: f.Through, Message: f.Text}
	}
	return out
}

package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
)

// errRefused is a check that found a problem, which it has already shown.
var errRefused = errors.New("the check found a problem")

func newCheckCommand(deps Deps) *cobra.Command {
	var (
		flags  checkFlags
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "check [--staged | --commit REV]",
		Short: "Check the record, its session files and its pages",
		Long: "Check the record: the log replays, nothing committed is changed or removed, each said and cites names a heading, " +
			"each id named exists, and the pages cite only what is in force or open. It checks the working tree; with --staged, " +
			"what the next commit holds; with --commit, a commit, each by the .ledger.toml it holds, and passing one that holds " +
			"none. It prints each problem and exits 1 if there is one, and reports a page past page_limit and git hooks not " +
			"turned on without failing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags.commitGiven = cmd.Flags().Changed("commit")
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
			result, err := deps.Checker.Check(cmd.Context(), p, subject)
			if err != nil {
				return err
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
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the problems and reports as JSON")
	// What git's pre-push hook gives for the push a --commit goes in, for
	// the hook alone.
	cmd.Flags().StringVar(&flags.push.Remote, "remote", "", "the remote the commit is pushed to")
	cmd.Flags().StringVar(&flags.push.Ref, "remote-ref", "", "the ref there it is pushed to")
	cmd.Flags().StringVar(&flags.push.Tip, "remote-sha", "", "the commit the remote holds at that ref now")
	for _, name := range []string{"remote", "remote-ref", "remote-sha"} {
		_ = cmd.Flags().MarkHidden(name) // each is declared just above
	}
	return cmd
}

// checkFlags are check's flags as given.
type checkFlags struct {
	staged      bool
	commit      string
	commitGiven bool
	push        check.Push
}

// subject is what the flags ask the check to judge.
func (f checkFlags) subject() (check.Subject, error) {
	switch {
	case f.staged && f.commitGiven:
		return check.Subject{}, errors.New("check takes --staged or --commit, not both")
	case f.commitGiven && f.commit == "":
		return check.Subject{}, errors.New("--commit takes a revision, such as HEAD")
	case f.push != check.Push{} && !f.commitGiven:
		return check.Subject{}, errors.New("--remote, --remote-ref and --remote-sha go with --commit, as the pre-push hook gives them")
	case f.push != check.Push{}:
		return check.Pushed(f.commit, f.push), nil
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

// findingText is a finding as file:line: what, leaving out the parts it
// lacks.
func findingText(f check.Finding) string {
	switch {
	case f.File == "":
		return f.Text
	case f.Line == 0:
		return fmt.Sprintf("%s: %s", f.File, f.Text)
	}
	return fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Text)
}

// CheckResult is what ledger check --json shows: the problems, which refuse,
// and the reports, which don't.
type CheckResult struct {
	Problems []CheckFinding `json:"problems"`
	Reports  []CheckFinding `json:"reports"`
}

// CheckFinding is one thing a check found: the file, from the repository's
// root, and its line, where it has them, and what.
type CheckFinding struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitzero"`
	Message string `json:"message"`
}

// checkResult maps what a check found into what check --json shows.
func checkResult(r check.Result) CheckResult {
	return CheckResult{Problems: checkFindings(r.Problems), Reports: checkFindings(r.Reports)}
}

func checkFindings(list []check.Finding) []CheckFinding {
	out := make([]CheckFinding, len(list))
	for i, f := range list {
		out[i] = CheckFinding{File: f.File, Line: f.Line, Message: f.Text}
	}
	return out
}

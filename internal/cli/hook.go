package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
)

func newHookCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Run what Ledger's git and Claude Code hooks run",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newSessionStartCommand(deps), newGuardCommand(deps))
	cmd.AddCommand(newCommitHookCommand(deps, githooks.PreCommit), newCommitHookCommand(deps, githooks.PreMergeCommit))
	cmd.AddCommand(newPrePushCommand(deps))
	return cmd
}

// newCommitHookCommand is what git's hook of the name runs before a
// commit, or a merge git makes itself, which skips pre-commit.
func newCommitHookCommand(deps Deps, name string) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: "Check what the next commit holds, as ledger check --staged does: what git's " + name + " hook runs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Locate(cmd.Context())
			if err != nil {
				return err
			}
			rewriteOlderHooks(cmd, p.Git(deps.Git))
			h := newHookCheck(cmd, deps, p)
			refused, err := h.check(check.Index())
			if err != nil {
				return err
			}
			if refused {
				return shownError{errRefused}
			}
			return nil
		},
	}
}

func newPrePushCommand(deps Deps) *cobra.Command {
	var lfs bool
	cmd := &cobra.Command{
		Use:   "pre-push REMOTE URL",
		Short: "Check each commit a push sends, as git's pre-push hook gives them: what that hook runs",
		Long: "Read git's pre-push lines on stdin, one for each ref the push sends, and check each commit pushed as ledger " +
			"check --commit does, skipping refs deleted and tags of a tree or a blob, holding a tip of the default branch to " +
			"what the remote REMOTE held of it, so rewriting pushed history and forcing the push is refused. Only tips are " +
			"checked: a bad commit followed by one that mends it passes. But where a tip keeps the record encrypted, every " +
			"commit the push sends that no ref of the remote holds is checked for a file of the record it stored with a " +
			"plain line, as history keeps it, each by the files it changed, a merge by those it resolved: the first is " +
			"named, with how to rewrite it rather than cover it. It names each push that fails, on stderr, and exits " +
			"1 if one does. With --lfs, once every tip passes, it runs git lfs pre-push REMOTE URL with the same lines on " +
			"stdin, and exits as it does.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			lines, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("read git's pre-push lines: %w", err)
			}
			p, err := deps.Locate(cmd.Context())
			if err != nil {
				return err
			}
			repo := p.Git(deps.Git)
			rewriteOlderHooks(cmd, repo)
			tips, err := githooks.PushedTips(cmd.Context(), repo, bytes.NewReader(lines))
			if err != nil {
				return err
			}
			if err := checkPushed(cmd, deps, p, args[0], tips); err != nil || !lfs {
				return err
			}
			return runLFSPrePush(cmd, deps, repo, args, lines)
		},
	}
	cmd.Flags().BoolVar(&lfs, "lfs", false, "run git lfs pre-push once every tip passes, as the hook ledger init puts in place of Git LFS's does")
	return cmd
}

// rewriteOlderHooks rewrites Ledger's git hooks an older Ledger wrote in
// repo in the current form, before the check reads them, saying so on
// stderr, so an upgrade reaches them without ledger init. It never fails
// the hook it runs in: where it can't rewrite them, the check's report of
// them stays, saying what to do. Where there's nothing to check, as on a
// branch from before Ledger, it still rewrites them, as git's own hooks
// folder serves every branch.
func rewriteOlderHooks(cmd *cobra.Command, repo git.Repo) {
	rewrote, err := githooks.RewriteOlder(cmd.Context(), repo)
	if err != nil {
		return
	}
	sayNotice(cmd.ErrOrStderr(), githooks.RewroteNotice(rewrote))
}

// checkPushed checks each tip a push to remote sends, naming on stderr each
// that fails, and refuses the push if one does.
func checkPushed(cmd *cobra.Command, deps Deps, p project.Project, remote string, tips []githooks.RefUpdate) error {
	if len(tips) == 0 {
		return nil
	}
	held, err := check.HeldRef(cmd.Context(), p.Git(deps.Git), remote)
	if err != nil {
		return err
	}
	c := pushCheck{
		hook: newHookCheck(cmd, deps, p), repo: p.Git(deps.Git), remote: remote, held: held,
		alone: make(map[string]check.Result), plain: make(map[string]bool),
	}
	failed := false
	for _, tip := range tips {
		refused, err := c.refuses(tip)
		if err != nil {
			return err
		}
		if !refused {
			continue
		}
		failed = true
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "pre-push: pushing %s (%s) to %s fails ledger check\n", tip.LocalRef, tip.LocalSHA, tip.RemoteRef); err != nil {
			return err
		}
	}
	if failed {
		return shownError{errRefused}
	}
	return nil
}

// pushCheck checks the tips of one push to remote, whose held ref is held,
// each commit whose check doesn't depend on the ref it's pushed to checked
// once, however many refs push it, and the commits each sends for a line of
// the record stored plain, each such commit named once.
type pushCheck struct {
	hook         *hookCheck
	repo         git.Repo
	remote, held string
	alone        map[string]check.Result // what each commit checked alone found, by its id
	plain        map[string]bool         // each commit named as storing a plain line, by the finding
}

// refuses reports whether the check refuses the tip: its check refuses it,
// or, where it keeps the record encrypted, a commit it sends stored a line
// of the record plain.
func (c *pushCheck) refuses(tip githooks.RefUpdate) (bool, error) {
	r, err := c.checks(tip)
	if err != nil || !r.Encrypted {
		return r.Refused(), err
	}
	plain, err := c.sendsPlain(tip)
	return r.Refused() || plain, err
}

// sendsPlain reports whether a commit the tip sends stored a line of the
// record plain, naming the first on stderr, once a push.
func (c *pushCheck) sendsPlain(tip githooks.RefUpdate) (bool, error) {
	sent := check.Sent{Ref: tip.LocalRef, Tip: tip.LocalSHA, Held: tip.RemoteSHA, Remote: c.remote}
	f, ok, err := check.StoredPlainSent(c.hook.cmd.Context(), c.repo, sent)
	if err != nil || !ok {
		return false, err
	}
	if said := findingText(f); !c.plain[said] {
		c.plain[said] = true
		if _, err := fmt.Fprintln(c.hook.cmd.ErrOrStderr(), said); err != nil {
			return false, err
		}
	}
	return true, nil
}

// checks is what the tip's check found.
func (c *pushCheck) checks(tip githooks.RefUpdate) (check.Result, error) {
	push := check.Push{Remote: c.remote, Ref: tip.RemoteRef, Tip: tip.RemoteSHA}
	if push.Held(c.held) {
		return c.hook.judge(check.Pushed(tip.LocalSHA, push))
	}
	if r, seen := c.alone[tip.LocalSHA]; seen {
		return r, nil
	}
	r, err := c.hook.judge(check.Commit(tip.LocalSHA))
	c.alone[tip.LocalSHA] = r
	return r, err
}

// runLFSPrePush runs Git LFS's pre-push, as the hook it took the place of
// did, with git's arguments and lines, its output the person's, and exits
// as it does. Where git-lfs isn't on the PATH, it stops the push, as Git
// LFS's own hook does.
func runLFSPrePush(cmd *cobra.Command, deps Deps, repo git.Repo, args []string, lines []byte) error {
	stopped := shownError{exitedError{what: "git lfs pre-push", code: 2}}
	installed, err := repo.LFSInstalled(cmd.Context())
	if err != nil {
		return err
	}
	if !installed {
		_, err := io.WriteString(cmd.ErrOrStderr(), "pre-push: this repository uses Git LFS, but git-lfs isn't installed, so the push stops "+
			"rather than leave its objects behind; install git-lfs, or, where the repository no longer uses Git LFS, remove git's "+
			"pre-push hook, then ledger init\n")
		if err != nil {
			return err
		}
		return stopped
	}
	code, err := deps.GitLFS.RunAttached(cmd.Context(), git.Attached{
		Dir:    repo.Dir,
		Args:   append([]string{"lfs", "pre-push"}, args...),
		Stdin:  lines,
		Stdout: cmd.OutOrStdout(),
		Stderr: cmd.ErrOrStderr(),
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return shownError{exitedError{what: "git lfs pre-push", code: code}}
	}
	return nil
}

// hookCheck checks what a git hook runs on in the project p, located, with
// the check of p's record for the process.
type hookCheck struct {
	cmd     *cobra.Command
	checker check.Checker
	p       project.Project
	noticed bool // whether it has said the record is at an older format
	locked  bool // whether it has said the record is locked on this machine
}

func newHookCheck(cmd *cobra.Command, deps Deps, p project.Project) *hookCheck {
	c := checker(deps, p)
	c.ByHook = true
	return &hookCheck{cmd: cmd, checker: c, p: p}
}

// check checks s, the index or a commit, prints what it found as ledger
// check does, on stderr, which git shows for a push as for a commit, and
// reports whether it refused. Where the record s holds is at an older
// format, it says so first, and to migrate, and where it is locked on this
// machine, it says so, each once however many subjects the hook checks.
// Where there was nothing to check, as on a branch from before Ledger, or
// in a repository without it under a global hooks folder, it says nothing.
func (h *hookCheck) check(s check.Subject) (bool, error) {
	result, err := h.judge(s)
	return result.Refused(), err
}

// judge is check, giving what the check found; where there was nothing to
// check, the zero Result.
func (h *hookCheck) judge(s check.Subject) (check.Result, error) {
	result, err := h.checker.Check(h.cmd.Context(), h.p, s)
	if err != nil || result.Nothing {
		return check.Result{}, err
	}
	if notice := project.OlderHookNotice(result.Format, h.p.Writes()); notice != "" && !h.noticed {
		h.noticed = true
		sayNotice(h.cmd.ErrOrStderr(), notice)
	}
	if result.Lock.Locked() && !h.locked {
		h.locked = true
		sayNotice(h.cmd.ErrOrStderr(), checkedLocked(result.Lock))
	}
	return result, writeCheck(h.cmd.ErrOrStderr(), result)
}

func newSessionStartCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "session-start",
		Short: "Print what ledger agent prints, saying so where the record can't be read, and nothing outside a project set up for Ledger",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := writeBriefing(cmd.Context(), deps)
			if errors.Is(err, project.ErrNotSetUp) {
				return nil // the hook never troubles a session in a project without Ledger
			}
			return err
		},
	}
}

func newGuardCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "guard",
		Short: "Refuse a Claude Code tool that would write .ledger/record.jsonl, read from the hook's JSON on stdin",
		Long: "Read Claude Code's PreToolUse JSON on stdin, and exit 2, saying to use ledger add, or to upgrade Ledger first for " +
			"a record of a newer format, where the tool's file is a .ledger/record.jsonl, unless it is being mended by hand: a " +
			"rebase, merge, cherry-pick or revert under way in its repository, the log unmerged in the index, or the log not " +
			"loading for a reason other than two entries with one id, which ledger renumber mends, or a line no key on this machine opens, " +
			"which it names, saying how to get access. Otherwise, and for input or a repository it can't read, exit 0 and print nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Input it can't read guards nothing, so the guard's own trouble never blocks a tool.
			input, _ := io.ReadAll(cmd.InOrStdin())
			guard := deps.Guard
			guard.Keys = func(p project.Project) project.Opener { return keyring(deps, p) }
			if err := guard.Refusal(cmd.Context(), input); err != nil {
				return blockedError{err}
			}
			return nil
		},
	}
}

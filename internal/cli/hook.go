package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

func newHookCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Run what Ledger's git and Claude Code hooks run",
		Long: "Run what Ledger's git and Claude Code hooks run. Ledger's git hooks are three entries in the repository's own " +
			"git config, hook.ledger-pre-commit, hook.ledger-pre-merge-commit and hook.ledger-pre-push, which ledger init " +
			"writes: each runs ledger hook pre-commit, pre-merge-commit or pre-push, calling ledger by its whole path. " +
			"Its Claude Code hooks in .claude/settings.json run ledger hook session-start and ledger hook guard.",
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(newSessionStartCommand(deps), newGuardCommand(deps))
	cmd.AddCommand(
		newCommitHookCommand(deps, githooks.PreCommit, check.Index()),
		newCommitHookCommand(deps, githooks.PreMergeCommit, check.Merge()),
	)
	cmd.AddCommand(newPrePushCommand(deps))
	return cmd
}

// newCommitHookCommand is what git's hook of the name runs before a
// commit, or a merge git makes itself, which skips pre-commit: it checks
// what the commit holds, as the subject s.
func newCommitHookCommand(deps Deps, name string, s check.Subject) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: "Check what the next commit holds, as ledger check --staged does: what git's " + name + " hook runs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Locate(cmd.Context())
			if err != nil {
				return err
			}
			h := newHookCheck(cmd, deps, p)
			refused, err := h.check(s)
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
	return &cobra.Command{
		Use:   "pre-push REMOTE URL",
		Short: "Check each commit a push sends, as git's pre-push hook gives them: what that hook runs",
		Long: "Read git's pre-push lines on stdin, one for each ref the push sends, and check each commit pushed as ledger " +
			"check --commit does, skipping refs deleted and tags of a tree or a blob, holding a tip of the default branch to " +
			"what the remote REMOTE held of it, so rewriting pushed history and forcing the push is refused, and refusing a branch at a " +
			"format older than this Ledger writes that REMOTE doesn't hold yet, as its refs stood when last fetched, saying to migrate it, or to fetch first, " +
			"unless the record is locked on this machine: " +
			"a tag, and a commit REMOTE holds, are read through the migrations, as ledger check --commit reads them. Only tips are " +
			"checked: a bad commit followed by one that mends it passes. But where a tip keeps the record encrypted, every merge " +
			"commit the push sends that no ref of the remote holds is judged as ledger check --commit judges one whose sides both " +
			"changed the access files, with no rotate in it, or that joins three or more commits, one of which changed them, the first " +
			"refused named, with how to undo it; and every " +
			"commit the push sends that no ref of the remote holds is checked for a file of the record it stored with a " +
			"plain line, as history keeps it, each by the files it changed, a merge by those it resolved: the first is " +
			"named, with how to rewrite it rather than cover it. It names each push that fails, on stderr, and exits " +
			"1 if one does.",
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
			tips, err := githooks.PushedTips(cmd.Context(), p.Git(deps.Git), bytes.NewReader(lines))
			if err != nil {
				return err
			}
			return checkPushed(cmd, deps, p, args[0], tips)
		},
	}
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
		alone: make(map[string]check.Result), said: make(map[string]bool),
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
// once, however many refs push it, and the commits each sends for a merge
// whose access check.UnrotatedSent refuses, and for a line of the record
// stored plain, each such commit named once.
type pushCheck struct {
	hook         *hookCheck
	repo         git.Repo
	remote, held string
	alone        map[string]check.Result // what each commit checked alone found, by its id
	said         map[string]bool         // each finding of a commit the push sends, as said
}

// refuses reports whether the check refuses the tip: its check refuses it;
// it pushes a branch at an older format, as olderBranch says; or, where it
// keeps the record encrypted, a merge it sends is refused, as
// check.UnrotatedSent says, or a commit it sends stored a line of the
// record plain.
func (c *pushCheck) refuses(tip githooks.RefUpdate) (bool, error) {
	r, err := c.checks(tip)
	if err != nil {
		return false, err
	}
	notice, err := c.olderBranch(tip, r)
	if err != nil {
		return false, err
	}
	older := notice != ""
	if older {
		if _, err := fmt.Fprintln(c.hook.cmd.ErrOrStderr(), findingText(check.Finding{File: settings.File, Text: notice})); err != nil {
			return false, err
		}
	}
	if !r.Encrypted {
		return r.Refused() || older, nil
	}
	sent := check.Sent{Ref: tip.LocalRef, Tip: tip.LocalSHA, Held: tip.RemoteSHA, Remote: c.remote}
	crossed, err := c.sends(check.UnrotatedSent, sent)
	if err != nil {
		return false, err
	}
	plain, err := c.sends(check.StoredPlainSent, sent)
	return r.Refused() || older || crossed || plain, err
}

// olderBranch is what refuses the tip where it pushes a branch whose record
// is at a format older than this Ledger writes, as r, its check, read it,
// that the remote doesn't hold yet: the branch migrates first; "" where it
// passes. A tag, a commit the remote holds, and a record locked on this
// machine, which can't migrate it, pass, as history at an older format is
// read through the migrations (D6ujs8).
func (c *pushCheck) olderBranch(tip githooks.RefUpdate, r check.Result) (string, error) {
	ctx, writes := c.hook.cmd.Context(), c.hook.p.Writes()
	branch, ok := strings.CutPrefix(tip.LocalRef, "refs/heads/")
	if !ok || !project.MigratesHere(r.Format, writes, r.Lock) {
		return "", nil
	}
	held, err := c.repo.RemoteHolds(ctx, c.remote, tip.LocalSHA)
	if err != nil || held {
		return "", err
	}
	fetched, err := c.repo.RemoteFetched(ctx, c.remote)
	if err != nil {
		return "", err
	}
	from := ""
	if fetched {
		from = c.remote
	}
	return project.OlderBranchNotice(branch, from, r.Format, writes), nil
}

// sends reports whether judge finds a commit sent refused, naming the
// first on stderr, once a push.
func (c *pushCheck) sends(judge func(context.Context, git.Repo, check.Sent) (check.Finding, bool, error), sent check.Sent) (bool, error) {
	f, ok, err := judge(c.hook.cmd.Context(), c.repo, sent)
	if err != nil || !ok {
		return false, err
	}
	if said := findingText(f); !c.said[said] {
		c.said[said] = true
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

// hookCheck checks what a git hook runs on in the project p, located, with
// the check of p's record for the process.
type hookCheck struct {
	cmd     *cobra.Command
	checker check.Checker
	p       project.Project
	locked  bool // whether it has said the record is locked on this machine
}

func newHookCheck(cmd *cobra.Command, deps Deps, p project.Project) *hookCheck {
	c := checker(deps, p)
	c.ByHook = true
	return &hookCheck{cmd: cmd, checker: c, p: p}
}

// check checks s, the index or a commit, prints what it found as ledger
// check does, on stderr, which git shows for a push as for a commit, and
// reports whether it refused: the check refuses the index while the record
// is at an older format, a commit of code alone included. Where the record
// is locked on this machine, it says so, once however many subjects the
// hook checks, first saying, where the working tree's record is at an older
// format, that its migration waits on someone with access: the check
// passes an older record only where it is locked here. Where there was
// nothing to check, as on a branch from before Ledger, it says nothing.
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
	if result.Lock.Locked() && !h.locked {
		h.locked = true
		sayNotice(h.cmd.ErrOrStderr(), olderLocked(h.p))
		sayNotice(h.cmd.ErrOrStderr(), checkedLocked(result.Lock))
	}
	return result, writeCheck(h.cmd.ErrOrStderr(), result)
}

func newSessionStartCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "session-start",
		Short: "Print where the record stands and the practice's opening, sending Claude to ledger agent for the rest, saying so where the record can't be read, and nothing outside a project set up for Ledger",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := writeStart(cmd.Context(), deps)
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
			"loading, as where two entries have one id. A log that doesn't load because no key on this machine opens a line of it " +
			"is refused, the line named, with how to get access. Otherwise, and for input or a repository it can't read, exit 0 and print nothing.",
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

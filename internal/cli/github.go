package cli

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/record"
)

// newGitHubCommand is github, opening the project by deps for each of its
// commands, which write the people file and the access files on an
// encrypted record, so refuse a record at an older format, as service does.
func newGitHubCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "github",
		Short: "Turn the check on GitHub on and off: ledger check on each pull request",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newGitHubOnCommand(deps), newGitHubOffCommand(deps))
	return cmd
}

func newGitHubOnCommand(deps Deps) *cobra.Command {
	var in github.On
	cmd := &cobra.Command{
		Use:   "on",
		Short: "Check each pull request on GitHub, and each push to the default branch, with ledger check",
		Long: "Write " + github.WorkflowPath + ", a GitHub Actions workflow that runs ledger check --commit HEAD --since BASE on each pull request, at the commit merging it would make, " +
			"and on each push to the default branch, judging every commit each brings, installing this Ledger's version with go install, and stage it. " +
			"The repository is origin's on GitHub, read as set and as git reads it, or the one --repo names, said where it isn't origin's; " +
			"the default branch is the one origin's HEAD names, where this clone holds it, else the one origin answers, asked. " +
			"On an encrypted record it first makes a key in memory, lists the service " + github.ServiceName + " in .ledger/people.toml and gives it access, " +
			"as ledger service add does, then sets the repository's " + github.SecretName + " secret to its private key with gh secret set, fed on stdin: " +
			"no file ever holds it, and GitHub never shows it again. Where giving access or setting the secret fails, or is interrupted, it takes the access back. " +
			"Run again with the service listed, it rewrites only the workflow, leaving the service and its secret as they are; " +
			"with the service removed, it brings it back with a new key. It commits nothing. " +
			"It names what is staged under .ledger/ and the workflow to commit, then how to make the check required, with branches up to date before merging. " +
			"It refuses, writing nothing, a development build of Ledger, which no workflow can install, a repository whose remote, origin, isn't on GitHub, " +
			"and one whose default branch neither this clone nor origin names; " +
			"on an encrypted record, where gh is missing or not signed in, and where the record is locked on this machine.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if p.Settings.Encrypt {
				held, err := readKeys(deps)
				if err != nil {
					return err
				}
				in.Held = held.Identities()
			}
			done, err := deps.GitHubOn.Enable(cmd.Context(), p, in)
			if err != nil {
				return err
			}
			return writeGitHubOn(deps.Out, done, deps.GitHubOn.Version)
		},
	}
	cmd.Flags().StringVar(&in.Repo, "repo", "", "the repository on GitHub, as OWNER/NAME, where origin reaches it by a name of its own, such as an ssh host alias")
	return cmd
}

// writeGitHubOn says what setting the check up did, at Ledger's version,
// what is left to commit, and how to make the check required.
func writeGitHubOn(w io.Writer, done github.Enabled, version string) error {
	out := &lines{w: w}
	sayOtherRepo(out, done.Repo, done.Origin)
	if done.Granted.Service.ID != "" {
		sayServiceAdded(out, done.Granted)
		out.say("set the %s secret of %s to the private key of %s, which no file holds", github.SecretName, done.Repo, github.ServiceName)
	}
	out.say("wrote %s, which checks each pull request, and each push to %s, with Ledger %s, and staged it", github.WorkflowPath, done.Branch, version)
	if done.Kept.ID != "" {
		out.say("left %s and the %s secret of %s as they are; to give it a new key, run ledger github off, then ledger github on",
			done.Kept.Name, github.SecretName, done.Repo)
	}
	committing := sayCommit(out, done.Staged)
	out.say("%sif it isn't required yet, make the check required: on GitHub, in the settings of %s, under Rules, add a branch ruleset for %s "+
		"that requires the status check %s to pass, with branches up to date before merging", then(committing), done.Repo, done.Branch, github.CheckName)
	return out.err
}

// sayOtherRepo says where --repo named a repository on GitHub other than
// origin's.
func sayOtherRepo(out *lines, repo, origin string) {
	if origin != "" {
		out.say("--repo names %s, not %s, the repository origin names on GitHub", repo, origin)
	}
}

// sayCommit says to commit what is staged, and push, reporting whether
// anything is.
func sayCommit(out *lines, staged []string) bool {
	if len(staged) > 0 {
		out.say("next: commit %s, and push", record.AndList(staged))
	}
	return len(staged) > 0
}

// then begins a line that follows a next line: "then, " where there is one.
func then(after bool) string {
	if after {
		return "then, "
	}
	return ""
}

func newGitHubOffCommand(deps Deps) *cobra.Command {
	var in github.Off
	cmd := &cobra.Command{
		Use:   "off",
		Short: "Stop checking pull requests on GitHub: the workflow, the service and its secret taken away",
		Long: "Take " + github.WorkflowPath + " out, and stage its removal. Where .ledger/people.toml lists the service " + github.ServiceName +
			", it removes it, as ledger service remove does: its access file goes, an encrypted record gets a new project key, " +
			"and its line stays, marked removed; then it deletes the repository's " + github.SecretName + " secret with gh secret delete. " +
			"A secret already gone counts as deleted. It removes .github/workflows/ and .github/ where taking the workflow leaves them empty. " +
			"On a record with no service, it takes the workflow out alone, and needs no origin on GitHub. It commits nothing, names what is staged to commit, " +
			"and says to take the check out of the default branch's required checks. " +
			"It refuses, writing nothing, where there is neither the workflow nor the service; and, where it removes the service, " +
			"a repository whose remote, origin, isn't on GitHub, gh missing or not signed in, and as ledger service remove refuses, as where the record is locked on this machine. " +
			"Where the secret can't be deleted, it has taken the workflow out and removed the service, and says so, exiting 1, with how to delete the secret by hand.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if p.Settings.Encrypt {
				held, err := readKeys(deps)
				if err != nil {
					return err
				}
				in.Held = held.Identities()
			}
			done, err := deps.GitHubOff.Disable(cmd.Context(), p, in)
			if done.Workflow || done.Removed.Service.ID != "" {
				if werr := writeGitHubOff(deps.Out, done, p.Rules().People); werr != nil {
					return errors.Join(err, werr)
				}
			}
			return err
		},
	}
	cmd.Flags().StringVar(&in.Repo, "repo", "", "the repository on GitHub, as OWNER/NAME, where origin reaches it by a name of its own, such as an ssh host alias")
	return cmd
}

// writeGitHubOff says what taking the check away did, naming each holder by
// its name in people, and what is left to commit.
func writeGitHubOff(w io.Writer, done github.Disabled, people record.People) error {
	out := &lines{w: w, people: people}
	sayOtherRepo(out, done.Repo, done.Origin)
	if done.Workflow {
		out.say("took %s out, and staged it", github.WorkflowPath)
	}
	if done.Removed.Service.ID != "" {
		sayServiceRemoved(out, done.Removed)
	}
	if done.Deleted {
		out.say("deleted the %s secret of %s", github.SecretName, done.Repo)
	}
	committing := sayCommit(out, done.Staged)
	saySealing(out, done.Removed.Access)
	where, ruleset := "the repository's settings", "the default branch's ruleset"
	if done.Repo != "" {
		where = "the settings of " + done.Repo
	}
	if done.Branch != "" {
		ruleset = "the ruleset for " + done.Branch
	}
	out.say("%sif it is required, take the check out: on GitHub, in %s, under Rules, take the status check %s out of %s, "+
		"or every pull request after waits on a check that never reports", then(committing), where, github.CheckName, ruleset)
	return out.err
}

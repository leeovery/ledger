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
		Long: "Write " + github.WorkflowPath + ", a GitHub Actions workflow that runs ledger check --commit HEAD on each pull request, at the commit merging it would make, " +
			"and on each push to the default branch, installing this Ledger's version with go install, and stage it. " +
			"On an encrypted record it first makes a key in memory, lists the service " + github.ServiceName + " in .ledger/people.toml and gives it access, " +
			"as ledger service add does, then sets the repository's " + github.SecretName + " secret to its private key with gh secret set, fed on stdin: " +
			"no file ever holds it, and GitHub never shows it again. Where the secret can't be set, it takes the access back. " +
			"Run again with the service listed, it rewrites only the workflow, leaving the service and its secret as they are; " +
			"with the service removed, it brings it back with a new key. It commits nothing. " +
			"It refuses, writing nothing, a development build of Ledger, which no workflow can install, and a repository whose remote, origin, isn't on GitHub; " +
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
	var staged []string
	if done.Granted.Service.ID != "" {
		staged = sayServiceAdded(out, done.Granted)
		out.say("set the %s secret of %s to the private key of %s, which no file holds", github.SecretName, done.Repo, github.ServiceName)
	}
	out.say("wrote %s, which checks each pull request, and each push to %s, with Ledger %s, and staged it", github.WorkflowPath, done.Branch, version)
	if done.Kept.ID != "" {
		out.say("left %s and the %s secret of %s as they are; to give it a new key, run ledger github off, then ledger github on",
			done.Kept.Name, github.SecretName, done.Repo)
	}
	out.say("next: commit %s, and push", record.AndList(append(staged, github.WorkflowPath)))
	out.say("then make the check required: on GitHub, in the settings of %s, under Rules, add a branch ruleset for %s requiring the status check %s",
		done.Repo, done.Branch, github.CheckName)
	return out.err
}

func newGitHubOffCommand(deps Deps) *cobra.Command {
	var in github.Off
	cmd := &cobra.Command{
		Use:   "off",
		Short: "Stop checking pull requests on GitHub: the workflow, the service and its secret taken away",
		Long: "Take " + github.WorkflowPath + " out, and stage its removal. Where .ledger/people.toml lists the service " + github.ServiceName +
			", it removes it, as ledger service remove does: its access file goes, an encrypted record gets a new project key, " +
			"and its line stays, marked removed; then it deletes the repository's " + github.SecretName + " secret with gh secret delete. " +
			"On a record with no service, it takes the workflow out alone. It commits nothing. " +
			"It refuses, writing nothing, where there is neither the workflow nor the service; and, where it removes the service, " +
			"a repository whose remote, origin, isn't on GitHub, gh missing or not signed in, and as ledger service remove refuses, as where the record is locked on this machine.",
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
	var staged []string
	if done.Workflow {
		out.say("took %s out, and staged it", github.WorkflowPath)
		staged = append(staged, github.WorkflowPath)
	}
	if done.Removed.Service.ID != "" {
		staged = append(staged, sayServiceRemoved(out, done.Removed)...)
	}
	if done.Deleted {
		out.say("deleted the %s secret of %s", github.SecretName, done.Repo)
	}
	out.say("next: commit %s, and push", record.AndList(staged))
	saySealing(out, done.Removed.Access)
	return out.err
}

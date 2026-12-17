package git_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	userName   = "config --get user.name"
	probe      = "-c hook.ledger-probe.event=pre-commit -c hook.ledger-probe.command=true hook list pre-commit"
	localHooks = `config --local --null --get-regexp ^hook\.ledger-`
	gitDirs    = "rev-parse --path-format=absolute --git-dir --git-common-dir"
)

func TestUserName(t *testing.T) {
	tests := []struct {
		name   string
		fake   *gittest.Runner
		want   string
		wantOK bool
	}{
		{"is user.name where it is set", gittest.New().Seed(userName, git.Result{Stdout: sample(t, "config-user-name.stdout")}, nil), "Lee Overy", true},
		{"is nothing where it is unset", gittest.New().Exit(userName, 1), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.UserName(t.Context())

			if err != nil || got != tt.want || ok != tt.wantOK {
				t.Errorf("UserName() = %q, %v, %v; want %q, %v", got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSettingIsTheValueAndTheScopeOfTheConfigHoldingIt(t *testing.T) {
	const read = "config --show-scope --get ledger.person"
	tests := []struct {
		name   string
		fake   *gittest.Runner
		want   git.Setting
		wantOK bool
	}{
		{"is the value and its scope where it is set", gittest.New().Seed(read, git.Result{Stdout: sample(t, "config-show-scope-person.stdout")}, nil), git.Setting{Value: "Lee", Scope: "global"}, true},
		{"is nothing where it is unset", gittest.New().Exit(read, 1), git.Setting{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.Setting(t.Context(), "ledger.person")

			if err != nil || got != tt.want || ok != tt.wantOK {
				t.Errorf("Setting(ledger.person) = %+v, %v, %v; want %+v, %v", got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSettingRefusesOutputWithNoScope(t *testing.T) {
	fake := gittest.New().Stdout("config --show-scope --get ledger.person", "p4tq8n\n")

	_, _, err := git.Repo{Runner: fake}.Setting(t.Context(), "ledger.person")

	want := `git config --show-scope --get ledger.person printed "p4tq8n\n", not a scope and a value`
	if err == nil || err.Error() != want {
		t.Errorf("Setting() error = %v, want %q", err, want)
	}
}

func TestLinked(t *testing.T) {
	tests := []struct {
		name   string
		sample string
		want   bool
	}{
		{"is false in the main checkout", "rev-parse-git-dir.stdout", false},
		{"is true in a worktree git worktree add made", "rev-parse-git-dir-linked.stdout", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Seed(gitDirs, git.Result{Stdout: sample(t, tt.sample)}, nil)

			got, err := git.Repo{Runner: fake}.Linked(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Linked() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestLinkedRefusesOutputItCannotRead(t *testing.T) {
	fake := gittest.New().Stdout(gitDirs, "/work/shop/.git\n")

	_, err := git.Repo{Runner: fake}.Linked(t.Context())

	want := `git rev-parse printed "/work/shop/.git\n", not a checkout's git folder and the one its repository shares`
	if err == nil || err.Error() != want {
		t.Errorf("Linked() error = %v, want %q", err, want)
	}
}

func TestLocalSettingsAreTheRepositorysOwnReadInOneGo(t *testing.T) {
	fake := gittest.New().Seed(localHooks, git.Result{Stdout: sample(t, "config-local-hooks.stdout")}, nil)

	got, err := git.Repo{Runner: fake}.LocalSettings(t.Context(), `^hook\.ledger-`)

	want := map[string]string{
		"hook.ledger-pre-commit.event": "pre-commit",
		"hook.ledger-pre-commit.command": `ledger_hook() { if [ -x '/work/bin/ledger' ]; then exec '/work/bin/ledger' hook pre-commit "$@"; ` +
			`else printf '%s\n' "ledger: not installed at /work/bin/ledger, so the record isn't checked" >&2; fi; }; ledger_hook`,
		"hook.ledger-pre-commit.enabled": "false",
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("LocalSettings(^hook.ledger-) = %q, %v\nwant %q", got, err, want)
	}
	if ran := fake.Ran(); len(ran) != 1 {
		t.Errorf("LocalSettings() ran git %d times, want once", len(ran))
	}
}

func TestLocalSettingsAreNoneWhereNoKeyMatches(t *testing.T) {
	fake := gittest.New().Exit(localHooks, 1)

	got, err := git.Repo{Runner: fake}.LocalSettings(t.Context(), `^hook\.ledger-`)

	if err != nil || len(got) != 0 {
		t.Errorf("LocalSettings() with no key matching = %q, %v; want none", got, err)
	}
}

func TestSetLocalSetsTheRepositorysOwnConfig(t *testing.T) {
	const set = "config --local --replace-all hook.ledger-pre-commit.event pre-commit"
	fake := gittest.New().Stdout(set, "")

	err := git.Repo{Runner: fake, Dir: "/work/shop"}.SetLocal(t.Context(), "hook.ledger-pre-commit.event", "pre-commit")

	ran := fake.Ran()
	if err != nil || len(ran) != 1 || strings.Join(ran[0].Args, " ") != set || ran[0].Dir != "/work/shop" {
		t.Errorf("SetLocal() = %v, ran %+v; want git %s in /work/shop", err, ran, set)
	}
}

func TestRunsConfigHooks(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner
		want bool
	}{
		{"is true where git lists the hook it was given", gittest.New().Seed(probe, git.Result{Stdout: sample(t, "hook-list-probe.stdout")}, nil), true},
		{"is false where git lists other hooks alone", gittest.New().Stdout(probe, "lint\ndisabled\tledger-probe\n"), false},
		{"is false where git exits 1, listing no hooks or having no hook command", gittest.New().Exit(probe, 1), false},
		{"is false where git hook has no list, exiting 129", gittest.New().Exit(probe, 129), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := git.Repo{Runner: tt.fake}.RunsConfigHooks(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("RunsConfigHooks() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestRunsConfigHooksFailsWhereGitDoes(t *testing.T) {
	fake := gittest.New().Seed(probe, git.Result{Stderr: sample(t, "config-bad.stderr")}, &gittest.ExitError{Code: 128})

	if got, err := (git.Repo{Runner: fake}).RunsConfigHooks(t.Context()); err == nil {
		t.Errorf("RunsConfigHooks() with git's config broken = %v, nil error; want git's", got)
	}
}

func TestRunsConfigHooksAsksInsideTheRepository(t *testing.T) {
	fake := gittest.New().Stdout(probe, "ledger-probe\n")

	if _, err := (git.Repo{Runner: fake, Dir: "/work/shop"}).RunsConfigHooks(t.Context()); err != nil {
		t.Fatal(err)
	}

	if ran := fake.Ran(); !slices.EqualFunc(ran, []string{"/work/shop"}, func(c git.Command, dir string) bool { return c.Dir == dir }) {
		t.Errorf("RunsConfigHooks() ran git %+v, want once, in /work/shop", ran)
	}
}

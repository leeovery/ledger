package ignores_test

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/ignores"
)

const (
	folderIgnored = "check-ignore --verbose --stdin -z --no-index"
	filesIgnored  = "check-ignore --verbose --stdin -z"
	ignoredUnder  = "ls-files --others --ignored --exclude-standard --full-name -z -- :(top,literal).ledger"
)

// rule is what git check-ignore -v -z prints for one path.
func rule(source, line, pattern, path string) string {
	return source + "\x00" + line + "\x00" + pattern + "\x00" + path + "\x00"
}

func TestFind(t *testing.T) {
	exclude := git.IgnoreRule{Source: ".git/info/exclude", Line: 7, Pattern: "/.ledger/"}
	toml := git.IgnoreRule{Source: ".gitignore", Line: 2, Pattern: "*.toml"}
	now := git.IgnoreRule{Source: ".gitignore", Line: 1, Pattern: "now.md"}
	tests := []struct {
		name string
		seed func(*gittest.Runner)
		want []ignores.Ignored
	}{
		{
			name: "nothing ignored",
			seed: func(f *gittest.Runner) { f.Exit(folderIgnored, 1).Stdout(ignoredUnder, "").Exit(filesIgnored, 1) },
		},
		{
			name: "the folder, standing for every file in it, and .ledger.toml",
			seed: func(f *gittest.Runner) {
				f.Stdout(folderIgnored, rule(".git/info/exclude", "7", "/.ledger/", ".ledger/")).
					Stdout(filesIgnored, rule(".gitignore", "2", "*.toml", ".ledger.toml"))
			},
			want: []ignores.Ignored{{Path: ".ledger/", Rule: exclude}, {Path: ".ledger.toml", Rule: toml}},
		},
		{
			name: "a file in the folder git doesn't track",
			seed: func(f *gittest.Runner) {
				f.Exit(folderIgnored, 1).Stdout(ignoredUnder, ".ledger/now.md\x00").
					Stdout(filesIgnored, rule(".gitignore", "1", "now.md", ".ledger/now.md"))
			},
			want: []ignores.Ignored{{Path: ".ledger/now.md", Rule: now}},
		},
		{
			name: "a folder a negated rule lets in",
			seed: func(f *gittest.Runner) {
				f.Stdout(folderIgnored, rule(".gitignore", "3", "!.ledger/", ".ledger/")).Stdout(ignoredUnder, "").Exit(filesIgnored, 1)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New()
			tt.seed(fake)

			got, err := ignores.Find(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Find() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestFindFailsWhereGitDoes(t *testing.T) {
	fake := gittest.New().Exit(folderIgnored, 128)

	if _, err := ignores.Find(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err == nil {
		t.Errorf("Find() where git check-ignore fails = nil error, want git's")
	}
}

func TestTheWords(t *testing.T) {
	folder := ignores.Ignored{Path: ".ledger/", Rule: git.IgnoreRule{Source: ".git/info/exclude", Line: 7, Pattern: "/.ledger/"}}
	toml := ignores.Ignored{Path: ".ledger.toml", Rule: git.IgnoreRule{Source: ".gitignore", Line: 2, Pattern: "*.toml"}}
	now := ignores.Ignored{Path: ".ledger/now.md", Rule: git.IgnoreRule{Source: ".gitignore", Line: 2, Pattern: "*.toml"}}
	const (
		one     = "remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml"
		several = "remove those rules, or narrow each so it ignores nothing in .ledger/ or .ledger.toml"
	)

	tests := []struct {
		name, got, want string
	}{
		{"the folder's report", folder.Report(),
			"git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:7, so no commit holds a file added there; " + one},
		{"a file's report", toml.Report(), "git ignores .ledger.toml by the rule *.toml at .gitignore:2, so no commit holds it; " + one},
		{"each why, together", ignores.Why([]ignores.Ignored{folder, toml}),
			"git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:7, so no commit holds a file added there; " +
				"git ignores .ledger.toml by the rule *.toml at .gitignore:2, so no commit holds it"},
		{"the fix for two rules", ignores.Fix([]ignores.Ignored{folder, toml}), several},
		{"the fix for one rule ignoring two files", ignores.Fix([]ignores.Ignored{toml, now}), one},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q\nwant %q", tt.got, tt.want)
			}
		})
	}
}

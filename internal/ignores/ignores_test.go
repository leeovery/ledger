package ignores_test

import (
	"reflect"
	"strings"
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

// askedAbout are the paths git check-ignore was given on stdin, without
// --no-index.
func askedAbout(f *gittest.Runner) []string {
	for _, c := range f.Ran() {
		if strings.Join(c.Args, " ") == filesIgnored {
			return strings.Split(strings.TrimSuffix(string(c.Stdin), "\x00"), "\x00")
		}
	}
	return nil
}

func TestFind(t *testing.T) {
	exclude := git.IgnoreRule{Source: ".git/info/exclude", Line: 7, Pattern: "/.ledger/"}
	toml := git.IgnoreRule{Source: ".gitignore", Line: 2, Pattern: "*.toml"}
	sessions := git.IgnoreRule{Source: ".gitignore", Line: 1, Pattern: "sessions/"}
	tests := []struct {
		name    string
		planned []string
		seed    func(*gittest.Runner)
		asked   []string
		want    []ignores.Ignored
	}{
		{
			name:  "nothing ignored",
			seed:  func(f *gittest.Runner) { f.Exit(folderIgnored, 1).Stdout(ignoredUnder, "").Exit(filesIgnored, 1) },
			asked: []string{".ledger.toml"},
		},
		{
			name:    "the folder, standing for every path in it, and .ledger.toml",
			planned: []string{".ledger.toml", ".ledger/record.jsonl"},
			seed: func(f *gittest.Runner) {
				f.Stdout(folderIgnored, rule(".git/info/exclude", "7", "/.ledger/", ".ledger/")).
					Stdout(filesIgnored, rule(".gitignore", "2", "*.toml", ".ledger.toml"))
			},
			asked: []string{".ledger.toml"},
			want:  []ignores.Ignored{{Paths: []string{".ledger/"}, Rule: exclude}, {Paths: []string{".ledger.toml"}, Rule: toml}},
		},
		{
			name: "the files Ledger reads in the folder, by rule, and none of the project's own",
			seed: func(f *gittest.Runner) {
				f.Exit(folderIgnored, 1).
					Stdout(ignoredUnder, ".ledger/sessions/2026-12-01.md\x00.ledger/.DS_Store\x00.ledger/record.jsonl.bak\x00.ledger/.#now.md\x00.ledger/sessions/._2026-12-01.md\x00.ledger/sessions/2026-12-02.md\x00").
					Stdout(filesIgnored, rule(".gitignore", "1", "sessions/", ".ledger/sessions/2026-12-01.md")+rule(".gitignore", "1", "sessions/", ".ledger/sessions/2026-12-02.md"))
			},
			asked: []string{".ledger.toml", ".ledger/sessions/2026-12-01.md", ".ledger/sessions/2026-12-02.md"},
			want:  []ignores.Ignored{{Paths: []string{".ledger/sessions/2026-12-01.md", ".ledger/sessions/2026-12-02.md"}, Rule: sessions}},
		},
		{
			name: "the folder and .ledger.toml by one rule, in one finding",
			seed: func(f *gittest.Runner) {
				f.Stdout(folderIgnored, rule(".gitignore", "1", ".ledger*", ".ledger/")).
					Stdout(filesIgnored, rule(".gitignore", "1", ".ledger*", ".ledger.toml"))
			},
			asked: []string{".ledger.toml"},
			want:  []ignores.Ignored{{Paths: []string{".ledger/", ".ledger.toml"}, Rule: git.IgnoreRule{Source: ".gitignore", Line: 1, Pattern: ".ledger*"}}},
		},
		{
			name:    "the paths init plans, each once",
			planned: []string{".ledger.toml", ".ledger/record.jsonl", ".ledger/sessions/"},
			seed: func(f *gittest.Runner) {
				f.Exit(folderIgnored, 1).Stdout(ignoredUnder, "").Stdout(filesIgnored, rule(".gitignore", "1", "sessions/", ".ledger/sessions/"))
			},
			asked: []string{".ledger.toml", ".ledger/record.jsonl", ".ledger/sessions/"},
			want:  []ignores.Ignored{{Paths: []string{".ledger/sessions/"}, Rule: sessions}},
		},
		{
			name: "a folder a negated rule lets in",
			seed: func(f *gittest.Runner) {
				f.Stdout(folderIgnored, rule(".gitignore", "3", "!.ledger/", ".ledger/")).Stdout(ignoredUnder, "").Exit(filesIgnored, 1)
			},
			asked: []string{".ledger.toml"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New()
			tt.seed(fake)

			got, err := ignores.Find(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}, tt.planned...)

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Find() = %+v, %v; want %+v", got, err, tt.want)
			}
			if asked := askedAbout(fake); !reflect.DeepEqual(asked, tt.asked) {
				t.Errorf("Find() asked git about %q, want %q", asked, tt.asked)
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
	excludeRule := git.IgnoreRule{Source: ".git/info/exclude", Line: 7, Pattern: "/.ledger/"}
	tomlRule := git.IgnoreRule{Source: ".gitignore", Line: 2, Pattern: "*.toml"}
	folder := ignores.Ignored{Paths: []string{".ledger/"}, Rule: excludeRule}
	toml := ignores.Ignored{Paths: []string{".ledger.toml"}, Rule: tomlRule}
	sessions := ignores.Ignored{Paths: []string{".ledger/sessions/a.md", ".ledger/sessions/b.md", ".ledger/sessions/c.md"},
		Rule: git.IgnoreRule{Source: ".gitignore", Line: 1, Pattern: "sessions/"}}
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
		{"one rule's report of several files", sessions.Report(),
			"git ignores 3 files of the record by the rule sessions/ at .gitignore:1, .ledger/sessions/a.md among them, so no commit holds them; " + one},
		{"each why, together", ignores.Why([]ignores.Ignored{folder, toml}),
			"git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:7, so no commit holds a file added there; " +
				"git ignores .ledger.toml by the rule *.toml at .gitignore:2, so no commit holds it"},
		{"the fix for two rules", ignores.Fix([]ignores.Ignored{folder, toml}), several},
		{"the fix for two rules, one of them found twice", ignores.Fix([]ignores.Ignored{toml, sessions, {Paths: []string{".ledger/"}, Rule: tomlRule}}), several},
		{"the fix for the folder and a file by one rule", ignores.Fix([]ignores.Ignored{folder, {Paths: []string{".ledger.toml"}, Rule: excludeRule}}), one},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q\nwant %q", tt.got, tt.want)
			}
		})
	}
}

package migrate_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

const (
	planFile = ".ledger/plan.md"
	nowFile  = ".ledger/now.md"
	plan     = "# Plan\n\n## Where we are\n\n- The iPad key (D1).\n"
	next     = "; next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md"
)

func TestMigrationToFormat2(t *testing.T) {
	tests := []struct {
		name         string
		settings     string
		plan         bool
		wantSettings string
		wantDid      string
		wantChanged  []string
	}{
		{
			name:         "renames plan.md and moves page_limit",
			settings:     "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\npage_limit = 3000 # lines\n",
			plan:         true,
			wantSettings: "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\npage_limits = { \".ledger/product.md\" = 3000 } # lines\n",
			wantDid:      "renamed .ledger/plan.md to .ledger/now.md, and moved page_limit into page_limits, as the limit of .ledger/product.md" + next,
			wantChanged:  []string{".ledger/now.md", ".ledger/plan.md", settings.File},
		},
		{
			name:         "renames plan.md, with no page_limit to move",
			settings:     settings1,
			plan:         true,
			wantSettings: "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\n",
			wantDid:      "renamed .ledger/plan.md to .ledger/now.md" + next,
			wantChanged:  []string{".ledger/now.md", ".ledger/plan.md", settings.File},
		},
		{
			name:         "moves page_limit, with no plan.md to rename",
			settings:     "format = 1\nowner = \"Lee\"\npage_limit = 500\n",
			wantSettings: "format = 2\nowner = \"Lee\"\npage_limits = { \".ledger/product.md\" = 500 }\n",
			wantDid:      "moved page_limit into page_limits, as the limit of .ledger/product.md" + next,
			wantChanged:  []string{settings.File},
		},
		{
			name:         "with neither to rename nor to move",
			settings:     settings1,
			wantSettings: "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\n",
			wantDid:      "found no .ledger/plan.md to rename and no page_limit to move" + next,
			wantChanged:  []string{settings.File},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProject(t, 2)
			write(t, p.Root, settings.File, tt.settings)
			if tt.plan {
				write(t, p.Root, planFile, plan)
			}
			m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

			r, err := m.Migrate(t.Context(), p)

			brings := "pages with one job each and a limit of their own: now.md holds what's in flight, one line per thread, and page_limits in .ledger.toml sets each page's limit"
			want := migrate.Report{From: 1, To: 2, Applied: []migrate.Applied{{To: 2, Did: tt.wantDid, Brings: brings}}, Changed: tt.wantChanged}
			if err != nil || !reflect.DeepEqual(r, want) {
				t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
			}
			if got := read(t, p.Root, settings.File); got != tt.wantSettings {
				t.Errorf("the settings read %q, want %q", got, tt.wantSettings)
			}
		})
	}
}

func TestMigrationToFormat2MovesPlanToNowItsTextUnchanged(t *testing.T) {
	p := newProject(t, 2)
	write(t, p.Root, planFile, plan)
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	after := snapshot(t, p.Root)
	if got := after[nowFile]; got != plan {
		t.Errorf("%s reads %q, want plan.md's text, %q", nowFile, got, plan)
	}
	if _, err := os.Stat(filepath.Join(p.Root, planFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there after the migration: %v", planFile, err)
	}
	delete(before, planFile)
	delete(before, settings.File)
	delete(after, nowFile)
	delete(after, settings.File)
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond plan.md and the settings:\n%q\nwant\n%q", after, before)
	}
}

func TestMigrationToFormat2KeepsPlansMode(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o664} {
		t.Run(mode.String(), func(t *testing.T) {
			p := newProject(t, 2)
			write(t, p.Root, planFile, plan)
			if err := os.Chmod(filepath.Join(p.Root, planFile), mode); err != nil {
				t.Fatal(err)
			}
			m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

			if _, err := m.Migrate(t.Context(), p); err != nil {
				t.Fatal(err)
			}

			if info, err := os.Stat(filepath.Join(p.Root, nowFile)); err != nil || info.Mode().Perm() != mode {
				t.Errorf("%s, renamed from plan.md at %v, = %v, %v; want it at %v", nowFile, mode, info, err, mode)
			}
		})
	}
}

func TestMigrationToFormat2Refuses(t *testing.T) {
	const both = "the migration to format 2 failed: .ledger/plan.md and .ledger/now.md both exist, so plan.md can't be renamed to now.md; nothing was written"
	tests := []struct {
		name     string
		settings string
		now      string // now.md's text, where there is one
		want     string
		wantFix  string
	}{
		{
			name:     "both plan.md and now.md",
			settings: settings1,
			now:      "# Now\n",
			want:     both,
			wantFix:  "delete one, keeping in the other what's current, then run ledger migrate again",
		},
		{
			name:     "both plan.md and now.md, the same byte for byte",
			settings: settings1,
			now:      plan,
			want:     both,
			wantFix:  "the two are the same, byte for byte, as a migration cut short leaves them, so deleting .ledger/plan.md is safe; then run ledger migrate again",
		},
		{
			name:     "both page_limit and page_limits",
			settings: "format = 1\nowner = \"Lee\"\npage_limit = 800\npage_limits = { \"CLAUDE.md\" = 80 }\n",
			want: "the migration to format 2 failed: .ledger.toml sets both page_limit and page_limits, so page_limit can't be moved: " +
				"move its limit into page_limits by hand; nothing was written",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProject(t, 2)
			write(t, p.Root, settings.File, tt.settings)
			write(t, p.Root, planFile, plan)
			if tt.now != "" {
				write(t, p.Root, nowFile, tt.now)
			}
			before := snapshot(t, p.Root)
			m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

			_, err := m.Migrate(t.Context(), p)

			if fix := fixOf(err); err == nil || err.Error() != tt.want || fix != tt.wantFix {
				t.Errorf("Migrate() error = %v, fix %q; want %q, fix %q", err, fix, tt.want, tt.wantFix)
			}
			if after := snapshot(t, p.Root); !maps.Equal(after, before) {
				t.Errorf("Migrate() that was refused left the files\n%q\nwant them as they were\n%q", after, before)
			}
		})
	}
}

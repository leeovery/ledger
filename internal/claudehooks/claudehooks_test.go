package claudehooks_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/claudehooks"
)

// installed is Ledger's hooks alone, as Merge writes them into settings that
// had none.
const installed = `{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "startup",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      },
      {
        "matcher": "clear",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      },
      {
        "matcher": "compact",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook guard"
          }
        ]
      }
    ]
  }
}
`

func TestMergeIntoNoSettingsWritesLedgersHooks(t *testing.T) {
	got, added, err := claudehooks.Merge(nil)

	if err != nil || string(got) != installed || !slices.Equal(added, claudehooks.Hooks()) {
		t.Errorf("Merge(nil) = %v, added %v; want every hook added:\n%s\nwant:\n%s", err, added, got, installed)
	}
}

func TestMergeKeepsEveryKeyAndHookAsItWas(t *testing.T) {
	settings := `{
  "permissions": {"allow": ["Bash(go test:*)"]},
  "hooks": {
    "PostToolUse": [{"matcher": "Write", "hooks": [{"type": "command", "command": "gofmt -w \/tmp\u0021", "timeout": 30}]}],
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "check-bash"}]}]
  },
  "model": "opus",
  "statusLine": {"type": "command", "command": "echo \u00e9\/<\"x\""},
  "cleanupPeriodDays": 1e2
}`

	got, added, err := claudehooks.Merge([]byte(settings))

	want := `{
  "permissions": {
    "allow": [
      "Bash(go test:*)"
    ]
  },
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Write",
        "hooks": [
          {
            "type": "command",
            "command": "gofmt -w \/tmp\u0021",
            "timeout": 30
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "command",
            "command": "check-bash"
          }
        ]
      },
      {
        "matcher": "Edit|Write|MultiEdit|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook guard"
          }
        ]
      }
    ],
    "SessionStart": [
      {
        "matcher": "startup",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      },
      {
        "matcher": "clear",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      },
      {
        "matcher": "compact",
        "hooks": [
          {
            "type": "command",
            "command": "ledger hook session-start"
          }
        ]
      }
    ]
  },
  "model": "opus",
  "statusLine": {
    "type": "command",
    "command": "echo \u00e9\/<\"x\""
  },
  "cleanupPeriodDays": 1e2
}
`
	if err != nil || string(got) != want || len(added) != 4 {
		t.Errorf("Merge(settings with other hooks) = %v, added %v:\n%s\nwant:\n%s", err, added, got, want)
	}
}

func TestMergeTwiceChangesNothing(t *testing.T) {
	once, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}

	twice, added, err := claudehooks.Merge(once)

	if err != nil || string(twice) != string(once) || len(added) != 0 {
		t.Errorf("Merge(merged) = %v, added %v, changed %v; want nothing added and the text as it was", err, added, string(twice) != string(once))
	}
}

func TestMergeAddsOnlyTheHooksNotAlreadyThere(t *testing.T) {
	settings := `{"hooks": {"SessionStart": [{"matcher": "clear", "hooks": [{"type": "command", "command": "echo hi"}, {"type": "command", "command": "ledger hook session-start"}]}]}}`

	_, added, err := claudehooks.Merge([]byte(settings))

	want := []claudehooks.Hook{claudehooks.Hooks()[0], claudehooks.Hooks()[2], claudehooks.Hooks()[3]}
	if err != nil || !slices.Equal(added, want) {
		t.Errorf("Merge(settings running session-start on clear) added %v, %v; want %v", added, err, want)
	}
}

func TestMergeCountsAGroupMatchingEverythingAsHoldingTheHook(t *testing.T) {
	tests := []struct {
		name    string
		matcher string
	}{
		{"no matcher", ``},
		{"an empty matcher", `"matcher": "",`},
		{"a star", `"matcher": "*",`},
		{"each source in a regular expression", `"matcher": "startup|clear|compact",`},
		{"a regular expression over the sources", `"matcher": "(startup|cl.*|compact)",`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := `{"hooks": {"SessionStart": [{` + tt.matcher + `"hooks": [{"type": "command", "command": "ledger hook session-start"}]}]}}`

			_, added, err := claudehooks.Merge([]byte(settings))

			if want := claudehooks.Hooks()[3:]; err != nil || !slices.Equal(added, want) {
				t.Errorf("Merge(session-start under %s) added %v, %v; want only %v", tt.name, added, err, want)
			}
		})
	}
}

func TestMergeAddsWhereAGroupsMatcherMissesASource(t *testing.T) {
	settings := `{"hooks": {"SessionStart": [{"matcher": "startup|clear", "hooks": [{"type": "command", "command": "ledger hook session-start"}]}],` +
		`"PreToolUse": [{"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "ledger hook guard"}]}]}}`

	_, added, err := claudehooks.Merge([]byte(settings))

	if want := claudehooks.Hooks()[2:]; err != nil || !slices.Equal(added, want) {
		t.Errorf("Merge(startup|clear, Edit|Write) added %v, %v; want compact and the guard, %v", added, err, want)
	}
}

func TestMergeRefusesSettingsItCannotRead(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		want     string // the message's start: json's own words, which follow, vary by build
	}{
		{"text that isn't JSON", `{"model": "opus",}`, `.claude/settings.json: not JSON: `},
		{"an empty file", ``, `.claude/settings.json: not JSON: it's empty`},
		{"an object cut short", `{"model": "opus"`, `.claude/settings.json: not JSON: it ends before the object does`},
		{"JSON that isn't an object", `["hooks"]`, `.claude/settings.json: not a JSON object`},
		{"two objects", `{} {}`, `.claude/settings.json: not JSON: more follows the object`},
		{"hooks that aren't an object", `{"hooks": []}`, `.claude/settings.json: hooks: not a JSON object`},
		{"an event that isn't a list", `{"hooks": {"PreToolUse": {}}}`, `.claude/settings.json: hooks.PreToolUse isn't a list of hooks: it's an object`},
		{"a hook that isn't a matcher and its hooks", `{"hooks": {"SessionStart": ["ledger"]}}`, `.claude/settings.json: hooks.SessionStart: hook 1 isn't a matcher and its hooks: `},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := claudehooks.Merge([]byte(tt.settings))

			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("Merge(%q) error = %v, want it to start %q", tt.settings, err, tt.want)
			}
		})
	}
}

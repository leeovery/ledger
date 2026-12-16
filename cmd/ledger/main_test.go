package main

import (
	"bytes"
	"strings"
	"testing"
)

// These runs stop before Ledger opens the project, so they never reach git.
func TestRunExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       int
		wantStdout string
		wantStderr string
	}{
		{name: "the version, unstamped", args: []string{"--version"}, want: 0, wantStdout: "ledger version dev\n"},
		{name: "help", args: []string{"--help"}, want: 0, wantStdout: "Usage:\n  ledger [command]"},
		{name: "an unknown command", args: []string{"shwo"}, want: 2, wantStderr: `ledger: unknown command "shwo" for "ledger"`},
		{name: "show without an id", args: []string{"show"}, want: 2, wantStderr: "ledger: accepts 1 arg(s), received 0"},
		{name: "show of what isn't an id", args: []string{"show", "d1"}, want: 2, wantStderr: `ledger: "d1" is not an id, such as D7k2mx or D12`},
		{
			name: "a usage error with --json, as JSON on stdout", args: []string{"show", "--json"}, want: 2,
			wantStdout: `{"error":{"kind":"usage","message":"accepts 1 arg(s), received 0"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(t.Context(), tt.args, strings.NewReader(""), &stdout, &stderr)

			if code != tt.want || !strings.Contains(stdout.String(), tt.wantStdout) || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("run(%q) = %d, stdout %q, stderr %q; want %d, stdout holding %q, stderr holding %q",
					tt.args, code, stdout.String(), stderr.String(), tt.want, tt.wantStdout, tt.wantStderr)
			}
		})
	}
}

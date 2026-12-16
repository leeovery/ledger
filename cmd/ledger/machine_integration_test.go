//go:build integration

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// machine is a person's machine, the test's own: a home, the config folder
// holding the keys folder, a global git config, and a PATH whose first
// ledger is a link to this test binary. Each command a test runs, ledger or
// git, runs in the machine's working folder with its environment; none
// changes the test process's, so tests run in parallel.
type machine struct {
	t        *testing.T
	ledgerAt string            // the link to this test binary, first on the PATH
	dir      string            // the working folder
	vars     map[string]string // the environment set over the test process's
}

// newMachine is a machine of the test's own, its working folder its home.
// The person's git settings, keys and ledger stay out of it.
func newMachine(t *testing.T) *machine {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	link := filepath.Join(bin, "ledger")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	return &machine{t: t, ledgerAt: link, dir: home, vars: map[string]string{
		"HOME":                home,
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL":   filepath.Join(home, ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_EDITOR":          "true",
		"PATH":                bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		// The race runtime sleeps a second as each process it built exits,
		// to catch races at exit; every hook and filter git starts here is
		// this test binary, built with it.
		"GORACE": "atexit_sleep_ms=0",
	}}
}

// on is the machine, its commands run for t, a subtest of the one that
// made it.
func (m *machine) on(t *testing.T) *machine {
	t.Helper()
	c := *m
	c.t = t
	return &c
}

// cd makes dir the working folder.
func (m *machine) cd(dir string) { m.dir = dir }

// setenv sets the variable name to value for each command run after.
func (m *machine) setenv(name, value string) { m.vars[name] = value }

// getenv is the variable name as the machine sets it.
func (m *machine) getenv(name string) string { return m.vars[name] }

// environ is the test process's environment, without its git variables or
// LEDGER_KEY, and the machine's own over it.
func (m *machine) environ() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if _, own := m.vars[name]; own || strings.HasPrefix(name, "GIT_") || name == "LEDGER_KEY" {
			continue
		}
		env = append(env, kv)
	}
	for name, value := range m.vars {
		env = append(env, name+"="+value)
	}
	return env
}

// command is name run with args in dir, on the machine.
func (m *machine) command(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(m.t.Context(), name, args...)
	cmd.Dir = dir
	cmd.Env = m.environ()
	return cmd
}

// ledger runs this ledger with args in the working folder, stdin piped,
// and gives its exit code and what it printed.
func (m *machine) ledger(stdin string, args ...string) (code int, stdout, stderr string) {
	m.t.Helper()
	cmd := m.command(m.dir, m.ledgerAt, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		if _, exited := errors.AsType[*exec.ExitError](err); !exited {
			m.t.Fatalf("ledger %s: %v", strings.Join(args, " "), err)
		}
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// mustLedger runs ledger with args in the working folder, failing the test
// where it fails, and gives what it printed on stdout.
func (m *machine) mustLedger(args ...string) string {
	m.t.Helper()
	code, stdout, stderr := m.ledger("", args...)
	if code != 0 {
		m.t.Fatalf("ledger %s = %d, stdout %q, stderr %q", strings.Join(args, " "), code, stdout, stderr)
	}
	return stdout
}

// gitAt runs git in dir, failing the test where it fails, and gives what
// it printed on stdout.
func (m *machine) gitAt(dir string, args ...string) string {
	m.t.Helper()
	out, stderr, err := m.gitMayAt(dir, args...)
	if err != nil {
		m.t.Fatalf("git %q in %s: %v\n%s", args, dir, err, stderr)
	}
	return out
}

// gitMayAt runs git in dir, and gives what it printed and how it failed.
func (m *machine) gitMayAt(dir string, args ...string) (stdout, stderr string, err error) {
	cmd := m.command(dir, "git", args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func resolvedTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

//go:build integration

package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// machine is a person's machine, the test's own: a home, the config folder
// holding the keys folder, a cache folder, a global git config, and a PATH
// whose first ledger is a link to this test binary. Each command a test
// runs, ledger or git, runs in the machine's working folder with its
// environment; none changes the test process's, so tests run in parallel.
type machine struct {
	t        *testing.T
	ledgerAt string            // the link to this test binary, first on the PATH
	dir      string            // the working folder
	vars     map[string]string // the environment set over the test process's
}

// noMaintenance is the global git config each machine starts from. Each
// commit and push would else start git maintenance detached, which on git
// 2.54 repacks even a small repository, deleting loose files a clone of it
// is still copying.
const noMaintenance = "[maintenance]\n\tauto = false\n"

// newMachine is a machine of the test's own, its working folder its home,
// and its person Lee, by id in its global git config. The person's git
// settings, keys and ledger stay out of it. A data race in any process it
// starts fails the test.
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
	home, races := t.TempDir(), t.TempDir()
	t.Cleanup(func() { failOnRaces(t, races) })
	write(t, filepath.Join(home, ".gitconfig"), noMaintenance+"[ledger]\n\tperson = "+lee+"\n")
	return &machine{t: t, ledgerAt: link, dir: home, vars: map[string]string{
		"HOME":                home,
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"XDG_CACHE_HOME":      filepath.Join(home, ".cache"),
		"GIT_CONFIG_GLOBAL":   filepath.Join(home, ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_EDITOR":          "true",
		"PATH":                bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		// Each ledger here, the test's or a hook or filter git runs, is
		// this test binary, built with the race detector. Its runtime
		// would sleep a second at each exit, and print a race to a stderr
		// no test may read; failOnRaces reads races instead.
		"GORACE": "atexit_sleep_ms=0 log_path=" + filepath.Join(races, "race"),
	}}
}

// The people of the projects the tests set up by hand, by id: Lee alone,
// unless a test lists Dalia too.
const (
	lee   = "p4tq8n"
	dalia = "p7dxw2"
)

// leeAlone lists Lee as the one person of a project of this Ledger's
// format, as its people file does; leeAndDalia lists Dalia too.
const (
	leeAlone    = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n]\n"
	leeAndDalia = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n  { id = \"" + dalia + "\", name = \"Dalia\" },\n\n]\n"
)

// peopleFile is where a project of this Ledger's format lists its people.
const peopleFile = ".ledger/people.toml"

// writeLeeAlone writes the settings of a project of this Ledger's format at
// root, and its people file, listing Lee alone.
func writeLeeAlone(t *testing.T, root string) {
	t.Helper()
	write(t, filepath.Join(root, ".ledger.toml"), "format = 10\n")
	write(t, filepath.Join(root, filepath.FromSlash(peopleFile)), leeAlone)
}

// failOnRaces fails t with each race report a process wrote in dir.
func failOnRaces(t *testing.T, dir string) {
	t.Helper()
	reports, err := filepath.Glob(filepath.Join(dir, "race.*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, report := range reports {
		t.Errorf("a ledger this test started found a data race:\n%s", read(t, report))
	}
}

// on is a copy of the machine, its commands run for t, a subtest of the
// one that made it.
func (m *machine) on(t *testing.T) *machine {
	t.Helper()
	c := *m
	c.t = t
	c.vars = maps.Clone(m.vars)
	return &c
}

// cd makes dir the working folder.
func (m *machine) cd(dir string) { m.dir = dir }

// setenv sets the variable name to value for each command run after.
func (m *machine) setenv(name, value string) { m.vars[name] = value }

// getenv is the variable name as the machine sets it.
func (m *machine) getenv(name string) string { return m.vars[name] }

// environ is the test process's environment, without its git variables,
// LEDGER_KEY, or the id of a Claude Code conversation running the tests,
// and the machine's own over it.
func (m *machine) environ() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if _, own := m.vars[name]; own || strings.HasPrefix(name, "GIT_") || name == "LEDGER_KEY" || name == "CLAUDE_CODE_SESSION_ID" {
			continue
		}
		env = append(env, kv)
	}
	for name, value := range m.vars {
		env = append(env, name+"="+value)
	}
	return env
}

// command is name run with args in dir, on the machine: a name without a
// slash found on the machine's PATH, not the test process's.
func (m *machine) command(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(m.t.Context(), m.lookPath(name), args...)
	cmd.Dir = dir
	cmd.Env = m.environ()
	return cmd
}

// lookPath is the first executable file name names on the machine's PATH,
// or name where it holds a slash or no such file is there.
func (m *machine) lookPath(name string) string {
	if strings.Contains(name, "/") {
		return name
	}
	for _, dir := range filepath.SplitList(m.vars["PATH"]) {
		at := filepath.Join(dir, name)
		if info, err := os.Stat(at); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return at
		}
	}
	return name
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

// unseat takes the machine's person out of its global git config, as on a
// machine that has never joined a project.
func (m *machine) unseat() {
	m.t.Helper()
	m.gitAt(m.dir, "config", "--global", "--unset", "ledger.person")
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

// gitCPU runs git in dir, failing the test where it fails, and gives the
// CPU time, user and system, that git and the processes it waited for
// took, the filter among them. Unlike the wall time, it holds none of
// another process's load.
func (m *machine) gitCPU(dir string, args ...string) time.Duration {
	m.t.Helper()
	cmd := m.command(dir, "git", args...)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		m.t.Fatalf("git %q in %s: %v\n%s", args, dir, err, errOut.String())
	}
	return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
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

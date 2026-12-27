package filter_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
)

// flush stands for a flush packet among the packets a test reads.
const flush = "<flush>"

// gitSide is what git writes to a filter process, packet by packet, as git
// frames it.
type gitSide struct {
	sent bytes.Buffer
}

// greet is the handshake git opens with, offering capabilities.
func (g *gitSide) greet(capabilities ...string) *gitSide {
	g.list("git-filter-client", "version=2")
	for i, c := range capabilities {
		capabilities[i] = "capability=" + c
	}
	return g.list(capabilities...)
}

// ask is a request to carry out command on the file at path, its keys and
// values more, then its content.
func (g *gitSide) ask(command, path, content string, more ...string) *gitSide {
	g.list(append([]string{"command=" + command, "pathname=" + path}, more...)...)
	for chunk := range slices.Chunk([]byte(content), 65516) {
		g.packet(chunk)
	}
	g.sent.WriteString("0000")
	return g
}

func (g *gitSide) list(lines ...string) *gitSide {
	for _, line := range lines {
		g.packet([]byte(line + "\n"))
	}
	g.sent.WriteString("0000")
	return g
}

func (g *gitSide) packet(data []byte) {
	fmt.Fprintf(&g.sent, "%04x", len(data)+4)
	g.sent.Write(data)
}

// packets are what a filter answered, each packet's data, a flush as flush.
func packets(t *testing.T, answered []byte) []string {
	t.Helper()
	var out []string
	for len(answered) > 0 {
		n, err := strconv.ParseUint(string(answered[:4]), 16, 16)
		if err != nil || (n != 0 && n < 4) || int(n) > len(answered) {
			t.Fatalf("the filter answered %q, which isn't a packet", answered)
		}
		if n == 0 {
			out = append(out, flush)
			answered = answered[4:]
			continue
		}
		out = append(out, string(answered[4:n]))
		answered = answered[n:]
	}
	return out
}

// serve runs a filter process on what git sent, with h, and gives what it
// answered and each failure it was told of.
func serve(t *testing.T, g *gitSide, h filter.Handler) ([]string, []error, error) {
	t.Helper()
	var answered bytes.Buffer
	var failed []error
	p := filter.Process{In: &g.sent, Out: &answered, Failed: func(err error) { failed = append(failed, err) }}
	err := p.Serve(t.Context(), h)
	return packets(t, answered.Bytes()), failed, err
}

// greeting is the filter's half of the handshake, taking capabilities.
func greeting(capabilities ...string) []string {
	out := []string{"git-filter-server\n", "version=2\n", flush}
	for _, c := range capabilities {
		out = append(out, "capability="+c+"\n")
	}
	return append(out, flush)
}

// fakeKeyring gives ring to open and seal with, and found to open alone, as
// keys found on another branch, and notes each commit it was asked to open
// a file of. Opening fails with openErr, after finding what it gives, and
// Sealing with sealErr. It holds keys where either ring does.
type fakeKeyring struct {
	ring     crypt.Ring
	found    crypt.Ring
	commits  []string
	openErr  error
	sealErr  error
	unstaged bool
}

func (k *fakeKeyring) Unstaged() bool { return k.unstaged }

func (k *fakeKeyring) Opening(_ context.Context, commit string, _ []byte) (crypt.Ring, error) {
	k.commits = append(k.commits, commit)
	opening, err := k.ring.Merge(k.found)
	return opening, errors.Join(err, k.openErr)
}

func (k *fakeKeyring) Sealing(context.Context) (crypt.Ring, error) { return k.ring, k.sealErr }

func (k *fakeKeyring) HoldsKeys() (bool, error) {
	return len(k.ring.Keys())+len(k.found.Keys()) > 0, nil
}

// fakeStored is what git last stored of each file, by path, as Versions
// gives it. No file is gone from the work tree.
type fakeStored map[string][]string

func (s fakeStored) Versions(_ context.Context, path string) ([][]byte, error) {
	var versions [][]byte
	for _, v := range s[path] {
		versions = append(versions, []byte(v))
	}
	return versions, nil
}

// InIndex is so of each file it holds.
func (s fakeStored) InIndex(_ context.Context, path string) (bool, error) {
	return len(s[path]) > 0, nil
}

func (fakeStored) Gone(context.Context) ([][]byte, error) { return nil, nil }

// newRecord is the filter of a record keys opens and seals, git storing
// nothing of it yet.
func newRecord(keys *fakeKeyring) *filter.Record {
	return &filter.Record{Keys: keys, Stored: fakeStored{}, Warn: func(error) {}}
}

// sealed is text sealed under ring.
func sealed(t *testing.T, ring crypt.Ring, text string) string {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatalf("Seal(%q) error = %v", text, err)
	}
	return string(out)
}

func newRing(tb testing.TB) crypt.Ring {
	tb.Helper()
	k, err := crypt.NewKey(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC))
	if err != nil {
		tb.Fatalf("NewKey() error = %v", err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		tb.Fatalf("NewRing() error = %v", err)
	}
	return r
}

func TestServeGreetsGitAndTakesCleanAndSmudgeAlone(t *testing.T) {
	g := new(gitSide).greet("clean", "smudge", "delay")
	var answered bytes.Buffer

	err := filter.Process{In: &g.sent, Out: &answered, Failed: func(error) {}}.Serve(t.Context(), newRecord(&fakeKeyring{}))

	want := "0016git-filter-server\n000eversion=2\n0000" + "0015capability=clean\n0016capability=smudge\n0000"
	if err != nil || answered.String() != want {
		t.Errorf("Serve() of the handshake answered %q, %v; want %q", answered.String(), err, want)
	}
}

func TestServeTakesOnlyTheCapabilitiesGitOffers(t *testing.T) {
	got, _, err := serve(t, new(gitSide).greet("smudge"), newRecord(&fakeKeyring{}))

	if want := greeting("smudge"); err != nil || !slices.Equal(got, want) {
		t.Errorf("Serve() offered smudge alone answered %q, %v; want %q", got, err, want)
	}
}

func TestServeRefusesAGitThatDoesntSpeakVersion2(t *testing.T) {
	g := new(gitSide)
	g.list("git-filter-client", "version=3")

	_, _, err := serve(t, g, newRecord(&fakeKeyring{}))

	if err == nil {
		t.Error("Serve() of git offering version 3 alone = no error, want refused")
	}
}

func TestServeFailsWhereGitStopsInTheMiddleOfAFile(t *testing.T) {
	g := new(gitSide).greet("clean", "smudge")
	g.list("command=clean", "pathname=.ledger/now.md")
	g.packet([]byte("a line\n"))

	_, _, err := serve(t, g, newRecord(&fakeKeyring{}))

	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Serve() of a file cut short error = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestCleanThenSmudgeGivesBackEveryByte(t *testing.T) {
	keys := &fakeKeyring{ring: newRing(t)}
	plain := "# Now\n\n- a thread\r\n" + strings.Repeat("a line long enough to fill packets\n", 4000) + "no newline"
	cleaned, _, err := serve(t, new(gitSide).greet("clean", "smudge").ask("clean", ".ledger/now.md", plain), newRecord(keys))
	if err != nil {
		t.Fatalf("Serve() of a clean error = %v", err)
	}
	stored := storedContent(t, cleaned[len(greeting("clean", "smudge")):])
	for line := range strings.Lines(stored) {
		if !strings.HasPrefix(line, "L1:") {
			t.Fatalf("clean stored the line %q, want every line sealed", line)
		}
	}

	opening := &fakeKeyring{ring: keys.ring}

	smudged, failed, err := serve(t, new(gitSide).greet("clean", "smudge").ask("smudge", ".ledger/now.md", stored, "treeish=c0ffee"), newRecord(opening))

	if got := storedContent(t, smudged[len(greeting("clean", "smudge")):]); err != nil || len(failed) != 0 || got != plain {
		t.Errorf("smudge of what clean stored gave %q, %v, failing %v; want the plain text back", got, err, failed)
	}
	if !slices.Equal(opening.commits, []string{"c0ffee"}) {
		t.Errorf("smudge asked the keyring of commits %q, want the treeish git named", opening.commits)
	}
}

// storedContent is the content of a successful answer, from answered, the
// packets after the handshake.
func storedContent(t *testing.T, answered []string) string {
	t.Helper()
	if len(answered) < 4 || answered[0] != "status=success\n" || answered[1] != flush || answered[len(answered)-1] != flush || answered[len(answered)-2] != flush {
		t.Fatalf("the filter answered %q, want status=success, the content, and an empty list", answered)
	}
	return strings.Join(answered[2:len(answered)-2], "")
}

func TestALockedCleanAnswersStatusErrorAndServesTheNextFile(t *testing.T) {
	g := new(gitSide).greet("clean", "smudge").
		ask("clean", ".ledger/now.md", "a plain line\n").
		ask("smudge", ".ledger/now.md", "a plain line\n")

	got, failed, err := serve(t, g, newRecord(&fakeKeyring{}))

	want := slices.Concat(greeting("clean", "smudge"), []string{"status=error\n", flush}, []string{"status=success\n", flush, "a plain line\n", flush, flush})
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Serve() of a clean with no key, then a smudge, answered %q, %v; want %q", got, err, want)
	}
	if len(failed) != 1 || !errors.Is(failed[0], crypt.ErrLocked) {
		t.Fatalf("Serve() told of failures %v, want the record locked", failed)
	}
	if _, ok := errors.AsType[*filter.LockedError](failed[0]); !ok {
		t.Errorf("Serve() told of %v, want a *LockedError, which says what to do", failed[0])
	}
	if want := "can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored"; failed[0].Error() != want {
		t.Errorf("the failure reads %q, want %q", failed[0], want)
	}
}

func TestALockedCleanTellsAKeysMakerToStageItsAccessFileFirst(t *testing.T) {
	g := new(gitSide).greet("clean").ask("clean", ".ledger/now.md", "a plain line\n")

	_, failed, err := serve(t, g, newRecord(&fakeKeyring{unstaged: true}))

	locked, ok := errors.AsType[*filter.LockedError](errors.Join(failed...))
	if err != nil || !ok || !locked.Unstaged {
		t.Fatalf("Serve() of a clean with a key made here, unstaged, told of %v, %v; want a *LockedError, Unstaged", failed, err)
	}
	if want := "stage the access file ledger encrypt on wrote first, with git add .ledger/access, then add again"; locked.Fix() != want {
		t.Errorf("Fix() = %q, want %q", locked.Fix(), want)
	}
}

func TestCleanKeepsAFileOfStoredLinesWithNoKey(t *testing.T) {
	stored := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"

	got, failed, err := serve(t, new(gitSide).greet("clean").ask("clean", ".ledger/now.md", stored), newRecord(&fakeKeyring{}))

	if want := slices.Concat(greeting("clean"), []string{"status=success\n", flush, stored, flush, flush}); err != nil || len(failed) != 0 || !slices.Equal(got, want) {
		t.Errorf("Serve() of a clean of stored lines with no key answered %q, %v, failing %v; want them as they are", got, err, failed)
	}
}

func TestASmudgeWhoseKeyringFailsChecksOutWhatItCanAndWarnsOnce(t *testing.T) {
	ring := newRing(t)
	opened := sealed(t, ring, "opened\n")
	other := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"
	broken := errors.New("LEDGER_KEY isn't a key")
	g := new(gitSide).greet("smudge").ask("smudge", ".ledger/now.md", opened+other).ask("smudge", ".ledger/record.jsonl", other)
	var warned []error
	record := &filter.Record{Keys: &fakeKeyring{ring: ring, openErr: broken}, Stored: fakeStored{}, Warn: func(err error) { warned = append(warned, err) }}

	got, failed, err := serve(t, g, record)

	want := slices.Concat(greeting("smudge"),
		[]string{"status=success\n", flush, "opened\n" + other, flush, flush},
		[]string{"status=success\n", flush, other, flush, flush})
	if err != nil || len(failed) != 0 || !slices.Equal(got, want) {
		t.Errorf("Serve() of smudges with a failing keyring answered %q, %v, failing %v; want each file opened as far as the keys found open it", got, err, failed)
	}
	if len(warned) != 1 || !errors.Is(warned[0], broken) {
		t.Fatalf("Serve() warned %v, want the keyring's error once", warned)
	}
	if _, ok := errors.AsType[*filter.LeftSealedError](warned[0]); !ok {
		t.Errorf("Serve() warned %v, want a *LeftSealedError", warned[0])
	}
}

func TestACleanWhoseKeyringFailsAnswersStatusError(t *testing.T) {
	broken := errors.New("the keys cache can't be read")
	record := &filter.Record{Keys: &fakeKeyring{sealErr: broken}, Stored: fakeStored{}, Warn: func(error) { t.Error("a clean warned, want it to fail") }}

	got, failed, err := serve(t, new(gitSide).greet("clean").ask("clean", ".ledger/now.md", "x\n"), record)

	if want := slices.Concat(greeting("clean"), []string{"status=error\n", flush}); err != nil || !slices.Equal(got, want) {
		t.Errorf("Serve() of a clean with a broken keyring answered %q, %v; want status=error", got, err)
	}
	if len(failed) != 1 || !errors.Is(failed[0], broken) {
		t.Errorf("Serve() told of failures %v, want the keyring's", failed)
	}
}

func TestLeftSealedSaysHowToCheckTheLinesOutAgain(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"a cause with no fix", errors.New("git failed"), "once that is fixed, any ledger command checks them out again, opened"},
		{"a cause with a fix", &filter.LockedError{}, (&filter.LockedError{}).Fix() + "; then any ledger command checks them out again, opened"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (&filter.LeftSealedError{Err: tt.err}).Fix(); got != tt.want {
				t.Errorf("Fix() = %q, want %q", got, tt.want)
			}
		})
	}
}

func FuzzServeAnswersInGitsFramingWhateverGitSends(f *testing.F) {
	whole := new(gitSide).greet("clean", "smudge").ask("clean", ".ledger/now.md", "a line\n").ask("smudge", ".ledger/now.md", "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n")
	for _, seed := range []string{whole.sent.String(), "", "0000", "0001", "0003", "ffff", "zzzz", "0013git-filter-client\n0000"} {
		f.Add(seed)
	}
	keys := &fakeKeyring{ring: newRing(f)}
	f.Fuzz(func(t *testing.T, sent string) {
		var answered bytes.Buffer
		p := filter.Process{In: strings.NewReader(sent), Out: &answered, Failed: func(error) {}}

		_ = p.Serve(t.Context(), newRecord(keys)) // what git sent may well be broken: the answer's framing is what's checked

		packets(t, answered.Bytes())
	})
}

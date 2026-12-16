package access_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/keys"
)

// classicKey and classicRecipient are an age key that isn't post-quantum,
// made for these tests, and its public half.
const (
	classicKey       = "AGE-SECRET-KEY-17XNWJR5LAT3JA08QLGZZQWW0VPYZULUV5Q23JFYRUSCV44LHTPPQ6WZET5"
	classicRecipient = "age1gjnq09s8lsqhele6mqmsshm7kltfaajd0s0mx8jcwk838rtfrefske7jp5"
)

func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatalf("GenerateHybridIdentity() error = %v", err)
	}
	return id
}

func newRing(t *testing.T) crypt.Ring {
	t.Helper()
	made := time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC)
	older, err := crypt.NewKey(made)
	if err != nil {
		t.Fatalf("NewKey() error = %v", err)
	}
	newer, err := crypt.NewKey(made.Add(time.Hour))
	if err != nil {
		t.Fatalf("NewKey() error = %v", err)
	}
	ring, err := crypt.NewRing(older, newer)
	if err != nil {
		t.Fatalf("NewRing() error = %v", err)
	}
	return ring
}

func lock(t *testing.T, ring crypt.Ring, recipient string) access.File {
	t.Helper()
	f, err := access.Lock(ring, recipient)
	if err != nil {
		t.Fatalf("Lock(%v) error = %v", ring, err)
	}
	return f
}

func ids(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

func TestAnAccessFileGivesBackItsRingThroughEncodeAndParse(t *testing.T) {
	id, ring := newIdentity(t), newRing(t)
	sealed, err := ring.Seal(crypt.File{Plain: []byte("secret\n")})
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	stored := lock(t, ring, id.Recipient().String()).Encode()

	f, err := access.Parse(stored)
	if err != nil {
		t.Fatalf("Parse(%q) error = %v", stored, err)
	}
	got, err := f.Open(id)

	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if !slices.Equal(ids(got), ids(ring)) {
		t.Errorf("Open() = %v, want %v", got, ring)
	}
	if opened := string(got.Open(sealed)); opened != "secret\n" {
		t.Errorf("the opened ring opens %q as %q, want %q", sealed, opened, "secret\n")
	}
	if again := f.Encode(); !bytes.Equal(again, stored) {
		t.Errorf("Parse(%q).Encode() = %q, want it unchanged", stored, again)
	}
}

func TestAnAccessFileIsTheRecipientLineThenTheArmoredRing(t *testing.T) {
	id := newIdentity(t)
	recipient := id.Recipient().String()

	got := string(lock(t, newRing(t), recipient).Encode())

	head := "recipient: " + recipient + "\n-----BEGIN AGE ENCRYPTED FILE-----\n"
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, "\n-----END AGE ENCRYPTED FILE-----\n") {
		t.Errorf("Lock().Encode() = %q, want %q, the armored ring, and its end line", got, head)
	}
}

func TestAnAccessFileNamesItsRecipientAndHoldsARing(t *testing.T) {
	recipient := newIdentity(t).Recipient().String()

	f := lock(t, newRing(t), recipient)

	if got := f.Recipient(); got != recipient {
		t.Errorf("Lock(ring, %q).Recipient() = %q, want it", recipient, got)
	}
	if !f.HasRing() {
		t.Errorf("Lock(ring, %q).HasRing() = false, want true", recipient)
	}
}

func TestTheZeroFileHasNoRecipientAndNoText(t *testing.T) {
	var f access.File

	if f.Recipient() != "" || f.Encode() != nil || f.HasRing() {
		t.Errorf("File{} = recipient %q, text %q, a ring %t; want none of them", f.Recipient(), f.Encode(), f.HasRing())
	}
}

func TestLockRefusesAnEmptyRing(t *testing.T) {
	f, err := access.Lock(crypt.Ring{}, newIdentity(t).Recipient().String())

	want := "lock the ring: encode a ring: a ring holds at least one key"
	if err == nil || err.Error() != want {
		t.Errorf("Lock(Ring{}) = %q, %v; want %q", f.Encode(), err, want)
	}
}

func TestOpenRefusesAFileLockingNoKeys(t *testing.T) {
	id := newIdentity(t)
	var locked bytes.Buffer
	armored := armor.NewWriter(&locked)
	w, err := age.Encrypt(armored, id.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`{"keys":[]}`)); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), armored.Close()); err != nil {
		t.Fatal(err)
	}
	f, err := access.Parse([]byte("recipient: " + id.Recipient().String() + "\n" + locked.String()))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	ring, err := f.Open(id)

	want := "read the ring the access file locks: decode a ring: a ring holds at least one key"
	if err == nil || err.Error() != want {
		t.Errorf("Open() of a file locking no keys = %v, %v; want %q", ring, err, want)
	}
}

func TestOpenTriesEachKeyGiven(t *testing.T) {
	id, other, ring := newIdentity(t), newIdentity(t), newRing(t)
	f := lock(t, ring, id.Recipient().String())

	got, err := f.Open(other, id)

	if err != nil || !slices.Equal(ids(got), ids(ring)) {
		t.Errorf("Open(another key, its key) = %v, %v; want %v", got, err, ring)
	}
}

func TestAKeyFromAKeysFolderOpensTheFileLockedForIt(t *testing.T) {
	folder := keys.Folder(t.TempDir())
	if _, err := folder.New("other"); err != nil {
		t.Fatalf("New(other) error = %v", err)
	}
	mine, err := folder.New("mine")
	if err != nil {
		t.Fatalf("New(mine) error = %v", err)
	}
	ring := newRing(t)
	f := lock(t, ring, mine.Recipient())
	held, err := folder.Read("")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	var identities []age.Identity
	for _, k := range held.Keys {
		identities = append(identities, k.Identity())
	}

	got, err := f.Open(identities...)

	if err != nil || !slices.Equal(ids(got), ids(ring)) {
		t.Errorf("Open(every key in the folder) = %v, %v; want %v", got, err, ring)
	}
}

func TestOpenSaysNoKeyGivenOpensIt(t *testing.T) {
	classic, err := age.ParseIdentities(strings.NewReader(classicKey))
	if err != nil {
		t.Fatalf("ParseIdentities(a classic key) error = %v", err)
	}
	tests := []struct {
		name string
		keys []age.Identity
	}{
		{"another key", []age.Identity{newIdentity(t)}},
		{"a classic key", classic},
		{"no keys", nil},
	}
	f := lock(t, newRing(t), newIdentity(t).Recipient().String())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.Open(tt.keys...)

			if !errors.Is(err, access.ErrNotOpened) {
				t.Errorf("Open(%s) = %v, %v; want ErrNotOpened", tt.name, got, err)
			}
		})
	}
}

func TestParseReadsAFileThatKeepsOnlyItsRecipient(t *testing.T) {
	id := newIdentity(t)
	recipient := id.Recipient().String()
	tests := []struct {
		name string
		text string
	}{
		{"with a newline", "recipient: " + recipient + "\n"},
		{"with no newline", "recipient: " + recipient},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := access.Parse([]byte(tt.text))

			if err != nil || f.Recipient() != recipient {
				t.Fatalf("Parse(%q) = %v, %v; want the recipient %q", tt.text, f.Recipient(), err, recipient)
			}
			if got, want := string(f.Encode()), "recipient: "+recipient+"\n"; got != want {
				t.Errorf("Parse(%q).Encode() = %q, want %q", tt.text, got, want)
			}
			if f.HasRing() {
				t.Errorf("Parse(%q).HasRing() = true, want false", tt.text)
			}
			if ring, err := f.Open(id); !errors.Is(err, access.ErrNoRing) {
				t.Errorf("Parse(%q).Open() = %v, %v; want no ring", tt.text, ring, err)
			}
		})
	}
}

func TestCutKeepsTheRecipientLineAlone(t *testing.T) {
	id := newIdentity(t)
	recipient := id.Recipient().String()
	f := lock(t, newRing(t), recipient)

	cut := f.Cut()

	if got, want := string(cut.Encode()), "recipient: "+recipient+"\n"; got != want {
		t.Errorf("Cut().Encode() = %q, want %q", got, want)
	}
	if cut.HasRing() {
		t.Error("Cut().HasRing() = true, want false")
	}
	if !f.HasRing() {
		t.Error("the file Cut was called on has no ring after, want it left as it was")
	}
}

func TestParseRefuses(t *testing.T) {
	recipient := newIdentity(t).Recipient().String()
	locked := string(lock(t, newRing(t), recipient).Encode())
	armored := strings.TrimPrefix(locked, "recipient: "+recipient+"\n")
	tests := []struct {
		name string
		text string
	}{
		{"an empty file", ""},
		{"a file with no recipient line", armored},
		{"a classic public key", "recipient: " + classicRecipient + "\n" + armored},
		{"a public key that isn't one", "recipient: age1pq1notakey\n" + armored},
		{"text after the recipient that isn't armor", "recipient: " + recipient + "\nkeys\n"},
		{"text after the armor", locked + "more\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if f, err := access.Parse([]byte(tt.text)); err == nil {
				t.Errorf("Parse(%q) = %v, want refused", tt.text, f.Recipient())
			}
		})
	}
}

func TestLockRefusesAKeyThatIsntPostQuantum(t *testing.T) {
	tests := []struct {
		name      string
		recipient string
	}{
		{"a classic public key", classicRecipient},
		{"a private key given by mistake", newIdentity(t).String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := access.Lock(newRing(t), tt.recipient)

			if err == nil {
				t.Fatalf("Lock(ring, %s) succeeded, want refused", tt.name)
			}
			if strings.Contains(err.Error(), tt.recipient[30:60]) {
				t.Errorf("Lock(ring, %s) error = %q, want the key it was given kept out", tt.name, err)
			}
		})
	}
}

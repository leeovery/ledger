// Package access locks a project's ring for one person's public key, as an
// access file under .ledger/access holds it, and opens it again; and names
// the files there, each person's access file or request for access.
package access

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/record"
)

// Dir is the folder of a project's access files, from the repository's
// root: one for each person the ring is locked for, named by their id, and
// beside them the requests for access not yet granted.
const Dir = record.Dir + "/access"

// GetAccess is what a person does whose machine can't read a record: joins,
// which asks for access with their key, or one it makes, for someone who
// can read it to grant; or brings here the key their access is for.
const GetAccess = "ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; " +
	"where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder"

// ErrNotOpened is returned, wrapped, when no key given opens an access file.
var ErrNotOpened = errors.New("no key here opens it")

// errNoRing is returned, wrapped, by Open on an access file that holds no
// ring, as encryption turned off leaves it.
var errNoRing = errors.New("it holds no ring")

const recipientLine = "recipient: "

// File is an access file: one public key, and the project's ring locked for
// it with age. Where encryption was turned off, the file keeps its public key
// and holds no ring.
type File struct {
	recipient *age.HybridRecipient
	locked    []byte // the ring, armored; nil when the file holds none
}

// Lock is an access file locking the ring for the public key recipient, an
// age post-quantum key (age1pq1…). It refuses an empty ring.
func Lock(ring crypt.Ring, recipient string) (File, error) {
	to, err := parseRecipient(recipient)
	if err != nil {
		return File{}, err
	}
	plain, err := crypt.EncodeRing(ring)
	if err != nil {
		return File{}, fmt.Errorf("lock the ring: %w", err)
	}
	var locked bytes.Buffer
	armored := armor.NewWriter(&locked)
	w, err := age.Encrypt(armored, to)
	if err != nil {
		return File{}, fmt.Errorf("lock the ring: %w", err)
	}
	if _, err := w.Write(plain); err != nil {
		return File{}, fmt.Errorf("lock the ring: %w", err)
	}
	if err := errors.Join(w.Close(), armored.Close()); err != nil {
		return File{}, fmt.Errorf("lock the ring: %w", err)
	}
	return File{recipient: to, locked: locked.Bytes()}, nil
}

// Parse reads an access file: a line "recipient: <public key>", then the
// locked ring, armored, or nothing more where encryption was turned off.
func Parse(data []byte) (File, error) {
	first, rest, _ := bytes.Cut(data, []byte("\n"))
	key, ok := strings.CutPrefix(string(first), recipientLine)
	if !ok {
		return File{}, errors.New(`the first line isn't "recipient: " and a public key`)
	}
	to, err := parseRecipient(key)
	if err != nil {
		return File{}, err
	}
	if len(bytes.TrimSpace(rest)) == 0 {
		return File{recipient: to}, nil
	}
	if _, err := io.Copy(io.Discard, armor.NewReader(bytes.NewReader(rest))); err != nil {
		return File{}, fmt.Errorf("read the locked ring: %w", err)
	}
	return File{recipient: to, locked: bytes.Clone(rest)}, nil
}

// parseRecipient reads a public key, which must be one of age's post-quantum
// keys. A text that isn't one is never quoted back, since it may be a private
// key given by mistake.
func parseRecipient(text string) (*age.HybridRecipient, error) {
	if !strings.HasPrefix(text, "age1pq1") {
		return nil, errors.New("the public key isn't an age post-quantum key, which starts age1pq1")
	}
	to, err := age.ParseHybridRecipient(text)
	if err != nil {
		return nil, fmt.Errorf("read the public key: %w", err)
	}
	return to, nil
}

// Request is a request for access: the public key recipient alone, an age
// post-quantum key (age1pq1…), locking no ring, which someone with access
// grants by locking the ring for it in the person's access file (D873ft).
func Request(recipient string) (File, error) {
	to, err := parseRecipient(recipient)
	if err != nil {
		return File{}, err
	}
	return File{recipient: to}, nil
}

// Encode is the access file as it is stored. The zero File has none.
func (f File) Encode() []byte {
	if f.recipient == nil {
		return nil
	}
	out := []byte(recipientLine + f.Recipient() + "\n")
	return append(out, f.locked...)
}

// Recipient is the public key the file locks the ring for. The zero File has
// none.
func (f File) Recipient() string {
	if f.recipient == nil {
		return ""
	}
	return f.recipient.String()
}

// Cut is the file cut to its recipient line, as encryption turned off
// leaves it: its public key alone, locking no ring, kept so turning
// encryption on again locks the new ring for the same key (D103).
func (f File) Cut() File { return File{recipient: f.recipient} }

// HasRing reports whether the file locks a ring. One that doesn't keeps only
// its recipient, as encryption turned off leaves it.
func (f File) HasRing() bool { return f.locked != nil }

// Open is the ring the file locks, opened with whichever of identities opens
// it. Where none does, the error matches ErrNotOpened.
func (f File) Open(identities ...age.Identity) (crypt.Ring, error) {
	if !f.HasRing() {
		return crypt.Ring{}, fmt.Errorf("open the access file: %w", errNoRing)
	}
	if len(identities) == 0 {
		return crypt.Ring{}, fmt.Errorf("open the access file with no keys: %w", ErrNotOpened)
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(f.locked)), identities...)
	if _, ok := errors.AsType[*age.NoIdentityMatchError](err); ok {
		return crypt.Ring{}, fmt.Errorf("open the access file with %d keys: %w", len(identities), ErrNotOpened)
	}
	if err != nil {
		return crypt.Ring{}, fmt.Errorf("open the access file: %w", err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return crypt.Ring{}, fmt.Errorf("open the access file: %w", err)
	}
	ring, err := crypt.DecodeRing(plain)
	if err != nil {
		return crypt.Ring{}, fmt.Errorf("read the ring the access file locks: %w", err)
	}
	return ring, nil
}

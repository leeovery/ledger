// Package crypt seals a project's record line by line under its ring of
// project keys, and opens it again.
package crypt

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/tink-crypto/tink-go/v2/daead/subtle"
)

// KeyID names a project key: 8 lowercase hex digits, from a SHA-256 of the
// key. It is public, and every stored line carries it.
type KeyID string

// Key is one project key: the 64 secret bytes that seal lines, its id, and
// when it was made. However it is printed or logged, it shows its id alone.
type Key struct {
	id   KeyID
	made time.Time
	// The secret and its cipher are held behind pointers: fmt prints a pointer
	// it reaches inside another value as an address, so a Key it can't ask to
	// format itself, as one in an unexported field, still never shows them.
	secret *[subtle.AESSIVKeySize]byte
	siv    *subtle.AESSIV
}

// NewKey makes a project key from 64 random bytes.
func NewKey(made time.Time) (Key, error) {
	secret := make([]byte, subtle.AESSIVKeySize)
	_, _ = rand.Read(secret) // crypto/rand never fails a read: it crashes the program first
	k, err := keyFrom(secret, made)
	if err != nil {
		return Key{}, fmt.Errorf("make a project key: %w", err)
	}
	return k, nil
}

// keyFrom is the project key holding secret.
func keyFrom(secret []byte, made time.Time) (Key, error) {
	siv, err := subtle.NewAESSIV(secret)
	if err != nil {
		return Key{}, err
	}
	held := (*[subtle.AESSIVKeySize]byte)(secret) // NewAESSIV refuses any other length
	return Key{id: idOf(held), made: made.UTC(), secret: held, siv: siv}, nil
}

// idOf is the id of the key secret. The hash is over a label and the key, so
// the id is never a hash that some other use of the key also makes.
func idOf(secret *[subtle.AESSIVKeySize]byte) KeyID {
	sum := sha256.Sum256(append([]byte("ledger key id\x00"), secret[:]...))
	return KeyID(hex.EncodeToString(sum[:4]))
}

// ID is the key's id.
func (k Key) ID() KeyID { return k.id }

// Made is when the key was made, in UTC.
func (k Key) Made() time.Time { return k.made }

// String names the key by its id.
func (k Key) String() string { return "project key " + string(k.id) }

// Format prints the key as String names it, whatever the verb, so that no
// verb, %d and %x among them, prints its secret.
func (k Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, k.String()) }

// LogValue keeps the key's secret out of a log line.
func (k Key) LogValue() slog.Value { return slog.StringValue(k.String()) }

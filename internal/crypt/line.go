package crypt

import (
	"bytes"
	"encoding/base64"
)

// A line in stored form is "L1:", the id of the key that sealed it, ":", and
// the line sealed with AES-SIV, in base64url with no padding. Nothing is
// bound in beside the line's text, so moving or renaming a file keeps its
// lines' ciphertext.
const (
	storedPrefix = "L1:"
	idLen        = 8
	tagLen       = 16 // AES-SIV's tag: a sealed empty line is this long
)

var b64 = base64.RawURLEncoding.Strict()

// sealLine is text sealed with k, in stored form.
func sealLine(k Key, text []byte) ([]byte, error) {
	sealed, err := k.siv.EncryptDeterministically(text, nil)
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(storedPrefix)+idLen+1+b64.EncodedLen(len(sealed)))
	line = append(line, storedPrefix...)
	line = append(line, k.id...)
	line = append(line, ':')
	return b64.AppendEncode(line, sealed), nil
}

// openLine is the text of a line in stored form whose key the ring holds. It
// is false for any other line, and for one its key doesn't open.
func (r Ring) openLine(line []byte) ([]byte, bool) {
	id, sealed, ok := parseStored(line)
	if !ok {
		return nil, false
	}
	k, ok := r.key(id)
	if !ok {
		return nil, false
	}
	text, err := k.siv.DecryptDeterministically(sealed, nil)
	if err != nil {
		return nil, false
	}
	return text, true
}

// parseStored reads a line in stored form: the id of its key, and its sealed
// bytes. It is strict, so ordinary text never passes for a stored line: the
// id is 8 lowercase hex digits, and the rest is base64url alone, long enough
// to hold a tag.
func parseStored(line []byte) (KeyID, []byte, bool) {
	rest, ok := bytes.CutPrefix(line, []byte(storedPrefix))
	if !ok || len(rest) < idLen+1 || rest[idLen] != ':' {
		return "", nil, false
	}
	id, encoded := rest[:idLen], rest[idLen+1:]
	if !allIn(id, isLowerHex) || !allIn(encoded, isBase64URL) {
		return "", nil, false
	}
	sealed, err := b64.AppendDecode(nil, encoded)
	if err != nil || len(sealed) < tagLen {
		return "", nil, false
	}
	return KeyID(id), sealed, true
}

// isStored reports whether line is in stored form.
func isStored(line []byte) bool {
	_, _, ok := parseStored(line)
	return ok
}

// allIn reports whether b holds at least one byte, and only bytes in.
func allIn(b []byte, in func(byte) bool) bool {
	for _, c := range b {
		if !in(c) {
			return false
		}
	}
	return len(b) > 0
}

func isLowerHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f'
}

// isBase64URL reports whether c is in base64url's alphabet. The decoder skips
// '\r' and '\n', so a line holding one must be refused before it decodes.
func isBase64URL(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_'
}

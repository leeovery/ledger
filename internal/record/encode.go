package record

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// Encode is the entry as one JSON object, as its line of the log holds it:
// type, id, date, by, said and area first, then the rest, each field with a
// value once. It is the one writer of the line format.
func Encode(e Entry) (jsontext.Value, error) {
	b, err := json.Marshal(entryToJSON(e))
	if err != nil {
		return nil, fmt.Errorf("encode the %s %s: %w", e.Type, e.ID, err)
	}
	return b, nil
}

// encodeLine is the entry as a line of the log, its newline included.
func encodeLine(e Entry) ([]byte, error) {
	b, err := Encode(e)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Field is one field of an entry, as its line holds it.
type Field struct {
	Name  string
	Value jsontext.Value
}

// Fields are the entry's fields, as its line holds them, in the line's order.
func Fields(e Entry) ([]Field, error) {
	line, err := Encode(e)
	if err != nil {
		return nil, err
	}
	dec := jsontext.NewDecoder(bytes.NewReader(line))
	if _, err := dec.ReadToken(); err != nil {
		return nil, fmt.Errorf("read back the %s %s: %w", e.Type, e.ID, err)
	}
	var out []Field
	for dec.PeekKind() == '"' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, fmt.Errorf("read back the %s %s: %w", e.Type, e.ID, err)
		}
		name := tok.String() // the next read voids the token, as it does a value
		v, err := dec.ReadValue()
		if err != nil {
			return nil, fmt.Errorf("read back the %s %s: %w", e.Type, e.ID, err)
		}
		out = append(out, Field{Name: name, Value: v.Clone()})
	}
	return out, nil
}

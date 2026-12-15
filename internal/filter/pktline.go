package filter

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// maxData is the most data one packet carries: git's limit of 65520 bytes a
// packet, less the four of its length.
const maxData = 65516

// flushPacket ends a list of packets.
const flushPacket = "0000"

// reader reads git's pkt-line framing: each packet four hex digits of its
// length, those four counted, then its data; "0000" a flush, ending a list.
type reader struct {
	r *bufio.Reader
}

// packet is the next packet's data, and whether it is a flush.
func (p reader) packet() ([]byte, bool, error) {
	var length [4]byte
	if _, err := io.ReadFull(p.r, length[:]); err != nil {
		return nil, false, err
	}
	n, err := strconv.ParseUint(string(length[:]), 16, 16)
	switch {
	case err != nil:
		return nil, false, fmt.Errorf("git sent %q, not a packet's length", length)
	case n == 0:
		return nil, true, nil
	case n < 4:
		return nil, false, fmt.Errorf("git sent the packet %04x, which this filter doesn't take", n)
	}
	data := make([]byte, n-4)
	if _, err := io.ReadFull(p.r, data); err != nil {
		return nil, false, unexpected(err)
	}
	return data, false, nil
}

// list is the text packets up to a flush, each without its newline. Where
// git closes the stream before a list, it is io.EOF.
func (p reader) list() ([]string, error) {
	var lines []string
	for {
		data, flush, err := p.packet()
		switch {
		case errors.Is(err, io.EOF) && len(lines) == 0:
			return nil, io.EOF
		case err != nil:
			return nil, unexpected(err)
		case flush:
			return lines, nil
		}
		lines = append(lines, strings.TrimSuffix(string(data), "\n"))
	}
}

// content is the data of the packets up to a flush, joined.
func (p reader) content() ([]byte, error) {
	var out []byte
	for {
		data, flush, err := p.packet()
		if err != nil {
			return nil, unexpected(err)
		}
		if flush {
			return out, nil
		}
		out = append(out, data...)
	}
}

// unexpected is err, an io.EOF in the middle of what git sends read as the
// stream cut short.
func unexpected(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

// writer writes git's pkt-line framing, buffered until a flush.
type writer struct {
	w *bufio.Writer
}

// list writes each line as a text packet, then a flush, and sends them.
func (p writer) list(lines ...string) error {
	for _, line := range lines {
		if err := p.packet([]byte(line + "\n")); err != nil {
			return err
		}
	}
	return p.flush()
}

// content writes data in as few packets as hold it, then a flush, and sends
// them.
func (p writer) content(data []byte) error {
	for len(data) > 0 {
		n := min(len(data), maxData)
		if err := p.packet(data[:n]); err != nil {
			return err
		}
		data = data[n:]
	}
	return p.flush()
}

func (p writer) packet(data []byte) error {
	if _, err := fmt.Fprintf(p.w, "%04x", len(data)+4); err != nil {
		return err
	}
	_, err := p.w.Write(data)
	return err
}

// flush ends a list, and sends what was written.
func (p writer) flush() error {
	if _, err := p.w.WriteString(flushPacket); err != nil {
		return err
	}
	return p.w.Flush()
}

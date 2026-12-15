// Package filter is Ledger's git filter: it speaks git's long-running
// process protocol, one process for each git command, and seals the
// record's lines as git stores them and opens them as git checks them out.
package filter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// File is a file git hands the filter: its path, from the repository's
// root, its content, and what git says of where it comes from.
type File struct {
	Path string
	// Treeish is the commit, or tree, git is checking the file out of,
	// where it names one, as it does for a clone, a worktree, a switch and
	// a reset.
	Treeish string
	Blob    string // the blob git is checking out, where it names one
	Ref     string // the branch git is checking out, where it names one
	Content []byte
}

// Handler cleans the files git stores, and smudges those it checks out.
type Handler interface {
	Clean(ctx context.Context, f File) ([]byte, error)
	Smudge(ctx context.Context, f File) ([]byte, error)
}

// Process is a long-running filter process: git writes to In, reads the
// answers from Out, and says only that the filter failed where it refuses a
// file, so Failed is told why, for the person to read.
type Process struct {
	In     io.Reader
	Out    io.Writer
	Failed func(err error)
}

// The capabilities this filter takes, of those git offers.
const (
	capClean  = "clean"
	capSmudge = "smudge"
)

// Serve speaks git's long-running filter protocol, version 2, with h
// cleaning and smudging each file git sends, until git closes In. A file h
// refuses is answered status=error, so git fails on it, as filter.<driver>
// .required makes it. Serve's error is the protocol broken, or a stream
// closed in the middle.
func (p Process) Serve(ctx context.Context, h Handler) error {
	in := reader{r: bufio.NewReaderSize(p.In, 1<<16)}
	out := writer{w: bufio.NewWriterSize(p.Out, 1<<16)}
	if err := handshake(in, out); err != nil {
		return fmt.Errorf("git's filter handshake: %w", err)
	}
	for {
		req, err := in.list()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read git's request: %w", err)
		}
		if err := p.answer(ctx, in, out, h, req); err != nil {
			return err
		}
	}
}

// handshake greets git, as version 2 of the protocol has it, and takes
// those capabilities git offers that the filter has: clean and smudge.
func handshake(in reader, out writer) error {
	welcome, err := in.list()
	if err != nil {
		return err
	}
	if len(welcome) == 0 || welcome[0] != "git-filter-client" || !slices.Contains(welcome[1:], "version=2") {
		return fmt.Errorf("git sent %q, not git-filter-client and version=2", welcome)
	}
	if err := out.list("git-filter-server", "version=2"); err != nil {
		return err
	}
	offered, err := in.list()
	if err != nil {
		return err
	}
	var taken []string
	for _, c := range []string{capClean, capSmudge} {
		if slices.Contains(offered, "capability="+c) {
			taken = append(taken, "capability="+c)
		}
	}
	return out.list(taken...)
}

// answer reads the content of the request git sent, as keys and values,
// has h clean or smudge it, and sends the result, or status=error.
func (p Process) answer(ctx context.Context, in reader, out writer, h Handler, req []string) error {
	content, err := in.content()
	if err != nil {
		return fmt.Errorf("read the file git sent: %w", err)
	}
	f, command := request(req, content)
	result, err := run(ctx, h, command, f)
	if err != nil {
		p.Failed(err)
		return out.list("status=error")
	}
	if err := out.list("status=success"); err != nil {
		return err
	}
	if err := out.content(result); err != nil {
		return err
	}
	return out.flush() // an empty list: the status stays success
}

// request is the file a request's keys and values, req, and its content
// make, and the command it gives.
func request(req []string, content []byte) (File, string) {
	f := File{Content: content}
	var command string
	for _, kv := range req {
		key, value, _ := strings.Cut(kv, "=")
		switch key {
		case "command":
			command = value
		case "pathname":
			f.Path = value
		case "treeish":
			f.Treeish = value
		case "blob":
			f.Blob = value
		case "ref":
			f.Ref = value
		}
	}
	return f, command
}

// run has h carry out command on f, saying which file failed.
func run(ctx context.Context, h Handler, command string, f File) ([]byte, error) {
	switch command {
	case capClean:
		out, err := h.Clean(ctx, f)
		if err != nil {
			return nil, fmt.Errorf("can't store %s: %w", f.Path, err)
		}
		return out, nil
	case capSmudge:
		out, err := h.Smudge(ctx, f)
		if err != nil {
			return nil, fmt.Errorf("can't check out %s: %w", f.Path, err)
		}
		return out, nil
	}
	return nil, fmt.Errorf("git asked to %q %s, which this filter doesn't do", command, f.Path)
}

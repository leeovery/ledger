package check

import (
	"context"
	"errors"
	"slices"

	"github.com/leeovery/ledger/internal/record"
)

// renamed are found, the problems a check found with what the log names,
// but with each evidence file the subject lacks that git saw renamed, to a
// path it holds, naming that path and the moved entry that records the
// move. Git's rename is a hint, never the record (D4rrfd). Git is asked
// of every such file at once, and where it fails to answer, found is as it
// was.
func renamed(ctx context.Context, found []error, v subjectView) ([]error, error) {
	var paths []string
	for _, err := range found {
		if absent, ok := errors.AsType[*record.AbsentEvidenceError](err); ok {
			paths = append(paths, absent.Path)
		}
	}
	if len(paths) == 0 {
		return found, nil
	}
	to, err := v.holdings.Renamed(ctx, v.tip, slices.Compact(slices.Sorted(slices.Values(paths))))
	if err != nil && ctx.Err() == nil {
		// git can fail to look, as in a clone without its blobs, offline:
		// the hint is only a hint, so the plain report stands without it.
		return found, nil
	}
	if err != nil {
		return nil, err
	}
	out := slices.Clone(found)
	for i, err := range out {
		out[i] = hint(err, to)
	}
	return out, nil
}

// hint is err, a problem on a line of the log, naming where git saw the
// evidence file it says is absent renamed to, where to says it was.
func hint(err error, to map[string]string) error {
	absent, isAbsent := errors.AsType[*record.AbsentEvidenceError](err)
	l, isLine := errors.AsType[*record.LineError](err)
	if !isAbsent || !isLine {
		return err
	}
	r, seen := to[absent.Path]
	if !seen {
		return err
	}
	return &record.LineError{Num: l.Num, Err: absent.Renamed(r)}
}

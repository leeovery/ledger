package logstore

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestReadGivesNothingForALogNotYetWritten(t *testing.T) {
	got, err := newStore(t).Read(t.Context())

	if err != nil || len(got) != 0 {
		t.Errorf("Read() = %q, %v; want nothing", got, err)
	}
}

func TestAppendHandsOverTheLogAndAddsToItsEnd(t *testing.T) {
	s := newStore(t)
	write(t, s.Path, "one\n")
	var seen string

	err := s.Append(t.Context(), func(log []byte) ([]byte, error) {
		seen = string(log)
		return []byte("two\n"), nil
	})

	if err != nil || seen != "one\n" {
		t.Fatalf("Append() = %v, handing next %q; want nil and %q", err, seen, "one\n")
	}
	if got := read(t, s.Path); got != "one\ntwo\n" {
		t.Errorf("after Append, the log is %q, want %q", got, "one\ntwo\n")
	}
}

func TestAppendWritesNothingWhenNextFails(t *testing.T) {
	s := newStore(t)
	write(t, s.Path, "one\n")
	refused := errors.New("refused")

	err := s.Append(t.Context(), func([]byte) ([]byte, error) { return []byte("two\n"), refused })

	if !errors.Is(err, refused) {
		t.Errorf("Append() = %v, want %v", err, refused)
	}
	if got := read(t, s.Path); got != "one\n" {
		t.Errorf("after a refused Append, the log is %q, want %q", got, "one\n")
	}
}

func TestAppendsOneAfterAnotherEachBuildOnTheOthersText(t *testing.T) {
	s := newStore(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			err := s.Append(t.Context(), func(log []byte) ([]byte, error) {
				return []byte(strings.Repeat("x", strings.Count(string(log), "\n")+1) + "\n"), nil
			})
			if err != nil {
				t.Errorf("Append() = %v", err)
			}
		})
	}
	wg.Wait()

	want := "x\nxx\nxxx\nxxxx\nxxxxx\nxxxxxx\nxxxxxxx\nxxxxxxxx\n"
	if got := read(t, s.Path); got != want {
		t.Errorf("after 8 Appends at once, the log is %q, want each line one longer than the last", got)
	}
}

func TestRewriteReplacesTheLogWhole(t *testing.T) {
	s := newStore(t)
	write(t, s.Path, "one\ntwo\n")
	var seen string

	err := s.Rewrite(t.Context(), func(log []byte) ([]byte, error) {
		seen = string(log)
		return []byte("one\n2\n"), nil
	})

	if err != nil || seen != "one\ntwo\n" {
		t.Fatalf("Rewrite() = %v, handing next %q; want nil and %q", err, seen, "one\ntwo\n")
	}
	if got := read(t, s.Path); got != "one\n2\n" {
		t.Errorf("after Rewrite, the log is %q, want %q", got, "one\n2\n")
	}
}

func TestRewriteWritesNothingWhenTheTextIsTheSame(t *testing.T) {
	s := newStore(t)

	err := s.Rewrite(t.Context(), func(log []byte) ([]byte, error) { return log, nil })

	if _, statErr := os.Stat(s.Path); err != nil || !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("Rewrite() of a log not yet written to the same text = %v, and the log %v; want nil and no log written", err, statErr)
	}
}

func TestRewriteWaitsForAnAppend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		write(t, s.Path, "one\n")
		held, release := make(chan struct{}), make(chan struct{})
		go func() {
			_ = s.Append(t.Context(), func([]byte) ([]byte, error) {
				close(held)
				<-release
				return []byte("two\n"), nil
			})
		}()
		<-held
		go func() {
			synctest.Wait()
			close(release)
		}()

		var seen string
		err := s.Rewrite(t.Context(), func(log []byte) ([]byte, error) {
			seen = string(log)
			return log, nil
		})

		if err != nil || seen != "one\ntwo\n" {
			t.Errorf("Rewrite() while an Append held the lock = %v, handed %q; want nil and the appended log", err, seen)
		}
	})
}

func TestAnAppendWaitsWhileTheLockIsHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		write(t, s.Path, "one\n")
		held, release := make(chan struct{}), make(chan struct{})
		go func() {
			_ = s.Hold(t.Context(), func() error {
				close(held)
				<-release
				return os.WriteFile(s.Path, []byte("held\n"), 0o644)
			})
		}()
		<-held
		go func() {
			synctest.Wait()
			close(release)
		}()

		var seen string
		err := s.Append(t.Context(), func(log []byte) ([]byte, error) {
			seen = string(log)
			return []byte("two\n"), nil
		})

		if err != nil || seen != "held\n" {
			t.Errorf("Append() while Hold ran = %v, handed %q; want nil and what was written under the hold", err, seen)
		}
	})
}

func TestAGuardThatFailsUnderTheLockStopsTheWrite(t *testing.T) {
	s := newStore(t)
	write(t, s.Path, "one\n")
	refused := errors.New("refused")
	held := false
	s.Guard = func() error {
		held = heldElsewhere(t, s)
		return refused
	}

	err := s.Append(t.Context(), func([]byte) ([]byte, error) { return []byte("two\n"), nil })

	if !errors.Is(err, refused) || !held {
		t.Errorf("Append() with a guard that refuses = %v, asked under the lock %t; want its error, asked under the lock", err, held)
	}
	if got := read(t, s.Path); got != "one\n" {
		t.Errorf("the log reads %q after a refused guard, want it as it was", got)
	}
}

// heldElsewhere reports whether another writer finds s's lock taken.
func heldElsewhere(t *testing.T, s Store) bool {
	t.Helper()
	other := Store{Path: s.Path, Lock: s.Lock, Wait: time.Millisecond}
	err := other.Hold(t.Context(), func() error { return nil })
	return errors.Is(err, ErrLocked)
}

func TestHoldGivesBackWhatItsWorkReturned(t *testing.T) {
	s := newStore(t)
	failed := errors.New("failed")

	err := s.Hold(t.Context(), func() error { return failed })

	if !errors.Is(err, failed) {
		t.Errorf("Hold() of work that failed = %v, want its error", err)
	}
	if err := s.Hold(t.Context(), func() error { return nil }); err != nil {
		t.Errorf("Hold() after a failed hold = %v, want the lock let go", err)
	}
}

func TestAppendGivesUpOnALockHeldTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		other := Store{Path: s.Path, Lock: s.Lock} // another session's store, sharing the lock
		held, release := make(chan struct{}), make(chan struct{})
		go func() {
			_ = other.Append(t.Context(), func([]byte) ([]byte, error) {
				close(held)
				<-release
				return nil, nil
			})
		}()
		<-held

		err := s.Append(t.Context(), func([]byte) ([]byte, error) { return []byte("late\n"), nil })

		close(release)
		if !errors.Is(err, ErrLocked) {
			t.Errorf("Append() while another holds the lock = %v, want ErrLocked", err)
		}
		synctest.Wait()
	})
}

func TestAppendStopsWaitingWhenTheContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		held, release := make(chan struct{}), make(chan struct{})
		go func() {
			_ = s.Append(t.Context(), func([]byte) ([]byte, error) {
				close(held)
				<-release
				return nil, nil
			})
		}()
		<-held
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := s.Append(ctx, func([]byte) ([]byte, error) { return []byte("late\n"), nil })

		close(release)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Append() past its context's end = %v, want context.DeadlineExceeded", err)
		}
		synctest.Wait()
	})
}

func newStore(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	return Store{Path: filepath.Join(dir, "record.jsonl"), Lock: filepath.Join(dir, "ledger.lock"), Wait: 5 * time.Second}
}

func write(t *testing.T, path, text string) {
	t.Helper()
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

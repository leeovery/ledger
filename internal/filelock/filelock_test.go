package filelock_test

import (
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/leeovery/ledger/internal/filelock"
)

func take(t *testing.T, path string, wait time.Duration) func() error {
	t.Helper()
	unlock, err := filelock.Take(t.Context(), path, wait)
	if err != nil {
		t.Fatalf("Take(%s) error = %v", path, err)
	}
	return unlock
}

func TestTakeWaitsForAnotherToLetGo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "x.lock")
		unlock := take(t, path, time.Second)
		go func() {
			synctest.Wait()
			_ = unlock()
		}()

		again, err := filelock.Take(t.Context(), path, time.Second)

		if err != nil {
			t.Fatalf("Take() while another held it, then let go = %v, want the lock", err)
		}
		_ = again()
	})
}

func TestTakeGivesUpOnceTheWaitRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "x.lock")
		unlock := take(t, path, time.Second)
		defer func() { _ = unlock() }()

		_, err := filelock.Take(t.Context(), path, time.Second)

		if !errors.Is(err, filelock.ErrHeld) {
			t.Errorf("Take() while another held it all the wait = %v, want ErrHeld", err)
		}
	})
}

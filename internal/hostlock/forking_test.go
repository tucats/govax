//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package hostlock

import (
	"os/exec"
	"sync"
	"testing"
)

// TestCloseWhileForking: a lock let go is free at once however many child
// processes are being started, each of which holds a copy of every
// descriptor for a moment.
func TestCloseWhileForking(t *testing.T) {
	path := lockable(t)
	stop := make(chan struct{})

	var wg sync.WaitGroup

	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = exec.Command("true").Run()
				}
			}
		})
	}

	refused := 0

	for range 3000 {
		f := open(t, path)

		lock, err := TryLockFile(f, path, Exclusive)
		if err != nil {
			refused++
		}

		_ = lock.Close()
		_ = f.Close()
	}

	close(stop)
	wg.Wait()

	if refused != 0 {
		t.Errorf("%d of 3000 refused", refused)
	}
}

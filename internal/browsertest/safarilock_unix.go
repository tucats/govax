//go:build unix

package browsertest

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// safariMu keeps a test process's Safari sessions one at a time; the
// lock file does so across processes ("go test ./..." runs a package's
// tests in a process of its own, several at once).
var safariMu sync.Mutex

// lockSafari waits until no other session of this harness has Safari,
// and returns the function that lets the next have it: Safari allows
// one automation session at a time.
func lockSafari() (func(), error) {
	safariMu.Lock()

	f, err := os.OpenFile(filepath.Join(os.TempDir(), "govax-safari.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		safariMu.Unlock()

		return nil, err
	}

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()

		safariMu.Unlock()

		return nil, err
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()

		safariMu.Unlock()
	}, nil
}

package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/testproc"
)

// TestHomePathCommands: a host file named with a leading "~" is in the
// home directory at DCL, as at a shell: TYPE reads one,
// INITIALIZE/CONTAINER makes a container there that MOUNT/CONTAINER
// mounts, COPY copies one onto that volume and back, and a message names
// one with the home directory spelled out (internal/hostpath, through
// rms's Side and Attach). It sets $HOME (%USERPROFILE% on Windows), so it
// runs in a process of its own.
func TestHomePathCommands(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if err := os.WriteFile(filepath.Join(home, "hello.txt"), []byte("Hello from home\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)

	if got := s.Run(`TYPE "~/hello.txt"`); !strings.Contains(got, "Hello from home") {
		t.Errorf("TYPE ~/hello.txt:\n%s", got)
	}

	if got := s.Run(`INITIALIZE/CONTAINER/SIZE=400 "~/home.dsk" HOMEVOL`); got != "" {
		t.Errorf("INITIALIZE/CONTAINER ~/home.dsk:\n%s", got)
	}

	if _, err := os.Stat(filepath.Join(home, "home.dsk")); err != nil {
		t.Fatalf("the container isn't in the home directory: %v", err)
	}

	if got := s.Run(`MOUNT/CONTAINER="~/home.dsk" DUA5: HOMEVOL`); !strings.Contains(got, "HOMEVOL mounted") {
		t.Errorf("MOUNT/CONTAINER=~/home.dsk:\n%s", got)
	}

	if got := s.Run(`COPY "~/hello.txt" DUA5:[000000]HELLO.TXT`); got != "" {
		t.Errorf("COPY from ~/hello.txt:\n%s", got)
	}

	if got := s.Run(`COPY DUA5:[000000]HELLO.TXT "~/back.txt"`); got != "" {
		t.Errorf("COPY to ~/back.txt:\n%s", got)
	}

	if data, err := os.ReadFile(filepath.Join(home, "back.txt")); err != nil || !strings.Contains(string(data), "Hello from home") {
		t.Errorf("~/back.txt: %q, %v", data, err)
	}

	s.Run("DISMOUNT DUA5:")

	// A message names the file with the home directory spelled out, as
	// VMS names a file by its logical name's translation.
	want := `"` + filepath.Join(home, "missing.txt") + `"`
	if got := s.Run(`TYPE "~/missing.txt"`); !strings.Contains(got, want) {
		t.Errorf("TYPE of a missing file:\n%s\nwant it named %s", got, want)
	}
}

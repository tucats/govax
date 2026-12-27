package exchange

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostlock"
)

// write makes a host file with the text given and returns its path.
func write(t *testing.T, dir, name, text string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestBuildAndCollect: files sent into two probes' directories come back
// as they went, a text file as text and a binary one byte for byte; a
// wildcard brings every match into a directory, named in lower case.
func TestBuildAndCollect(t *testing.T) {
	t.Parallel()

	host := t.TempDir()
	vol := filepath.Join(host, "exchange", "run.dsk")

	text := "line one\n\tand a tab\n\nlast\n"
	binary := string([]byte{0, 1, 2, 0x0a, 0xff, 'x', 0x0d, 0x0a})

	err := Build(vol, "PROBES", 0, []Probe{
		{Name: "one", Sends: []Send{
			{Host: write(t, host, "a.txt", text), VMS: "A.TXT"},
			{Host: write(t, host, "b.txt", "bee\n"), VMS: "B.TXT"},
			{Host: write(t, host, "data.bin", binary), VMS: "DATA.BIN", Binary: true},
		}},
		{Name: "TWO", Sends: []Send{{Host: write(t, host, "c.com", "$ EXIT\n"), VMS: "C.COM"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(host, "out")

	written, err := Collect(vol, "ONE", []Fetch{
		{VMS: "A.TXT", Host: filepath.Join(out, "a.txt")},
		{VMS: "DATA.BIN", Host: filepath.Join(out, "sub", "data.bin"), Binary: true},
		{VMS: "*.TXT", Host: filepath.Join(out, "all")},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		filepath.Join(out, "a.txt"), filepath.Join(out, "sub", "data.bin"),
		filepath.Join(out, "all", "a.txt"), filepath.Join(out, "all", "b.txt"),
	}
	if !slices.Equal(written, want) {
		t.Errorf("written %q, want %q", written, want)
	}

	for path, text := range map[string]string{want[0]: text, want[1]: binary, want[2]: text, want[3]: "bee\n"} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.HasPrefix(got, []byte(text)) {
			t.Errorf("%s: %q (%v), want %q", path, got, err, text)
		}
	}

	if got, _ := os.ReadFile(want[1]); string(got) != binary {
		t.Errorf("the binary file: %q, want %q", got, binary)
	}

	if got, _ := os.ReadFile(want[0]); string(got) != text {
		t.Errorf("the text file: %q, want %q", got, text)
	}

	// The other probe's directory is its own.
	if written, err := Collect(vol, "two", []Fetch{{VMS: "C.COM", Host: filepath.Join(out, "c.com")}}); err != nil || len(written) != 1 {
		t.Errorf("TWO's file: %q, %v", written, err)
	}
}

// TestCollectFailures: a file that isn't there, and a wildcard matching
// nothing, are failures that don't stop the other fetches.
func TestCollectFailures(t *testing.T) {
	t.Parallel()

	host := t.TempDir()
	vol := filepath.Join(host, "run.dsk")

	if err := Build(vol, "PROBES", 2000, []Probe{{Name: "P", Sends: []Send{{Host: write(t, host, "a.txt", "a\n"), VMS: "A.TXT"}}}}); err != nil {
		t.Fatal(err)
	}

	written, err := Collect(vol, "P", []Fetch{
		{VMS: "GONE.TXT", Host: filepath.Join(host, "gone.txt")},
		{VMS: "*.LIS", Host: filepath.Join(host, "lis")},
		{VMS: "A.TXT", Host: filepath.Join(host, "back.txt")},
	})

	if !slices.Equal(written, []string{filepath.Join(host, "back.txt")}) {
		t.Errorf("written %q", written)
	}

	if want := "[P]GONE.TXT isn't on the exchange volume\nno file on the exchange volume matches [P]*.LIS"; err == nil || err.Error() != want {
		t.Errorf("the error: %v", err)
	}

	if _, err := Collect(filepath.Join(host, "none.dsk"), "P", nil); err == nil {
		t.Error("no volume: no error")
	}
}

// TestBuildFailure: a file that can't be sent fails the build, and the
// half-made volume is removed.
func TestBuildFailure(t *testing.T) {
	t.Parallel()

	host := t.TempDir()
	vol := filepath.Join(host, "run.dsk")

	err := Build(vol, "PROBES", 0, []Probe{{Name: "P", Sends: []Send{{Host: filepath.Join(host, "missing.txt"), VMS: "M.TXT"}}}})
	if err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Errorf("the error: %v", err)
	}

	if _, serr := os.Stat(vol); !os.IsNotExist(serr) {
		t.Errorf("the volume is still there: %v", serr)
	}
}

// TestBusy: a volume a govax process has is neither built over nor
// deleted.
func TestBusy(t *testing.T) {
	path := write(t, t.TempDir(), "busy.dsk", "in use")

	lock, err := hostlock.TryLockShared(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := Build(path, "PROBE", 4000, nil); !errors.Is(err, hostlock.ErrLocked) {
		t.Errorf("Build: %v", err)
	}

	if err := Remove(path); !errors.Is(err, hostlock.ErrLocked) {
		t.Errorf("Remove: %v", err)
	}

	if b, err := os.ReadFile(path); err != nil || string(b) != "in use" {
		t.Errorf("the volume was changed: %q, %v", b, err)
	}

	_ = lock.Close()

	if err := Remove(path); err != nil {
		t.Error(err)
	}
}

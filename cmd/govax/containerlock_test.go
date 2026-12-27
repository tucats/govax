package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/hostlock"
)

// TestHostCommandsBusy: a host command leaves a container that a govax
// session has as it is, and says it is in use; one that only reads is let
// in beside a reader (docs/planning/PHASE-207 - container locking.md,
// Decision 8).
func TestHostCommandsBusy(t *testing.T) {
	dir := t.TempDir()

	reel := filepath.Join(dir, "reel.tap")
	if err := tapeBuild([]string{reel, "BUSY01"}, false, false, io.Discard); err != nil {
		t.Fatal(err)
	}

	disk := filepath.Join(dir, "disk.dsk")
	if err := damage.BuildSample(disk, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	text := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(text, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	analyze := func(repair bool) func() error {
		return func() error {
			return analyzeDiskStructure([]string{disk}, analyzeFlags{diskStructure: true, repair: repair}, io.Discard)
		}
	}

	for _, c := range []struct {
		name, path string
		reads      bool
		run        func() error
	}{
		{"tape list", reel, true, func() error { return tapeList([]string{reel}, false, io.Discard) }},
		{"tape check", reel, true, func() error { return tapeCheck([]string{reel}, io.Discard) }},
		{"tape files", reel, true, func() error { return tapeFiles([]string{reel}, false, io.Discard) }},
		{"tape extract", reel, true, func() error { return tapeExtract([]string{reel, t.TempDir()}, "", io.Discard) }},
		{"tape add", reel, false, func() error { return tapeAdd([]string{reel, text}, false, io.Discard) }},
		{"tape trim", reel, false, func() error { return tapeTrim([]string{reel}, io.Discard) }},
		{"tape create --replace", reel, false, func() error { return tapeCreate([]string{reel}, true, io.Discard) }},
		{"tape build --replace", reel, false, func() error { return tapeBuild([]string{reel, "NEW001"}, false, true, io.Discard) }},
		{"analyze", disk, true, analyze(false)},
		{"analyze --repair", disk, false, analyze(true)},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, err := os.ReadFile(c.path)
			if err != nil {
				t.Fatal(err)
			}

			for _, mode := range []hostlock.Mode{hostlock.Exclusive, hostlock.Shared} {
				take := hostlock.TryLock
				if mode == hostlock.Shared {
					take = hostlock.TryLockShared
				}

				lock, err := take(c.path)
				if err != nil {
					t.Fatal(err)
				}

				err = c.run()
				_ = lock.Close()

				refused := err != nil && strings.Contains(err.Error(), "in use by another")
				if want := mode == hostlock.Exclusive || !c.reads; refused != want {
					t.Errorf("held %v: refused %v, want %v: %v", mode, refused, want, err)
				}
			}

			after, err := os.ReadFile(c.path)
			if err != nil || !bytes.Equal(before, after) {
				t.Errorf("the container was changed (%v)", err)
			}
		})
	}
}

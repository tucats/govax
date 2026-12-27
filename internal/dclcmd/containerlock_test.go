package dclcmd_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/rms"
)

// TestMountContainerBusy: MOUNT/CONTAINER refuses a container another
// session has for writing, the host told which file; two sessions may
// both read one with /NOWRITE (docs/planning/PHASE-207 - container
// locking.md, Decisions 4 and 6).
func TestMountContainerBusy(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	s.Console.RTL.System.HostReports = &hostdiag.Reporter{}

	path := filepath.Join(t.TempDir(), "shared.dsk")
	if err := damage.BuildSample(path, "SHARED"); err != nil {
		t.Fatal(err)
	}

	other := rms.NewMountTable()
	if err := other.Mount("DUA9", path, true); err != nil {
		t.Fatal(err)
	}

	mount := `MOUNT/CONTAINER="` + path + `" DUA4:`

	for _, line := range []string{mount, strings.Replace(mount, "MOUNT", "MOUNT/NOWRITE", 1)} {
		got := s.Run(line)
		if !strings.Contains(got, `%MOUNT-F-BUSY, container "`+path+`" is in use by another govax session`) {
			t.Errorf("%s beside a writer:\n%s", line, got)
		}

		if _, ok := s.Console.Mounts.AttachmentOf("DUA4"); ok {
			t.Errorf("%s left the container in the drive", line)
		}
	}

	if err := other.Dismount("DUA9"); err != nil {
		t.Fatal(err)
	}

	if err := other.Mount("DUA9", path, false); err != nil {
		t.Fatal(err)
	}

	defer func() { _ = other.Dismount("DUA9") }()

	if got := s.Run(mount); !strings.Contains(got, "%MOUNT-F-BUSY") {
		t.Errorf("a writer beside a reader:\n%s", got)
	}

	if got := s.Run(strings.Replace(mount, "MOUNT", "MOUNT/NOWRITE", 1)); !strings.Contains(got, "SHARED mounted on") ||
		strings.Contains(got, "WRITELOCK") {
		t.Errorf("a reader beside a reader:\n%s", got)
	}

	if err := other.Dismount("DUA9"); err != nil {
		t.Fatal(err)
	}

	if err := other.Mount("DUA9", path, true); err == nil {
		t.Error("a writer was let in beside this session's reader")
	}
}

// TestDefaultVolumeBusy: a default volume another session has isn't
// mounted, with the reason, and the session goes on without it.
func TestDefaultVolumeBusy(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	path := filepath.Join(t.TempDir(), "work.dsk")
	if err := damage.BuildSample(path, "WORK"); err != nil {
		t.Fatal(err)
	}

	other := rms.NewMountTable()
	if err := other.Mount("DUA9", path, true); err != nil {
		t.Fatal(err)
	}

	defer func() { _ = other.Dismount("DUA9") }()

	var out bytes.Buffer

	was := s.Console.Out
	s.Console.Out = &out
	s.Console.Commands().MountDefaultVolume(dclcmd.DefaultVolume{File: path, Device: "DUA7"})
	s.Console.Out = was

	got := out.String()
	if !strings.Contains(got, "%MOUNT-W-NODEFAULT") || !strings.Contains(got, "-MOUNT-F-BUSY") {
		t.Errorf("the default volume:\n%s", got)
	}

	if _, mounted := s.Console.Mounts.Lookup("DUA7"); mounted {
		t.Error("it is mounted")
	}
}

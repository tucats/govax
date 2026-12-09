package rms

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/hfs"
)

// TestCondition holds Session.Condition to its rules
// (docs/planning/PHASE-157 - normalized messages.md, D.1): each failure a
// read of a volume or host file gives, as a message names it.
func TestCondition(t *testing.T) {
	t.Parallel()

	s, _ := newDirectoryTestSession(t)
	if err := s.SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	host := t.TempDir()
	if err := os.Mkdir(filepath.Join(host, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	read := func(spec string, hostFile bool) error {
		_, _, err := s.ReadRecordFile(FileLocation{Host: hostFile, Name: spec}, TextRecords)

		return err
	}

	for _, tc := range []struct {
		what      string
		spec      string
		host      bool
		name      string
		status    string
		stv       string
		wantsHost bool
	}{
		{"a missing file", "NOSUCH.TXT", false, "DUA0:[000000]NOSUCH.TXT;", "RMS$_FNF", "", false},
		{"a missing directory", "[NOSUCHDIR]NOSUCH.TXT", false, "DUA0:[NOSUCHDIR]NOSUCH.TXT;", "RMS$_DNF", "SS$_NOSUCHFILE", false},
		{"a device that doesn't exist", "NOSUCHDEV:NOSUCH.TXT", false, "NOSUCHDEV:[000000]NOSUCH.TXT;", "RMS$_DEV", "SS$_NOSUCHDEV", false},
		{"a missing host file", filepath.Join(host, "nosuch.txt"), true, `"` + filepath.Join(host, "nosuch.txt") + `"`, "RMS$_FNF", "", true},
		{"a missing host directory", filepath.Join(host, "nodir", "nosuch.txt"), true, `"` + filepath.Join(host, "nodir", "nosuch.txt") + `"`, "RMS$_DNF", "SS$_NOSUCHFILE", true},
		{"a host directory", filepath.Join(host, "dir"), true, `"` + filepath.Join(host, "dir") + `"`, "HFS$_ISDIR", "", true},
	} {
		got := s.Condition(read(tc.spec, tc.host), tc.spec, "", false)

		want := FileCondition{Name: tc.name, Host: tc.wantsHost, Status: conditionValue(t, tc.status)}
		if tc.stv != "" {
			want.STV = conditionValue(t, tc.stv)
		}

		if got != want {
			t.Errorf("%s: %+v, want %+v", tc.what, got, want)
		}
	}

	// The default name gives a missing file its type.
	if got := s.Condition(read("NOSUCH.MAR", false), "NOSUCH", ".MAR", false); got.Name != "DUA0:[000000]NOSUCH.MAR;" {
		t.Errorf("with a default name: %q", got.Name)
	}

	// Without a session, the error alone: the name as given, uppercased,
	// and a volume file not found is RMS$_FNF.
	var none *Session
	if got := none.Condition(read("[NOSUCHDIR]X.TXT", false), "[nosuchdir]x.txt", "", false); got.Name != "[NOSUCHDIR]X.TXT" || got.Status != rmsFileNotFound {
		t.Errorf("without a session: %+v", got)
	}

	// A file made in a directory that isn't there is RMS$_DNF, and one
	// made on a volume mounted read-only RMS$_WLK.
	create := func(spec string) error {
		_, err := s.CreateRecordFile(FileLocation{Name: spec}, TextRecords, [][]byte{[]byte("x")})

		return err
	}

	if got := s.Condition(create("[NOSUCHDIR]Y.OBJ"), "[NOSUCHDIR]Y.OBJ", "", true); got.Status != rmsDirNotFound || got.STV != ssNoSuchFile {
		t.Errorf("made in a missing directory: %+v", got)
	}

	readOnly := newTestVolumeFile(t, "ROVOL")
	if err := s.Mounts.Mount("DUA1", readOnly, false); err != nil {
		t.Fatal(err)
	}

	if got := s.Condition(create("DUA1:[000000]Y.OBJ"), "DUA1:[000000]Y.OBJ", "", true); got.Status != rmsWriteLocked {
		t.Errorf("made on a volume mounted read-only: %+v", got)
	}

	// An error nothing knows is RMS$_RER for a read, RMS$_WER for a write.
	if got := s.Condition(os.ErrClosed, "X.TXT", "", false); got.Status != rmsReadError {
		t.Errorf("an unknown read error: %+v", got)
	}

	if got := s.Condition(os.ErrClosed, "X.TXT", "", true); got.Status != rmsWriteError {
		t.Errorf("an unknown write error: %+v", got)
	}
}

// conditionValue is the condition value VMS names name: an RMS$, SS$, or
// HFS$ condition.
func conditionValue(t *testing.T, name string) uint32 {
	t.Helper()

	if name == "HFS$_ISDIR" {
		return hfs.StatusIsDir
	}

	return vmsConst(name)
}

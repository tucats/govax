package dclshr_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// typeSystem is a system whose TYPE is TYPE.EXE, as every system volume
// has it: SYS$SYSTEM:TYPE.EXE and SYS$SHARE:DCLSHR.EXE, which CONSOLE.DCL's
// verb TYPE names; with the default directory [TEST], empty.
func typeSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// handlerSystem is a system whose TYPE is govax's Go handler: TYPE.EXE
// deleted, DCL runs the handler bound to the verb instead, with nothing
// said (docs/planning/PHASE-154 - native TYPE.md, D.1); with the default
// directory [TEST], empty.
func handlerSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("DELETE SYS$SYSTEM:TYPE.EXE;*",
		"CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// TestTypeImage types files with TYPE.EXE: one file; a wildcard, each
// file under its heading; a list, whose second element takes the first's
// directory; and a name that finds nothing, SEARCHFAIL in TYPE's
// facility, with the list going on after it and $STATUS its condition
// value, marked shown.
func TestTypeImage(t *testing.T) {
	t.Parallel()

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "alpha one", "alpha two")
	s.WriteText("[TEST]B.TXT", "beta")
	s.Quietly("CREATE/DIRECTORY [.SUB]")
	s.WriteText("[TEST.SUB]C.TXT", "gamma")
	s.WriteText("[TEST.SUB]D.TXT", "delta")

	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"TYPE A.TXT", []string{"alpha one", "alpha two"}},
		{"TYPE *.TXT", []string{
			" ", "SYS$SYSDEVICE:[TEST]A.TXT;1", " ", "alpha one", "alpha two",
			" ", "SYS$SYSDEVICE:[TEST]B.TXT;1", " ", "beta",
		}},
		// A list's first element isn't headed, its second and later are
		// (VMS 7.1: testdata/msg157's F35, sel139's T06).
		{"TYPE [.SUB]C.TXT,D.TXT", []string{
			"gamma",
			" ", "SYS$SYSDEVICE:[TEST.SUB]D.TXT;1", " ", "delta",
		}},
		{"TYPE NOSUCH.TXT,B.TXT", []string{
			"%TYPE-W-SEARCHFAIL, error searching for SYS$SYSDEVICE:[TEST]NOSUCH.TXT;",
			"-RMS-E-FNF, file not found",
			" ", "SYS$SYSDEVICE:[TEST]B.TXT;1", " ", "beta",
		}},
		{"TYPE B.TXT,NOSUCH.TXT", []string{
			"beta",
			"%TYPE-W-SEARCHFAIL, error searching for SYS$SYSDEVICE:[TEST]NOSUCH.TXT;",
			"-RMS-E-FNF, file not found",
		}},
	} {
		got := strings.TrimSuffix(s.Run(tc.command), "\n")
		if want := strings.Join(tc.want, "\n"); got != want {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", tc.command, got, want)
		}
	}

	s.Run("TYPE NOSUCH.TXT")

	if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X10951238\"\n" {
		t.Errorf("$STATUS after SEARCHFAIL: %q", got)
	}
}

// TestTypeHandlerCases: TYPE is TYPE.EXE while it is there, host files
// included (docs/planning/PHASE-156 - host file system library.md, D.13):
// a host path, with /HOST before or after it, is typed by the image.
// Only TYPE.EXE reads TYPE$DEFAULT_FILESPEC, so with it .TXT, "host" (no
// type) is host.txt to the image and host.lis, not found, to the Go
// handler: which TYPE ran shows. SYS$SHARE:DCLSHR.EXE deleted, TYPE.EXE
// still runs, on the DCLSHR built into govax; TYPE.EXE deleted, TYPE is
// the handler, with nothing said.
func TestTypeHandlerCases(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	hostFile := filepath.Join(dir, "host.txt")

	if err := os.WriteFile(hostFile, []byte("from the host\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "alpha")
	s.Quietly(`DEFINE TYPE$DEFAULT_FILESPEC ".TXT"`)

	noType := `"` + filepath.Join(dir, "host") + `"`
	for _, command := range []string{"TYPE " + noType, "TYPE/HOST " + noType, "TYPE " + noType + "/HOST"} {
		if got := s.Run(command); got != "from the host\n" {
			t.Errorf("%s, by TYPE.EXE: %q", command, got)
		}
	}

	if got := s.Run("TYPE A"); got != "alpha\n" {
		t.Errorf("TYPE A with TYPE.EXE: %q", got)
	}

	s.Quietly("DELETE SYS$SHARE:DCLSHR.EXE;*")

	if got := s.Run("TYPE A"); got != "alpha\n" {
		t.Errorf("TYPE A without SYS$SHARE:DCLSHR.EXE: %q", got)
	}

	if got := s.Run("TYPE " + noType); got != "from the host\n" {
		t.Errorf("TYPE %s without SYS$SHARE:DCLSHR.EXE: %q", noType, got)
	}

	s.Quietly("DELETE SYS$SYSTEM:TYPE.EXE;*")

	if got := s.Run("TYPE A.TXT"); got != "alpha\n" {
		t.Errorf("TYPE A.TXT without TYPE.EXE: %q", got)
	}

	if got := s.Run("TYPE A"); !strings.Contains(got, "A.LIS") {
		t.Errorf("TYPE A without TYPE.EXE, not the handler's: %q", got)
	}

	if got := s.Run("TYPE " + noType); !strings.Contains(got, "host.lis") {
		t.Errorf("TYPE %s without TYPE.EXE, not the handler's: %q", noType, got)
	}

	if got := s.Run(`TYPE "` + hostFile + `"`); got != "from the host\n" {
		t.Errorf("a host file without TYPE.EXE: %q", got)
	}
}

// TestMyTypeVerb: README.TXT's way to try a TYPE.EXE of one's own works:
// MYTYPE.CLD, from the examples directory, defines MYTYPE, whose image is
// MYTYPE_DIR:TYPE (here the supplied one, in SYS$SYSTEM), and MYTYPE
// types as TYPE does, its qualifiers and the file list included.
func TestMyTypeVerb(t *testing.T) {
	t.Parallel()

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "alpha")
	s.WriteText("[TEST]B.TXT", "beta")
	s.Quietly("DEFINE MYTYPE_DIR SYS$SYSTEM:",
		"SET COMMAND SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]MYTYPE")

	for _, command := range []string{"A.TXT", "*.TXT/EXCLUDE=B", "A.TXT,B.TXT", "A"} {
		got, want := s.Run("MYTYPE "+command), s.Run("TYPE "+command)
		if got != want {
			t.Errorf("MYTYPE %s:\n%q\nTYPE %s:\n%q", command, got, command, want)
		}
	}

	if got := s.Run("MYTYPE A.TXT"); got != "alpha\n" {
		t.Errorf("MYTYPE A.TXT: %q", got)
	}
}

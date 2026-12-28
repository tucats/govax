package dclshell_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestRunHostQualifier: /HOST after RUN's file name means a host file
// whatever the name looks like, in a subprocess as in process 1. The
// default directory is on a volume, so a bare name without /HOST is the
// volume's file (rms's rule 4), and two images of one name, one on the
// volume and one in the host's current directory, show which was run. A
// subprocess's RUN once dropped /HOST and ran the volume's image.
//
// It changes the test process's directory, so it isn't parallel.
func TestRunHostQualifier(t *testing.T) {
	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[RUNHOST]", "SET DEFAULT SYS$SYSDEVICE:[RUNHOST]")

	source := func(from string) []string {
		return []string{
			"\t.TITLE\tWHICH",
			"MSG:\t.ASCID\t/WHICH: from the " + from + "/",
			"\t.ENTRY\tSTART,^M<>",
			"\tPUSHAQ\tMSG",
			"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
			"\tMOVL\t#1,R0",
			"\tRET",
			"\t.END\tSTART",
		}
	}

	s.WriteText("[RUNHOST]WHICH.MAR", source("volume")...)
	s.Quietly("MACRO WHICH", "LINK WHICH")

	dir := t.TempDir()
	mar, obj, exe := filepath.Join(dir, "which.mar"), filepath.Join(dir, "which.obj"), filepath.Join(dir, "which.exe")

	if err := os.WriteFile(mar, []byte(strings.Join(source("host"), "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s.Quietly(`MACRO "`+mar+`"/OBJECT="`+obj+`"`, `LINK "`+obj+`"/EXECUTABLE="`+exe+`"`)

	// A bare name with /HOST is a file in the host's current directory.
	t.Chdir(dir)

	for _, c := range []struct{ line, want string }{
		{"RUN WHICH", "from the volume"},
		{"RUN WHICH/HOST", "from the host"},
		{"RUN WHICH.EXE/HOST", "from the host"},
		{"SPAWN RUN WHICH", "from the volume"},
		{"SPAWN RUN WHICH/HOST", "from the host"},
		{"SPAWN RUN WHICH.EXE/HOST", "from the host"},
		{"SPAWN RUN/NODEBUG WHICH/HOST", "from the host"},
	} {
		out := s.Run(c.line)

		if !strings.Contains(out, "WHICH: "+c.want) {
			t.Errorf("%s: want %q, got:\n%s", c.line, c.want, out)
		}
	}

	// In a procedure that a subprocess runs, the same.
	proc := filepath.Join(dir, "which.com")
	if err := os.WriteFile(proc, []byte("$ RUN WHICH/HOST\n$ RUN WHICH\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := s.Run(`SPAWN @"` + proc + `"`)

	host, volume := strings.Index(out, "WHICH: from the host"), strings.Index(out, "WHICH: from the volume")
	if host < 0 || volume < host {
		t.Errorf("the procedure's RUNs, the host's image and then the volume's:\n%s", out)
	}
}

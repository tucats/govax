package dclcmd_test

import (
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestCopySysInput is COPY and APPEND of SYS$INPUT in a command
// procedure (docs/planning/PHASE-211 - deviations round.md, subtask 6):
// the input is the data lines after the command, as it is for CREATE
// and TYPE, and not a file to look up. COPY SYS$INPUT was
// %DCL-E-AMBIGUOUS, and APPEND SYS$INPUT took the default directory's
// files for its input.
//
// The cases: the name with and without its colon; a logical name that
// leads to SYS$INPUT; APPEND to a file that is there; APPEND/NEW_VERSION
// to one that isn't; and /LOG, which counts the records.
func TestCopySysInput(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.WriteText("[000000]C.COM",
		"$ COPY SYS$INPUT OUT.TXT",
		"line one",
		"line two",
		"$ TYPE OUT.TXT",
		"$ COPY SYS$INPUT: OUT.TXT",
		"with a colon",
		"$ TYPE OUT.TXT",
		"$ APPEND SYS$INPUT OUT.TXT",
		"appended",
		"$ TYPE OUT.TXT",
		"$ DEFINE/USER INFILE SYS$INPUT",
		"$ COPY/LOG INFILE NAMED.TXT",
		"through a name",
		"and a second record",
		"$ TYPE NAMED.TXT",
		"$ APPEND/NEW_VERSION/LOG SYS$INPUT NEW.TXT",
		"made by append",
		"$ TYPE NEW.TXT",
		"$ DIRECTORY/NOHEADING/NOTRAILING OUT.TXT;*",
	)

	s.Quietly("SET DEFAULT DUA0:[000000]")

	want := "line one\nline two\n" +
		"with a colon\n" +
		"with a colon\nappended\n" +
		"%COPY-S-COPIED, SYS$INPUT: copied to DUA0:[000000]NAMED.TXT;1 (2 records)\n" +
		"through a name\nand a second record\n" +
		"%APPEND-I-CREATED, DUA0:[000000]NEW.TXT;1 created\n" +
		"%APPEND-S-COPIED, SYS$INPUT: copied to DUA0:[000000]NEW.TXT;1 (1 record)\n" +
		"made by append\n" +
		"DUA0:[000000]OUT.TXT;2\nDUA0:[000000]OUT.TXT;1\n"

	if got := s.Run("@C"); got != want {
		t.Errorf("@C:\n got %q\nwant %q", got, want)
	}
}

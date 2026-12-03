package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// mcrProgram is a program that prints where it was linked from: from, one
// word, is its message.
func mcrProgram(from string) string {
	return `	.TITLE	MCRT
	.PSECT	DATA,NOEXE,WRT
MSG:	.ASCID	/` + from + `/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	MCRT,^M<>
	PUSHAQ	MSG
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVL	#1,R0
	RET
	.END	MCRT
`
}

// TestMCRSystemDefault checks the default file specification of MCR's
// image and a foreign command's, SYS$SYSTEM:.EXE: a bare name runs SYS$SYSTEM's image, not the default
// directory's of the same name, which RUN runs; a name with its own
// device and directory keeps them, and one with a directory alone gets
// SYS$SYSTEM's rooted device; and a name SYS$SYSTEM
// has no file of fails as VMS 7.3's DCL fails it (testdata/mp/probe5,
// step 9), naming the image as typed and the file it looked for.
func TestMCRSystemDefault(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	writeText(t, c, "[TEST]MCRT.MAR", sourceLines(mcrProgram("TEST"))...)
	writeText(t, c, "[TEST]MCRS.MAR", sourceLines(mcrProgram("SYSTEM"))...)
	quietly(t, run,
		"MACRO MCRT", "LINK MCRT",
		"MACRO MCRS", "LINK MCRS/EXECUTABLE=SYS$SYSTEM:MCRT.EXE",
		"MT :== $MCRT", "MTD :== $SYS$SYSDEVICE:[TEST]MCRT", "NS :== $NOSUCH",
	)

	for _, tc := range []struct{ command, want string }{
		{"MCR MCRT", "SYSTEM\n"},
		{"MC MCRT", "SYSTEM\n"},
		{"MCR MCRT.EXE", "SYSTEM\n"},
		{"RUN MCRT", "TEST\n"},
		{"MCR SYS$SYSDEVICE:[TEST]MCRT", "TEST\n"},
		{"MCR SYS$SYSTEM:MCRT", "SYSTEM\n"},
		{"MT", "SYSTEM\n"},
		{"MTD", "TEST\n"},
	} {
		if got := run(tc.command); got != tc.want {
			t.Errorf("%s printed %q, want %q", tc.command, got, tc.want)
		}
	}

	got := run("MCR NOSUCH") + run("SHOW SYMBOL $STATUS")

	const want = "%DCL-W-ACTIMAGE, error activating image NOSUCH\n" +
		"-CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSEXE]NOSUCH.EXE;\n" +
		"  $STATUS == \"%X100388B2\"\n"

	if got != want {
		t.Errorf("MCR NOSUCH printed:\n%s\nwant:\n%s", got, want)
	}

	if got := run("NS") + run("SHOW SYMBOL $STATUS"); got != want {
		t.Errorf("NS (NOSUCH as a foreign command) printed:\n%s\nwant:\n%s", got, want)
	}

	// A directory with no device takes SYS$SYSTEM's device, the rooted
	// SYS$SYSROOT, so the directory is one below the root's, as RMS
	// places a directory on a concealed, rooted device.
	got = run("MCR [TEST]MCRT")
	if want := "%DCL-W-ACTIMAGE, error activating image [TEST]MCRT\n" +
		"-CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][TEST]MCRT.EXE;\n"; got != want {
		t.Errorf("MCR [TEST]MCRT printed:\n%s\nwant:\n%s", got, want)
	}

	if strings.Contains(run("MCR AUTHORIZE SHOW SYSTEM/BRIEF"), "ACTIMAGE") {
		t.Error("MCR AUTHORIZE didn't reach govax's AUTHORIZE")
	}
}

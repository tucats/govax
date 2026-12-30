package console

import (
	"bytes"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// PLIGRTL, the PL/I run-time library (docs/planning/PHASE-119 - PLI
// support.md, subtask 4): a MACRO program calls its routines, links against
// it with no options file, and runs, with the image built into govax or one
// of the user's own, in both paging modes; and FTNRTL, found through the
// same table of built-in images, is unchanged (TestFTNRTL).

// pliCaller calls PLIG$VERSION with a string 20 characters long (the text
// is 12, so eight blanks pad it), says whether its value is V1.0's, writes
// a last line, and ends with PLIG$STOP, which writes nothing.
const pliCaller = `	.TITLE	PLICALL
	.PSECT	DATA,WRT,NOEXE,LONG
TEXT:	.BLKB	20
DESC:	.WORD	20
	.BYTE	14,1
	.ADDRESS TEXT
OK:	.ASCID	/version ok/
BAD:	.ASCID	/version wrong/
LAST:	.ASCID	/END OF RUN/
	.PSECT	CODE,NOWRT,EXE,LONG
	.ENTRY	START,^M<R2>
	PUSHAQ	DESC
	CALLS	#1,G^PLIG$VERSION
	MOVL	R0,R2
	PUSHAQ	DESC
	CALLS	#1,G^LIB$PUT_OUTPUT
	MOVAQ	OK,R0
	CMPL	R2,#^X00010000
	BEQL	10$
	MOVAQ	BAD,R0
10$:	PUSHL	R0
	CALLS	#1,G^LIB$PUT_OUTPUT
	PUSHAQ	LAST
	CALLS	#1,G^LIB$PUT_OUTPUT
	CALLS	#0,G^PLIG$STOP
	MOVL	#4,R0
	RET
	.END	START
`

// pliCallerRun is what PLICALL writes, and $STATUS after it: STOP's
// SS$_NORMAL, not the 4 the code after the call would return.
const pliCallerRun = "PLIGRTL V1.0        \nversion ok\nEND OF RUN\n  $STATUS == \"%X00000001\"\n"

func TestPLIRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	eachLoader(t, func(t *testing.T, paging bool) {
		d, c, buf := shareFindConsole(t, paging)
		s := c.ContainerSession

		if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]PLICALL.MAR"}, rms.TextRecords, splitSource(pliCaller)); err != nil {
			t.Fatal(err)
		}

		// SYS$SHARE leads nowhere that holds the library, so the locator
		// gets to the built-in one.
		shareFindRun(t, d, "DEFINE SYS$SHARE DUA2:[000000]")
		shareFindRun(t, d, "MACRO PLICALL")
		shareFindRun(t, d, "LINK PLICALL")

		if out := buf.String(); out != "" {
			t.Errorf("MACRO and LINK said:\n%s", out)
		}

		if got := shareRun(t, d, buf, "PLICALL"); got != pliCallerRun {
			t.Errorf("PLICALL:\n%s\nwant:\n%s", got, pliCallerRun)
		}

		// The program's list of shareable images names PLIGRTL, and
		// the image it ran with was govax's own.
		shareFindRun(t, d, "RUN/NOEXECUTE PLICALL")

		if spec := imageSpec(c, plirtl.Name); spec != rms.BuiltinSpec(plirtl.Name) {
			t.Errorf("%s came from %q", plirtl.Name, spec)
		}

		// The library built from its sources with govax's commands, as
		// its options file says, and named by a logical name, is used
		// instead, at run time and by LINK.
		plirtlBuild(t, d, c)
		buf.Reset()
		shareFindRun(t, d, "DEFINE PLIGRTL DUA1:[000000]PLIGRTL.EXE")

		if got := shareRun(t, d, buf, "PLICALL"); got != pliCallerRun {
			t.Errorf("PLICALL with the user's library:\n%s\nwant:\n%s", got, pliCallerRun)
		}

		shareFindRun(t, d, "RUN/NOEXECUTE PLICALL")

		if spec := imageSpec(c, plirtl.Name); !strings.HasPrefix(spec, "DUA1:[000000]PLIGRTL.EXE") {
			t.Errorf("with PLIGRTL defined, it came from %q", spec)
		}

		shareFindRun(t, d, "LINK/EXECUTABLE=PLICALL2 PLICALL")

		if got := shareRun(t, d, buf, "PLICALL2"); got != pliCallerRun {
			t.Errorf("PLICALL2:\n%s", got)
		}
	})
}

// imageSpec is where the loaded program's shareable image name came from.
func imageSpec(c *Console, name string) string {
	for _, icb := range c.ImageState(nil).ICBList {
		if icb.Name == name {
			return icb.Spec.Name
		}
	}

	return ""
}

// plirtlBuild copies the library's sources to DUA1:[000000], its options
// file as PLIGRTL.OPT, and builds the image there with MACRO and
// LINK/SHAREABLE, as the options file's comment says.
func plirtlBuild(t *testing.T, d *Dispatcher, c *Console) {
	t.Helper()

	s := c.ContainerSession

	copyIn := func(file, name string) {
		data, err := fs.ReadFile(plirtl.Files, file)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name}, rms.TextRecords, splitSource(string(data))); err != nil {
			t.Fatal(err)
		}
	}

	copyIn(plirtl.OptionsFile, plirtl.Name+".OPT")

	sources, err := fs.ReadDir(plirtl.Files, plirtl.SourceDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range sources {
		name := strings.ToUpper(e.Name())
		copyIn(path.Join(plirtl.SourceDir, e.Name()), name)
		// A MACRO module is assembled. The library's message source
		// file is compiled by the Message utility.
		if module, ok := strings.CutSuffix(name, ".MSG"); ok {
			shareFindRun(t, d, "MESSAGE "+module)
		} else {
			shareFindRun(t, d, "MACRO "+strings.TrimSuffix(name, ".MAR"))
		}
	}

	builtin, _ := plirtl.Image(plirtl.Name)
	restore := asBuiltBy(builtin)
	err = d.Dispatch("LINK/SHAREABLE=PLIGRTL/NOSYSLIB PLIGRTL/OPTIONS")
	restore()

	if err != nil && !vmserrors.MessageInhibited(err) {
		t.Fatalf("LINK/SHAREABLE: %v", err)
	}

	built, _, err := s.ReadRawFile(rms.FileLocation{Name: "DUA1:[000000]PLIGRTL.EXE"})
	if err != nil {
		t.Fatal(err)
	}

	checkRebuiltPLIRTL(t, built)
}

// checkRebuiltPLIRTL fails t unless built, a PLIGRTL.EXE built from
// the library's sources with govax's MACRO and LINK, is the built-in image
// but for the link time, the linker's name, and the modules' creation
// times.
func checkRebuiltPLIRTL(t *testing.T, built []byte) {
	t.Helper()

	builtin, _ := plirtl.Image(plirtl.Name)
	if len(built) != len(builtin) {
		t.Fatalf("the commands' library is %d bytes, the built-in one %d", len(built), len(builtin))
	}

	differ := 0

	for i := range built {
		if built[i] != builtin[i] {
			differ++
		}
	}

	if differ > 32 {
		t.Errorf("the commands' library differs from the built-in one in %d bytes", differ)
	}

	if !bytes.Contains(built, []byte("PLIG$STOP")) {
		t.Error("the commands' library has no PLIG$STOP")
	}
}

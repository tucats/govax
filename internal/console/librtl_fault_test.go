package console

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
)

// The LIB$ routines' failures that are signals rather than statuses
// (docs/planning/PHASE-53, subtask 4): an argument a routine can't reach is an
// access violation, as on VMS, and a routine govax lacks signals
// SS$_UNSUPPORTED when called, so an image that names one still runs.

// runMacroProgram assembles, links, and runs source as one module,
// returning R0 and what it wrote (after the kernel's own boot message).
func runMacroProgram(t *testing.T, source string) (uint32, string) {
	t.Helper()

	c := newBootableConsole(t)
	out := &bytes.Buffer{}
	c.Out = out
	dir := t.TempDir()
	path := filepath.Join(dir, "prog")

	writeHostFile(t, path+".mar", source)

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: path + ".mar", Object: path + ".obj"}); err != nil {
		t.Fatalf("MACRO: %v\n%s", err, out.String())
	}

	if err := c.cmd().Link(dclcmd.LinkOptions{Objects: []string{path}, Executable: path + ".exe"}); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	r0 := runImage(t, c, path+".exe")
	_, after, _ := strings.Cut(out.String(), "Kernel initialized\n\r\n\r")

	return r0, after
}

// libraryRow is a traceback row of a PC in a shareable image linked
// without traceback, a run-time library's: blank module and routine
// columns, and the PC as both rel PC and abs PC.
var libraryRow = regexp.MustCompile(`(?m)^ {59}([0-9A-F]{8})  ([0-9A-F]{8})$`)

// maskLibraryRows replaces each of out's libraryRow lines whose two PCs
// agree with "(library)": where LIBRTL is, and so its PCs, depends on
// its image's size.
func maskLibraryRows(out string) string {
	return libraryRow.ReplaceAllStringFunc(out, func(row string) string {
		m := libraryRow.FindStringSubmatch(row)
		if m[1] != m[2] {
			return row
		}

		return "(library)"
	})
}

// TestLibrtlMissingRoutine: an image calling LIB$$GET_VM_POINTERS, an
// entry internal to VMS's LIBRTL that govax doesn't have, links and runs;
// the call signals SS$_UNSUPPORTED with the routine's name, raised in
// LIBRTL (its stub's frame, at its PC: docs/planning/PHASE-175 - RTL
// images.md, B.12), which the traceback handler shows with its dump (the
// image was linked with traceback), and, the condition being an error
// rather than a severe one, returns SS$_UNSUPPORTED.
func TestLibrtlMissingRoutine(t *testing.T) {
	t.Parallel()
	r0, out := runMacroProgram(t, "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSTART,^M<>\n\tCALLS\t#0,G^LIB$$GET_VM_POINTERS\n\tRET\n\t.END\tSTART\n")

	if r0 != 0xE4A { // SS$_UNSUPPORTED
		t.Errorf("R0 = %#x, want SS$_UNSUPPORTED (0xE4A)", r0)
	}

	want := "%SYSTEM-E-UNSUPPORTED, unsupported operation or function\n" +
		"-GOVAX-E-NOTIMPL, routine LIB$$GET_VM_POINTERS is not implemented in govax\n" +
		"%TRACE-E-TRACEBACK, symbolic stack dump follows\n" +
		"module name     routine name                     line       rel PC    abs PC\r\n\n" +
		"(library)\n" +
		".MAIN.          START                                      00000009  00000209\n"
	if out = maskLibraryRows(out); out != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

// TestMissingService: a service in the P1 vector with no routine behind it
// signals as a missing LIB$ routine does (docs/planning/PHASE-83, Decision 6), where it
// used to be a reserved operand fault. A handler that continues, or none,
// gets SS$_UNSUPPORTED back.
func TestMissingService(t *testing.T) {
	t.Parallel()
	r0, out := runMacroProgram(t, "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSTART,^M<>\n\tCALLS\t#0,G^SYS$GETLUI\n\tRET\n\t.END\tSTART\n")

	if r0 != 0xE4A { // SS$_UNSUPPORTED
		t.Errorf("R0 = %#x, want SS$_UNSUPPORTED (0xE4A)", r0)
	}

	want := "%SYSTEM-E-UNSUPPORTED, unsupported operation or function\n" +
		"-GOVAX-E-NOTIMPL, routine SYS$GETLUI is not implemented in govax\n" +
		"%TRACE-E-TRACEBACK, symbolic stack dump follows\n" +
		"module name     routine name                     line       rel PC    abs PC\r\n\n" +
		".MAIN.          START                                      00000009  00000209\n"
	if out != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

// TestLibrtlAccessViolation: LIB$ADAWI given an address it can't read, or
// one it can't write, signals SS$_ACCVIO with the hardware's reason mask
// and address; no handler takes it, and the image ends with it.
func TestLibrtlAccessViolation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, add, sign, mask, va string
	}{
		// Beyond P0's length: a length violation (reason bit 0).
		{"read", "PUSHL\t#^X20000000", "PUSHAL\tSIGN", "01", "20000000"},
		// The code psect is read-only: a write (reason bit 2).
		{"write", "PUSHAL\tADD", "PUSHAB\tSTART", "04", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r0, out := runMacroProgram(t, "\t.PSECT\tDATA,NOEXE,WRT,LONG\n"+
				"ADD:\t.LONG\t1\nSUM:\t.LONG\t2\nSIGN:\t.LONG\t0\n"+
				"\t.PSECT\tCODE,NOWRT,EXE\n"+
				"\t.ENTRY\tSTART,^M<>\n\t"+tc.sign+"\n\tPUSHAL\tSUM\n\t"+tc.add+"\n"+
				"\tCALLS\t#3,G^LIB$ADAWI\n\tMOVL\t#1,R0\n\tRET\n\t.END\tSTART\n")

			if r0 != 0x1000000C { // SS$_ACCVIO, message shown
				t.Errorf("R0 = %#x, want SS$_ACCVIO with the message inhibited (0x1000000C)", r0)
			}

			prefix := "%SYSTEM-F-ACCVIO, access violation, reason mask=" + tc.mask + ", virtual address=" + tc.va
			if !strings.HasPrefix(out, prefix) {
				t.Errorf("output %q, want it to start %q", out, prefix)
			}
		})
	}
}

// TestLibrtlAccessViolationContinued: a handler that continues the
// access violation makes the routine return SS$_ACCVIO.
func TestLibrtlAccessViolationContinued(t *testing.T) {
	t.Parallel()
	r0, out := runMacroProgram(t, "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tHANDLER,^M<>\n\tMOVL\t#1,R0\n\tRET\n"+ // SS$_CONTINUE
		"\t.ENTRY\tSTART,^M<>\n\tMOVAB\tHANDLER,(FP)\n"+
		"\tPUSHL\t#0\n\tPUSHL\t#0\n\tPUSHL\t#^X20000000\n"+
		"\tCALLS\t#3,G^LIB$ADAWI\n\tRET\n\t.END\tSTART\n")

	if r0 != 0xC {
		t.Errorf("R0 = %#x, want SS$_ACCVIO (0xC)", r0)
	}

	if out != "" {
		t.Errorf("output %q, want none: the handler took the condition", out)
	}
}

// TestLibrtlConditionInLibrary: LIB$ADAWI's access violation is raised in
// LIBRTL, as VMS's routine's own instruction raises it
// (docs/planning/PHASE-175 - RTL images.md, B.12). START's handler sees
// it at depth 1, the stub's frame being depth 0, and the signal array's
// PC is in LIBRTL's pages: within 64 KB of LIB$AB_ASC_EBC, the table at
// the image's offset 0. The program ends with the depth, or 99 if the PC
// is elsewhere.
func TestLibrtlConditionInLibrary(t *testing.T) {
	t.Parallel()
	r0, out := runMacroProgram(t, "\t.PSECT\tDATA,NOEXE,WRT,LONG\n"+
		"SIGPC:\t.LONG\t0\nDEPTH:\t.LONG\t-1\n"+
		"\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tHANDLER,^M<>\n"+
		"\tMOVL\t4(AP),R0\n\tMOVL\t(R0),R1\n\tMOVL\t-4(R0)[R1],SIGPC\n"+ // the signal array's PC
		"\tMOVL\t8(AP),R0\n\tMOVL\t8(R0),DEPTH\n"+ // the mechanism array's depth
		"\tMOVL\t#1,R0\n\tRET\n"+ // SS$_CONTINUE
		"\t.ENTRY\tSTART,^M<R2>\n\tMOVAB\tHANDLER,(FP)\n"+
		"\tPUSHL\t#0\n\tPUSHL\t#0\n\tPUSHL\t#^X20000000\n"+
		"\tCALLS\t#3,G^LIB$ADAWI\n"+
		"\tMOVAB\tG^LIB$AB_ASC_EBC,R1\n\tSUBL3\tR1,SIGPC,R2\n"+
		"\tCMPL\tR2,#^X10000\n\tBGEQU\t10$\n\tMOVL\tDEPTH,R0\n\tRET\n"+
		"10$:\tMOVL\t#99,R0\n\tRET\n\t.END\tSTART\n")

	if r0 != 1 {
		t.Errorf("R0 = %d, want depth 1 with the PC in LIBRTL (99: the PC is elsewhere)", int32(r0))
	}

	if out != "" {
		t.Errorf("output %q, want none: the handler took the condition", out)
	}
}

// TestMthrtlConditionInLibrary: MTH$SQRT of -1.0 signals MTH$_SQUROONEG
// from MTHRTL's own error routine, as VMS's does (docs/planning/PHASE-175
// - RTL images.md, B.12; testdata/rtl175's T03 and T04): START's handler
// sees it at depth 2, below the error routine's frame and the stub's (or
// MTH$$SIGNAL_JSB's, for the JSB entry, which has none), with the signal
// array's PC in MTHRTL's pages and its one FAO argument the user PC, the
// call's return address. The handler continues, and the routine returns
// the reserved operand, R0 ^X8000. The program ends with the depth, or
// with 91 (the PC isn't in MTHRTL), 92 (the user PC is wrong), or 93 (R0
// isn't the reserved operand).
func TestMthrtlConditionInLibrary(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, call string }{
		{"CALL", "\tPUSHAF\tMINUS1\n\tCALLS\t#1,G^MTH$SQRT\n"},
		{"JSB", "\tMOVF\tMINUS1,R0\n\tJSB\tG^MTH$SQRT_R3\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r0, out := runMacroProgram(t, "\t.PSECT\tDATA,NOEXE,WRT,LONG\n"+
				"MINUS1:\t.FLOAT\t-1.0\nSIGPC:\t.LONG\t0\nUSERPC:\t.LONG\t0\nDEPTH:\t.LONG\t-1\n"+
				"\t.PSECT\tCODE,NOWRT,EXE\n"+
				"\t.ENTRY\tHANDLER,^M<>\n"+
				"\tMOVL\t4(AP),R0\n\tMOVL\t(R0),R1\n\tMOVL\t-4(R0)[R1],SIGPC\n"+ // the signal array's PC
				"\tMOVL\t12(R0),USERPC\n"+ // the FAO argument
				"\tMOVL\t8(AP),R0\n\tMOVL\t8(R0),DEPTH\n"+ // the mechanism array's depth
				"\tMOVL\t#1,R0\n\tRET\n"+ // SS$_CONTINUE
				"\t.ENTRY\tSTART,^M<R2>\n\tMOVAB\tHANDLER,(FP)\n"+
				tc.call+
				"BACK:\tCMPL\tR0,#^X8000\n\tBNEQ\t30$\n"+
				"\tMOVAB\tG^MTH$ACOS,R1\n\tSUBL3\tR1,SIGPC,R2\n"+ // MTH$ACOS: the image's offset 0
				"\tCMPL\tR2,#^X10000\n\tBGEQU\t10$\n"+
				"\tMOVAB\tBACK,R1\n\tCMPL\tR1,USERPC\n\tBNEQ\t20$\n"+
				"\tMOVL\tDEPTH,R0\n\tRET\n"+
				"10$:\tMOVL\t#91,R0\n\tRET\n"+
				"20$:\tMOVL\t#92,R0\n\tRET\n"+
				"30$:\tMOVL\t#93,R0\n\tRET\n\t.END\tSTART\n")

			if r0 != 2 {
				t.Errorf("R0 = %d, want depth 2 (91: the PC isn't in MTHRTL; 92: the user PC; 93: R0)", int32(r0))
			}

			if out != "" {
				t.Errorf("output %q, want none: the handler took the condition", out)
			}
		})
	}
}

package debugger_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmsimage"
)

// countSource counts R2 down from 5, adding 1 to R3 each time round LOOP.
const countSource = `	.title	count
	.entry	start,^m<>
	movl	#5,r2
	clrl	r3
loop:	incl	r3
	sobgtr	r2,loop
	movl	#1,r0
	ret
	.end	start
`

// debugImage assembles and links src /DEBUG in a directory of its own,
// and returns the image's file name.
func debugImage(t *testing.T, s *session, name, src string) string {
	t.Helper()

	dir := t.TempDir()
	mar, obj, exe := filepath.Join(dir, name+".mar"), filepath.Join(dir, name+".obj"), filepath.Join(dir, name+".exe")

	if err := os.WriteFile(mar, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{
		`MACRO/DEBUG "` + mar + `"/OBJECT="` + obj + `"`,
		`LINK/DEBUG "` + obj + `"/EXECUTABLE="` + exe + `"`,
	} {
		if out, err := s.do(t, line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out)
		}
	}

	return exe
}

// TestSubprocessRunDebug: RUN/DEBUG in a subprocess debugs the image with
// the subprocess's own debugger (Phase 149, subtask 4): its commands come
// from the procedure's data lines, a breakpoint stops the image, EXAMINE
// shows its registers, and GO runs it to its end.
func TestSubprocessRunDebug(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "count", countSource)

	proc := filepath.Join(t.TempDir(), "dbg.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
EXAMINE R2
GO
EXAMINE R3
CANCEL BREAK/ALL
GO
EXIT
$ SHOW SYMBOL $STATUS
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	t.Logf("\n%s", out)

	for _, want := range []string{
		"%DEBUG-I-INITIAL",
		"break at COUNT\\START\\LOOP",
		"COUNT\\START\\%R2:",
		"COUNT\\START\\%R3:",
		"%DEBUG-I-EXITSTATUS",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// callSource is countSource with a routine of its own to CALL: TWICE
// returns its argument doubled.
const callSource = `	.title	calls
	.entry	start,^m<>
	movl	#5,r2
	clrl	r3
loop:	incl	r3
	sobgtr	r2,loop
	movl	#1,r0
	ret
	.entry	twice,^m<r2>
	movl	#77,r2
	mull3	#2,4(ap),r0
	ret
	.entry	quit,^m<>
	pushl	#^x2C
	calls	#1,g^sys$exit
	ret
	.end	start
`

// TestSubprocessCall: CALL at a process debugger's DBG>, the image
// stopped at a breakpoint, runs the routine in the process and shows its
// value; the image's registers are as they were, R0 too, as VMS V7.1's
// debugger left them (testdata/dbgcmd's call.dlg; TWICE's R2 is put
// back), and GO goes on from the breakpoint (Phase 149, subtask 4).
func TestSubprocessCall(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "calls", callSource)

	proc := filepath.Join(t.TempDir(), "call.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
CALL TWICE(21)
EXAMINE R0
EXAMINE R2
CANCEL BREAK/ALL
GO
EXIT
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	for _, want := range []string{
		"value returned is 0000002A",
		"CALLS\\START\\%R0:        00000000",
		"CALLS\\START\\%R2:        00000005",
		"%DEBUG-I-EXITSTATUS",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// TestSubprocessCallExit: EXIT at a stop inside a routine that CALL
// called, in a process debugger. SHOW CALLS there names the program
// beneath the routine, as VMS V7.1's did (testdata/dbgcmd's call.dlg),
// and EXIT ends the image and the session though the routine never
// returned: the procedure's next command runs.
func TestSubprocessCallExit(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "calls", callSource)

	proc := filepath.Join(t.TempDir(), "callexit.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
SET BREAK TWICE
CALL TWICE(21)
SHOW CALLS
EXIT
$ WRITE SYS$OUTPUT "after the session"
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	for _, want := range []string{
		"break at routine CALLS\\TWICE",
		"----- above routine called from DEBUG CALL command\n*CALLS           START",
		"after the session",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}

	if strings.Contains(out, "value returned") {
		t.Errorf("TWICE returned, though the session ended inside it:\n%s", out)
	}
}

// TestSubprocessCallQuit: a routine that CALL called, in a process
// debugger, calls $EXIT. That is the image's exit, with the status that
// the routine gave: the session says so, shows no value returned, and
// has no program to run afterwards.
func TestSubprocessCallQuit(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "calls", callSource)

	// QUIT's status is SS$_ABORT, an error, so the procedure goes on
	// only with SET NOON.
	proc := filepath.Join(t.TempDir(), "callquit.com")
	body := `$ SET NOON
$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
CALL QUIT
GO
EXIT
$ WRITE SYS$OUTPUT "after the session"
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	for _, want := range []string{
		"%DEBUG-I-EXITSTATUS, is '%SYSTEM-F-ABORT",
		"%DEBUG-E-BADSTARTPC",
		"after the session",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}

	if strings.Contains(out, "value returned") {
		t.Errorf("QUIT returned, though it called $EXIT:\n%s", out)
	}
}

// protectSource maps one page of a global section twice: writable at
// R2's address, and read-only at R3's. HERE is after both.
const protectSource = `	.title	protect
	$secdef
	.psect	data,wrt,noexe,long
inadr:	.long	^x200,^x200
range:	.long	0,0
range2:	.long	0,0
name:	.ascid	/DBG149_GBL/
	.psect	code,exe,nowrt,long
	.entry	start,^m<r2,r3>
	$crmpsc_s inadr=inadr,retadr=range,gsdnam=name,pagcnt=#1,-
		flags=#<sec$m_gbl!sec$m_wrt!sec$m_pagfil!sec$m_expreg>
	$mgblsc_s inadr=inadr,retadr=range2,gsdnam=name,flags=#sec$m_expreg
	movl	range,r2
	movl	range2,r3
here:	movl	#1,r0
	ret
	.end	start
`

// TestProcessMemoryProtection: a process's debugger reads and writes
// with its program's protection (Phase 149, subtask 5; Decision 7).
// System space can't be read or written; the global section's read-only
// mapping is read but not written, while its writable mapping is
// written, the change seen through both; the image's own code, read-only
// but private, is patched; and a PSW with a must-be-zero bit set is
// refused.
func TestProcessMemoryProtection(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "protect", protectSource)

	// Process 1's hardware PCB, a kernel-only page of system space.
	pcb := fmt.Sprintf("%08X", s.c.Machine.ProcessOne().Stacks.PCB)

	proc := filepath.Join(t.TempDir(), "protect.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK HERE
GO
EXAMINE ` + pcb + `
DEPOSIT ` + pcb + ` = 0
EXAMINE 80000000
DEPOSIT 80000000 = 0
DEPOSIT .R2 = 1234
EXAMINE .R3
DEPOSIT .R3 = 5678
EXAMINE .R2
DEPOSIT/BYTE HERE = 1
EXAMINE/BYTE HERE
DEPOSIT PSL = 100
EXIT
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	for _, want := range []string{
		"%DEBUG-E-NOACCESSR, no read access to address " + pcb + "\n",
		"%DEBUG-E-NOACCESSW, no write access to address " + pcb + "\n",
		"80000000:       ",
		"%DEBUG-E-NOACCESSW, no write access to address 80000000\n",
		":       00001234\n%DEBUG-E-NOACCESSW, no write access to address ",
		":       00001234\n",
		":       01\n",
		"%DEBUG-E-IVALOUTBNDS, value assigned is out of bounds at or near '100'\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// TestSingleUserSysDebug: in single-user govax SYSDEBUG is process 1's
// machine debugger, its machine commands there, and a subprocess's DCL
// refuses it (Phase 149, subtask 6).
func TestSingleUserSysDebug(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)

	if out, err := s.do(t, "SYSDEBUG"); err != nil {
		t.Fatalf("SYSDEBUG: %v\n%s", err, out)
	}

	if !s.db.Active() {
		t.Fatal("SYSDEBUG opened no session")
	}

	if out, err := s.do(t, "SHOW QUANTUM"); err != nil || strings.Contains(out, "SYSDEBUG") {
		t.Errorf("SHOW QUANTUM: %v\n%s", err, out)
	}

	if out, err := s.do(t, "EXIT"); err != nil || s.db.Active() {
		t.Fatalf("EXIT: %v\n%s", err, out)
	}

	out, _ := s.do(t, "SPAWN SYSDEBUG")
	if !strings.Contains(out, "%GOVAX-E-NOTSUBPROC, SYSDEBUG ") {
		t.Errorf("SPAWN SYSDEBUG:\n%s", out)
	}
}

// TestSubprocessRunDebugDamagedImages: the two rules of RUN/DEBUG for an
// image file that isn't as LINK wrote it, in a subprocess as in process
// 1. A byte after the global symbol table (an image copied as text) costs
// nothing: the process's debugger starts. A table that can't be read is
// told of, and the image runs without the debugger.
func TestSubprocessRunDebugDamagedImages(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "count", countSource)

	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	longer, cut := filepath.Join(dir, "longer.exe"), filepath.Join(dir, "cut.exe")

	if err := os.WriteFile(longer, append(append([]byte(nil), data...), 0x0A), 0o644); err != nil {
		t.Fatal(err)
	}

	gst := int(img.GSTVBN-1) * vmsimage.BlockSize

	if err := os.WriteFile(cut, data[:gst+3], 0o644); err != nil {
		t.Fatal(err)
	}

	proc := filepath.Join(dir, "dbg.com")
	body := `$ RUN/DEBUG "` + longer + `"
EXAMINE R2
GO
EXIT
$ WRITE SYS$OUTPUT "between"
$ RUN/DEBUG "` + cut + `"
$ WRITE SYS$OUTPUT "after"
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	t.Logf("\n%s", out)

	first, second, found := strings.Cut(out, "between")
	if !found {
		t.Fatalf("the procedure didn't reach its second RUN:\n%s", out)
	}

	for _, want := range []string{"%DEBUG-I-INITIAL", "COUNT\\START\\%R2:", "%DEBUG-I-EXITSTATUS"} {
		if !strings.Contains(first, want) {
			t.Errorf("the image with a byte after its table: no %q in:\n%s", want, first)
		}
	}

	if strings.Contains(first, "NOSYMTAB") {
		t.Errorf("a warning for the image with a byte after its table:\n%s", first)
	}

	if !strings.Contains(second, "%DEBUG-W-NOSYMTAB, debugger not started, symbol table of CUT not readable") {
		t.Errorf("the image with its table cut: no warning in:\n%s", second)
	}

	if strings.Contains(second, "%DEBUG-I-INITIAL") || !strings.Contains(second, "after") {
		t.Errorf("the image with its table cut:\n%s", second)
	}
}

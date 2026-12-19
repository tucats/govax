package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// A program's operator-assisted $MOUNT (docs/planning/PHASE-193 - mount
// services.md, Decision 7), held to VMS 7.1's (testdata/mnt193's G
// cases): ALICE's program waits in $MOUNT, the other processes running,
// while CAROL, an operator for DISKS, answers or puts the volume in the
// drive.

// mountProgram193 writes ALICE's MNTG.MAR, a program whose $MOUNT asks
// for SCR191 in DUA3:, with MNT$M_MESSAGE when message is true, and
// writes "#MOUNT" and the status it returned.
func mountProgram193(s *multitest.System, message bool) {
	flags := "0"
	if message {
		flags = "MNT$M_MESSAGE"
	}

	s.WriteFile("DUA1:[ALICE]MNTG.MAR",
		"	.TITLE	MNTG",
		"	$MNTDEF",
		"	.PSECT	DATA,NOEXE,WRT,LONG",
		"ITEMS:	.WORD	5, MNT$_DEVNAM",
		"	.ADDRESS	DEV",
		"	.LONG	0",
		"	.WORD	6, MNT$_VOLNAM",
		"	.ADDRESS	VOL",
		"	.LONG	0",
		"	.WORD	4, MNT$_FLAGS",
		"	.ADDRESS	FLAGS",
		"	.LONG	0",
		"	.WORD	9, MNT$_COMMENT",
		"	.ADDRESS	COMMENT",
		"	.LONG	0",
		"	.LONG	0",
		"DEV:	.ASCII	/DUA3:/",
		"VOL:	.ASCII	/SCR191/",
		"FLAGS:	.LONG	"+flags,
		"COMMENT:	.ASCII	/g comment/",
		"FAOCTL:	.ASCID	/#MOUNT !XL/",
		"OUTBUF:	.BLKB	80",
		"OUTDSC:	.WORD	80",
		"	.BYTE	14,1",
		"	.ADDRESS	OUTBUF",
		"OUTLEN:	.WORD	0",
		"	.PSECT	CODE,EXE,NOWRT",
		"	.ENTRY	START, ^M<R2>",
		"	$MOUNT_S	ITMLST=ITEMS",
		"	MOVL	R0, R2",
		"	$FAO_S	CTRSTR=FAOCTL, OUTLEN=OUTLEN, OUTBUF=OUTDSC, P1=R2",
		"	MOVW	OUTLEN, OUTDSC",
		"	PUSHAQ	OUTDSC",
		"	CALLS	#1, G^LIB$PUT_OUTPUT",
		"	MOVL	#1, R0",
		"	RET",
		"	.END	START")
}

// buildMountProgram193 has ALICE build MNTG.EXE, and runs s until it is
// built.
func buildMountProgram193(t *testing.T, s *multitest.System, a *multitest.Line, message bool) {
	t.Helper()

	mountProgram193(s, message)
	a.Type("MACRO MNTG", "LINK MNTG", `WRITE SYS$OUTPUT "BUILT"`)
	runUntil(t, s, "\nBUILT\n", a)

	if strings.Contains(a.Transcript(), "%MACRO") || strings.Contains(a.Transcript(), "%LINK") {
		t.Fatalf("ALICE's build:\n%s", a.Transcript())
	}
}

// wantRun193 checks that ALICE's last RUN MNTG wrote each of wants, in
// order.
func wantRun193(t *testing.T, a *multitest.Line, wants ...string) {
	t.Helper()

	got := a.Transcript()
	got = got[strings.LastIndex(got, "$ RUN MNTG\n"):]

	at := 0
	for _, want := range wants {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Errorf("ALICE's RUN MNTG has no %q (in order):\n%s", want, got)

			return
		}

		at += i + len(want)
	}
}

// TestMountServiceAttach193: CAROL puts SCR191 in the drive, and ALICE's
// waiting $MOUNT mounts it: OPRQST with the comment, MOUNTED, RQSTDON,
// and SS$_NORMAL; CAROL told the request was satisfied.
func TestMountServiceAttach193(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, path := assistSystem(t)
	buildMountProgram193(t, s, a, true)

	a.Type("RUN MNTG")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:\ng comment", c, a)
	runUntil(t, s, "OPRQST", a, c)

	attach(t, s, "DUA3", path)
	runUntil(t, s, "#MOUNT", a, c)
	runUntil(t, s, "was satisfied.", c, a)

	wantRun193(t, a, "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\ng comment\n"+
		"%MOUNT-I-MOUNTED, SCR191 mounted on _GOVAX$DUA3:\n"+
		"%MOUNT-I-RQSTDON, operator request canceled; mount completed successfully\n"+
		"#MOUNT 00000001\n")
}

// TestMountServiceAbort193: CAROL's REPLY/ABORT ends ALICE's $MOUNT:
// with MNT$M_MESSAGE, OPREPLY and OPRABORT written and the status
// inhibited (%X107281F4); without, nothing written and %X007281F4.
func TestMountServiceAbort193(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, message := range []bool{true, false} {
		s, a, c, _ := assistSystem(t)
		buildMountProgram193(t, s, a, message)

		a.Type("RUN MNTG")
		runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

		c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()) + ` "g aborted"`)
		runUntil(t, s, "#MOUNT", a, c)

		if message {
			// The operator's line, then a blank line, as VMS 7.1's MOUNT
			// wrote them (testdata/mnt191's H01).
			wantRun193(t, a, "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\ng comment\n"+
				"%MOUNT-I-OPREPLY, g aborted\n",
				"by operator _GOVAX$TTA1:\n\n%MOUNT-F-OPRABORT, mount aborted by operator\n#MOUNT 107281F4\n")

			continue
		}

		after := a.Transcript()[strings.LastIndex(a.Transcript(), "RUN MNTG"):]
		if strings.Contains(after, "%MOUNT") || !strings.Contains(after, "#MOUNT 007281F4") {
			t.Errorf("ALICE without MNT$M_MESSAGE:\n%s", after)
		}
	}
}

// TestMountServiceCancel193: Ctrl/Y and EXIT run ALICE's program down
// while $MOUNT waits: OPRQSTCAN (MNT$M_MESSAGE), and CAROL told the
// request was canceled; the program writes nothing more.
func TestMountServiceCancel193(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)
	buildMountProgram193(t, s, a, true)

	a.Type("RUN MNTG")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)
	runUntil(t, s, "OPRQST", a, c)

	a.Press("\x19")
	a.TypeWhen(func() bool { return strings.HasSuffix(a.RawOutput(), "$ ") }, "EXIT")
	runUntil(t, s, "OPRQSTCAN", a, c)
	runUntil(t, s, "was canceled", c, a)

	if strings.Contains(a.Transcript(), "#MOUNT") {
		t.Errorf("the program went on after EXIT:\n%s", a.Transcript())
	}
}

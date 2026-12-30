package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The security review of the message services
// (docs/planning/PHASE-214 - message utility.md, Decision 11 and
// subtask 12): what a user can make the system read and show through an
// image's message sections.

// msgSecCode is MSGA_ONE of the test's message source: facility 1001
// with the customer's bit, message 1, an error.
const msgSecCode = "0BE9800A"

// msgSecProgram is a program that shows MSGA_ONE with $PUTMSG, while it
// runs, with whatever privileges the image has.
var msgSecProgram = []string{
	"        .TITLE  PTR",
	"        .PSECT  DATA,NOEXE,WRT,LONG",
	"VEC:    .LONG   1",
	"        .LONG   ^X" + msgSecCode,
	"        .PSECT  CODE,EXE,NOWRT",
	"        .ENTRY  START,^M<>",
	"        $PUTMSG_S MSGVEC=VEC",
	"        MOVL    #1,R0",
	"        RET",
	"        .END    START",
}

// msgSecSource is a message source file that gives MSGA_ONE text.
func msgSecSource(text string) []string {
	return []string{
		"        .TITLE  MSGSEC",
		"        .FACILITY MSGA,1001 /PREFIX=MSGA_",
		"        .SEVERITY ERROR",
		"        .BASE   1",
		"        ONE     <" + text + ">",
		"        .END",
	}
}

// msgSecSystem is a system with ALICE, who has no privilege, and the
// program PTR.EXE in DUA1:[PTR], which every user may run. PTR has no
// messages of its own: its message section is a pointer to the file
// PTRMSG, which SYSTEM made in SYS$MESSAGE with the text "the system's
// text".
func msgSecSystem(t *testing.T) *multitest.System {
	t.Helper()

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{alice},
	})

	quiet := func(command string) {
		t.Helper()

		if out := s.Dispatch(command); strings.Contains(out, "-W-") || strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", command, out)
		}
	}

	quiet("CREATE/DIRECTORY DUA1:[PTR]")
	quiet("SET SECURITY/PROTECTION=(W:RE) DUA1:[000000]PTR.DIR")

	s.WriteFile("DUA1:[PTR]PTR.MAR", msgSecProgram...)
	s.WriteFile("DUA1:[PTR]SYSTEXT.MSG", msgSecSource("the system's text")...)

	quiet("MACRO/OBJECT=DUA1:[PTR]PTR DUA1:[PTR]PTR")
	quiet("MESSAGE/OBJECT=DUA1:[PTR]SYSTEXT DUA1:[PTR]SYSTEXT")
	quiet("LINK/SHAREABLE=SYS$MESSAGE:PTRMSG DUA1:[PTR]SYSTEXT")
	quiet("MESSAGE/FILE_NAME=PTRMSG/OBJECT=DUA1:[PTR]PTRP DUA1:[PTR]SYSTEXT")
	quiet("LINK/NOTRACEBACK/EXECUTABLE=DUA1:[PTR]PTR DUA1:[PTR]PTR,DUA1:[PTR]PTRP")
	quiet("SET SECURITY/PROTECTION=(W:RE) DUA1:[PTR]PTR.EXE")
	quiet("SET SECURITY/PROTECTION=(W:RE) SYS$MESSAGE:PTRMSG.EXE")

	return s
}

// TestMessagePointer214Access: the file that a message pointer names is
// read with the process's own access, never with the privileges of an
// installed image (Decision 11).
//
// ALICE runs PTR, whose pointer names PTRMSG. Plain, the image follows
// her logical name PTRMSG to a message file of her own, as any file that
// her process opens. Installed with READALL, the image doesn't follow
// her logical name, and reads SYS$MESSAGE's file only while ALICE
// herself may read it: with the file closed to her, the value has no
// message, though the image's READALL would open any file.
func TestMessagePointer214Access(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := msgSecSystem(t)

	const (
		systems = "%MSGA-E-ONE, the system's text"
		alices  = "%MSGA-E-ONE, text of ALICE's own"
		none    = "%NONAME-E-NOMSG, Message number " + msgSecCode
	)

	s.WriteFile("DUA1:[ALICE]MINE.MSG", msgSecSource("text of ALICE's own")...)

	a := secLogin(t, s, "ALICE")

	step := 0

	// run types commands at ALICE's terminal, then RUN of PTR, and
	// returns what PTR wrote.
	run := func(commands ...string) string {
		t.Helper()

		step++
		done := "DONE" + string(rune('0'+step))

		for _, c := range commands {
			a.Type(c)
		}

		a.Type("RUN DUA1:[PTR]PTR")
		a.Type(`WRITE SYS$OUTPUT "` + done + `"`)
		runUntil(t, s, done+"\n", a)

		return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(after(a.Transcript(), "RUN DUA1:[PTR]PTR")), `$ WRITE SYS$OUTPUT "`+done+`"`))
	}

	system := func(command string) {
		t.Helper()

		if out := s.Dispatch(command); strings.Contains(out, "-W-") || strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", command, out)
		}
	}

	check := func(what, got, want string) {
		t.Helper()

		if !strings.HasPrefix(got, want) {
			t.Errorf("%s: PTR wrote %q, want %q", what, got, want)
		}
	}

	check("plain, the file open to all", run(), systems)

	check("plain, ALICE's logical name",
		run("MESSAGE MINE", "LINK/SHAREABLE MINE", "DEFINE PTRMSG DUA1:[ALICE]MINE.EXE"), alices)

	// Installed with a privilege, the image is led by no name of the
	// user's.
	system("INSTALL ADD DUA1:[PTR]PTR/PRIVILEGED=(READALL)")
	check("installed, ALICE's logical name", run(), systems)

	// The file closed to ALICE: READALL is the image's, not hers.
	system("SET SECURITY/PROTECTION=(S:RWED,O:RWED,G,W) SYS$MESSAGE:PTRMSG.EXE")
	check("installed, the file closed to ALICE", run("DEASSIGN PTRMSG"), none)

	// Plain again, the closed file is closed to the plain image too.
	system("INSTALL REMOVE DUA1:[PTR]PTR")
	check("plain, the file closed to ALICE", run(), none)

	// SYSTEM may read it, by a run at a terminal of its own.
	sys := secLogin(t, s, "SYSTEM")
	sys.Type("RUN DUA1:[PTR]PTR")
	sys.Type(`WRITE SYS$OUTPUT "SYSDONE"`)
	runUntil(t, s, "SYSDONE\n", sys)
	check("SYSTEM, the file closed to others", strings.TrimSpace(after(sys.Transcript(), "RUN DUA1:[PTR]PTR")), systems)
}

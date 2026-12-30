package multitest_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsimage"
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

// msgSecShown types commands on l, and returns what F$MESSAGE of MSGA_ONE
// shows after them. It takes the process message file away afterward.
func msgSecShown(t *testing.T, s *multitest.System, l *multitest.Line, commands ...string) string {
	t.Helper()

	for _, c := range commands {
		l.Type(c)
	}

	const show = "WRITE SYS$OUTPUT F$MESSAGE(%X" + msgSecCode + ")"

	l.Type(show)
	msgSecWait(t, s, l)

	out := after(l.Transcript(), show)
	l.Type("SET MESSAGE/DELETE")

	return strings.TrimSpace(strings.Split(out, "\n")[0])
}

// msgSecMarks counts the marks that msgSecWait has typed, so that each
// is a text of its own in the transcript.
var msgSecMarks int

// msgSecWait runs the system until l has carried out everything typed
// so far: it types a WRITE of a mark that the transcript has not shown
// before, and waits for the mark.
func msgSecWait(t *testing.T, s *multitest.System, l *multitest.Line) {
	t.Helper()

	msgSecMarks++
	mark := "MARK" + strconv.Itoa(msgSecMarks)

	l.Type(`WRITE SYS$OUTPUT "` + mark + `"`)
	runUntil(t, s, mark+"\n", l)
}

// msgSecOutput is what command wrote on l: the transcript after its
// last echo, up to the next prompt.
func msgSecOutput(l *multitest.Line, command string) string {
	out := after(l.Transcript(), command)
	if at := strings.Index(out, "\n$ "); at >= 0 {
		out = out[:at]
	}

	return strings.TrimSpace(strings.TrimPrefix(out, "$ "))
}

// TestMessageSecurity214Files: SET MESSAGE's file is read with the
// user's access, and through the host lock.
//
// At a remote terminal ALICE names host files, one that is there and one
// that is not: both are refused with one answer, so the command tells
// nothing of the host's files, and the process has no message file
// afterward. A volume file that is closed to her is refused with RMS's
// privilege violation. A file of her own serves her. A file of more
// than the limit's size is refused before it is read.
func TestMessageSecurity214Files(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := msgSecSystem(t)

	const (
		systems = "%MSGA-E-ONE, the system's text"
		none    = "%NONAME-E-NOMSG, Message number " + msgSecCode
	)

	system := func(command string) {
		t.Helper()

		if out := s.Dispatch(command); strings.Contains(out, "-W-") || strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", command, out)
		}
	}

	// A message file on the host, a real one, and a volume file that is
	// closed to ALICE.
	host, err := filepath.Abs(filepath.Join("..", "..", "testdata", "msg214b", "vax", "bafile.exe"))
	if err != nil {
		t.Fatal(err)
	}

	system("COPY SYS$MESSAGE:PTRMSG.EXE DUA1:[PTR]CLOSED.EXE")
	system("SET SECURITY/PROTECTION=(S:RWED,O:RWED,G,W) DUA1:[PTR]CLOSED.EXE")

	// A file one block longer than the limit, of zeros.
	big := filepath.Join(t.TempDir(), "big.exe")
	if err := os.WriteFile(big, make([]byte, vmsimage.MaxMessageFile+512), 0o644); err != nil {
		t.Fatal(err)
	}

	system(`COPY/BINARY "` + big + `"/HOST DUA1:[ALICE]BIG.EXE`)
	system("SET SECURITY/PROTECTION=(W:RE) DUA1:[ALICE]BIG.EXE")

	a := secLogin(t, s, "ALICE")

	refusal := func(command string) string {
		t.Helper()

		a.Type(command)
		msgSecWait(t, s, a)

		return msgSecOutput(a, command)
	}

	// The host files go by logical names, so that the commands are
	// short enough for a line of the terminal.
	a.Type(`DEFINE HOSTFILE "` + host + `"`)
	a.Type(`DEFINE NOFILE "` + filepath.Join(filepath.Dir(host), "nosuch.exe") + `"`)

	there := refusal("SET MESSAGE HOSTFILE")
	missing := refusal("SET MESSAGE NOFILE")

	const closed = "%RMS-E-PRV, insufficient privilege or file protection violation"

	if there != closed || missing != closed {
		t.Errorf("a host file that is there: %q; one that is not: %q; want %q for both", there, missing, closed)
	}

	if got := msgSecShown(t, s, a); got != none {
		t.Errorf("after the refused host file: %q, want %q", got, none)
	}

	if got := refusal("SET MESSAGE DUA1:[PTR]CLOSED"); got != closed {
		t.Errorf("a file closed to ALICE: %q, want %q", got, closed)
	}

	if got, want := refusal("SET MESSAGE BIG"), "%SYSTEM-F-VASFULL, virtual address space is full"; got != want {
		t.Errorf("a file past the limit: %q, want %q", got, want)
	}

	if got := msgSecShown(t, s, a); got != none {
		t.Errorf("after the refused files: %q, want %q", got, none)
	}

	if got := msgSecShown(t, s, a, "SET MESSAGE SYS$MESSAGE:PTRMSG"); got != systems {
		t.Errorf("a file that ALICE may read: %q, want %q", got, systems)
	}
}

// TestMessageSecurity214Processes: a process message file is its own
// process's. ALICE's file changes what ALICE is shown, the text of a
// system message included, and nothing that BOB or the operator is
// shown, nor what ALICE is shown after she logs in again.
func TestMessageSecurity214Processes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	bob := corevms.UserAccount{Name: "BOB", UIC: 0o200<<16 | 0o2}
	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{alice, bob},
	})

	// ALICE's file gives texts of her own to MSGA_ONE and to RMS$_FNF.
	s.WriteFile("DUA1:[ALICE]MINE.MSG",
		"        .TITLE  MINE",
		"        .FACILITY MSGA,1001 /PREFIX=MSGA_",
		"        .SEVERITY ERROR",
		"        ONE     <text of ALICE's own>",
		"        .FACILITY RMS,1 /SYSTEM /PREFIX=MINE_",
		"        .SEVERITY ERROR",
		"        .BASE   82",
		"        FNF     <no such file, says ALICE>",
		"        .END")

	a := secLogin(t, s, "ALICE")
	b := secLogin(t, s, "BOB")

	const (
		fnf      = "WRITE SYS$OUTPUT F$MESSAGE(%X00018292)"
		one      = "WRITE SYS$OUTPUT F$MESSAGE(%X" + msgSecCode + ")"
		alices   = "%MSGA-E-ONE, text of ALICE's own"
		aliceFNF = "%RMS-E-FNF, no such file, says ALICE"
		none     = "%NONAME-E-NOMSG, Message number " + msgSecCode
		realFNF  = "%RMS-E-FNF, file not found"
	)

	shown := func(l *multitest.Line, command string) string {
		t.Helper()

		return strings.TrimSpace(strings.Split(after(l.Transcript(), command), "\n")[0])
	}

	for _, c := range []string{"MESSAGE MINE", "LINK/SHAREABLE MINE", "SET MESSAGE MINE", one, fnf} {
		a.Type(c)
	}

	msgSecWait(t, s, a)

	if got := shown(a, one); got != alices {
		t.Errorf("ALICE, her own message: %q, want %q", got, alices)
	}

	if got := shown(a, fnf); got != aliceFNF {
		t.Errorf("ALICE, a system message: %q, want %q", got, aliceFNF)
	}

	// BOB and the operator are shown what the system has.
	b.Type(one)
	b.Type(fnf)
	msgSecWait(t, s, b)

	if got := shown(b, one); got != none {
		t.Errorf("BOB, ALICE's message: %q, want %q", got, none)
	}

	if got := shown(b, fnf); got != realFNF {
		t.Errorf("BOB, a system message: %q, want %q", got, realFNF)
	}

	if got := strings.TrimSpace(s.Dispatch(fnf)); got != realFNF {
		t.Errorf("the operator, a system message: %q, want %q", got, realFNF)
	}

	// A new session of ALICE's has no message file.
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	a2 := secLogin(t, s, "ALICE")

	a2.Type(one)
	a2.Type(fnf)
	msgSecWait(t, s, a2)

	if got := shown(a2, one); got != none {
		t.Errorf("ALICE again, her message: %q, want %q", got, none)
	}

	if got := shown(a2, fnf); got != realFNF {
		t.Errorf("ALICE again, a system message: %q, want %q", got, realFNF)
	}
}

// TestMessageSecurity214Privileged: a text of the user's own choosing
// is not formatted with the arguments of an image installed with
// privileges.
//
// HOLDS shows a value that it has no message for, with one $FAO
// argument, the address of a string in its own memory. ALICE's process
// message file gives the value a text with a directive that reads a
// string at an argument's address. Run as a plain image, HOLDS shows
// the string: the directive read ALICE's own process. Installed with a
// privilege, HOLDS is shown no text from ALICE's file, so no directive
// of hers reads its memory. When the image has ended, DCL's report of
// its status has ALICE's text again, which is shown unformatted.
func TestMessageSecurity214Privileged(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{alice},
	})

	system := func(command string) {
		t.Helper()

		if out := s.Dispatch(command); strings.Contains(out, "-W-") || strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", command, out)
		}
	}

	// The value is MSGB_ONE: facility 1002 with the customer's bit,
	// message 1, an error. HOLDS ends with it as its status.
	const code = "0BEA800A"

	system("CREATE/DIRECTORY DUA1:[PTR]")
	system("SET SECURITY/PROTECTION=(W:RE) DUA1:[000000]PTR.DIR")

	s.WriteFile("DUA1:[PTR]HOLDS.MAR",
		"        .TITLE  HOLDS",
		"        .PSECT  DATA,NOEXE,WRT,LONG",
		"HELD:   .ASCIC  /what the image holds/",
		"VEC:    .LONG   3",
		"        .LONG   ^X"+code,
		"        .LONG   1",
		"        .ADDRESS HELD",
		"        .PSECT  CODE,EXE,NOWRT",
		"        .ENTRY  START,^M<>",
		"        $PUTMSG_S MSGVEC=VEC",
		"        MOVL    #^X"+code+",R0",
		"        RET",
		"        .END    START")

	system("MACRO/OBJECT=DUA1:[PTR]HOLDS DUA1:[PTR]HOLDS")
	system("LINK/NOTRACEBACK/EXECUTABLE=DUA1:[PTR]HOLDS DUA1:[PTR]HOLDS")
	system("SET SECURITY/PROTECTION=(W:RE) DUA1:[PTR]HOLDS.EXE")

	s.WriteFile("DUA1:[ALICE]MINE.MSG",
		"        .TITLE  MINE",
		"        .FACILITY MSGB,1002 /PREFIX=MSGB_",
		"        .SEVERITY ERROR",
		"        ONE     <ALICE reads: !AC>/FAO_COUNT=1",
		"        .END")

	a := secLogin(t, s, "ALICE")

	run := func() string {
		t.Helper()

		a.Type("RUN DUA1:[PTR]HOLDS")
		msgSecWait(t, s, a)

		return msgSecOutput(a, "RUN DUA1:[PTR]HOLDS")
	}

	const (
		none     = "%NONAME-E-NOMSG, Message number " + code
		read     = "%MSGB-E-ONE, ALICE reads: what the image holds"
		unformed = "%MSGB-E-ONE, ALICE reads: !AC"
	)

	for _, c := range []string{"MESSAGE MINE", "LINK/SHAREABLE MINE", "SET MESSAGE MINE"} {
		a.Type(c)
	}

	// Plain: the image's $PUTMSG formats ALICE's text with the image's
	// argument, and DCL then shows the status with the text as it is.
	if got, want := run(), read+"\n"+unformed; got != want {
		t.Errorf("a plain image:\n%s\nwant\n%s", got, want)
	}

	// Installed with a privilege: the image is shown no text of ALICE's.
	// DCL's report, after the image has run down, has her text.
	system("INSTALL ADD DUA1:[PTR]HOLDS/PRIVILEGED=(READALL)")

	if got, want := run(), none+"\n"+unformed; got != want {
		t.Errorf("an image installed with a privilege:\n%s\nwant\n%s", got, want)
	}

	system("INSTALL REMOVE DUA1:[PTR]HOLDS")

	if got, want := run(), read+"\n"+unformed; got != want {
		t.Errorf("a plain image again:\n%s\nwant\n%s", got, want)
	}
}

package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// The security review of the mount services (docs/planning/PHASE-193 -
// mount services.md, subtask 12): what a program's own $MOUNT,
// $DISMOU, and GOVAX$MOUNT_CONTAINER calls can reach at a remote
// terminal. Every user here logs in at a remote line, as an SSH or web
// user does, with vax.multiuser.host false, the default (the host
// lock); the console is the host user's. MOUNT and DISMOUNT, the images
// over the services, are containersec191_test.go's, at the same lines.

// mountCallSpec is one call a review program makes: a name for its
// output line, the routine (SYS$MOUNT, or GOVAX$MOUNT_CONTAINER found in
// MOUNTSHR), the device and label for the item list (a label of "" is
// left out), the item list's flags, and, for GOVAX$MOUNT_CONTAINER, the
// container's name.
type mountCallSpec struct {
	Name, Device, Label, Flags, Container string
	ViaContainer                          bool
}

// mountSecProgram is a MACRO-32 program making calls, each writing a line
// "NAME XXXXXXXX", the call's name and the condition value it returned
// (LIB$FIND_IMAGE_SYMBOL's, if GOVAX$MOUNT_CONTAINER can't be found).
// With loop above 0 it makes them loop times over.
func mountSecProgram(calls []mountCallSpec, loop int) []string {
	lines := []string{
		"	.TITLE	MSEC",
		"	$MNTDEF",
		"	.PSECT	DATA,NOEXE,WRT,LONG",
		"IMG:	.ASCID	/MOUNTSHR/",
		"SYM:	.ASCID	/GOVAX$MOUNT_CONTAINER/",
		"ROUT:	.LONG	0",
		"FAOCTL:	.ASCID	/!AS !XL/",
		"OUTBUF:	.BLKB	80",
		"OUTDSC:	.WORD	80",
		"	.BYTE	14,1",
		"	.ADDRESS	OUTBUF",
		"OUTLEN:	.WORD	0",
		fmt.Sprintf("COUNT:	.LONG	%d", max(loop, 1)),
	}

	code := []string{
		"	.PSECT	CODE,EXE,NOWRT",
		"	.ENTRY	START, ^M<R2>",
		"	PUSHAL	ROUT",
		"	PUSHAQ	SYM",
		"	PUSHAQ	IMG",
		"	CALLS	#3, G^LIB$FIND_IMAGE_SYMBOL",
		"AGAIN:",
	}

	for i, c := range calls {
		// The names are delimited by "|", which no name here has.
		lines = append(lines,
			fmt.Sprintf("N%d:	.ASCID	|%s|", i, c.Name),
			fmt.Sprintf("D%d:	.ASCII	|%s|", i, c.Device),
			fmt.Sprintf("F%d:	.LONG	%s", i, c.Flags),
			fmt.Sprintf("C%d:	.ASCID	|%s|", i, c.Container))

		if c.Label != "" {
			lines = append(lines, fmt.Sprintf("V%d:	.ASCII	|%s|", i, c.Label))
		}

		lines = append(lines,
			fmt.Sprintf("L%d:	.WORD	%d, MNT$_DEVNAM", i, len(c.Device)),
			fmt.Sprintf("	.ADDRESS	D%d", i),
			"	.LONG	0",
			fmt.Sprintf("	.WORD	4, MNT$_FLAGS"),
			fmt.Sprintf("	.ADDRESS	F%d", i),
			"	.LONG	0")

		if c.Label != "" {
			lines = append(lines,
				fmt.Sprintf("	.WORD	%d, MNT$_VOLNAM", len(c.Label)),
				fmt.Sprintf("	.ADDRESS	V%d", i),
				"	.LONG	0")
		}

		lines = append(lines, "	.LONG	0")

		if c.ViaContainer {
			code = append(code,
				"	MOVL	ROUT, R0",
				fmt.Sprintf("	BEQL	%d$", 100+i),
				fmt.Sprintf("	PUSHAQ	C%d", i),
				fmt.Sprintf("	PUSHAL	L%d", i),
				"	CALLS	#2, @ROUT",
				fmt.Sprintf("	BRB	%d$", 100+i))
		} else {
			code = append(code,
				fmt.Sprintf("	PUSHAL	L%d", i),
				"	CALLS	#1, G^SYS$MOUNT",
				fmt.Sprintf("	BRB	%d$", 100+i))
		}

		code = append(code,
			fmt.Sprintf("%d$:	MOVL	R0, R2", 100+i),
			"	MOVW	#80, OUTDSC",
			fmt.Sprintf("	$FAO_S	CTRSTR=FAOCTL, OUTLEN=OUTLEN, OUTBUF=OUTDSC, P1=#N%d, P2=R2", i),
			"	MOVW	OUTLEN, OUTDSC",
			"	PUSHAQ	OUTDSC",
			"	CALLS	#1, G^LIB$PUT_OUTPUT",
			"	MOVW	#80, OUTDSC")
	}

	code = append(code,
		"	SOBGTR	COUNT, 1$",
		"	MOVL	#1, R0",
		"	RET",
		"1$:	BRW	AGAIN",
		"	.END	START")

	return append(lines, code...)
}

// mountSecBuild writes calls as the program DUA1:[ALICE]NAME.MAR and has
// line l (at DUA1:[ALICE]) assemble and link it.
func mountSecBuild(t *testing.T, s *multitest.System, l *multitest.Line, name string, calls []mountCallSpec, loop int) {
	t.Helper()

	s.WriteFile("DUA1:[ALICE]"+name+".MAR", mountSecProgram(calls, loop)...)
	l.Type("SET DEFAULT DUA1:[ALICE]", "MACRO/NOLIST "+name, "LINK "+name, `WRITE SYS$OUTPUT "BUILT `+name+`"`)
	runUntil(t, s, "BUILT "+name+"\n", l)

	if out := after(l.Transcript(), "MACRO/NOLIST "+name); strings.Contains(out, "%MACRO") || strings.Contains(out, "%LINK") {
		t.Fatalf("building %s:\n%s", name, out)
	}
}

// mountSecStatuses are the "NAME XXXXXXXX" lines in text, by name.
func mountSecStatuses(text string) map[string]string {
	got := map[string]string{}

	for _, m := range regexp.MustCompile(`(?m)^([A-Z0-9_]+) ([0-9A-F]{8})\r?$`).FindAllStringSubmatch(text, -1) {
		got[m[1]] = m[2]
	}

	return got
}

// mountSecDir makes a host directory with the container ONE.DSK,
// labeled ONE, and returns the container's path, short so that no line
// wraps.
func mountSecDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "m193")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	path := filepath.Join(dir, "one.dsk")
	if err := damage.BuildSample(path, "ONE"); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestMountSecurity193Host: a program at a remote line reaches no host
// file through the services, whatever its privileges. SYSTEM, with every
// privilege, calls GOVAX$MOUNT_CONTAINER with a host path: refused as
// SYSMAN's CONTAINER ATTACH is (MOUNT$_NOPRIV), the drive left empty,
// and a path to no file refused the same, so that the refusal tells
// nothing of the host's files.
// $MOUNT's item list has no item for a host file, and a DEVNAM that is
// a host path, or a file's name, names no device (NOSUCHDEV). The host
// user's own GOVAX$MOUNT_CONTAINER is mountcmd's TestImagesRun.
func TestMountSecurity193Host(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	one := mountSecDir(t)

	sys := secLogin(t, s, "SYSTEM", "ALL")

	calls := []mountCallSpec{
		{Name: "CONTAINER", Device: "DUA4:", Flags: "MNT$M_NOASSIST", Container: one, ViaContainer: true},
		{Name: "NOFILE", Device: "DUA4:", Flags: "MNT$M_NOASSIST", Container: filepath.Join(filepath.Dir(one), "none.dsk"), ViaContainer: true},
		{Name: "CONTAINERSYSTEM", Device: "DUA4:", Label: "ONE", Flags: "MNT$M_NOASSIST!MNT$M_SYSTEM", Container: one, ViaContainer: true},
		{Name: "HOSTPATH", Device: one, Label: "ONE", Flags: "MNT$M_NOASSIST"},
		{Name: "FILENAME", Device: "one.dsk", Label: "ONE", Flags: "MNT$M_NOASSIST"},
		{Name: "HOMEDIR", Device: "~/one.dsk", Label: "ONE", Flags: "MNT$M_NOASSIST"},
	}

	mountSecBuild(t, s, sys, "MSECH", calls, 0)

	sys.Type("RUN MSECH", `WRITE SYS$OUTPUT "RAN"`)
	runUntil(t, s, "RAN\n", sys)

	got := mountSecStatuses(after(sys.Transcript(), "RUN MSECH"))

	want := map[string]string{"CONTAINER": "00720024", "NOFILE": "00720024", "CONTAINERSYSTEM": "00720024"}
	for name, status := range want {
		if got[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s (MOUNT-F-NOPRIV)\n%s", name, got[name], status, sys.Transcript())
		}
	}

	for _, name := range []string{"HOSTPATH", "FILENAME", "HOMEDIR"} {
		if got[name] != "0072090C" {
			t.Errorf("%s: %%X%s, want %%X0072090C (NOSUCHDEV)\n%s", name, got[name], sys.Transcript())
		}
	}

	if path := attachedTo(s, "DUA4"); path != "" {
		t.Errorf("DUA4 holds %q after the remote calls, want nothing", path)
	}

	if _, mounted := s.C.RTL.Mounts.Lookup("DUA4"); mounted {
		t.Errorf("DUA4 is mounted after the remote calls")
	}
}

// TestMountSecurity193Flood: a program looping on an assisted $MOUNT
// asks the operators once a call: each call waits for the reply, so a
// process has one request at a time, and its requests go no faster
// than the operator answers them. The request goes with the process
// (a hang-up cancels it).
func TestMountSecurity193Flood(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)

	calls := []mountCallSpec{{Name: "ASSISTED", Device: "DUA3:", Label: "SCR191", Flags: "0"}}
	mountSecBuild(t, s, a, "MSECF", calls, 50)

	a.Type("RUN MSECF")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

	// The program goes on waiting while the system runs on: CAROL's
	// own commands run, and no second request comes.
	c.Type(`WRITE SYS$OUTPUT "LATER"`, "WAIT 00:00:01", `WRITE SYS$OUTPUT "STILL"`)
	runUntil(t, s, "STILL\n", c, a)

	first := lastRequest(c.Transcript())
	if n := len(requestNumber.FindAllString(c.Transcript(), -1)); n != 1 {
		t.Fatalf("CAROL saw %d requests from ALICE's looping program, want 1:\n%s", n, c.Transcript())
	}

	if strings.Contains(a.Transcript(), "ASSISTED ") {
		t.Fatalf("the program's first $MOUNT returned before any reply:\n%s", a.Transcript())
	}

	// The operator's abort answers the call, and the loop's next call
	// asks again: one more request.
	c.Type("REPLY/ABORT=" + first)
	runUntilRequest(t, s, c, first)

	if !strings.Contains(a.Transcript(), "ASSISTED 007281F4") {
		t.Errorf("the aborted $MOUNT's status: want %%X007281F4 (OPRABORT):\n%s", a.Transcript())
	}

	second := lastRequest(c.Transcript())

	a.HangUp()
	runUntil(t, s, "Request "+second+" was canceled", c)
}

// TestMountSecurity193Marked: a volume marked for dismount and another
// job's files. ALICE, unprivileged, can't take SYSTEM's system volume
// away (DISMOUNT and DISMOUNT/OVERRIDE=CHECKS are refused, the volume
// left mounted and unmarked); the operator's DISMOUNT/OVERRIDE=CHECKS
// marks it while ALICE has a file open, which she reads on and closes,
// but she opens no other file on it, nor mounts it again, and the
// volume goes when her file closes.
func TestMountSecurity193Marked(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	openDrives(t, s, "DUA2")

	path := filepath.Join(t.TempDir(), "scr193.dsk")
	if err := damage.BuildSample(path, "SCR193"); err != nil {
		t.Fatal(err)
	}

	attach(t, s, "DUA2", path)

	for _, cmd := range []string{"MOUNT/SYSTEM/NOASSIST DUA2: SCR193", "CREATE/DIRECTORY DUA2:[PUB]", "SET SECURITY/PROTECTION=(W:RWE) DUA2:[000000]PUB.DIR"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA2:[PUB]HELD.DAT", "one", "two")
	s.WriteFile("DUA2:[PUB]OTHER.DAT", "three")

	for _, name := range []string{"HELD", "OTHER"} {
		s.Dispatch("SET SECURITY/PROTECTION=(W:R) DUA2:[PUB]" + name + ".DAT")
	}

	a := secLogin(t, s, "ALICE")

	a.Type("OPEN/READ H DUA2:[PUB]HELD.DAT", "READ H X", `WRITE SYS$OUTPUT "GOT ", X`,
		"DISMOUNT DUA2:", "SHOW SYMBOL $STATUS",
		"DISMOUNT/OVERRIDE=CHECKS DUA2:", "SHOW SYMBOL $STATUS",
		`WRITE SYS$OUTPUT "TRIED"`)
	runUntil(t, s, "TRIED\n", a)

	if out := after(a.Transcript(), "DISMOUNT DUA2:"); !strings.Contains(out, "NOSYSNAM") {
		t.Errorf("ALICE's DISMOUNT of the system volume: want NOSYSNAM:\n%s", out)
	}

	if out := after(a.Transcript(), "DISMOUNT/OVERRIDE=CHECKS DUA2:"); !strings.Contains(out, "NOSYSNAM") {
		t.Errorf("ALICE's DISMOUNT/OVERRIDE=CHECKS of the system volume: want NOSYSNAM:\n%s", out)
	}

	if _, mounted := s.C.RTL.Mounts.Lookup("DUA2"); !mounted || s.C.RTL.Mounts.MarkedForDismount("DUA2") {
		t.Fatalf("after ALICE's dismounts DUA2 is mounted %v, marked %v; want mounted, not marked", mounted, s.C.RTL.Mounts.MarkedForDismount("DUA2"))
	}

	if out := s.Dispatch("DISMOUNT/OVERRIDE=CHECKS DUA2:"); !strings.Contains(out, "MARKEDDMT") {
		t.Fatalf("the operator's DISMOUNT/OVERRIDE=CHECKS: %q, want MARKEDDMT", out)
	}

	before := len(a.Transcript())

	a.Type("READ H X", `WRITE SYS$OUTPUT "GOT ", X`,
		"OPEN/READ O DUA2:[PUB]OTHER.DAT", "SHOW SYMBOL $STATUS",
		"MOUNT/NOASSIST/SHARE DUA2: SCR193", "SHOW SYMBOL $STATUS",
		`WRITE SYS$OUTPUT "MARKED"`)
	runUntil(t, s, "MARKED\n", a)

	marked := a.Transcript()[before:]

	if !strings.Contains(marked, "GOT two") {
		t.Errorf("ALICE's read of her open file on the marked volume: want GOT two:\n%s", marked)
	}

	if out := after(marked, "OPEN/READ O DUA2:[PUB]OTHER.DAT"); !strings.Contains(out, "%DCL-E-OPENIN") || strings.Contains(out, "GOT three") {
		t.Errorf("ALICE's new open on the marked volume: want OPENIN:\n%s", out)
	}

	if out := after(marked, "MOUNT/NOASSIST/SHARE DUA2: SCR193"); !strings.Contains(out, "DEVMOUNT") {
		t.Errorf("ALICE's mount of the marked volume: want DEVMOUNT:\n%s", out)
	}

	a.Type("CLOSE H", "WAIT 00:00:01", `WRITE SYS$OUTPUT "CLOSED"`)
	runUntil(t, s, "CLOSED\n", a)

	if _, mounted := s.C.RTL.Mounts.Lookup("DUA2"); mounted {
		t.Errorf("DUA2 is still mounted after ALICE closed the last file on it")
	}
}

// TestMountSecurity193List: containers.json, the one way through the
// host lock, at a program's own GOVAX$MOUNT_CONTAINER as at SYSMAN's
// CONTAINER ATTACH. CAROL, an operator, mounts a listed name, and is
// refused a host path and a name the list hasn't (NOTLISTED, govax's
// own condition under MOUNT's facility); ALICE, without OPER, is refused
// the listed name (NOOPER).
func TestMountSecurity193List(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := secDir(t)
	s.C.HostRoot = dir
	writeList(t, dir, `{"Data": "one.dsk"}`)
	openDrives(t, s, "DUA3")

	a := secLogin(t, s, "ALICE")
	carol := secLogin(t, s, "CAROL", "OPER")

	calls := []mountCallSpec{
		{Name: "PATH", Device: "DUA3:", Label: "TWO", Flags: "MNT$M_NOASSIST", Container: filepath.Join(dir, "two.dsk"), ViaContainer: true},
		{Name: "MISSING", Device: "DUA3:", Flags: "MNT$M_NOASSIST", Container: "MISSING", ViaContainer: true},
		{Name: "LISTED", Device: "DUA3:", Label: "ONE", Flags: "MNT$M_NOASSIST", Container: "DATA", ViaContainer: true},
	}

	mountSecBuild(t, s, a, "MSECL", calls, 0)

	a.Type("RUN MSECL", `WRITE SYS$OUTPUT "RAN"`)
	runUntil(t, s, "RAN\n", a)

	code := func(ident string) string { return fmt.Sprintf("%08X", vmserrors.MountContainerCodes[ident]) }

	if got := mountSecStatuses(after(a.Transcript(), "RUN MSECL")); got["LISTED"] != code("NOOPER") {
		t.Errorf("ALICE's GOVAX$MOUNT_CONTAINER of a listed name: %%X%s, want %%X%s (NOOPER)\n%s", got["LISTED"], code("NOOPER"), a.Transcript())
	}

	if path := attachedTo(s, "DUA3"); path != "" {
		t.Fatalf("DUA3 holds %q after ALICE's calls", path)
	}

	carol.Type("RUN DUA1:[ALICE]MSECL", `WRITE SYS$OUTPUT "RAN"`)
	runUntil(t, s, "RAN\n", carol)

	got := mountSecStatuses(after(carol.Transcript(), "RUN DUA1:[ALICE]MSECL"))
	for name, want := range map[string]string{"PATH": code("NOTLISTED"), "MISSING": code("NOTLISTED"), "LISTED": "00000001"} {
		if got[name] != want {
			t.Errorf("CAROL's %s: %%X%s, want %%X%s\n%s", name, got[name], want, carol.Transcript())
		}
	}

	if path := attachedTo(s, "DUA3"); path != filepath.Join(dir, "one.dsk") {
		t.Errorf("DUA3 holds %q, want the listed one.dsk", path)
	}
}

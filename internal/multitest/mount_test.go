package multitest_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The refusals MOUNT's kinds give (docs/planning/PHASE-148 - volumes
// among users.md, Decision 3).
const (
	mountNoPriv   = "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation"
	mountNoSysnam = "%MOUNT-F-NOSYSNAM, operation requires SYSNAM privilege"
	mountNoGrpnam = "%MOUNT-F-NOGRPNAM, operation requires GRPNAM privilege"
	mountDevAlloc = "%SYSTEM-W-DEVALLOC, device already allocated to another user"
	mountRefused  = "%MOUNT-F-DEVALLOC, device already allocated to another user"
	mountDevMount = "%MOUNT-F-DEVMOUNT, device is already mounted"
	mountConflict = "%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\SYSTEM\\"
)

// cannotDismount is DISMOUNT's answer for a volume the caller's job has
// no mount of, as VMS 7.1 gave it (testdata/vol148's J09, J11).
func cannotDismount(device string) string {
	return "%DISM-W-CANNOTDMT, " + device + ": cannot be dismounted\n%SYSTEM-F-DEVNOTMOUNT, device is not mounted"
}

// defineRAMDisks has the operator define the RAM disks MDA1 to MDA(n),
// which users may then mount.
func defineRAMDisks(t *testing.T, s *multitest.System, n int) {
	t.Helper()

	for unit := 1; unit <= n; unit++ {
		cmd := "DEFINE/DEVICE MDA" + string(rune('0'+unit)) + " /MAXBLOCK=1000"
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}
}

// openRAMDisks has the operator open the RAM disks MDA1 to MDA(n) to
// every user (W:RWPL), so that users outside the system group may
// allocate them: the DISK template gives the world nothing, and VMS 7.1
// refused TESTER's ALLOCATE of an unmounted drive (testdata/dev192's
// B01; docs/planning/PHASE-192 - device security.md, Decision 5).
func openRAMDisks(t *testing.T, s *multitest.System, n int) {
	t.Helper()

	for unit := 1; unit <= n; unit++ {
		cmd := "SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) MDA" + string(rune('0'+unit)) + ":"
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}
}

// ownership is how the volume on device was mounted, failing the test
// if nothing is.
func ownership(t *testing.T, s *multitest.System, device string) rms.Ownership {
	t.Helper()

	o, ok := s.C.RTL.Mounts.Ownership(device)
	if !ok {
		t.Fatalf("nothing is mounted on %s", device)
	}

	return o
}

// allocatedTo is the PID device is allocated to, 0 if it isn't.
func allocatedTo(t *testing.T, s *multitest.System, device string) uint32 {
	t.Helper()

	d, ok := s.C.RTL.Devices.Find(device)
	if !ok {
		t.Fatalf("no device %s", device)
	}

	if !d.Allocated() {
		return 0
	}

	return d.PID
}

// wantAfter fails the test unless, for each pair, the transcript's
// output after the command p[0] has p[1] in it, or, for an empty p[1],
// no error or warning. The commands are found in order, each after the
// last.
func wantAfter(t *testing.T, who, transcript string, pairs ...[2]string) {
	t.Helper()

	from := 0

	for _, p := range pairs {
		at := strings.Index(transcript[from:], "$ "+p[0]+"\n")
		if at < 0 {
			t.Errorf("%s: no %s:\n%s", who, p[0], transcript)

			continue
		}

		at += from
		from = at + len(p[0]) + 3
		rest := transcript[from:]
		if next := strings.Index(rest, "$ "); next >= 0 {
			rest = rest[:next]
		}

		if p[1] == "" {
			if strings.Contains(rest, "-E-") || strings.Contains(rest, "-F-") || strings.Contains(rest, "-W-") {
				t.Errorf("%s: %s failed:\n%s", who, p[0], rest)
			}
		} else if !strings.Contains(rest, p[1]) {
			t.Errorf("%s: %s: no %q:\n%s", who, p[0], p[1], rest)
		}
	}
}

// TestMountKinds: in a multiuser system, an ordinary user's plain MOUNT
// makes a private volume, its device allocated to the user's job, and
// MOUNT/SHARE a shareable one, which a second user joins, twice, each a
// mount of its own (VMS 7.1's M03); neither may MOUNT/SYSTEM or /GROUP,
// nor two kinds at once. The second user can't mount the first's private
// volume, plainly or /SHARE, nor join with the wrong label. The
// operator's /GROUP and /SYSTEM volumes are the group's and everyone's.
func TestMountKinds(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 4)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA2: SHR",
		"MOUNT/SYSTEM MDA3: X", "MOUNT/GROUP MDA3: X", "MOUNT/SYSTEM/SHARE MDA3: X")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	alicePID := a.Env.Process.PID

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT MDA1: APRIV", ""},
		[2]string{"MOUNT/SHARE MDA2: SHR", ""},
		[2]string{"MOUNT/SYSTEM MDA3: X", mountNoSysnam},
		[2]string{"MOUNT/GROUP MDA3: X", mountNoGrpnam},
		[2]string{"MOUNT/SYSTEM/SHARE MDA3: X", mountConflict})

	if o := ownership(t, s, "MDA1"); o.Kind != rms.MountPrivate || o.Owner != alicePID || o.Job != alicePID {
		t.Errorf("MDA1: %+v, want private, ALICE's (%08X)", o, alicePID)
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != alicePID {
		t.Errorf("MDA1 is allocated to %08X, want ALICE's %08X", pid, alicePID)
	}

	if pid := allocatedTo(t, s, "MDA2"); pid != 0 {
		t.Errorf("the shared MDA2 is allocated to %08X", pid)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA1: APRIV", "MOUNT/SHARE MDA2: WRONG",
		"MOUNT/SHARE MDA2: SHR", "MOUNT/SHARE MDA2:", "MOUNT MDA2:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	bobPID := b.Env.Process.PID

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT MDA1: APRIV", mountRefused},
		[2]string{"MOUNT/SHARE MDA1: APRIV", mountRefused},
		[2]string{"MOUNT/SHARE MDA2: WRONG", mountDevMount},
		[2]string{"MOUNT/SHARE MDA2: SHR", ""},
		[2]string{"MOUNT/SHARE MDA2:", ""},
		[2]string{"MOUNT MDA2:", mountDevMount})

	if o := ownership(t, s, "MDA2"); o.Kind != rms.MountShared || !slices.Equal(o.Jobs, []uint32{alicePID, bobPID, bobPID}) ||
		o.MountCount() != 3 {
		t.Errorf("MDA2: %+v, want shared by ALICE's and BOB's jobs", o)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("MOUNT/GROUP MDA3: GRP", "MOUNT/SYSTEM MDA4: SYS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	wantAfter(t, "SYSTEM", op.Transcript(),
		[2]string{"MOUNT/GROUP MDA3: GRP", ""},
		[2]string{"MOUNT/SYSTEM MDA4: SYS", ""})

	if o := ownership(t, s, "MDA3"); o.Kind != rms.MountGroup || o.Group != uint16(op.Env.Process.UICGroup()) {
		t.Errorf("MDA3: %+v, want the operator's group's", o)
	}

	if o := ownership(t, s, "MDA4"); o.Kind != rms.MountSystem {
		t.Errorf("MDA4: %+v, want a system volume", o)
	}
}

// TestMountBySubprocess: a subprocess's private mount is its job's: the
// volume's job, its owner, and the device's allocation are the master
// process's (Decision 2).
func TestMountBySubprocess(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})
	defineRAMDisks(t, s, 1)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SPAWN MOUNT MDA1: SUB")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if strings.Contains(a.Transcript(), "-F-") || strings.Contains(a.Transcript(), "-E-") {
		t.Fatalf("SPAWN MOUNT:\n%s", a.Transcript())
	}

	alicePID := a.Env.Process.PID

	if o := ownership(t, s, "MDA1"); o.Kind != rms.MountPrivate || o.Owner != alicePID || o.Job != alicePID {
		t.Errorf("MDA1: %+v, want private, ALICE's job's (%08X)", o, alicePID)
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != alicePID {
		t.Errorf("MDA1 is allocated to %08X, want ALICE's %08X", pid, alicePID)
	}
}

// TestMountSingleUser: in a single-user session MOUNT's default is a
// system volume, needing SYSNAM, as it always was, and /NOSHARE makes a
// private one (Decision 3).
func TestMountSingleUser(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})
	if s.SystemMode() {
		t.Skip("a single-user session's rule: TestMountKinds is system mode's")
	}

	defineRAMDisks(t, s, 1)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: X", "MOUNT/NOSHARE MDA1: X")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT MDA1: X", mountNoSysnam},
		[2]string{"MOUNT/NOSHARE MDA1: X", ""})

	if o := ownership(t, s, "MDA1"); o.Kind != rms.MountPrivate || o.Owner != a.Env.Process.PID {
		t.Errorf("MDA1: %+v, want private, ALICE's", o)
	}

	if out := s.Dispatch("MOUNT MDA2: Y"); !strings.Contains(out, "NOSUCHDEV") {
		// The console's own MOUNT (process 1, with SYSNAM) still makes a
		// system volume; MDA2 isn't a RAM disk, so it says so.
		t.Errorf("console MOUNT MDA2: %q", out)
	}
}

// TestVolumeReach: who reaches each kind of volume (Decision 4, as VMS
// 7.1 settled it: the phase doc's A.9). The owner of a private volume,
// and a subprocess of the owner, reach it; another user gets RMS$_DNR
// from DIRECTORY, DCL's OPEN, and a program's $OPEN (its STV
// SS$_DEVALLOC), and SS$_DEVALLOC from $ASSIGN. A shared volume the
// job hasn't mounted, and another group's group volume, are reached as
// any volume is: protection decides. F$GETDVI reports any device.
func TestVolumeReach(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 3)

	// A program that assigns a channel to MDA1 and exits with $ASSIGN's
	// status.
	for _, home := range []string{"ALICE", "BOB"} {
		s.WriteFile("DUA1:["+home+"]ASG.MAR",
			"        .TITLE  ASG",
			"DEV:    .ASCID  /MDA1:/",
			"CHAN:   .WORD   0",
			"        .ENTRY  START,^M<>",
			"        $ASSIGN_S DEVNAM=DEV,CHAN=CHAN",
			"        RET",
			"        .END    START")
	}

	// A program that opens a file on MDA1 or MDA2 and exits with $OPEN's
	// status, or the FAB's STV.
	for name, exit := range map[string]string{"OPN": "MOVL    FAB+FAB$L_STS,R0", "STV": "MOVL    FAB+FAB$L_STV,R0"} {
		for unit, file := range map[string]string{"1": "DATA.DIR", "2": "DATA.DIR"} {
			s.WriteFile("DUA1:[BOB]"+name+unit+".MAR",
				"        .TITLE  "+name+unit,
				"        $FABDEF",
				"FAB:    $FAB    FNM=<MDA"+unit+":[000000]"+file+">",
				"        .ENTRY  START,^M<>",
				"        $OPEN   FAB=FAB",
				"        "+exit,
				"        BISL2   #^X10000000,R0",
				"        RET",
				"        .END    START")
		}
	}

	// The operator's group volume: group 1's, SYSTEM's, not the users'.
	if out := s.Dispatch("MOUNT/GROUP MDA3: GRP"); strings.Contains(out, "-F-") || strings.Contains(out, "-E-") {
		t.Fatalf("MOUNT/GROUP: %s", out)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "CREATE/DIRECTORY MDA1:[DATA]", "MOUNT/SHARE MDA2: SHR",
		"CREATE/DIRECTORY MDA2:[DATA]",
		"MACRO ASG", "LINK ASG", "RUN ASG", `WRITE SYS$OUTPUT "OWNER ", $STATUS`,
		`SPAWN DIRECTORY MDA1:[000000]DATA.DIR`,
		`SPAWN RUN ASG`, `WRITE SYS$OUTPUT "SUB ", $STATUS`,
		"DIRECTORY MDA3:[000000]")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT MDA1: APRIV", ""},
		[2]string{"CREATE/DIRECTORY MDA1:[DATA]", ""},
		[2]string{`WRITE SYS$OUTPUT "OWNER ", $STATUS`, "OWNER %X00000001"},
		[2]string{"SPAWN DIRECTORY MDA1:[000000]DATA.DIR", "DATA.DIR;1"},
		[2]string{`WRITE SYS$OUTPUT "SUB ", $STATUS`, "SUB %X00000001"},
		// The volume's reached; its MFD's protection refuses ALICE.
		[2]string{"DIRECTORY MDA3:[000000]", "-RMS-E-PRV"})

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("DIRECTORY MDA1:[000000]", "OPEN/READ F MDA1:[000000]DATA.DIR",
		"MACRO ASG", "LINK ASG", "RUN ASG", `WRITE SYS$OUTPUT "OTHER ", $STATUS`,
		"DIRECTORY MDA2:[000000]",
		"MACRO OPN1", "LINK OPN1", "MACRO STV1", "LINK STV1", "MACRO OPN2", "LINK OPN2", "MACRO STV2", "LINK STV2",
		"RUN OPN1", `WRITE SYS$OUTPUT "STS1 ", $STATUS`, "RUN STV1", `WRITE SYS$OUTPUT "STV1 ", $STATUS`,
		"RUN OPN2", `WRITE SYS$OUTPUT "STS2 ", $STATUS`, "RUN STV2", `WRITE SYS$OUTPUT "STV2 ", $STATUS`,
		`WRITE SYS$OUTPUT F$GETDVI("MDA1","MNT")`,
		"MOUNT/SHARE MDA2: SHR", "DIRECTORY MDA2:[000000]")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"DIRECTORY MDA1:[000000]", "%DIRECT-E-OPENIN, error opening MDA1:[000000]*.*;* as input\n" +
			"-RMS-E-DNR, device not ready, not mounted, or unavailable"},
		[2]string{"OPEN/READ F MDA1:[000000]DATA.DIR", "%DCL-E-OPENIN, error opening MDA1:[000000]DATA.DIR; as input\n" +
			"-RMS-E-DNR, device not ready, not mounted, or unavailable"},
		[2]string{`WRITE SYS$OUTPUT "OTHER ", $STATUS`, "OTHER %X00000840"},
		[2]string{"DIRECTORY MDA2:[000000]", "Directory MDA2:[000000]"},
		// RMS$_DNR with SS$_DEVALLOC for the private volume, and success
		// on the shared one, each with STS$M_INHIB_MSG set by the
		// program.
		[2]string{`WRITE SYS$OUTPUT "STS1 ", $STATUS`, "STS1 %X10018272"},
		[2]string{`WRITE SYS$OUTPUT "STV1 ", $STATUS`, "STV1 %X10000840"},
		[2]string{`WRITE SYS$OUTPUT "STS2 ", $STATUS`, "STS2 %X10010001"},
		[2]string{`WRITE SYS$OUTPUT "STV2 ", $STATUS`, "STV2 %X10000000"},
		[2]string{`WRITE SYS$OUTPUT F$GETDVI("MDA1","MNT")`, "TRUE"},
		[2]string{"MOUNT/SHARE MDA2: SHR", ""})

	// After joining, the shared volume's directory lists.
	got := b.Transcript()
	if i := strings.LastIndex(got, "$ DIRECTORY MDA2:[000000]\n"); i < 0 || !strings.Contains(got[i:], "DATA.DIR;1") {
		t.Errorf("BOB's DIRECTORY of the shared volume after joining:\n%s", got)
	}
}

// TestVolumeNames: a volume's DISK$label goes in the system table for a
// system volume, the group table for a group volume, and the job table
// for a shared or private one, where each job that joins a shared volume
// gets its own (Decision 5). Another user's job doesn't see a private or
// shared volume's name until it joins, nor another group's.
func TestVolumeNames(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 4)

	for _, cmd := range []string{"MOUNT/GROUP MDA3: GRP", "MOUNT/SYSTEM MDA4: SYS"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-F-") || strings.Contains(out, "-E-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA2: SHR",
		`WRITE SYS$OUTPUT "A1 ", F$TRNLNM("DISK$APRIV","LNM$JOB")`,
		`WRITE SYS$OUTPUT "A2 ", F$TRNLNM("DISK$SHR","LNM$JOB")`,
		`WRITE SYS$OUTPUT "A3 ", F$TRNLNM("DISK$GRP")`,
		`WRITE SYS$OUTPUT "A4 ", F$TRNLNM("DISK$SYS","LNM$SYSTEM")`,
		`SPAWN WRITE SYS$OUTPUT "A5 ", F$TRNLNM("DISK$APRIV")`,
		`WRITE SYS$OUTPUT "A6 ", F$TRNLNM("DISK$APRIV","LNM$SYSTEM")`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	for _, want := range []string{"\nA1 _MDA1:\n", "\nA2 _MDA2:\n", "\nA3 \n", "\nA4 _MDA4:\n", "\nA5 _MDA1:\n", "\nA6 \n"} {
		if !strings.Contains(a.Transcript(), want) {
			t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
		}
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type(`WRITE SYS$OUTPUT "B1 ", F$TRNLNM("DISK$APRIV")`,
		`WRITE SYS$OUTPUT "B2 ", F$TRNLNM("DISK$SHR")`,
		"MOUNT/SHARE MDA2:",
		`WRITE SYS$OUTPUT "B3 ", F$TRNLNM("DISK$SHR","LNM$JOB")`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	for _, want := range []string{"\nB1 \n", "\nB2 \n", "\nB3 _MDA2:\n"} {
		if !strings.Contains(b.Transcript(), want) {
			t.Errorf("BOB: no %q:\n%s", want, b.Transcript())
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`WRITE SYS$OUTPUT "O1 ", F$TRNLNM("DISK$GRP","LNM$GROUP")`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if !strings.Contains(op.Transcript(), "\nO1 _MDA3:\n") {
		t.Errorf("SYSTEM: the group volume's name isn't in its group table:\n%s", op.Transcript())
	}
}

// TestDismountKinds: DISMOUNT by kind (Decision 6, as VMS 7.1 settled
// it: the phase doc's A.9). Another user can't dismount a private volume
// (%SYSTEM-W-DEVALLOC; the operator, with SHARE, gets CANNOTDMT and
// DEVNOTMOUNT), nor a shared one its job hasn't mounted (CANNOTDMT and
// DEVNOTMOUNT); a job leaving a shared volume others keep loses its name
// and the count drops, with no need to close files; the last job's
// DISMOUNT ends the volume, refused while a file is open; a private
// volume's DISMOUNT deallocates its device. A group volume of another
// group, like a system volume, needs SYSNAM (%SYSTEM-F-NOSYSNAM,
// testdata/mnt193's H cases).
func TestDismountKinds(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 4)

	for _, cmd := range []string{"MOUNT/GROUP MDA3: GRP", "MOUNT/SYSTEM MDA4: SYS"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-F-") || strings.Contains(out, "-E-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA2: SHR", "OPEN/WRITE G MDA2:[000000]S.TXT", "CLOSE G",
		"SET SECURITY/PROTECTION=(W:RE) MDA2:[000000]S.TXT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// BOB leaves the shared volume with a file on it open.
	b.Type("DISMOUNT MDA2:", "MOUNT/SHARE MDA2:", "OPEN/READ F MDA2:[000000]S.TXT", "DISMOUNT MDA1:",
		"DISMOUNT MDA3:", "DISMOUNT MDA4:", "DISMOUNT MDA2:",
		`WRITE SYS$OUTPUT "B1 ", F$TRNLNM("DISK$SHR","LNM$JOB")`, "DISMOUNT MDA2:", "CLOSE F")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	alicePID := a.Env.Process.PID

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT/SHARE MDA2:", ""},
		[2]string{"OPEN/READ F MDA2:[000000]S.TXT", ""},
		[2]string{"DISMOUNT MDA1:", mountDevAlloc},
		[2]string{"DISMOUNT MDA3:", "%SYSTEM-F-NOSYSNAM, operation requires SYSNAM privilege"},
		[2]string{"DISMOUNT MDA4:", "%SYSTEM-F-NOSYSNAM, operation requires SYSNAM privilege"},
		[2]string{`WRITE SYS$OUTPUT "B1 ", F$TRNLNM("DISK$SHR","LNM$JOB")`, "B1 \n"})

	if got := b.Transcript(); !strings.HasPrefix(got[strings.Index(got, "$ DISMOUNT MDA2:\n")+len("$ DISMOUNT MDA2:\n"):], cannotDismount("MDA2")) {
		t.Errorf("BOB's first DISMOUNT of the shared volume, before joining:\n%s", got)
	}

	if got := b.Transcript(); !strings.Contains(got[strings.LastIndex(got, "$ DISMOUNT MDA2:\n"):], cannotDismount("MDA2")) {
		t.Errorf("BOB's DISMOUNT of the shared volume after leaving it:\n%s", got)
	}

	if o := ownership(t, s, "MDA2"); !slices.Equal(o.Jobs, []uint32{alicePID}) {
		t.Errorf("MDA2 after BOB left: %+v, want ALICE's job alone", o)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("DISMOUNT MDA1:", "DISMOUNT MDA3:", "DISMOUNT MDA4:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	wantAfter(t, "SYSTEM", op.Transcript(),
		[2]string{"DISMOUNT MDA1:", cannotDismount("MDA1")},
		[2]string{"DISMOUNT MDA3:", ""},
		[2]string{"DISMOUNT MDA4:", ""})

	a.Type("OPEN/WRITE F MDA2:[000000]A.TXT", "DISMOUNT MDA2:", "CLOSE F", "DISMOUNT MDA2:", "DISMOUNT MDA1:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()
	if !strings.Contains(got, "%DISM-W-CANNOTDMT, MDA2: cannot be dismounted\n%DISM-W-USERFILES, 1 user file open on volume") {
		t.Errorf("ALICE's DISMOUNT with a file open:\n%s", got)
	}

	for _, device := range []string{"MDA1", "MDA2", "MDA3", "MDA4"} {
		if _, mounted := s.C.RTL.Mounts.Ownership(device); mounted {
			t.Errorf("%s is still mounted:\n%s", device, got)
		}
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != 0 {
		t.Errorf("MDA1 is still allocated, to %08X", pid)
	}
}

// TestJobEndVolumes: a job's end leaves its volumes (Decision 7). ALICE
// logs out with a file open on her private volume: it is dismounted and
// its device deallocated, and her job leaves the shared volume, which
// BOB's job keeps. BOB's line hangs up: the shared volume, its last job
// gone, is dismounted. CAROL's process is stopped by the operator: her
// private volume goes too. The operator's group volume stays.
func TestJobEndVolumes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := corevms.UserAccount{Name: "CAROL", UIC: 0o300<<16 | 0o1}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol}})
	defineRAMDisks(t, s, 4)

	if out := s.Dispatch("MOUNT/GROUP MDA4: GRP"); strings.Contains(out, "-F-") || strings.Contains(out, "-E-") {
		t.Fatalf("MOUNT/GROUP: %s", out)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA2: SHR")
	c.Type("MOUNT MDA3: CPRIV")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), c.Transcript())
	}

	b.Type("MOUNT/SHARE MDA2: SHR")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	a.Type("OPEN/WRITE F MDA1:[000000]OPEN.TXT", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if _, mounted := s.C.RTL.Mounts.Ownership("MDA1"); mounted {
		t.Errorf("ALICE's private MDA1 is still mounted after her LOGOUT:\n%s", a.Transcript())
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != 0 {
		t.Errorf("MDA1 is still allocated, to %08X", pid)
	}

	if o := ownership(t, s, "MDA2"); !slices.Equal(o.Jobs, []uint32{b.Env.Process.PID}) {
		t.Errorf("MDA2 after ALICE's LOGOUT: %+v, want BOB's job alone", o)
	}

	b.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if _, mounted := s.C.RTL.Mounts.Ownership("MDA2"); mounted {
		t.Error("the shared MDA2 is still mounted after its last job's hang-up")
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("STOP/IDENTIFICATION=" + hex8(c.Env.Process.PID))

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if _, mounted := s.C.RTL.Mounts.Ownership("MDA3"); mounted {
		t.Errorf("CAROL's private MDA3 is still mounted after STOP:\n%s", op.Transcript())
	}

	if o := ownership(t, s, "MDA4"); o.Kind != rms.MountGroup {
		t.Errorf("the group volume: %+v", o)
	}
}

// TestAllocate: ALLOCATE and DEALLOCATE (Decision 8), and how they meet
// MOUNT. ALICE allocates MDA1 with a logical name, then MDA2 with the
// same name (superseding it); BOB can't allocate or mount MDA1, and
// ALLOCATE MD gives him the first free RAM disk. ALICE's private mount of
// her own MDA1 leaves it allocated after DISMOUNT; DEALLOCATE of a
// mounted device is refused; MOUNT/SHARE deallocates the device it
// mounts. DEALLOCATE/ALL frees BOB's.
func TestAllocate(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 3)
	openRAMDisks(t, s, 3)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("ALLOCATE MDA1: WORK", `WRITE SYS$OUTPUT "W1 ", F$TRNLNM("WORK","LNM$PROCESS")`,
		"ALLOCATE MDA1:", `WRITE SYS$OUTPUT "S1 ", $STATUS`, "ALLOCATE MDA2: WORK")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"ALLOCATE MDA1: WORK", "%DCL-I-ALLOC, _GOVAX$MDA1: allocated"},
		[2]string{`WRITE SYS$OUTPUT "W1 ", F$TRNLNM("WORK","LNM$PROCESS")`, "W1 _GOVAX$MDA1:"},
		[2]string{"ALLOCATE MDA1:", "%DCL-I-ALLOC, _GOVAX$MDA1: allocated"},
		// VMS 7.1's $STATUS for a device the process had already
		// (testdata/vol148's A04).
		[2]string{`WRITE SYS$OUTPUT "S1 ", $STATUS`, "S1 %X00030001"},
		[2]string{"ALLOCATE MDA2: WORK", "%DCL-I-ALLOC, _GOVAX$MDA2: allocated\n%DCL-I-SUPERSEDE, previous value of WORK has been superseded"})

	b.Type("ALLOCATE MDA1:", "MOUNT MDA1: X", "DEALLOCATE MDA1:", "ALLOCATE MD,MDA2")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"ALLOCATE MDA1:", mountDevAlloc},
		[2]string{"MOUNT MDA1: X", mountRefused},
		[2]string{"DEALLOCATE MDA1:", "%SYSTEM-W-DEVNOTALLOC"},
		[2]string{"ALLOCATE MD,MDA2", "%DCL-I-ALLOC, _GOVAX$MDA3: allocated"})

	a.Type("MOUNT MDA1: APRIV", "DEALLOCATE MDA1:", "DISMOUNT MDA1:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT MDA1: APRIV", ""},
		[2]string{"DEALLOCATE MDA1:", "%SYSTEM-F-DEVMOUNT"},
		[2]string{"DISMOUNT MDA1:", ""})

	if pid := allocatedTo(t, s, "MDA1"); pid != a.Env.Process.PID {
		t.Errorf("MDA1, which ALICE allocated before mounting it, is allocated to %08X after DISMOUNT", pid)
	}

	a.Type("DEALLOCATE WORK", "MOUNT/SHARE MDA2: SHR", "DEALLOCATE MDA1:")
	b.Type("DEALLOCATE/ALL")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"DEALLOCATE WORK", ""},
		[2]string{"MOUNT/SHARE MDA2: SHR", ""},
		[2]string{"DEALLOCATE MDA1:", ""})

	for _, device := range []string{"MDA1", "MDA2", "MDA3"} {
		if pid := allocatedTo(t, s, device); pid != 0 {
			t.Errorf("%s is still allocated, to %08X", device, pid)
		}
	}
}

// TestSubprocessAllocatedVolume: a subprocess that allocates a device
// and mounts it privately keeps it: the volume is the subprocess's
// (Decision 2), and its master can't reach it. When the subprocess ends
// the volume stays mounted, and it and its device pass to the master,
// the device to be deallocated by its DISMOUNT (VMS 7.1:
// testdata/vol148's S12 and S13).
func TestSubprocessAllocatedVolume(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})
	defineRAMDisks(t, s, 1)
	openRAMDisks(t, s, 1)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SPAWN", "ALLOCATE MDA1:", "MOUNT MDA1: SUBV")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	var sub *corevms.Environment

	for _, p := range s.C.RTL.System.Processes() {
		if p.Process.Owner == a.Env.Process.PID {
			sub = p
		}
	}

	if sub == nil {
		t.Fatalf("no subprocess:\n%s", a.Transcript())
	}

	if o := ownership(t, s, "MDA1"); o.Kind != rms.MountPrivate || o.Owner != sub.Process.PID || o.Job != a.Env.Process.PID {
		t.Errorf("MDA1: %+v, want private, owned by the subprocess %08X in ALICE's job", o, sub.Process.PID)
	}

	if st := a.Env.VolumeReach("MDA1"); st == 0 {
		t.Error("ALICE's master process reaches its subprocess's own volume")
	}

	if st := sub.VolumeReach("MDA1"); st != 0 {
		t.Errorf("the subprocess doesn't reach its own volume: %08X", st)
	}

	a.Type("LOGOUT", `WRITE SYS$OUTPUT "BACK"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	alicePID := a.Env.Process.PID

	if o := ownership(t, s, "MDA1"); o.Owner != alicePID || o.MountCount() != 1 {
		t.Errorf("MDA1 after its subprocess's end: %+v, want ALICE's (%08X)\n%s", o, alicePID, a.Transcript())
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != alicePID {
		t.Errorf("MDA1 is allocated to %08X, want ALICE's %08X", pid, alicePID)
	}

	if st := a.Env.VolumeReach("MDA1"); st != 0 {
		t.Errorf("ALICE doesn't reach the volume she was given: %08X", st)
	}

	a.Type("SHOW DEVICE/FULL MDA1:", "DISMOUNT MDA1:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if flat := strings.ReplaceAll(a.Transcript(), "\n", ""); !strings.Contains(flat, "allocated, deallocate on    dismount") {
		t.Errorf("SHOW DEVICE/FULL doesn't say MOUNT's allocation:\n%s", a.Transcript())
	}

	if _, mounted := s.C.RTL.Mounts.Ownership("MDA1"); mounted {
		t.Errorf("MDA1 is still mounted after ALICE's DISMOUNT:\n%s", a.Transcript())
	}

	if pid := allocatedTo(t, s, "MDA1"); pid != 0 {
		t.Errorf("MDA1 is still allocated, to %08X", pid)
	}
}

// TestShowDeviceKinds: SHOW DEVICE and F$GETDVI by kind (Decision 9). A
// private volume is "Mounted alloc", an allocated device with nothing
// mounted "Online alloc", and a shared volume's Mnt Cnt counts its
// mounts; SHOW DEVICE/FULL shows another user an allocated disk's owner,
// then, to one without SHARE, %SYSTEM-W-DEVALLOC; F$GETDVI's MOUNTCNT,
// PID, and ALL follow the kind, and SHR is set for every mounted volume
// (VMS 7.1: the phase doc's A.9).
func TestShowDeviceKinds(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 3)
	openRAMDisks(t, s, 3)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MDA1: APRIV", "MOUNT/SHARE MDA2: SHR", "ALLOCATE MDA3:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	b.Type("MOUNT/SHARE MDA2: SHR", "SHOW DEVICE MDA", "SHOW DEVICE/FULL MDA1:",
		`WRITE SYS$OUTPUT "C2 ", F$GETDVI("MDA2","MOUNTCNT"), " C1 ", F$GETDVI("MDA1","MOUNTCNT")`,
		`WRITE SYS$OUTPUT "P1 ", F$GETDVI("MDA1","PID")`,
		`WRITE SYS$OUTPUT "A1 ", F$GETDVI("MDA1","ALL"), " A2 ", F$GETDVI("MDA2","ALL"), " A3 ", F$GETDVI("MDA3","ALL")`,
		`WRITE SYS$OUTPUT "S1 ", F$GETDVI("MDA1","SHR"), " S2 ", F$GETDVI("MDA2","SHR")`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	got := b.Transcript()
	alicePID := hex8(a.Env.Process.PID)

	// The terminal wraps SHOW DEVICE/FULL's lines at 80 columns.
	flat := strings.ReplaceAll(got, "\n", "")
	for _, want := range []string{
		"Disk GOVAX$MDA1:, device type RAM_DISK, is online, allocated, deallocate on" +
			"    dismount, mounted, file-oriented device,",
		// The owner process is ALICE's, the owner UIC the device's
		// (VMS 7.1's for TESTER's private mount: testdata/vol194's E04).
		`Owner process            "ALICE"    Owner UIC                      [SYSTEM]`,
		"Owner process ID        " + alicePID,
		"Mount status             Process    Cache name",
		// BOB has no SHARE privilege (VMS 7.1's TESTER: J06): the
		// volume's owner and protection are refused.
		"Maximum buffers in FCP cache        605%SYSTEM-W-DEVALLOC, device already allocated to another user",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("BOB's SHOW DEVICE/FULL: no %q:\n%s", want, got)
		}
	}

	for _, want := range []string{
		"\nGOVAX$MDA1:             Mounted alloc        0  APRIV",
		"\nGOVAX$MDA2:             Mounted              0  SHR",
		"\nGOVAX$MDA3:             Online alloc         0\n",
		"\nC2 2 C1 1\n",
		"\nP1 " + alicePID + "\n",
		"\nA1 TRUE A2 FALSE A3 TRUE\n",
		"\nS1 TRUE S2 TRUE\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("BOB: no %q:\n%s", want, got)
		}
	}

	if !regexp.MustCompile(`MDA2:\s+Mounted\s+0\s+SHR\s+\d+\s+\d+\s+2\n`).MatchString(got) {
		t.Errorf("the shared volume's Mnt Cnt isn't 2:\n%s", got)
	}
}

// TestUserRAMDisks: on a multiuser system an ordinary user's
// DEFINE/DEVICE makes a RAM disk of the user's own (Decision 10),
// allocated to the job, which no other job may define again or mount;
// one username's disks, over all its jobs, may total no more than
// vax.ramdisk.user (65,536 blocks by default); a system disk still needs
// CMKRNL; and the job's end releases its disks, and no other job's.
func TestUserRAMDisks(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	const quota = "%GOVAX-E-RAMQUOTA, your RAM disks would total 80000 blocks (quota 65536)"

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	defineRAMDisks(t, s, 1)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("DEFINE/DEVICE MDA5 /MAXBLOCK=40000", "MOUNT MDA5: AWORK",
		"DEFINE/DEVICE MDA6 /MAXBLOCK=40000", "DISMOUNT MDA5")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	alicePID := a.Env.Process.PID

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"DEFINE/DEVICE MDA5 /MAXBLOCK=40000", ""},
		[2]string{"MOUNT MDA5: AWORK", ""},
		[2]string{"DEFINE/DEVICE MDA6 /MAXBLOCK=40000", quota},
		[2]string{"DISMOUNT MDA5", ""})

	if !strings.Contains(a.Transcript(), "-GOVAX-I-RAMKEY, the limit is configuration key vax.ramdisk.user") {
		t.Errorf("ALICE: no RAMKEY naming vax.ramdisk.user:\n%s", a.Transcript())
	}

	if s.C.RTL.Mounts.IsMemory("MDA6") {
		t.Error("the refused MDA6 was defined")
	}

	if pid := allocatedTo(t, s, "MDA5"); pid != alicePID {
		t.Errorf("MDA5 after its DISMOUNT is allocated to %08X, want ALICE's job, %08X", pid, alicePID)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("DEFINE/DEVICE MDA5 /MAXBLOCK=1000", "MOUNT MDA5: X", "DEFINE/DEVICE MDA1 /MAXBLOCK=1000",
		"DEFINE/DEVICE MDA7 /MAXBLOCK=40000")

	// A second job of ALICE's counts against the same quota.
	a2, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a2.Type("DEFINE/DEVICE MDA8 /MAXBLOCK=40000", "DEFINE/DEVICE MDA8 /MAXBLOCK=20000")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, b.Transcript(), a2.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"DEFINE/DEVICE MDA5 /MAXBLOCK=1000", mountDevAlloc},
		[2]string{"MOUNT MDA5: X", mountRefused},
		[2]string{"DEFINE/DEVICE MDA1 /MAXBLOCK=1000", mountNoPriv},
		[2]string{"DEFINE/DEVICE MDA7 /MAXBLOCK=40000", ""})

	wantAfter(t, "ALICE's second job", a2.Transcript(),
		[2]string{"DEFINE/DEVICE MDA8 /MAXBLOCK=40000", quota},
		[2]string{"DEFINE/DEVICE MDA8 /MAXBLOCK=20000", ""})

	a.Type("MOUNT MDA5: AWORK", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if s.C.RTL.Mounts.IsMemory("MDA5") {
		t.Error("ALICE's MDA5 outlived her job")
	}

	if _, found := s.C.RTL.Devices.Find("MDA5"); found {
		t.Error("MDA5's device record outlived ALICE's job")
	}

	for _, device := range []string{"MDA1", "MDA7", "MDA8"} {
		if !s.C.RTL.Mounts.IsMemory(device) {
			t.Errorf("%s went with ALICE's first job", device)
		}
	}

	// A user's disk mounted /SHARE may be joined, and it outlives its
	// owner's job while another job has it mounted, counting against the
	// owner's quota, until the last mount goes (the author's hands-on
	// check of Phase 148).
	a2.Type("MOUNT/SHARE MDA8: ASHR")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a2.Transcript())
	}

	b.Type("MOUNT/SHARE MDA8: ASHR", "DIRECTORY/NOHEAD/NOTRAIL MDA8:[000000]000000.DIR")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, b.Transcript())
	}

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT/SHARE MDA8: ASHR", ""},
		[2]string{"DIRECTORY/NOHEAD/NOTRAIL MDA8:[000000]000000.DIR", "000000.DIR;1"})

	a2.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a2.Transcript())
	}

	if o, mounted := s.C.RTL.Mounts.Ownership("MDA8"); !mounted || o.MountCount() != 1 {
		t.Fatalf("ALICE's shared MDA8 after her job's end: %+v, %t; want BOB's mount", o, mounted)
	}

	// ALICE's quota still counts MDA8's 20000 blocks.
	a3, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a3.Type("DEFINE/DEVICE MDA9 /MAXBLOCK=50000")

	b.Type("DIRECTORY/NOHEAD/NOTRAIL MDA8:[000000]000000.DIR", "DISMOUNT MDA8:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a3.Transcript(), b.Transcript())
	}

	wantAfter(t, "ALICE's third job", a3.Transcript(),
		[2]string{"DEFINE/DEVICE MDA9 /MAXBLOCK=50000", "%GOVAX-E-RAMQUOTA, your RAM disks would total 70000 blocks"})

	wantAfter(t, "BOB", b.Transcript(),
		[2]string{"MOUNT/SHARE MDA8: ASHR", ""},
		[2]string{"DIRECTORY/NOHEAD/NOTRAIL MDA8:[000000]000000.DIR", "000000.DIR;1"},
		[2]string{"DIRECTORY/NOHEAD/NOTRAIL MDA8:[000000]000000.DIR", "000000.DIR;1"},
		[2]string{"DISMOUNT MDA8:", ""})

	if _, mounted := s.C.RTL.Mounts.Ownership("MDA8"); mounted || s.C.RTL.Mounts.IsMemory("MDA8") {
		t.Error("ALICE's MDA8 outlived its last mount")
	}

	if _, found := s.C.RTL.Devices.Find("MDA8"); found {
		t.Error("MDA8's device record outlived its last mount")
	}

	a3.Type("DEFINE/DEVICE MDA9 /MAXBLOCK=50000")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a3.Transcript())
	}

	wantAfter(t, "ALICE's third job", a3.Transcript(),
		[2]string{"DEFINE/DEVICE MDA9 /MAXBLOCK=50000", "%GOVAX-E-RAMQUOTA"},
		[2]string{"DEFINE/DEVICE MDA9 /MAXBLOCK=50000", ""})
}

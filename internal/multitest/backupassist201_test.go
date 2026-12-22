package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// BACKUP's /ASSIST (docs/planning/PHASE-201 - BACKUP on tape.md,
// subtask 3), held to VMS 7.1's (testdata/bck201's M04): ALICE's BACKUP
// to a reel that won't do puts its question to CAROL, an operator for
// TAPES, and waits for the answer.

// backupAssistSystem is a system with ALICE and CAROL logged in, CAROL
// an operator for TAPES, a blank reel in MUA1:, and a file for ALICE to
// save, X.TXT.
func backupAssistSystem(t *testing.T) (s *multitest.System, a, c *multitest.Line, reel string) {
	t.Helper()

	s = multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice, operAccount(t)}})
	openDrives(t, s, "MUA1")

	reel = filepath.Join(t.TempDir(), "blank.tap")
	if err := os.WriteFile(reel, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: reel, Path: reel, Kind: rms.AttachStanding, Tape: true}); err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA1:[ALICE]X.TXT", "the file BACKUP saves")

	var err error

	if a, err = s.Login("ALICE"); err != nil {
		t.Fatal(err)
	}

	if c, err = s.Login("CAROL"); err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=TAPES")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	return s, a, c, reel
}

// TestBackupAssist201: the request carries MOUNTERR, its reason, and the
// question; ALICE is told OPERASSIST, and each reply, OPREPLY. /PENDING
// waits on, a reply that isn't an answer asks anew, and OVERWRITE
// begins the reel as BCK001. A save set whose name matches no label
// asks again, and /ABORT ends it as QUIT does, ABORT, %X10A3819C.
func TestBackupAssist201(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, reel := backupAssistSystem(t)

	a.Type("BACKUP X.TXT MUA1:A1.BCK/REWIND/LABEL=BCK001")
	runUntil(t, s, "specify option (QUIT, NEW tape or OVERWRITE tape)", c, a)

	first := lastRequest(c.Transcript())

	wantRequest := "Request " + first + ", from user ALICE on GOVAX\n" +
		"%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA1 was not mounted because \n" +
		" its label does not match the one requested\n" +
		" specify option (QUIT, NEW tape or OVERWRITE tape)\n"
	if !strings.Contains(c.Transcript(), wantRequest) {
		t.Errorf("CAROL: no %q:\n%s", wantRequest, c.Transcript())
	}

	c.Type("REPLY/PENDING="+first+` "wait"`, "REPLY/TO="+first+` "MAYBE"`)
	runUntilRequest(t, s, c, first)

	second := lastRequest(c.Transcript())
	c.Type("REPLY/TO=" + second + ` "OVERWRITE"`)
	runUntil(t, s, "%BACKUP-I-LBLOVRWRITE", a, c)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	want := "%MOUNT-I-MOUNTED, BCK001 mounted on _GOVAX$MUA1:\n" +
		"%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA1 was not mounted because \n" +
		" its label does not match the one requested\n" +
		"%BACKUP-I-OPERASSIST, operator assistance has been requested\n" +
		"%BACKUP-I-OPREPLY, operator reply is \"MAYBE\"\n" +
		"%BACKUP-I-OPREPLY, operator reply is \"OVERWRITE\"\n" +
		// The line wraps at the terminal's 80 columns, as VMS 7.1's did.
		"%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is BCK00\n1 \n"
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	// The question is the operators', not ALICE's.
	if strings.Contains(a.Transcript(), "specify option") || strings.Contains(a.Transcript(), "BACKUP> ") {
		t.Errorf("ALICE was asked:\n%s", a.Transcript())
	}

	// VMS 7.1's BACKUP left %X10000001 (testdata/bck201's W03).
	wantAfter(t, "ALICE", a.Transcript(), [2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X10000001"`})

	// A name matching no label asks again; /ABORT is QUIT.
	a.Type("BACKUP X.TXT MUA1:OTHER.BCK")
	runUntilRequest(t, s, c, second)

	c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()))
	runUntil(t, s, "%BACKUP-F-ABORT", a, c)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"BACKUP X.TXT MUA1:OTHER.BCK", "%BACKUP-I-OPREPLY, operator reply is \"\"\n%BACKUP-F-ABORT, operator requested abort on fatal error"},
		[2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X10A3819C"`})

	// QUIT unloaded the reel; what OVERWRITE wrote is on it.
	if _, loaded := s.C.RTL.Mounts.Tape("MUA1"); loaded {
		t.Error("the reel is still in MUA1: after QUIT")
	}

	// A simh reel's first record: its length, 80, in four bytes, then VOL1.
	data, err := os.ReadFile(reel)
	if err != nil {
		t.Fatal(err)
	}

	if len(data) < 14 || string(data[:4]) != "P\x00\x00\x00" || string(data[4:14]) != "VOL1BCK001" {
		t.Errorf("the reel's first record: % x", data[:min(len(data), 14)])
	}
}

// TestBackupAssistCancel201: Ctrl/Y and EXIT give BACKUP's request up,
// the operators told "Request n was canceled", and $STATUS left as it
// was (unconfirmed for BACKUP: MOUNT's rule).
func TestBackupAssistCancel201(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := backupAssistSystem(t)

	a.Type("MOUNT/NOASSIST DUA9: SCR201", "BACKUP X.TXT MUA1:A1.BCK/REWIND/LABEL=BCK001")
	runUntil(t, s, "OPERASSIST", a, c)
	runUntil(t, s, "specify option", c, a)

	a.Press("\x19")
	a.TypeWhen(func() bool { return strings.HasSuffix(a.RawOutput(), "$ ") }, "EXIT")
	runUntil(t, s, "was canceled", c, a)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(), [2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X1072090C"`})

	if n := lastRequest(c.Transcript()); !strings.Contains(c.Transcript(), "Request "+n+" was canceled") {
		t.Errorf("CAROL: no cancel of request %s:\n%s", n, c.Transcript())
	}

	// The tape stays mounted, as BACKUP left it.
	if _, mounted := s.C.RTL.Mounts.TapeMounted("MUA1"); !mounted {
		t.Error("MUA1: isn't mounted after the canceled BACKUP")
	}
}

// TestBackupAssistNew201: the operator's NEW unloads the reel, and
// BACKUP waits, saying nothing, until another is loaded; it mounts that
// one and asks about it in turn, as VMS 7.1's did (testdata/bck201's
// W03, at the terminal). OVERWRITE, without /REWIND, then finds the blank
// reel has no volume to append to, LABELERR and NOTANSI, as W03 did.
func TestBackupAssistNew201(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := backupAssistSystem(t)

	a.Type("BACKUP X.TXT MUA1:MONTHLY.BCK")
	runUntil(t, s, "specify option", c, a)

	first := lastRequest(c.Transcript())
	c.Type("REPLY/TO=" + first + ` "NEW"`)
	runUntil(t, s, `operator reply is "NEW"`, a, c)

	if err := s.RunUntil(func() bool { _, loaded := s.C.RTL.Mounts.Tape("MUA1"); return !loaded }); err != nil {
		t.Fatalf("%v: the reel wasn't unloaded\n%s", err, a.Transcript())
	}

	// Nothing more is said while BACKUP waits for the next reel.
	waiting := a.Transcript()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if a.Transcript() != waiting {
		t.Errorf("ALICE was told something while BACKUP waited:\n%s", a.Transcript())
	}

	next := filepath.Join(t.TempDir(), "next.tap")
	if err := os.WriteFile(next, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: next, Path: next, Kind: rms.AttachStanding, Tape: true}); err != nil {
		t.Fatal(err)
	}

	runUntilRequest(t, s, c, first)
	c.Type("REPLY/TO=" + lastRequest(c.Transcript()) + ` "OVERWRITE"`)
	runUntil(t, s, "-BACKUP-F-NOTANSI", a, c)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	want := "%BACKUP-I-OPREPLY, operator reply is \"NEW\"\n" +
		"%MOUNT-I-MOUNTED, MONTHL mounted on _GOVAX$MUA1:\n" +
		"%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA1 was not mounted because \n"
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	// OVERWRITE without /REWIND appends, and the blank reel has no volume
	// to append to: W03's LABELERR, the reel left as it was.
	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"BACKUP X.TXT MUA1:MONTHLY.BCK", "%BACKUP-I-OPREPLY, operator reply is \"OVERWRITE\"\n" +
			"%BACKUP-F-LABELERR, error in tape label processing on MUA1:[000000]MONTHLY.BCK;\n" +
			"-BACKUP-F-NOTANSI, tape is not valid ANSI format\n"},
		[2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X10A3810C"`})

	if data, err := os.ReadFile(next); err != nil || len(data) != 0 {
		t.Errorf("the next reel: %d bytes, %v", len(data), err)
	}
}

// TestBackupAssistVolumes201: a save set longer than ALICE's reel goes on
// on the next, which BACKUP asks the TAPES operators for, MOUNT's way,
// as VMS 7.1's batch job did (testdata/bck201's M04): RESUME, OPRQST
// with BACKUP's line, MOUNTED and RQSTDON once CAROL loads the reel,
// "Request n was satisfied." to her; then the reel asked about through
// her in turn, DENSITY's warning, and its code the command's status.
func TestBackupAssistVolumes201(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, reel := backupAssistSystem(t)

	load := func(path string) {
		t.Helper()

		if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding,
			Tape: true, Capacity: 200000}); err != nil {
			t.Fatal(err)
		}
	}

	// The blank reel again, a reel of 200,000 bytes.
	if err := s.C.RTL.Mounts.Detach("MUA1"); err != nil {
		t.Fatal(err)
	}

	load(reel)

	text := strings.Repeat("the quick brown fox jumps over the lazy dog 0123456789\n", 1800)
	s.WriteFile("DUA1:[ALICE]BIG1.DAT", text)
	s.WriteFile("DUA1:[ALICE]BIG2.DAT", strings.ToUpper(text))

	a.Type("BACKUP/LOG BIG1.DAT,BIG2.DAT MUA1:AS.BCK/REWIND/LABEL=AS0001")
	runUntil(t, s, "specify option", c, a)
	c.Type("REPLY/TO=" + lastRequest(c.Transcript()) + ` "OVERWRITE"`)
	runUntil(t, s, "Please mount volume AS0002", c, a)

	asked := lastRequest(c.Transcript())

	wantRequest := "Request " + asked + ", from user ALICE on GOVAX\n" +
		"Please mount volume AS0002 in device _GOVAX$MUA1:\n" +
		"BACKUP requests: Saveset AS.BCK, Volume number 02, write ENABLED\n"
	if !strings.Contains(c.Transcript(), wantRequest) {
		t.Errorf("CAROL: no %q:\n%s", wantRequest, c.Transcript())
	}

	if _, loaded := s.C.RTL.Mounts.Tape("MUA1"); loaded {
		t.Fatal("the first reel is still in MUA1:")
	}

	second := filepath.Join(t.TempDir(), "as2.tap")
	if err := os.WriteFile(second, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	load(second)
	runUntil(t, s, "Request "+asked+" was satisfied.", c, a)
	runUntilRequest(t, s, c, asked)
	c.Type("REPLY/TO=" + lastRequest(c.Transcript()) + ` "OVERWRITE"`)
	runUntil(t, s, "BIG2.DAT", a, c)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	want := "%BACKUP-I-RESUME, resuming operation on volume 2\n" +
		"%MOUNT-I-OPRQST, Please mount volume AS0002 in device _GOVAX$MUA1:\n" +
		"BACKUP requests: Saveset AS.BCK, Volume number 02, write ENABLED\n" +
		"%MOUNT-I-MOUNTED, AS0002 mounted on _GOVAX$MUA1:\n" +
		"%MOUNT-I-RQSTDON, operator request canceled; mount completed successfully\n" +
		"%BACKUP-W-MOUNTERR, volume 2 on _GOVAX$MUA1 was not mounted because \n" +
		" its label does not match the one requested\n" +
		"%BACKUP-I-OPERASSIST, operator assistance has been requested\n" +
		"%BACKUP-I-OPREPLY, operator reply is \"OVERWRITE\"\n" +
		"%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is AS000\n2 \n\n" +
		"%BACKUP-W-DENSITY, MUA1:[]AS.BCK; does not support specified density - default u\nsed\n" +
		"%MOUNT-I-MOUNTED, AS0002 mounted on _GOVAX$MUA1:\n" +
		"%BACKUP-S-COPIED, copied "
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	if i, j := strings.Index(a.Transcript(), "BIG1.DAT;1"), strings.Index(a.Transcript(), "%BACKUP-I-RESUME"); i < 0 || i > j {
		t.Errorf("ALICE: BIG1.DAT not copied before RESUME:\n%s", a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(), [2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X10A38280"`})
}

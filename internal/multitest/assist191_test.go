package multitest_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The operator-assisted mount (docs/planning/PHASE-191 - containers and
// devices.md, Decision 5), held to VMS 7.1's (testdata/mnt191's F01 to
// P01): ALICE's MOUNT asks CAROL, an operator enabled for DISKS, for the
// volume, and CAROL answers.

// assistSystem is a system with ALICE and CAROL logged in, CAROL an
// operator for DISKS, and SCR191's container, which the test attaches.
func assistSystem(t *testing.T) (s *multitest.System, a, c *multitest.Line, path string) {
	t.Helper()

	s = multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice, operAccount(t)}})
	openDrives(t, s, "DUA1", "DUA2", "DUA3")

	path = filepath.Join(t.TempDir(), "scr191.dsk")
	if err := damage.BuildSample(path, "SCR191"); err != nil {
		t.Fatal(err)
	}

	var err error

	if a, err = s.Login("ALICE"); err != nil {
		t.Fatal(err)
	}

	if c, err = s.Login("CAROL"); err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=DISKS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	return s, a, c, path
}

// openDrives gives the world every access to each drive, as
// testdata/mnt191's O02 did with SET SECURITY/CLASS=DEVICE, so that an
// unprivileged user may mount a volume there: VMS's default protection
// for a disk gives the world none (Decision 17).
func openDrives(t *testing.T, s *multitest.System, drives ...string) {
	t.Helper()

	for _, d := range drives {
		cmd := "SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) " + d + ":"
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}
}

// attach attaches path to drive, as an operator's CONTAINER ATTACH does.
func attach(t *testing.T, s *multitest.System, drive, path string) {
	t.Helper()

	if _, err := s.C.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}
}

// requestNumber is the number of the last request from ALICE that the
// transcript shows.
var requestNumber = regexp.MustCompile(`Request (\d+), from user ALICE`)

// lastRequest is the number of the last request from ALICE in
// transcript, or "".
func lastRequest(transcript string) string {
	m := requestNumber.FindAllStringSubmatch(transcript, -1)
	if len(m) == 0 {
		return ""
	}

	return m[len(m)-1][1]
}

// runUntil runs s until transcript (asked each time) contains text.
func runUntil(t *testing.T, s *multitest.System, text string, lines ...*multitest.Line) {
	t.Helper()

	err := s.RunUntil(func() bool { return strings.Contains(lines[0].Transcript(), text) })
	if err != nil {
		var all []string
		for _, l := range lines {
			all = append(all, l.Transcript())
		}

		t.Fatalf("%v: waiting for %q\n%s", err, text, strings.Join(all, "\n-----\n"))
	}
}

// runUntilRequest runs s until c's transcript shows a request from ALICE
// other than the one numbered prev.
func runUntilRequest(t *testing.T, s *multitest.System, c *multitest.Line, prev string) {
	t.Helper()

	if err := s.RunUntil(func() bool { return lastRequest(c.Transcript()) != prev }); err != nil {
		t.Fatalf("%v: no request after %s\n%s", err, prev, c.Transcript())
	}
}

// TestMountAssistAttach191: the operator attaches the container, and
// the waiting MOUNT mounts it: MOUNTED, RQSTDON, and the operator told
// "Request n was satisfied." (P01). The request carries /COMMENT's line.
func TestMountAssistAttach191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, path := assistSystem(t)

	a.Type(`MOUNT DUA3: SCR191 /COMMENT="p01 comment"`)
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:\np01 comment", c, a)

	attach(t, s, "DUA3", path)
	runUntil(t, s, "RQSTDON", a, c)
	runUntil(t, s, "was satisfied.", c, a)

	want := "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\np01 comment\n" +
		"%MOUNT-I-MOUNTED, SCR191 mounted on _"
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	if !strings.Contains(a.Transcript(), "%MOUNT-I-RQSTDON, operator request canceled; mount completed successfully") {
		t.Errorf("ALICE: no RQSTDON:\n%s", a.Transcript())
	}

	if _, mounted := s.C.RTL.Mounts.Lookup("DUA3"); !mounted {
		t.Errorf("DUA3 not mounted")
	}
}

// TestMountAssistReplies191: REPLY's answers (H01 to H07): /PENDING is
// shown and the mount waits on; /TO with text that isn't SUBSTITUTE's
// is a bad reply, told to the operators and the requester, and a new
// request; /TO "s dua2" mounts the volume in DUA2, with the logical name
// given; /ABORT ends a second mount with OPRABORT, %X107281F4; /TO with
// no text asks anew.
func TestMountAssistReplies191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, path := assistSystem(t)
	attach(t, s, "DUA2", path)

	a.Type("MOUNT DUA3: SCR191 WORK191")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

	first := lastRequest(c.Transcript())
	c.Type("REPLY/PENDING="+first+` "h05 wait"`, "REPLY/TO="+first+` "h02 done"`)
	runUntil(t, s, "BADREPLY", a, c)
	runUntil(t, s, "error in operator reply", c, a)

	second := lastRequest(c.Transcript())
	runUntil(t, s, "Request "+second+",", c, a)

	if second == first {
		t.Fatalf("no new request after the bad reply:\n%s", c.Transcript())
	}

	c.Type("REPLY/TO=" + second + ` "s dua2"`)
	runUntil(t, s, "mounted on _", a, c)

	a.Type("SHOW SYMBOL $STATUS", "SHOW LOGICAL WORK191", "DISMOUNT/NOUNLOAD DUA2:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X00000001"`},
		[2]string{"SHOW LOGICAL WORK191", "DUA2:"})

	for _, want := range []string{
		"%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\n%MOUNT-I-OPREPLY, h05 wait\n",
		"request " + first + " is pending by operator _GOVAX$",
		"%MOUNT-I-OPREPLY, h02 done\n",
		// The line wraps at the terminal's 80 columns, as VMS 7.1's did.
		"%MOUNT-I-OPRQST, error in operator reply, type = 9, status = 8029, ID = 1,  repl\ny = /H02 DONE\n",
		"%MOUNT-F-BADREPLY, invalid operator reply message\n%MOUNT-I-OPRQST, Please mount volume SCR191",
		"%MOUNT-I-OPREPLY, s dua2\n",
	} {
		if !strings.Contains(a.Transcript(), want) {
			t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
		}
	}

	// The operators' notice of the bad reply, its line cut short as VMS
	// 7.1's was.
	if !strings.Contains(c.Transcript(), "Message from user ALICE on GOVAX\n"+
		"error in operator reply, type = 9, status = 8029, ID = 1,  reply = /H02 DONE\n") {
		t.Errorf("CAROL: no notice of the bad reply:\n%s", c.Transcript())
	}

	// /TO with no text asks anew; /ABORT ends it.
	a.Type("MOUNT DUA3: SCR191")
	runUntilRequest(t, s, c, second)

	before := lastRequest(c.Transcript())
	c.Type("REPLY/TO=" + before)
	runUntil(t, s, "%MOUNT-I-OPREPLY, \n", a, c)
	runUntilRequest(t, s, c, before)

	c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()) + ` "h01 aborted"`)
	runUntil(t, s, "OPRABORT", a, c)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"MOUNT DUA3: SCR191", "%MOUNT-I-OPREPLY, h01 aborted\n"},
		[2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X107281F4"`})

	if !strings.Contains(a.Transcript(), "\n\n%MOUNT-F-OPRABORT, mount aborted by operator\n") {
		t.Errorf("ALICE: no OPRABORT after a blank line:\n%s", a.Transcript())
	}
}

// TestMountAssistCancel191: Ctrl/Y and EXIT give the request up (F01):
// OPRQSTCAN, the operators told "Request n was canceled", and $STATUS
// left as it was, the NOSUCHDEV of the MOUNT/NOASSIST before it.
func TestMountAssistCancel191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)

	a.Type("MOUNT/NOASSIST DUA9: SCR191", "MOUNT DUA3: SCR191")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)
	runUntil(t, s, "OPRQST", a, c)

	a.Press("\x19")
	a.TypeWhen(func() bool { return strings.HasSuffix(a.RawOutput(), "$ ") }, "EXIT")
	runUntil(t, s, "OPRQSTCAN", a, c)
	runUntil(t, s, "was canceled", c, a)

	a.Type("SHOW SYMBOL $STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		[2]string{"EXIT", "%MOUNT-I-OPRQSTCAN, operator request canceled"},
		[2]string{"SHOW SYMBOL $STATUS", `$STATUS == "%X1072090C"`})

	if n := lastRequest(c.Transcript()); !strings.Contains(c.Transcript(), "Request "+n+" was canceled") {
		t.Errorf("CAROL: no cancel of request %s:\n%s", n, c.Transcript())
	}
}

// TestMountAssistTroubles191: the wrong volume (L01) and a drive another
// job has (M01) are requests too, in VMS 7.1's words; the wrong volume
// is told the operators first in a message.
func TestMountAssistTroubles191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, path := assistSystem(t)
	attach(t, s, "DUA2", path)

	a.Type("MOUNT DUA2: WRONG")
	runUntil(t, s, "Please mount volume WRONG in device _GOVAX$DUA2:", c, a)

	if !strings.Contains(c.Transcript(), "Message from user ALICE on GOVAX\ndevice _GOVAX$DUA2: contains the wrong volume\n") {
		t.Errorf("CAROL: no message of the wrong volume:\n%s", c.Transcript())
	}

	c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()))
	runUntil(t, s, "OPRABORT", a, c)

	// CAROL mounts the volume privately; ALICE's mount asks for the drive.
	c.Type("MOUNT/NOASSIST DUA2: SCR191")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	a.Type("MOUNT DUA2: SCR191")
	runUntil(t, s, "device _GOVAX$DUA2: is not available for mounting.", c, a)

	// The drive given up wakes ALICE's mount.
	c.Type("DISMOUNT/NOUNLOAD DUA2:")
	runUntil(t, s, "RQSTDON", a, c)

	want := "%MOUNT-I-OPRQST, device _GOVAX$DUA2: contains the wrong volume\n" +
		"%MOUNT-I-OPRQST, Please mount volume WRONG in device _GOVAX$DUA2:\n"
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	if !strings.Contains(a.Transcript(), "%MOUNT-I-OPRQST, device _GOVAX$DUA2: is not available for mounting.\n") {
		t.Errorf("ALICE: no request for the drive:\n%s", a.Transcript())
	}
}

// TestMountAssistNoOperator191: with no operator enabled for DISKS or
// DEVICES, an interactive MOUNT says NOOPR and waits for the drive (G01),
// which an attach then gives it; /NOMESSAGE says nothing.
func TestMountAssistNoOperator191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, path := assistSystem(t)

	// The console, an operator for every class from the start, gives
	// them up too.
	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("REPLY/DISABLE")
	op.Type("REPLY/DISABLE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	a.Type("MOUNT DUA3: SCR191")
	runUntil(t, s, "NOOPR", a, c)

	attach(t, s, "DUA3", path)
	runUntil(t, s, "mounted on _", a, c)

	want := "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\n" +
		"%MOUNT-I-NOOPR, no operator available to service request\n"
	if !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE: no %q:\n%s", want, a.Transcript())
	}

	a.Type("DISMOUNT/NOUNLOAD DUA3:", "MOUNT/NOMESSAGE DUA2: SCR191")

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "MOUNT/NOMESSAGE DUA2: SCR191\n") }); err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(t.TempDir(), "other.dsk")
	if err := damage.BuildSample(other, "SCR191"); err != nil {
		t.Fatal(err)
	}

	attach(t, s, "DUA2", other)
	runUntil(t, s, "mounted on _GOVAX$DUA2", a, c)

	if strings.Count(a.Transcript(), "OPRQST") != 1 {
		t.Errorf("ALICE: /NOMESSAGE's messages shown:\n%s", a.Transcript())
	}
}

// TestMountAssistBatch191: a batch job's assisted mount with no operator
// enabled fails (N01): OPRQST, then BATCHNOOPR, %X107281FC.
func TestMountAssistBatch191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, _, c, _ := assistSystem(t)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("REPLY/DISABLE")
	op.Type("REPLY/DISABLE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]N01.COM", "$ SET NOON", "$ MOUNT DUA3: SCR191", `$ WRITE SYS$OUTPUT "#STATUS ", $STATUS`)

	for _, cmd := range []string{
		"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START N01_Q",
		"SUBMIT/QUEUE=N01_Q/NOPRINTER/LOG=DUA1:[ALICE]N01.LOG DUA1:[ALICE]N01.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.RunUntil(func() bool { return s.C.RTL.System.ExecutingJobs() == 0 }); err != nil {
		t.Fatal(err)
	}

	log := s.Dispatch("TYPE DUA1:[ALICE]N01.LOG")

	want := "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\n" +
		"%MOUNT-F-BATCHNOOPR, no operator available to service batch request\n"
	if !strings.Contains(log, want) || !strings.Contains(log, "#STATUS %X107281FC") {
		t.Errorf("the job's log: no %q and #STATUS %%X107281FC:\n%s", want, log)
	}
}

// TestMountAssistHangUp191: a process deleted while its MOUNT waits (a
// hang-up here, STOP/QUEUE/ENTRY in H02 and H07) cancels its request,
// the operators told "Request n was canceled".
func TestMountAssistHangUp191(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)

	a.Type("MOUNT DUA3: SCR191")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

	n := lastRequest(c.Transcript())

	a.HangUp()
	runUntil(t, s, "Request "+n+" was canceled", c, a)
}

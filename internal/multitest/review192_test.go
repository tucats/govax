package multitest_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDeviceSecurityReview is Phase 192's security review at a remote
// terminal (docs/planning/PHASE-192 - device security.md, subtask 13):
// the survey's experiment walked again, and the ways a user might reach
// past a device's profile or quiet the alarms. ALICE, an ordinary user
// logged in remotely, is refused the console's terminal, a printer, an
// idle terminal unit, BOB's terminal, a change to OPA0:'s profile, SET
// and SHOW AUDIT, and the files the profiles and the alarm settings are
// kept in; her own terminal's profile is hers to read, and to put an
// alarm ACE on. Before her,
// SYSTEM's changes write both kept files.
func TestDeviceSecurityReview(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true, Accounts: []corevms.UserAccount{alice, bob}})

	// The kept files: a template changed (VMS$OBJECTS.DAT) and an alarm
	// enabled (VMS$AUDIT_SERVER.DAT).
	for _, cmd := range []string{
		"SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=MAILBOX/PROTECTION=(S:RWPL,O:RWPL,G,W) DEVICE",
		"SET AUDIT/ALARM/ENABLE=MOUNT",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	bobs := "_" + b.Terminal().Device() + ":"

	a.Type(
		"ALLOCATE OPA0:",
		"ALLOCATE LPA0:",
		"OPEN/WRITE X _TTA5:",
		"OPEN/WRITE Y "+bobs,
		"SHOW SECURITY/CLASS=DEVICE TT:",
		"SET SECURITY/CLASS=DEVICE/ACL=(ALARM=SECURITY,ACCESS=WRITE+SUCCESS) TT:",
		"SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) OPA0:",
		"SET AUDIT/ALARM/DISABLE=ACL",
		"SHOW AUDIT",
		"TYPE SYS$SYSTEM:VMS$OBJECTS.DAT",
		"DELETE SYS$SYSTEM:VMS$OBJECTS.DAT;*",
		"TYPE SYS$MANAGER:VMS$AUDIT_SERVER.DAT",
		"DELETE SYS$MANAGER:VMS$AUDIT_SERVER.DAT;*",
	)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	wantAfter(t, "ALICE", a.Transcript(),
		// The console's terminal, no one logged in at it here: the
		// TERMINAL template gives the world nothing (with SYSTEM logged
		// in, its owner refuses it first, DEVALLOC: dev192's B01).
		[2]string{"ALLOCATE OPA0:", "%SYSTEM-F-NOPRIV"},
		// The PRINTER template gives the world nothing.
		[2]string{"ALLOCATE LPA0:", "%SYSTEM-F-NOPRIV"},
		// Nor does the TERMINAL template, to an idle unit.
		[2]string{"OPEN/WRITE X _TTA5:", "-RMS-E-PRV"},
		// Another user's terminal is that user's.
		[2]string{"OPEN/WRITE Y " + bobs, "DEVALLOC"},
		// Her own terminal is hers.
		[2]string{"SHOW SECURITY/CLASS=DEVICE TT:", "Owner: [ALICE]"},
		// An alarm ACE on what she controls, as the Guide to System
		// Security (VMS 6.0, 3.10.2) lets an owner add one.
		[2]string{"SET SECURITY/CLASS=DEVICE/ACL=(ALARM=SECURITY,ACCESS=WRITE+SUCCESS) TT:", ""},
		[2]string{"SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) OPA0:", "NOPRIV"},
		// The alarms can't be quieted, nor their settings read.
		[2]string{"SET AUDIT/ALARM/DISABLE=ACL", "%SYSTEM-F-NOSECURITY"},
		[2]string{"SHOW AUDIT", "%SYSTEM-F-NOSECURITY"},
		// The kept files are (S:RWED,O:RWED,G,W), [SYSTEM]'s.
		[2]string{"TYPE SYS$SYSTEM:VMS$OBJECTS.DAT", "-RMS-E-PRV"},
		[2]string{"DELETE SYS$SYSTEM:VMS$OBJECTS.DAT;*", "-RMS-E-PRV"},
		[2]string{"TYPE SYS$MANAGER:VMS$AUDIT_SERVER.DAT", "-RMS-E-PRV"},
		[2]string{"DELETE SYS$MANAGER:VMS$AUDIT_SERVER.DAT;*", "-RMS-E-PRV"},
	)

	// The settings she couldn't change are as SYSTEM left them.
	if out := s.Dispatch("SHOW AUDIT/ALARM"); !strings.Contains(out, "  ACL\n") || !strings.Contains(out, "  Mount\n") {
		t.Errorf("SHOW AUDIT/ALARM after ALICE's tries:\n%s", out)
	}
}

// TestOperatorFloodBounded: an ordinary user's REQUESTs in a loop, at an
// operator whose terminal is held by Ctrl/S, are queued for it only up
// to the bound a broadcast may wait behind (corevms's noticeBacklog);
// the rest are dropped there, not kept in the host's memory. Ctrl/Q
// gives the operator what was queued. The same holds for security
// alarms, which reach the operators by the same way.
func TestOperatorFloodBounded(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true, Accounts: []corevms.UserAccount{alice, operAccount(t)}})

	const sends = 600

	// Short enough not to wrap; each message is about 150 bytes.
	text := strings.Repeat("flood", 8)
	s.WriteFile("SYS$SYSDEVICE:[000000]FLOOD.COM",
		"$ N = 0",
		"$LOOP:",
		`$ REQUEST/TO=TAPES "`+text+`"`,
		"$ N = N + 1",
		"$ IF N .LT. "+strconv.Itoa(sends)+" THEN GOTO LOOP",
		"$ EXIT")

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=TAPES")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	c.Feed("\x13")
	a.Type("@SYS$SYSDEVICE:[000000]FLOOD")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	before := strings.Count(c.RawOutput(), text)

	c.Feed("\x11")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	got := strings.Count(c.RawOutput(), text)

	if got == 0 || got >= sends || got*len(text) > 64*1024 {
		t.Errorf("%d REQUESTs at a held operator: %d reached it (%d before Ctrl/Q), want some and at most 64 KB's",
			sends, got, before)
		t.Logf("ALICE:\n%s\nCAROL:\n%s", a.Transcript(), c.Transcript())
	}
}

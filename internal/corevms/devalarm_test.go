package corevms

import (
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
)

// The cases here are VMS 7.1's, from testdata/dev192's H02 to H05: the
// alarms a device's access, a mailbox made or deleted, and an alarm ACE
// raise, as the security operator (here the console) sees them.

// alarmFixture is a system whose console is a security operator, its
// output out.
func alarmFixture(t *testing.T) (*Environment, *strings.Builder, *arena) {
	t.Helper()

	env, out, a, _, _ := operatorFixture(t)
	env.Operator.console |= opcClassSecurity
	out.Reset()

	return env, out, a
}

// enableAlarms enables the alarm events items for /CLASS=class, as SET
// AUDIT/ALARM/ENABLE does.
func enableAlarms(t *testing.T, env *Environment, class string, on bool, items ...string) {
	t.Helper()

	if err := env.System.alarmEvents().apply(items, class, on); err != nil {
		t.Fatal(err)
	}
}

// alarms are the alarm messages in out, each its lines after OPCOM's
// banner.
func alarms(out string) []string {
	var found []string

	for _, part := range strings.Split(out, "%%%%%%%%%%%  OPCOM  ")[1:] {
		if strings.Contains(part, "Message from user AUDIT$SERVER") {
			found = append(found, part)
		}
	}

	return found
}

// wantFields checks that alarm has each of fields, a whole line each.
func wantFields(t *testing.T, alarm string, fields ...string) {
	t.Helper()

	for _, f := range fields {
		if !strings.Contains(alarm, "\n"+f+"\n") {
			t.Errorf("no line %q in the alarm\n%s", f, alarm)
		}
	}
}

// TestAccessFailureAlarm: ACCESS=FAILURE for DEVICE raises an alarm for
// TESTER's $ASSIGN the profile refuses, naming READ, the device's owner
// and protection, and NOPRIV (H02); none for a device another process
// holds (DEVALLOC), and none with the event disabled.
func TestAccessFailureAlarm(t *testing.T) {
	env, out, a := alarmFixture(t)
	defineTestDevice(env, "TTA3", iodev.DeviceClassTT)
	user := stranger(t, env)

	// As shipped, nothing.
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), a.alloc(2)), ssNoPriv)

	if got := alarms(out.String()); len(got) != 0 {
		t.Fatalf("alarms as shipped:\n%s", got)
	}

	enableAlarms(t, env, "DEVICE", true, "ACCESS=FAILURE")
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), a.alloc(2)), ssNoPriv)

	got := alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms, want 1:\n%s", len(got), out.String())
	}

	wantFields(t, got[0],
		"Security alarm (SECURITY) on "+env.NodeName+", system id: 0",
		"Auditable event:          Object access",
		"Event information:        channel assignment request ($ASSIGN)",
		"Object class name:        DEVICE",
		"Object name:              _"+env.NodeName+"$TTA3:",
		"Object owner:             "+user.OwnerText(uic(1, 4)),
		"Object protection:        SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:",
		"Access requested:         READ",
		"Status:                   %SYSTEM-F-NOPRIV, insufficient privilege or object protection violation")

	if !strings.Contains(got[0], "\nUsername:                 "+user.Process.Username) {
		t.Errorf("the alarm's username:\n%s", got[0])
	}

	// Held by another process: DEVALLOC, and no alarm.
	out.Reset()

	held := defineTestDevice(env, "TTA4", iodev.DeviceClassTT)
	held.Security.Protection = 0
	assignCall(t, env, a, "TTA4:", 0)
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA4:"), a.alloc(2)), ssDevAlloc)

	if got := alarms(out.String()); len(got) != 0 {
		t.Errorf("an alarm for DEVALLOC:\n%s", got)
	}

	enableAlarms(t, env, "DEVICE", false, "ACCESS=FAILURE")
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), a.alloc(2)), ssNoPriv)

	if got := alarms(out.String()); len(got) != 0 {
		t.Errorf("an alarm with FAILURE disabled:\n%s", got)
	}
}

// TestAccessSuccessAlarm: ACCESS=SUCCESS raises SYSTEM's $ASSIGN of a
// terminal (READ,WRITE, no owner or protection), and a mailbox's write
// twice, WRITE and then LOGICAL, with no event information (H03).
func TestAccessSuccessAlarm(t *testing.T) {
	env, out, a := alarmFixture(t)
	defineTestDevice(env, "TTA3", iodev.DeviceClassTT)
	_, mch := crembx(t, env, a, 0, 0, 0, "")

	enableAlarms(t, env, "DEVICE", true, "ACCESS=SUCCESS")
	assignCall(t, env, a, "TTA3:", 0)

	got := alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms, want 1:\n%s", len(got), out.String())
	}

	wantFields(t, got[0],
		"Event information:        channel assignment request ($ASSIGN)",
		"Access requested:         READ,WRITE",
		"Status:                   %SYSTEM-S-NORMAL, normal successful completion")

	if strings.Contains(got[0], "Object owner:") {
		t.Errorf("a success names the owner:\n%s", got[0])
	}

	out.Reset()

	write := vmsdef.Symbols["IO$_WRITEVBLK"] | vmsdef.Symbols["IO$M_NOW"]
	wantR0(t, mbxQIO(t, env, 0, mch, write, a.alloc(8), 0, a.str("x"), 1), ssNormal)

	got = alarms(out.String())
	if len(got) != 2 {
		t.Fatalf("%d alarms for a mailbox write, want 2:\n%s", len(got), out.String())
	}

	wantFields(t, got[0], "Access requested:         WRITE")
	wantFields(t, got[1], "Access requested:         LOGICAL")

	if strings.Contains(got[0], "Event information:") {
		t.Errorf("a $QIO's alarm has event information:\n%s", got[0])
	}
}

// TestACLAlarm: an alarm ACE raises the accesses it names, success or
// failure, while ACL alarms are enabled (as shipped): TESTER's refused
// $ASSIGN, and a mailbox's WRITE but not its LOGICAL (H04); nothing with
// ACL disabled.
func TestACLAlarm(t *testing.T) {
	env, out, a := alarmFixture(t)
	tt := defineTestDevice(env, "TTA3", iodev.DeviceClassTT)
	tt.Security.ACL = aceFor(t, "(ALARM=SECURITY,ACCESS=READ+WRITE+SUCCESS+FAILURE)")

	_, mch := crembx(t, env, a, 0, 0, 0, "")

	m := mailboxOn(t, env, mch)
	m.Device.Security.ACL = tt.Security.ACL

	user := stranger(t, env)
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), a.alloc(2)), ssNoPriv)

	got := alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms, want 1:\n%s", len(got), out.String())
	}

	wantFields(t, got[0], "Access requested:         READ", "Object name:              _"+env.NodeName+"$TTA3:")

	out.Reset()

	write := vmsdef.Symbols["IO$_WRITEVBLK"] | vmsdef.Symbols["IO$M_NOW"]
	wantR0(t, mbxQIO(t, env, 0, mch, write, a.alloc(8), 0, a.str("x"), 1), ssNormal)

	got = alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms for the mailbox write, want 1 (WRITE):\n%s", len(got), out.String())
	}

	wantFields(t, got[0], "Access requested:         WRITE")

	out.Reset()
	enableAlarms(t, env, "FILE", false, "ACL")
	wantR0(t, callLNM(t, user, serviceSysAssign, a.desc("TTA3:"), a.alloc(2)), ssNoPriv)

	if got := alarms(out.String()); len(got) != 0 {
		t.Errorf("an alarm with ACL disabled:\n%s", got)
	}
}

// TestMailboxEventAlarms: CREATE and DELETE for DEVICE raise "Object
// creation" at $CREMBX and "Object deletion", naming LOGICAL, when the
// mailbox goes (H05).
func TestMailboxEventAlarms(t *testing.T) {
	env, out, a := alarmFixture(t)
	enableAlarms(t, env, "DEVICE", true, "CREATE", "DELETE", "DEACCESS")

	_, ch := crembx(t, env, a, 0, 0, 0, "")
	name := mailboxOn(t, env, ch).Device.Name

	got := alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms, want 1:\n%s", len(got), out.String())
	}

	wantFields(t, got[0],
		"Auditable event:          Object creation",
		"Object name:              _"+env.NodeName+"$"+name+":",
		"Status:                   %SYSTEM-S-NORMAL, normal successful completion")

	if strings.Contains(got[0], "Access requested:") {
		t.Errorf("a creation names an access:\n%s", got[0])
	}

	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysDassgn, ch), ssNormal)

	got = alarms(out.String())
	if len(got) != 1 {
		t.Fatalf("%d alarms at the deletion, want 1:\n%s", len(got), out.String())
	}

	wantFields(t, got[0], "Auditable event:          Object deletion", "Access requested:         LOGICAL")
}

// TestBreakinAlarmGated: the listeners' break-in alarms are sent while
// BREAKIN is enabled for their class, NETWORK, and not otherwise.
func TestBreakinAlarmGated(t *testing.T) {
	env, out, _ := alarmFixture(t)
	sys := env.System

	sys.PostSecurityAlarm("Network breakin detection", "ALICE", "192.0.2.7")
	sys.sendAlarms()

	if !strings.Contains(out.String(), "Auditable event:          Network breakin detection") {
		t.Fatalf("no break-in alarm as shipped:\n%s", out.String())
	}

	out.Reset()
	enableAlarms(t, env, "FILE", false, "BREAKIN=NETWORK")
	sys.PostSecurityAlarm("Network breakin detection", "ALICE", "192.0.2.7")
	sys.sendAlarms()

	if out.Len() != 0 {
		t.Errorf("a break-in alarm with BREAKIN=NETWORK disabled:\n%s", out.String())
	}
}

// TestProtectionText: an alarm's protection, a device's letters and a
// volume's (H02, H06).
func TestProtectionText(t *testing.T) {
	t.Parallel()

	if got := protectionText(0xFF00, "RWPL"); got != "SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:" {
		t.Errorf("FF00: %q", got)
	}

	if got := protectionText(0, "RWCD"); got != "SYSTEM:RWCD, OWNER:RWCD, GROUP:RWCD, WORLD:RWCD" {
		t.Errorf("0: %q", got)
	}

	if got := protectionText(0xEF00, "RWPL"); got != "SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:R" {
		t.Errorf("EF00: %q", got)
	}
}

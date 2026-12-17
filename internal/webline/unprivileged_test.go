package webline_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestWebUnprivileged: what an account with no privileges reaches at a
// web terminal (docs/planning/PHASE-184 - web terminal milestone.md,
// subtask 9), as sshline's TestSSHUnprivileged probes an SSH session:
// a web line is a remote terminal, so the host's gate, the operator's
// commands, and other users' processes are refused as they are over
// SSH. Phase 184's commands are among them: SHOW INTRUSION and DELETE/
// INTRUSION_RECORD need SECURITY, and SYSMAN (SHUTDOWN NODE) and SET
// LOGINS, which a shutdown's limit is, OPER. EDIT/HOST, which runs over
// SSH for an account with SYSPRV, is refused at a web line whatever the
// privileges: there is no host terminal to relay a host editor to.
func TestWebUnprivileged(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ws := newWebSystem(t)

	a := ws.login("alice", 80, 24)
	alicePID := regexp.MustCompile(`PID=([0-9A-F]{8})`).FindStringSubmatch(ws.command(a, `WRITE SYS$OUTPUT "PID=", F$GETJPI("","PID")`))

	if alicePID == nil {
		t.Fatalf("no PID:\n%s", a.text())
	}

	b := ws.login("bob", 80, 24)

	const (
		noPriv   = "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation"
		rmsPriv  = "-RMS-E-PRV, insufficient privilege or file protection violation"
		notMulti = "is not available in multiuser mode"
	)

	for _, probe := range []struct{ command, want string }{
		// Host files, host programs, and containers: the host's gate.
		{`TYPE "/etc/hosts"`, rmsPriv},
		{`SPAWN/HOST ls`, "%GOVAX-E-NOTREMOTE, SPAWN/HOST is not available on a remote terminal"},
		// A web line has no host terminal to relay a host editor to.
		{`EDIT/HOST X.TXT`, "%GOVAX-E-NOTREMOTE, EDIT is not available on a remote terminal"},
		{`MOUNT/CONTAINER="/tmp/govax-probe.dsk" DUA3:`, "%MOUNT-F-NOOPER, /CONTAINER requires OPER privilege"},
		{`INITIALIZE/CONTAINER "/tmp/govax-probe.dsk" /DEVICE=RX50 PROBE`, noPriv},
		{`SET DEFAULT "/tmp"`, "%GOVAX-E-HOSTDEF"},

		// The operator's commands, and those that work the machine.
		{`SET RADIX HEXADECIMAL`, "%GOVAX-E-NOTOPER, SET RADIX is an operator command"},
		{`SET EDITOR/COMMAND=vi`, "%GOVAX-E-NOTOPER, SET EDITOR is an operator command"},
		{`SYSDEBUG`, "%GOVAX-E-NOTOPER, SYSDEBUG is an operator command"},
		{`ASM`, notMulti},

		// Privileges not authorized.
		{`SET PROCESS/PRIVILEGES=(SYSPRV,CMKRNL,SECURITY,OPER)`, "%SYSTEM-W-NOTALLPRIV"},
		{`TYPE "/etc/hosts"`, rmsPriv},

		// The break-in database, the logins, and the shutdown.
		{`SHOW INTRUSION`, "%SYSTEM-F-NOSECURITY, operation requires SECURITY privilege"},
		{`DELETE/INTRUSION_RECORD "127.0.0.1::BOB"`, "%SYSTEM-F-NOSECURITY, operation requires SECURITY privilege"},
		{`SET LOGINS/INTERACTIVE=0`, "%SYSTEM-F-NOOPER, operation requires OPER privilege"},
		{`MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0`, "%SYSMAN-F-NOOPER, SYSMAN requires OPER privilege"},

		// Other users.
		{`STOP/ID=` + alicePID[1], noPriv},
		{`RUN SYS$SYSTEM:AUTHORIZE`, "%UAF-E-NAOFIL"},
	} {
		got := ws.command(b, probe.command)

		if !strings.Contains(got, probe.want) {
			t.Errorf("%s: no %q:\n%s", probe.command, probe.want, got)
		}
	}

	// Nothing BOB typed shut the system down or stopped ALICE.
	if ws.sys.C.RTL.System.ShutdownRequested() {
		t.Error("the system is shutting down")
	}

	if got := ws.command(a, `WRITE SYS$OUTPUT "STILL HERE"`); !strings.Contains(got, "\nSTILL HERE\n") {
		t.Errorf("ALICE's session:\n%s", got)
	}
}

// command types a command at c and returns what the session wrote up to
// DCL's next prompt.
func (ws *webSystem) command(c *client, command string) string {
	ws.t.Helper()

	before := len(c.text())
	prompts := strings.Count(c.text(), "$ ")

	c.send(ws.t, command+"\r")
	ws.run(c, c.has("$ ", prompts+1+strings.Count(command, "$ ")))

	return c.text()[before:]
}

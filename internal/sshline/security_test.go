package sshline_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// command types line at c's session and returns what the session wrote
// for it, up to its next prompt.
func (ss *sshSystem) command(c *client, line string) string {
	ss.t.Helper()

	before := c.text()
	prompts := strings.Count(before, "$ ")

	c.send(ss.t, line+"\r")
	ss.run(c, c.has("$ ", prompts+1))

	return strings.TrimPrefix(c.text(), before)
}

// TestSSHUnprivileged is the phase's security review's probe
// (docs/planning/PHASE-147 - SSH.md, subtask 10), kept: what BOB, an
// account with no privileges logged in over SSH, can't reach. Each
// command's output must have its refusal.
func TestSSHUnprivileged(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{Homes: true}, sshline.Config{})

	// A program of BOB's own that asks for kernel mode.
	ss.sys.WriteFile("DUA1:[BOB]CMK.MAR",
		"	.TITLE	CMK",
		"	.ENTRY	START, ^M<>",
		"	$CMKRNL_S ROUTIN=KR",
		"	RET",
		"	.ENTRY	KR, ^M<>",
		"	MOVL	#1, R0",
		"	RET",
		"	.END	START")
	ss.sys.Dispatch("SET FILE/OWNER=[BOB] DUA1:[BOB]CMK.MAR")

	a := ss.login("alice")
	alicePID := regexp.MustCompile(`PID=([0-9A-F]{8})`).FindStringSubmatch(ss.command(a, `WRITE SYS$OUTPUT "PID=", F$GETJPI("","PID")`))
	if alicePID == nil {
		t.Fatalf("no PID:\n%s", a.text())
	}

	b := ss.login("bob")

	const (
		noPriv   = "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation"
		rmsPriv  = "-RMS-E-PRV, insufficient privilege or file protection violation"
		notMulti = "is not available in multiuser mode"
	)

	for _, probe := range []struct{ command, want string }{
		// Host files, host programs, and containers: the host's gate.
		{`TYPE "/etc/hosts"`, rmsPriv},
		{`SPAWN/HOST ls`, "%GOVAX-E-NOTREMOTE, SPAWN/HOST is not available on a remote terminal"},
		{`EDIT/HOST X.TXT`, noPriv},
		{`MOUNT/CONTAINER="/tmp/govax-probe.dsk" DUA3:`, "%MOUNT-F-NOOPER, /CONTAINER requires OPER privilege"},
		{`INITIALIZE/CONTAINER "/tmp/govax-probe.dsk" /DEVICE=RX50 PROBE`, noPriv},
		{`SET DEFAULT "/tmp"`, "%GOVAX-E-HOSTDEF"},

		// The operator's commands, and those that work the machine.
		{`SET RADIX HEXADECIMAL`, "%GOVAX-E-NOTOPER, SET RADIX is an operator command"},
		{`SET EDITOR/COMMAND=vi`, "%GOVAX-E-NOTOPER, SET EDITOR is an operator command"},
		{`SYSDEBUG`, "%GOVAX-E-NOTOPER, SYSDEBUG is an operator command"},
		{`ASM`, notMulti},

		// Kernel mode, and privileges not authorized.
		{`MACRO CMK`, ""},
		{`LINK CMK`, ""},
		{`RUN CMK`, noPriv},
		// The user's own debugger runs the program, which still can't
		// reach kernel mode (Phase 149).
		{"RUN/DEBUG CMK\rGO\rEXIT", "%DEBUG-I-EXITSTATUS, is '%SYSTEM-F-NOPRIV"},
		{`INSTALL ADD CMK.EXE/PRIVILEGED=CMKRNL`, "%SYSTEM-F-NOCMKRNL"},
		{`SET PROCESS/PRIVILEGES=(SYSPRV,CMKRNL)`, "%SYSTEM-W-NOTALLPRIV"},
		{`TYPE "/etc/hosts"`, rmsPriv},

		// The break-in database, the logins, and the shutdown (Phase 184).
		{`SHOW INTRUSION`, "%SYSTEM-F-NOSECURITY, operation requires SECURITY privilege"},
		{`DELETE/INTRUSION_RECORD "127.0.0.1::BOB"`, "%SYSTEM-F-NOSECURITY, operation requires SECURITY privilege"},
		{`SET LOGINS/INTERACTIVE=0`, "%SYSTEM-F-NOOPER, operation requires OPER privilege"},
		{`MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0`, "%SYSMAN-F-NOOPER, SYSMAN requires OPER privilege"},

		// Other users.
		{`COPY CMK.MAR DUA1:[ALICE]`, rmsPriv},
		{`STOP/ID=` + alicePID[1], noPriv},
		{`RUN SYS$SYSTEM:AUTHORIZE`, "%UAF-E-NAOFIL"},
	} {
		got := ss.command(b, probe.command)

		if probe.want == "" {
			if strings.Contains(got, "-E-") || strings.Contains(got, "-F-") {
				t.Errorf("%s:\n%s", probe.command, got)
			}

			continue
		}

		if !strings.Contains(got, probe.want) {
			t.Errorf("%s: no %q:\n%s", probe.command, probe.want, got)
		}
	}
}

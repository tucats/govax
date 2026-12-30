package dclshell_test

import (
	"strings"
	"testing"
)

// TestRun174Detached: RUN/DETACHED, and RUN/UIC, make a detached process
// (docs/planning/PHASE-174 - RUN process.md, subtask 5), and DETINFO's
// report from inside it is VMS 7.1's (testdata/run174's R01-R06, P01-P05,
// Q01-Q03): no owner, its own master, MODE OTHER and JOBTYPE DETACHED, no
// terminal, PRC$M_DETACH and PRC$M_NOUAF in its flags; the privileges,
// priorities, and flags each qualifier asks for; the UIC given by number
// and by name; and the quotas a creator with DETACH may give above its
// own, and the quotas held to its own without.
func TestRun174Detached(t *testing.T) {
	t.Parallel()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]")

	if out := s.Run("MCR AUTHORIZE ADD TESTER/UIC=[200,201]/PASSWORD=TESTER174/DEVICE=DUA0:/DIRECTORY=[TESTER]"); !strings.Contains(out, "added") {
		t.Fatalf("AUTHORIZE ADD TESTER:\n%s", out)
	}

	const qbig = "/BUFFER_LIMIT=900000/FILE_LIMIT=900/PAGE_FILE=900000" +
		"/QUEUE_LIMIT=900/ENQUEUE_LIMIT=9000/SUBPROCESS_LIMIT=90" +
		"/AST_LIMIT=900/IO_BUFFERED=900/IO_DIRECT=900/WORKING_SET=1000" +
		"/MAXIMUM_WORKING_SET=5000/EXTENT=9000"

	// BYTLM is the quota given less 384 on both systems: DETINFO's image
	// file and its report, 192 bytes each (Phase 212). QLOW (D28) isn't
	// here: at PQL_M's minimums VMS's process couldn't make its report,
	// for a reason the probe doesn't show, where govax's can.
	unlike := run174Masks()

	// Two wakeups scheduled, as the probe's SYSTEM had when D27 ran (its
	// HOLD and SUBH): each holds a timer queue entry of this job's.
	for _, name := range []string{"HOLD", "SUBH"} {
		option := "/DETACHED"
		if name == "SUBH" {
			option = ""
		}

		if out := s.Run("RUN" + option + "/DELAY=0:30:00/PROCESS_NAME=" + name + " TICK"); !strings.HasPrefix(out, "%RUN-S-PROC_ID") {
			t.Fatalf("RUN/DELAY %s:\n%s", name, out)
		}
	}

	for _, c := range []struct {
		command, name string
		masks         map[string]string
		before, after string
	}{
		{command: "RUN/DETACHED/PROCESS_NAME=D01/INPUT=NL:/OUTPUT=D01.LOG/ERROR=D01.ERR DETINFO", name: "D01"},
		{command: "RUN/DETACHED/PROCESS_NAME=D02 DETINFO", name: "D02"},
		{command: "RUN/DETACHED DETINFO", name: "NONAME"},
		{command: "RUN/DETACHED/PROCESS_NAME=D06A/OUTPUT=R06A" + strings.Repeat("X", 55) + ".LOG DETINFO", name: "D06A"},
		{command: "RUN/DETACHED/PROCESS_NAME=D06B/OUTPUT=R06B" + strings.Repeat("X", 56) + ".LOG DETINFO", name: "D06B"},
		{command: "RUN/DETACHED/PROCESS_NAME=D07D/DEBUG DETINFO", name: "D07D"},
		{command: "RUN/DETACHED/PROCESS_NAME=D11/PRIVILEGES=NOSAME DETINFO", name: "D11"},
		{command: "RUN/DETACHED/PROCESS_NAME=D12/PRIVILEGES=(SAME,NOOPER) DETINFO", name: "D12"},
		{command: "RUN/DETACHED/PROCESS_NAME=D13/PRIVILEGES=(TMPMBX,NETMBX) DETINFO", name: "D13"},
		{command: "RUN/DETACHED/PROCESS_NAME=D14/PRIORITY=2 DETINFO", name: "D14"},
		{command: "RUN/DETACHED/PROCESS_NAME=D15/PRIORITY=8 DETINFO", name: "D15"},
		{command: "RUN/DETACHED/PROCESS_NAME=D16/NORESOURCE_WAIT/SERVICE_FAILURE/NOSWAPPING/NOACCOUNTING DETINFO", name: "D16"},
		{command: "RUN/DETACHED/PROCESS_NAME=D16B/RESOURCE_WAIT/NOSERVICE_FAILURE/SWAPPING/ACCOUNTING DETINFO", name: "D16B"},
		{command: "RUN/PROCESS_NAME=D17/UIC=[200,201] DETINFO", name: "D17"},
		{command: "RUN/PROCESS_NAME=D18/UIC=TESTER DETINFO", name: "D18"},
		{command: "RUN/PROCESS_NAME=D19/UIC=[TESTER] DETINFO", name: "D19"},
		{command: "RUN/DETACHED/PROCESS_NAME=D21/TRUSTED DETINFO", name: "D21"},
		{command: "RUN/DETACHED/PROCESS_NAME=D26" + qbig + "/TIME_LIMIT=0:01:00 DETINFO", name: "D26"},
		{
			command: "RUN/DETACHED/PROCESS_NAME=D27" + qbig + " DETINFO", name: "D27",
			before: "SET PROCESS/PRIVILEGES=(NODETACH,NOCMKRNL)", after: "SET PROCESS/PRIVILEGES=(DETACH,CMKRNL)",
			// Held to the creator's quotas, which aren't VMS's SYSTEM's.
			// Its timer queue entries are what the creator has left, 28
			// of 30 on both systems, with two wakeups scheduled.
			masks: run174D27Masks(),
		},
	} {
		if c.before != "" {
			s.Quietly(c.before)
		}

		out := s.Run(c.command)
		if !strings.HasPrefix(out, "%RUN-S-PROC_ID, identification of created process is ") {
			t.Errorf("%s:\n%s", c.command, out)
		}

		if c.after != "" {
			s.Quietly(c.after)
		}

		masks := c.masks
		if masks == nil {
			masks = unlike
		}

		run174Report(t, s, c.name, masks)
	}
}

// TestRun174Faults: /ON is refused for any node, this one's too, as
// VMS 7.1 refused it with no DECnet (testdata/run174's P06), and a
// detached process whose image faults writes its condition and
// traceback to its /ERROR file, its line to its /OUTPUT file, with or
// without /DUMP (P07); govax's /DUMP writes no DETINFO.DMP (a
// deviation, docs/DEVIATIONS.md).
func TestRun174Faults(t *testing.T) {
	t.Parallel()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]")

	for _, c := range []string{
		`RUN/DETACHED/PROCESS_NAME=D22/ON='F$GETSYI("NODENAME")' DETINFO`,
		"RUN/DETACHED/PROCESS_NAME=D23/ON=FOO DETINFO",
	} {
		if got := s.Run(c); got != "%RUN-F-CREPRC, process creation failed\n-SYSTEM-F-NOSUCHNODE, remote node is unknown\n" {
			t.Errorf("%s:\n%s", c, got)
		}
	}

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING D2%.TXT"); !strings.Contains(got, "NOFILES") {
		t.Errorf("D2%%.TXT: %q", got)
	}

	for _, name := range []string{"F24", "F25"} {
		dump := map[string]string{"F24": "/DUMP", "F25": ""}[name]
		s.Run("RUN/DETACHED" + dump + "/PROCESS_NAME=" + name + "/OUTPUT=" + name + ".LOG/ERROR=" + name + ".ERR DETINFO")
		run174Wait(t, s, name)

		for _, ext := range []string{".LOG", ".ERR"} {
			// The traceback's heading is one record with a CR LF in it, on
			// VMS too; run174Repo leaves out the CR.
			got := strings.TrimRight(strings.ReplaceAll(s.Run("TYPE "+name+ext), "\r", ""), "\n")
			if want := strings.TrimRight(run174Repo(t, "vax/files/"+name+ext), "\n"); got != want {
				t.Errorf("%s%s:\n%q\nVMS's:\n%q", name, ext, got, want)
			}
		}
	}
}

// TestRun174Unprivileged: RUN (Process) by a creator with only TMPMBX and
// NETMBX, as VMS 7.1 took it from TESTER's batch job (testdata/run174's
// T01-T06, RUN174T.LOG): another UIC, /NOSWAPPING, /NOACCOUNTING, and
// /TRUSTED refused with NOPRIV; quotas, a priority, and privileges above
// the creator's lowered to its own without a word; and MAXDETACH's limit
// of live detached processes (EXPRCLM), which subprocesses don't count
// against and a stopped process no longer counts against; and CANCEL of
// another UIC's process refused.
func TestRun174Unprivileged(t *testing.T) {
	t.Parallel()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]")

	// Another UIC's process, for T07's CANCEL, made while the creator
	// still has its privileges.
	other := s.Run("RUN/DETACHED/UIC=[200,201]/DELAY=1:00:00/PROCESS_NAME=OTHER TICK")

	s.Quietly("SET PROCESS/PRIVILEGES=(NOALL,TMPMBX,NETMBX)")

	const created = "%RUN-S-PROC_ID, identification of created process is "

	// T07: CANCEL of another UIC's process without GROUP or WORLD is
	// NOPRIV by its PID, and NONEXPR by its name, which is looked up in
	// the caller's group (RUN174T.LOG's $STATUS %X00000024, %X000008E8).
	pid := strings.TrimSpace(strings.TrimPrefix(other, created))
	for _, c := range []struct{ command, want, status string }{
		{"CANCEL/IDENTIFICATION=" + pid, "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n", "%X00000024"},
		{"CANCEL OTHER", "%SYSTEM-W-NONEXPR, nonexistent process\n", "%X000008E8"},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s: %q, want %q", c.command, got, c.want)
		}

		if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \""+c.status+"\"\n" {
			t.Errorf("%s: %s", c.command, got)
		}
	}

	// OTHER is SYSTEM's, and would count against MAXDETACH below.
	s.Quietly("SET PROCESS/PRIVILEGES=ALL", "STOP/IDENTIFICATION="+pid, "SET PROCESS/PRIVILEGES=(NOALL,TMPMBX,NETMBX)")
	s.Console.RTL.Process.LastLogin.MaxDetach = 2

	const noPriv = "%RUN-F-CREPRC, process creation failed\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"

	const exPrcLm = "%RUN-F-CREPRC, process creation failed\n-SYSTEM-F-EXPRCLM, exceeded process limit\n"

	for _, c := range []struct{ command, want string }{
		{"RUN/DETACHED/UIC=[300,1]/PROCESS_NAME=T01 DETINFO", noPriv},
		{"RUN/DETACHED/PROCESS_NAME=T02/BUFFER_LIMIT=900000/AST_LIMIT=900/WORKING_SET=1000/PRIORITY=8/PRIVILEGES=(OPER,TMPMBX) DETINFO", created},
		{"RUN/DETACHED/PROCESS_NAME=T04S/NOSWAPPING DETINFO", noPriv},
		{"RUN/DETACHED/PROCESS_NAME=T04A/NOACCOUNTING DETINFO", noPriv},
		{"RUN/DETACHED/PROCESS_NAME=T04T/TRUSTED DETINFO", noPriv},
		{"RUN/PROCESS_NAME=T04P/PRIORITY=8 DETINFO", created},
		{"RUN/DETACHED/DELAY=0:10:00/PROCESS_NAME=TM1 TICK", created},
		{"RUN/DETACHED/DELAY=0:10:00/PROCESS_NAME=TM2 TICK", created},
		{"RUN/DETACHED/DELAY=0:10:00/PROCESS_NAME=TM3 TICK", exPrcLm},
		{"RUN/DELAY=0:10:00/PROCESS_NAME=TM4 TICK", created},
		{"STOP TM1", ""},
		{"RUN/DETACHED/DELAY=0:10:00/PROCESS_NAME=TM5 TICK", created},
	} {
		got := s.Run(c.command)
		if c.want == created && !strings.HasPrefix(got, created) || c.want != created && got != c.want {
			t.Errorf("%s:\n%s", c.command, got)
		}

		status := map[string]string{noPriv: "%X10C0801C", exPrcLm: "%X10C0801C", created: "%X00000001"}[c.want]
		if got := s.Run("SHOW SYMBOL $STATUS"); status != "" && got != "  $STATUS == \""+status+"\"\n" {
			t.Errorf("%s: %s", c.command, got)
		}
	}

	// T02 and T04P: the priority and privileges the creator's, the
	// quotas its own, DFWSCNT the one given (T02.TXT, T04P.TXT).
	astlm := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","ASTLM")`))

	for name, want := range map[string][]string{
		"T02":  {"JPI PRIB 4\n", "JPI AUTHPRI 4\n", "JPI AUTHPRIV 0000000000108000\n", "JPI CURPRIV 0000000000108000\n", "JPI CREPRC_FLAGS 00000240\n", "JPI ASTLM " + astlm + "\n", "JPI DFWSCNT 1004\n", "JPI MAXDETACH 2\n"},
		"T04P": {"JPI PRIB 4\n", "JPI AUTHPRIV 0000000000108000\n", "JPI CREPRC_FLAGS 00000040\n"},
	} {
		run174Wait(t, s, name)

		report := s.Run("TYPE " + name + ".TXT")
		for _, w := range want {
			if !strings.Contains(report, w) {
				t.Errorf("%s: no %q in\n%s", name, w, report)
			}
		}
	}
}

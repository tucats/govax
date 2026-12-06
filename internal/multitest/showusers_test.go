package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// usr144Log is the probe's log, VMS 7.1's answers (testdata/usr144).
const usr144Log = "../../testdata/usr144/vax/usr144.log"

// vmsTimestamp is a date and time as SHOW USERS's heading shows it.
var vmsTimestamp = regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`)

// probeCase is case id's command and what it wrote, from the probe's log:
// the "$ " line after the case's heading, and the lines after it up to
// the next "$ " line (for a case whose command is followed by a TYPE,
// the TYPE's output).
func probeCase(t *testing.T, log []string, id string) (command, output string) {
	t.Helper()

	start := -1

	for i, line := range log {
		if strings.HasPrefix(line, "#### CASE "+id+":") {
			start = i
		}
	}

	if start < 0 {
		t.Fatalf("no case %s in the log", id)
	}

	i := start + 1
	for i < len(log) && !strings.HasPrefix(log[i], "$ ") {
		i++
	}

	command = strings.TrimPrefix(log[i], "$ ")

	var out []string

	for i++; i < len(log) && !strings.HasPrefix(log[i], "$ "); i++ {
		out = append(out, log[i])
	}

	// /OUTPUT's file, typed by the next command but one.
	if len(out) == 0 && strings.Contains(command, "/OUTPUT=") {
		for ; i < len(log) && !strings.HasPrefix(log[i], "$ TYPE "); i++ {
		}

		for i++; i < len(log) && !strings.HasPrefix(log[i], "$ "); i++ {
			out = append(out, log[i])
		}
	}

	return command, strings.Join(out, "\n")
}

// TestShowUsersOracle holds SHOW USERS to the probe's U cases, byte for
// byte but the time: process 1, SYSTEM at OPA0, alone, then with a
// subprocess waiting (USR144_SUB) and a batch job waiting (BATCH_1), each
// qualifier, a username, a prefix, a pattern, and one that matches no
// one. The PIDs are the probe's, put in place of govax's.
func TestShowUsersOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	data, err := os.ReadFile(usr144Log)
	if err != nil {
		t.Fatal(err)
	}

	log := strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n")

	s := multitest.New(t, multitest.Options{Homes: true})

	// The probe's session is process 1's, at OPA0; in system mode process
	// 1 is JOB_CONTROL, with no session (TestShowUsersSessions covers SHOW
	// USERS there).
	if s.SystemMode() {
		t.Skip("the probe's session is process 1's, which system mode makes JOB_CONTROL")
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{
		"CREATE/DIRECTORY DUA1:[USR144LOG]",
		"DEFINE/JOB/EXECUTIVE_MODE SYS$LOGIN DUA1:[USR144LOG]",
		"SET DEFAULT DUA1:[USR144LOG]",
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START USR144_Q",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[USR144LOG]USR144B.COM", "$ WAIT 00:03:00")

	pids := map[string]string{} // govax's PID to the probe's

	pids[fmt.Sprintf("%08X", s.C.RTL.Process.PID)] = "00000116"

	check := func(id string) {
		t.Helper()

		command, want := probeCase(t, log, id)

		got := strings.TrimSuffix(s.Dispatch(command), "\n")

		if strings.Contains(command, "/OUTPUT=") {
			got = strings.TrimSuffix(s.Dispatch("TYPE DUA1:[USR144LOG]USERS.LIS"), "\n")
		}

		for g, p := range pids {
			got = strings.ReplaceAll(got, g, p)
		}

		got = vmsTimestamp.ReplaceAllString(got, "TIME")
		want = vmsTimestamp.ReplaceAllString(want, "TIME")

		if got != want {
			t.Errorf("case %s, %s:\n%s\nwant\n%s", id, command, got, want)
		}
	}

	check("U01")
	check("U02")

	if out := s.Dispatch("SPAWN/NOWAIT/PROCESS=USR144_SUB/INPUT=NL:/OUTPUT=NL: WAIT 00:03:00"); !strings.Contains(out, "SPAWNED") {
		t.Fatalf("SPAWN: %s", out)
	}

	if out := s.Dispatch("SUBMIT/QUEUE=USR144_Q/NOPRINTER/LOG_FILE=DUA1:[USR144LOG]USR144B.LOG DUA1:[USR144LOG]USR144B.COM"); !strings.Contains(out, "entry") {
		t.Fatalf("SUBMIT: %s", out)
	}

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	for _, p := range s.C.RTL.System.UserProcesses() {
		switch p.Kind {
		case corevms.UserSubprocess:
			pids[fmt.Sprintf("%08X", p.PID)] = "00000117"
		case corevms.UserBatch:
			pids[fmt.Sprintf("%08X", p.PID)] = "00000118"

			if p.Name != "BATCH_1" {
				t.Errorf("the batch job's process is %q, want BATCH_1", p.Name)
			}
		}
	}

	if len(pids) != 3 {
		t.Fatalf("the subprocess and batch job aren't both running: %v\n%s\n%s\n%s\n%s", pids,
			s.Dispatch("SHOW QUEUE/ALL/FULL USR144_Q"), s.Dispatch("SHOW SYSTEM"), s.Dispatch("DIRECTORY DUA1:[USR144LOG]"), s.Dispatch("TYPE DUA1:[USR144LOG]*.LOG"))
	}

	for n := 3; n <= 18; n++ {
		check(fmt.Sprintf("U%02d", n))
	}
}

// TestShowUsersSessions is SHOW USERS with users logged in at terminals:
// each user's interactive processes counted, in username order, and
// /FULL's line for each, with its unit, as VMS 7.1 shows a terminal
// (testdata/usr144's U04).
func TestShowUsersSessions(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET PROCESS/NAME=ALICE_ONE", "SPAWN/NOWAIT/NOLOG/PROCESS=ALICE_SUB/INPUT=NL:/OUTPUT=NL: WAIT 00:03:00")
	b.Type("SHOW USERS ALICE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := vmsTimestamp.ReplaceAllString(s.Dispatch("SHOW USERS"), "TIME")

	want := "      OpenVMS User Processes at TIME\n" +
		"    Total number of users = 3,  number of processes = 4\n" +
		"\n" +
		" Username     Interactive  Subprocess   Batch\n" +
		" ALICE             1         1\n" +
		" BOB               1\n" +
		" SYSTEM            1\n"

	// In system mode process 1 is JOB_CONTROL, a detached process, which
	// SHOW USERS doesn't list.
	if s.SystemMode() {
		want = strings.Replace(want, "users = 3,  number of processes = 4", "users = 2,  number of processes = 3", 1)
		want = strings.TrimSuffix(want, " SYSTEM            1\n")
	}

	if got != want {
		t.Errorf("SHOW USERS:\n%s\nwant\n%s", got, want)
	}

	full := s.Dispatch("SHOW USERS/FULL/NOHEADING")

	wantFull := fmt.Sprintf(" ALICE    ALICE_ONE     %08X  TTA1:    \n"+
		" ALICE    ALICE_SUB     %08X  (subprocess of %08X)\n"+
		" BOB      BOB           %08X  TTA0:    \n"+
		" SYSTEM   SYSTEM        %08X  OPA0:    \n",
		a.Env.Process.PID, subprocessOf(s, a.Env.Process.PID), a.Env.Process.PID, b.Env.Process.PID, s.C.RTL.Process.PID)

	if s.SystemMode() {
		wantFull = wantFull[:strings.Index(wantFull, " SYSTEM ")]
	}

	if full != wantFull {
		t.Errorf("SHOW USERS/FULL/NOHEADING:\n%q\nwant\n%q", full, wantFull)
	}

	// A user's SHOW USERS, with a username, at their own terminal.
	if !strings.Contains(b.Transcript(), " ALICE             1\n") {
		t.Errorf("BOB's SHOW USERS ALICE:\n%s", b.Transcript())
	}
}

// subprocessOf is the PID of master's subprocess.
func subprocessOf(s *multitest.System, master uint32) uint32 {
	for _, p := range s.C.RTL.System.UserProcesses() {
		if p.Owner == master {
			return p.PID
		}
	}

	return 0
}

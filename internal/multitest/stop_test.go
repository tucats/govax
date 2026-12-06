package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestStopBatchJobFromConsole: in a multiuser system, the operator's STOP
// of a batch job that computes deletes the job, and the system and the
// operator's session go on (it once moved the CPU to the parked process
// 1 from the session's DCL, which deleted the console session and shut
// the system down). STOP of JOB_CONTROL is refused.
func TestStopBatchJobFromConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true})

	queues := t.TempDir() + "/qman.json"
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{"CREATE/DIRECTORY DUA1:[LOOP145]"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[LOOP145]SPIN.MAR",
		"        .TITLE  SPIN",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")
	s.WriteFile("DUA1:[LOOP145]SPIN.COM",
		"$ SET PROCESS/PRIORITY=0",
		"$ SET DEFAULT DUA1:[LOOP145]",
		"$ MACRO SPIN",
		"$ LINK SPIN",
		"$ RUN SPIN")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START STOP145_Q",
		"SUBMIT/QUEUE=STOP145_Q/NOPRINTER/LOG_FILE=DUA1:[LOOP145]SPIN.LOG DUA1:[LOOP145]SPIN.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	var pid string

	for _, p := range s.C.RTL.System.Processes() {
		if strings.HasPrefix(p.Process.Name, "BATCH_") {
			pid = strings.TrimLeft(strings.ToUpper(hex8(p.Process.PID)), "0")
		}
	}

	jobControl := strings.TrimLeft(hex8(s.C.ProcessOne().Process.PID), "0")

	if pid == "" {
		t.Fatal("no batch job's process")
	}

	// The job computes, so the machine is never idle: the STOP is a
	// press, typed while it runs.
	op.Press("STOP/IDENTIFICATION=" + pid + "\r")
	op.Type(`WRITE SYS$OUTPUT "STILL UP"`, "SHOW SYSTEM", "STOP/IDENTIFICATION="+jobControl)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q\n%s", err, op.Transcript(), s.Dispatch("SHOW SYSTEM"))
	}

	got := op.Transcript()
	if !strings.Contains(got, "\nSTILL UP\n") || strings.Contains(got, "BATCH_") {
		t.Errorf("after STOP of the batch job:\n%s", got)
	}

	if !strings.Contains(got, "$ STOP/IDENTIFICATION="+jobControl+"\n%SYSTEM-F-NOPRIV, ") {
		t.Errorf("STOP of JOB_CONTROL wasn't refused:\n%s", got)
	}

	if s.C.RTL.System.ShutdownRequested() {
		t.Error("the STOP shut the system down")
	}
}

func hex8(v uint32) string { return fmt.Sprintf("%08X", v) }

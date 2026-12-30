package corevms

import "testing"

// keysCLI is a command interpreter of which only the control keys
// matter: the embedded CLI is nil, and no other method is called.
type keysCLI struct {
	CLI
	keys uint32
}

func (c keysCLI) ControlKeys(_, _ uint32) uint32 { return c.keys }

// TestStandingCharges: a process's command interpreter holds a little of
// the process's quotas, by the kind of job it is: at a terminal one AST
// for each control key enabled, in a batch job or a detached process one
// AST and one timer queue entry, and 128 bytes while no image of the
// user's runs. A process with no command interpreter holds nothing.
func TestStandingCharges(t *testing.T) {
	env, _ := fixture()
	p, job := env.Process, env.Process.Job

	counts := func() [4]uint32 {
		return [4]uint32{
			p.ASTLimit - env.remainingASTs(),
			job.Pooled.TQELM - env.remainingTimers(),
			job.Pooled.BYTLM - env.remainingBytes(),
			job.Pooled.BYTLM - env.byteLimit(),
		}
	}

	if got := counts(); got != [4]uint32{} {
		t.Fatalf("with no command interpreter the process holds %v of its ASTs, timer entries, and bytes", got)
	}

	for _, tt := range []struct {
		name  string
		class JobClass
		keys  uint32
		image bool
		want  [4]uint32
	}{
		{"a terminal, Ctrl/Y", JobLocal, CLICtrlY, false, [4]uint32{1, 0, 128, 128}},
		{"a terminal, Ctrl/T and Ctrl/Y", JobRemote, CLICtrlT | CLICtrlY, false, [4]uint32{2, 0, 128, 128}},
		{"a terminal, no keys", JobLocal, 0, false, [4]uint32{0, 0, 128, 128}},
		{"a terminal, an image running", JobLocal, CLICtrlY, true, [4]uint32{1, 0, 0, 0}},
		{"a batch job", JobBatch, CLICtrlY, false, [4]uint32{1, 1, 128, 128}},
		{"a detached process", JobDetached, 0, false, [4]uint32{1, 1, 128, 128}},
		{"a detached process, an image running", JobDetached, 0, true, [4]uint32{1, 1, 0, 0}},
	} {
		env.CLI, job.Class, p.imageFile = keysCLI{keys: tt.keys}, tt.class, tt.image

		// The fixture's process is process 1, whose job with no class
		// is the console's, a local one, unless it is a multiuser
		// system's job controller.
		job.controller = tt.class == JobDetached

		want := tt.want
		if tt.image {
			// The image's file is one of the job's open files, with
			// its bytes.
			want[2], want[3] = openFileBytes, openFileBytes
		}

		if got := counts(); got != want {
			t.Errorf("%s: holds %v of its ASTs, timer entries, byte count, and byte limit; want %v", tt.name, got, want)
		}
	}

	// A process made with no terminal holds what a batch job's does,
	// in a terminal's job too, whatever its control keys
	// (testdata/run174's L05).
	env.CLI, job.Class, p.imageFile, job.controller = keysCLI{keys: CLICtrlT | CLICtrlY}, JobLocal, false, false
	env.noTerminal = true

	if got, want := counts(), ([4]uint32{1, 1, 128, 128}); got != want {
		t.Errorf("no terminal: holds %v of its ASTs, timer entries, byte count, and byte limit; want %v", got, want)
	}
}

// TestWaitCommandHoldsATimerEntry: DCL's WAIT in a process holds one of
// its job's timer queue entries for as long as the process waits, as a
// timer request does; a wait for something else holds none.
func TestWaitCommandHoldsATimerEntry(t *testing.T) {
	parent, _ := fixture()
	child := newSubprocess(t, parent)

	limit := parent.Process.Job.Pooled.TQELM
	never := func() bool { return false }

	if got := parent.remainingTimers(); got != limit {
		t.Fatalf("before any wait %d timer queue entries are left of %d", got, limit)
	}

	// A wait that isn't the WAIT command's.
	_ = child.WaitUntil(never, 0)
	child.waiting = child.pendingWait

	if got := parent.remainingTimers(); got != limit {
		t.Errorf("a wait for the host holds a timer queue entry: %d left of %d", got, limit)
	}

	// The WAIT command's.
	_ = child.TimerWait(never, 0)
	child.waiting = child.pendingWait

	if got := parent.remainingTimers(); got != limit-1 {
		t.Errorf("while a subprocess is in WAIT its job has %d timer queue entries left, want %d", got, limit-1)
	}

	child.waiting = nil

	if got := parent.remainingTimers(); got != limit {
		t.Errorf("after the wait %d timer queue entries are left of %d", got, limit)
	}
}

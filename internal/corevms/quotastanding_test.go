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
}

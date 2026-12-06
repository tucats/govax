package corevms

import "testing"

// TestHangUp is a session terminal's hang-up (hangup.go): a Ctrl/Y AST
// enabled on a channel to it is queued with SS$_HANGUP for its
// parameter, a $QIO read in progress completes with SS$_HANGUP, and the
// master of the job that owns the terminal is marked for deletion with
// that final status. A second look does nothing more.
func TestHangUp(t *testing.T) {
	env, line, a, ch := drivenFixture(t)

	// TTA0 is a session's terminal, the console being elsewhere.
	env.System.SetConsoleDevice("OPA0")
	term := env.terminal

	master := newProcess(t, env)
	term.owner = master.Process.Job

	enableAST(t, env, ch, fnCtrlYAST, 0x5000, 9, 0)

	iosb, buf := a.alloc(8), a.alloc(20)
	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)

	line.HangUp()
	env.pollEvents()

	if got := queuedASTs(env); len(got) != 1 || got[0].routine != 0x5000 || got[0].param != ssHangUp {
		t.Errorf("queued %+v, want the Ctrl/Y AST with SS$_HANGUP", got)
	}

	if st, _, _ := readIOSB(a, iosb); st != uint16(ssHangUp) {
		t.Errorf("the $QIO read's status %d, want SS$_HANGUP", st)
	}

	if !master.deletePending && !master.Deleted {
		t.Error("the job's master isn't marked for deletion")
	}

	if master.Process.ExitStatus != ssHangUp {
		t.Errorf("the master's final status %#x, want SS$_HANGUP", master.Process.ExitStatus)
	}

	env.Process.ast.queue = nil
	env.pollEvents()

	if got := queuedASTs(env); len(got) != 0 {
		t.Errorf("a second look queued %+v", got)
	}
}

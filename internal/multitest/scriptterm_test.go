package multitest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// corevms's ScriptTerminal is a termscript Terminal.
var _ termscript.Terminal = (*corevms.ScriptTerminal)(nil)

// TestScriptTerminalWaitInput is WAIT INPUT's test on the console's line
// (docs/planning/PHASE-165 - terminal scripts.md, subtask 6): a command
// procedure writes 1000 lines, and a second command is typed ahead while
// it writes. WAIT INPUT must hold only once both commands have finished,
// their output all sent and the prompt after them written: the output
// doesn't grow after it holds, and ends with the second command's line
// and the prompt.
func TestScriptTerminalWaitInput(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	s.WriteFile("DUA1:[000000]LOOP.COM",
		"$ I = 0",
		"$ LOOP:",
		"$ I = I + 1",
		"$ WRITE SYS$OUTPUT \"LINE ''I'\"",
		"$ IF I .LT. 1000 THEN GOTO LOOP")

	st := corevms.NewScriptTerminal(s.C.RTL.System, s.ConsoleLine())
	defer st.Close()

	st.SetTerminal(s.C.RTL.Terminal())

	type outcome struct {
		result      *termscript.Result
		waiting     bool   // what WaitingForInput said once LOOP.COM had begun
		whileBusy   string // the output just after it said so
		afterWait   string // the output when WAIT INPUT held
		afterSettle string // the output a while later
	}

	done := make(chan outcome, 1)

	go func() {
		var o outcome

		sess := termscript.NewSession(st, termscript.Options{Name: "WAITINPUT"})

		check := func(err error) bool {
			if err != nil {
				st.HangUp()

				o.result = sess.Finish()
				done <- o

				return false
			}

			return true
		}

		if !check(sess.WaitInput(30*time.Second)) || !check(sess.Type("SET DEFAULT DUA1:[000000]")) ||
			!check(sess.WaitInput(30*time.Second)) || !check(sess.Type("@LOOP")) {
			return
		}

		// Type ahead while the procedure writes, once it has begun.
		if !check(sess.WaitFor("LINE 10\r\n", 30*time.Second)) {
			return
		}

		// The output is taken after the question, not before: if it
		// doesn't have the procedure's last line yet, the procedure was
		// still writing when the question was asked.
		o.waiting = st.WaitingForInput()
		o.whileBusy = string(st.Output())

		if !check(sess.Type("WRITE SYS$OUTPUT \"AFTER\"")) || !check(sess.WaitInput(60*time.Second)) {
			return
		}

		o.afterWait = string(st.Output())

		time.Sleep(200 * time.Millisecond)

		o.afterSettle = string(st.Output())

		if !check(sess.Type("LOGOUT")) || !check(sess.WaitEnd(30*time.Second)) {
			return
		}

		o.result = sess.Finish()
		done <- o
	}()

	s.C.RunDriven(s.D, nil, nil)
	st.End()

	var o outcome

	select {
	case o = <-done:
	case <-time.After(2 * time.Minute):
		st.HangUp()
		t.Fatal("the script didn't end")
	}

	if !o.result.OK() {
		t.Fatalf("%v\n%s", o.result.Failures, o.result.Capture)
	}

	// WaitingForInput is false while LOOP.COM writes. The script asks
	// once it has seen the tenth line of the thousand, which is while the
	// procedure writes unless the host kept the script's goroutine
	// waiting until the procedure was done (a busy host, or one
	// processor: the thousand lines take a few hundredths of a second).
	// Then a true answer may be a right one, and shows nothing.
	switch done := strings.Contains(o.whileBusy, "LINE 1000\r\n"); {
	case !o.waiting:
	case done:
		t.Log("the script was held back until LOOP.COM had written its last line: WaitingForInput while it writes wasn't seen")
	default:
		last := o.whileBusy[max(0, len(o.whileBusy)-40):]
		t.Errorf("WaitingForInput held while LOOP.COM was writing: the output had got to %q", last)
	}

	if o.afterWait != o.afterSettle {
		t.Errorf("output grew after WAIT INPUT held:\n%q", o.afterSettle[len(o.afterWait):])
	}

	if !strings.Contains(o.afterWait, "LINE 1000\r\n") || !strings.HasSuffix(o.afterWait, "AFTER\r\n\r\x00$ ") {
		tail := o.afterWait[max(0, len(o.afterWait)-200):]
		t.Errorf("when WAIT INPUT held, the output ended:\n%q", tail)
	}
}

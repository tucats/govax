package console_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/testproc"
)

// TestControlY_levelZero is single-user govax's Ctrl/Y at the console
// while an image runs at command level 0 (Phase 149): DCL reads the
// Ctrl/Y level, with the image paused, as VMS's DCL does, and govax goes
// on. CONTINUE lets the image finish; STOP ends it, quietly, $STATUS
// SS$_CONTROLY; a RUN typed there ends it and then runs; DEBUG opens the
// machine debugger on it where it stopped, whose EXIT ends it; and a
// Ctrl/Y during the debugger's GO reads the Ctrl/Y level too, DEBUG
// returning to DBG> and EXIT ending the image and the session.
func TestControlY_levelZero(t *testing.T) {
	testproc.Parallel(t)

	setup := func(t *testing.T) (*console.Console, *console.Dispatcher, *bytes.Buffer, string, string) {
		var out bytes.Buffer

		c := console.New(&out)
		c.Paths = respath.New(nil, bootdata.FS)
		d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
		consoletest.InstallDebugger(t, c, d)

		c.In = strings.NewReader("")

		if err := c.RunHostProcedure("startup.com", d.Dispatch); err != nil {
			t.Fatalf("STARTUP.COM: %v\n%s", err, out.String())
		}

		forever := buildImage(t, c, "forever", strings.Replace(spinSource, "COUNT", "0", 1))
		finite := buildImage(t, c, "finite", strings.Replace(spinSource, "COUNT", "100", 1))

		return c, d, &out, forever, finite
	}

	// typeDuring dispatches line with typed as the terminal's input, and
	// Ctrl/Y typed once the run has had time to start.
	typeDuring := func(c *console.Console, d *console.Dispatcher, out *bytes.Buffer, typed, line string) string {
		out.Reset()
		c.In = strings.NewReader(typed)

		engine := c.Engine

		go func() {
			time.Sleep(20 * time.Millisecond)
			engine.AttentionKey(cpu.AttentionCtrlY)
		}()

		if err := d.Dispatch(line); err != nil {
			out.WriteString("%" + err.Error() + "\n")
		}

		return out.String()
	}

	const ssControlY = 0x611

	t.Run("STOP", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		c, d, out, forever, _ := setup(t)

		got := typeDuring(c, d, out, "STOP\n", `RUN "`+forever+`"`)
		if strings.Contains(got, "ATTENTION") || c.ImageActive() || c.Status() != ssControlY || !c.Running() {
			t.Errorf("output %q, image active %v, $STATUS %08X, running %v; want no ATTENTION, false, %08X, true",
				got, c.ImageActive(), c.Status(), c.Running(), ssControlY)
		}
	})

	t.Run("CONTINUE", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		c, d, out, forever, _ := setup(t)

		// The image goes on after CONTINUE: a second Ctrl/Y finds it
		// still running, and STOP ends it.
		out.Reset()
		c.In = strings.NewReader("CONTINUE\nSTOP\n")

		engine := c.Engine

		go func() {
			time.Sleep(20 * time.Millisecond)
			engine.AttentionKey(cpu.AttentionCtrlY)
			time.Sleep(50 * time.Millisecond)
			engine.AttentionKey(cpu.AttentionCtrlY)
		}()

		_ = d.Dispatch(`RUN "` + forever + `"`)

		if got := out.String(); strings.Count(got, c.Prompt()) != 2 || c.ImageActive() || c.Status() != ssControlY {
			t.Errorf("output %q, image active %v, $STATUS %08X; want two prompts, false, %08X", got, c.ImageActive(), c.Status(), ssControlY)
		}
	})

	t.Run("RUN", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		c, d, out, forever, finite := setup(t)

		got := typeDuring(c, d, out, `RUN "`+finite+"\"\n", `RUN "`+forever+`"`)
		if !strings.Contains(got, "spun\n") || c.ImageActive() || c.Status() != 1 {
			t.Errorf("output %q, image active %v, $STATUS %08X; want spun, false, 1", got, c.ImageActive(), c.Status())
		}
	})

	t.Run("DEBUG", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		c, d, out, forever, _ := setup(t)

		got := typeDuring(c, d, out, "DEBUG\n", `RUN "`+forever+`"`)
		if !strings.Contains(got, "%DEBUG-I-INITIAL, Language: MACRO, Module: SPIN\n") || !c.InDebugger() || !c.ImageActive() {
			t.Fatalf("output %q, in the debugger %v, image active %v; want INITIAL, true, true", got, c.InDebugger(), c.ImageActive())
		}

		// A Ctrl/Y during GO: DEBUG brings DBG> back, the image as it was.
		typeDuring(c, d, out, "DEBUG\n", "GO")

		if !c.InDebugger() || !c.ImageActive() {
			t.Fatalf("after GO, Ctrl/Y, DEBUG: in the debugger %v, image active %v; want both", c.InDebugger(), c.ImageActive())
		}

		// And EXIT at the Ctrl/Y level ends the image and the session.
		got = typeDuring(c, d, out, "EXIT\n", "GO")

		if c.InDebugger() || c.ImageActive() || c.Status() != ssControlY || !c.Running() {
			t.Errorf("after GO, Ctrl/Y, EXIT: output %q, in the debugger %v, image active %v, $STATUS %08X, running %v; want false, false, %08X, true",
				got, c.InDebugger(), c.ImageActive(), c.Status(), c.Running(), ssControlY)
		}
	})
}

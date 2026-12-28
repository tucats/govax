package console_test

import (
	"bytes"
	"io"
	"strings"
	"sync"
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
// on. CONTINUE lets the image finish; EXIT ends it, quietly, $STATUS
// as it was (VMS 7.1 keeps it after Ctrl/Y and EXIT, testdata/mnt191's
// F01); STOP ends it and leaves $STATUS SS$_NORMAL (VMS 7.1,
// testdata/mode210's Y1); a RUN typed there ends it and then runs; DEBUG opens the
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

	// ended runs the image, types Ctrl/Y and then command, and wants
	// the image ended and $STATUS as status makes it from the failure
	// that the command before the image left.
	ended := func(t *testing.T, command string, status func(before uint32) uint32) {
		t.Helper()

		c, d, out, forever, _ := setup(t)

		_ = d.Dispatch("SHOW SYMBOL NO_SUCH_SYMBOL")
		before := c.Status()

		if before&1 != 0 {
			t.Fatalf("SHOW SYMBOL NO_SUCH_SYMBOL: $STATUS %08X, want a failure", before)
		}

		want := status(before)

		got := typeDuring(c, d, out, command+"\n", `RUN "`+forever+`"`)
		if strings.Contains(got, "ATTENTION") || c.ImageActive() || c.Status() != want || !c.Running() {
			t.Errorf("output %q, image active %v, $STATUS %08X, running %v; want no ATTENTION, false, %08X, true",
				got, c.ImageActive(), c.Status(), c.Running(), want)
		}
	}

	t.Run("EXIT", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		// EXIT leaves the failure as $STATUS, marked as shown
		// (STS$M_INHIB_MSG, dclshell's keptStatus).
		ended(t, "EXIT", func(before uint32) uint32 { return before | 0x10000000 })
	})

	t.Run("STOP", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		// STOP leaves SS$_NORMAL, whatever the command before left.
		ended(t, "STOP", func(uint32) uint32 { return 1 })
	})

	t.Run("CONTINUE", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		c, d, out, forever, _ := setup(t)

		// The image goes on after CONTINUE: a second Ctrl/Y finds it
		// still running, and STOP ends it.
		out.Reset()

		engine := c.Engine
		ctrlY := func() { engine.AttentionKey(cpu.AttentionCtrlY) }
		in := &cueReader{text: "CONTINUE\nSTOP\n"}

		stop := make(chan struct{})
		defer close(stop)

		// The first Ctrl/Y is typed until DCL reads its Ctrl/Y level; the
		// second, from when DCL has taken CONTINUE's line until it reads
		// the level again. A key typed while DCL reads the level is the
		// read's, and dropped, and two keys on a timer could both come
		// before DCL took the first, under a loaded host, and count as
		// one, leaving the image running for ever.
		in.cue("CONTINUE\n", func(reads int) { go in.typeUntilRead(reads, ctrlY, stop) })
		c.In = in

		go func() {
			time.Sleep(20 * time.Millisecond)
			in.typeUntilRead(0, ctrlY, stop)
		}()

		_ = d.Dispatch(`RUN "` + forever + `"`)

		// STOP's $STATUS is SS$_NORMAL.
		if got := out.String(); strings.Count(got, c.Prompt()) != 2 || c.ImageActive() || c.Status() != 1 {
			t.Errorf("output %q, image active %v, $STATUS %08X; want two prompts, false, 00000001", got, c.ImageActive(), c.Status())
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

		// And EXIT at the Ctrl/Y level ends the image and the session,
		// $STATUS as it was.
		before := c.Status()
		got = typeDuring(c, d, out, "EXIT\n", "GO")

		if c.InDebugger() || c.ImageActive() || c.Status() != before || !c.Running() {
			t.Errorf("after GO, Ctrl/Y, EXIT: output %q, in the debugger %v, image active %v, $STATUS %08X, running %v; want false, false, %08X, true",
				got, c.InDebugger(), c.ImageActive(), c.Status(), c.Running(), before)
		}
	})
}

// cueReader is a terminal's input for a test that must type a key at a
// known point: DCL reads it a byte at a time, and when a cued line's last
// byte is read, the cue runs, on DCL's goroutine, before DCL acts on the
// line.
type cueReader struct {
	mu    sync.Mutex
	text  string
	pos   int
	reads int // the reads DCL has made
	cues  map[int]func(reads int)
}

// cue runs fn, given the reads made so far, when line, which must be in
// the text, has been read.
func (r *cueReader) cue(line string, fn func(reads int)) {
	if r.cues == nil {
		r.cues = map[int]func(int){}
	}

	r.cues[strings.Index(r.text, line)+len(line)] = fn
}

// typeUntilRead types a key (typed) every 10 ms while DCL has made no
// read since its reads-th, and returns once it has made one, or stop is
// closed. A key and a read can't interleave: none is typed once the next
// read has begun.
func (r *cueReader) typeUntilRead(reads int, typed func(), stop <-chan struct{}) {
	for {
		r.mu.Lock()
		waiting := r.reads == reads

		if waiting {
			typed()
		}

		r.mu.Unlock()

		if !waiting {
			return
		}

		select {
		case <-stop:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (r *cueReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	r.reads++

	if r.pos >= len(r.text) || len(p) == 0 {
		r.mu.Unlock()

		return 0, io.EOF
	}

	n := copy(p[:1], r.text[r.pos:])
	r.pos += n
	fn, reads := r.cues[r.pos], r.reads
	r.mu.Unlock()

	if fn != nil {
		fn(reads)
	}

	return n, nil
}

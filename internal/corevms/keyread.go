package corevms

import (
	"slices"

	"github.com/tucats/govax/internal/sched"
)

// Key reads (docs/planning/PHASE-169 - EDT screen.md, subtask 2): a
// screen editor in Go, EDT, reads its terminal a key at a time, as VMS's
// EDT reads with no echo, nothing filtered, and escape sequences taken
// whole. A key read is a synchronous read in the terminal's queue, as a
// line read is (readTerminalInput), which waits its turn and is armed
// then; the driver keeps its finished line as a $QIO read's, so that the
// key's escape sequence isn't cut into a line and its newline.

// KeyReads reports whether env's terminal reads a key at a time
// (ReadTerminalKey): whether it is driven, govax its terminal driver.
func (env *Environment) KeyReads() bool {
	return env.terminal != nil && env.terminal.drv != nil
}

// ReadTerminalKey reads one key from env's terminal, a driven one
// (KeyReads), as a screen editor reads its keys (docs/planning/PHASE-169
// - EDT screen.md, Decision 8): with no echo, nothing filtered or edited,
// the first key typed ending the read (ttline's Params.Key). The key is
// its bytes: a character, a control character, or a whole escape
// sequence. Ctrl/C, Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T are the
// driver's, as for any read. ok is false when the terminal has hung up.
// With the scheduler on, err is ErrWait while the key hasn't been typed,
// or another process's read comes first, as readTerminalInput's; the
// caller calls again when TerminalReadReady says.
func (env *Environment) ReadTerminalKey() (key string, ok bool, err error) {
	term := env.terminal
	if term == nil || term.drv == nil {
		return "", false, nil
	}

	spec := readSpec{key: true, noEcho: true, trmNoEcho: true, noFilter: true, escape: true}

	// With the scheduler off, the read waits here for its key.
	if env.engine == nil {
		r := &terminalRead{env: env, spec: spec}
		term.drv.arm(r)
		dr := term.drv.wait(r)
		term.drv.disarm(r)

		return keyRead(dr)
	}

	sys := env.System

	// A line read of env's own left in the queue (a read a Ctrl/Y
	// stopped) isn't this one: it goes, and this read takes its place.
	i := slices.IndexFunc(term.queue, env.isSynchronousRead)
	if i >= 0 && !term.queue[i].spec.key {
		sys.dropTerminalRead(term, i)
		i = -1
	}

	if i < 0 {
		sys.pushRead(term, &terminalRead{env: env, spec: spec})
		i = len(term.queue) - 1
	}

	term.promptHead()

	entry := term.queue[i]
	ready := func() bool {
		return len(term.queue) > 0 && term.queue[0] == entry && term.drv.hasResult(entry)
	}

	if !ready() {
		return "", false, env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTerminalInput, ready)
	}

	dr, _ := term.drv.take(entry)
	env.terminalDone()
	env.countIO(false)

	return keyRead(dr)
}

// keyRead is a key read's finished line as ReadTerminalKey returns it:
// the key's bytes, the line's character or its terminator; ok false
// after a hang-up.
func keyRead(dr drivenResult) (key string, ok bool, err error) {
	if dr.status == ssHangUp {
		return "", false, nil
	}

	return string(dr.res.Line) + string(dr.res.Terminator), true, nil
}

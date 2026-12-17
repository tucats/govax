package corevms

import (
	"slices"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vmsdef"
)

// Record reads (docs/planning/PHASE-190 - terminal GET.md, Decision 1):
// RMS's $GET of a driven terminal reads as VMS's RMS does, one terminal
// read with the RAB's options as its modifiers, and gets back the line
// and the terminator that ended it, as a $QIO read does, so that RMS can
// give the terminator to the program (RAB$L_STV) and keep an escape
// sequence whole. The read is a synchronous read in the terminal's
// queue, as a line read is: it waits its turn and is armed then, and its
// prompt and echo are laid out as a line read's (promptText, the
// carriage return a finished line leaves owed).

// ReadTerminalRecord is rms.Context's ReadTerminal: read, a $GET's
// record, read from env's terminal if it is driven. handled is false
// for one that isn't, whose record RMS reads as bytes. With the
// scheduler on, err is ErrWait while the record hasn't come, or another
// process's read comes first: the service is called again.
func (env *Environment) ReadTerminalRecord(read rms.TerminalRead) (rec rms.TerminalRecord, handled bool, err error) {
	term := env.terminal
	if term == nil || term.drv == nil {
		return rms.TerminalRecord{}, false, nil
	}

	spec := readSpec{
		prompt: read.Prompt, maxLen: read.MaxLen - read.EscapeRoom, record: true,
		noEcho: read.NoEcho, upcase: read.Upcase, noFilter: read.NoFilter, purge: read.Purge,

		// A XABTRM's (RAB$V_ETO, TerminalItems).
		trmNoEcho: read.TrmNoEcho, escape: read.Escape, noEdit: read.NoEdit, noRecall: read.NoRecall,
		initial: read.Initial, echoFrom: read.EchoFrom, preloaded: read.Initial != "", escapeRoom: read.EscapeRoom,
		verify: read.Verify,
	}

	if read.Terminators != nil {
		mask := ttline.Set(*read.Terminators)
		spec.terminators = &mask
	}

	if read.Timed {
		spec.timed, spec.limit = true, uint64(max(read.TimeLimit, 0))*vmsdef.TicksPerSecond
	}

	// With the scheduler off, the read waits here for its line; a time
	// limit needs the scheduler's clock.
	if env.engine == nil {
		r := &terminalRead{env: env, prompt: spec.prompt, spec: spec}
		term.drv.arm(r)
		dr := term.drv.wait(r)
		term.drv.disarm(r)

		return env.extendedRecord(read, terminalRecordOf(dr), dr), true, nil
	}

	sys := env.System

	// A read of env's own of another kind left in the queue (one a
	// Ctrl/Y stopped) isn't this one: it goes, and this read takes its
	// place.
	i := slices.IndexFunc(term.queue, env.isSynchronousRead)
	if i >= 0 && !term.queue[i].spec.record {
		sys.dropTerminalRead(term, i)
		i = -1
	}

	if i < 0 {
		sys.pushRead(term, &terminalRead{env: env, prompt: spec.prompt, spec: spec, limit: spec.limit, timed: spec.timed})
		i = len(term.queue) - 1
	}

	term.promptHead()

	entry := term.queue[i]
	ready := func() bool {
		return len(term.queue) > 0 && term.queue[0] == entry && (term.drv.hasResult(entry) || entry.expired())
	}

	if !ready() {
		return rms.TerminalRecord{}, true, env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTerminalInput, ready)
	}

	dr, ok := term.drv.take(entry)
	if !ok {
		dr = term.drv.expireRecord(entry)
	}

	env.terminalDone()

	return env.extendedRecord(read, terminalRecordOf(dr), dr), true, nil
}

// extendedRecord gives an item-list read's record (RAB$V_ETO) its IOSB's
// status and cursor bytes, which RAB$L_STV has (rms.TerminalRecord.Info).
func (env *Environment) extendedRecord(read rms.TerminalRead, rec rms.TerminalRecord, dr drivenResult) rms.TerminalRecord {
	if read.Extended {
		v := read.Verify
		rec.Info = extendedBytes(dr.res, v != nil && (v.Arrows || v.Toggle))
	}

	return rec
}

// terminalRecordOf is a record read's finished line as RMS takes it: its
// characters, its terminator, and how it ended. Ctrl/Z with nothing
// before it, and a hang-up, are end of file.
func terminalRecordOf(dr drivenResult) rms.TerminalRecord {
	res := dr.res
	rec := rms.TerminalRecord{Data: res.Line, Terminator: res.Terminator}

	switch {
	case dr.status == ssHangUp:
		rec.Status = rms.TerminalEndOfFile
	case dr.status == ssTimeout:
		rec.Status = rms.TerminalTimedOut
	case dr.status == ssOpIncompl:
		rec.Status = rms.TerminalIncomplete
	case len(res.Line) == 0 && len(res.Terminator) == 1 && res.Terminator[0] == ctrlZ:
		rec.Status = rms.TerminalEndOfFile
	case res.Reason == ttline.Full:
		rec.Status = rms.TerminalFull
	case res.Reason == ttline.BadEscape:
		rec.Status = rms.TerminalBadEscape
	case res.Reason == ttline.PartEscape:
		rec.Status = rms.TerminalPartEscape
	}

	return rec
}

// TerminalWidth is rms.Context's: the width of env's terminal, the size
// of its device buffer; 0 without one.
func (env *Environment) TerminalWidth() int {
	if env.terminal == nil {
		return 0
	}

	columns, _ := env.terminal.ScreenSize()

	return columns
}

package corevms

import "time"

// The frozen machine (docs/planning/PHASE-149 - debugger in any process.md,
// Decision 8).
//
// A multiuser system's SYSDEBUG holds the machine at its prompt, as
// XDELTA holds a VMS system: no process runs, no timer is acted on, and
// the terminals' keys wait in their type-ahead. Its DBG> lines are read
// at the console session's terminal all the same, through the terminal's
// driver (ReadLineFrozen), which edits and echoes them on the line's own
// goroutine, as it does whatever the machine is doing. When SYSDEBUG ends,
// the time the machine stood still counts toward no session's idle limit
// (RestartIdleClocks).

// ReadLineFrozen reads a line of at most maxLen bytes at env's terminal,
// after prompt, with the machine stopped: no process is scheduled while
// it waits. The read is armed at the terminal's driver itself, not
// queued behind the terminal's other reads; it waits for the line in the
// host, letting the system loop's idle hook look meanwhile (a test
// harness types there). A Ctrl/C or Ctrl/Y typed meanwhile is dropped,
// since no image runs for it to interrupt. recall is the lines the
// terminal's recall keys go through, oldest first, as a CLI's command
// read's (TerminalReadOptions); nil recalls only the terminal's last
// line. ok is false at the input's end: Ctrl/Z, a hang-up, or a stop the
// idle hook asked for. The machine's.
func (env *Environment) ReadLineFrozen(prompt string, maxLen int, recall []string) (line string, ok bool) {
	t, sys := env.terminal, env.System

	// A terminal govax doesn't drive (a host-edited one) is read as the
	// scheduler-less console reads it, blocking.
	if t == nil || t.drv == nil {
		env.writeConsole(prompt)

		return readTerminalLine(env, maxLen)
	}

	d := t.drv
	spec := readSpec{prompt: prompt, maxLen: maxLen, recall: recall, ownRecall: recall != nil}
	d.arm(&terminalRead{env: env, prompt: prompt, maxLen: maxLen, spec: spec})

	src := drivenInput{d}

	sys.frozenRead = true
	defer func() { sys.frozenRead = false }()

	for !src.Ready() {
		if hook := sys.IdleHook; hook != nil && hook() {
			return "", false
		}

		if src.Ready() {
			break
		}

		sys.IdleWait()
	}

	line, ok = readTerminalLine(env, maxLen)

	t.noted.Swap(0)
	t.pending.Swap(0)

	return line, ok
}

// FrozenRead reports whether ReadLineFrozen is waiting for a line: the
// machine stands still, and a test harness that types when the machine
// is idle (internal/multitest) may type it.
func (sys *System) FrozenRead() bool { return sys.frozenRead }

// RestartIdleClocks starts each terminal's idle time again, as if a key
// had just been typed: the machine stood still (SYSDEBUG), and a person's
// absence meanwhile isn't counted. The machine's.
func (sys *System) RestartIdleClocks() {
	sys.idleLogout.lastLook = time.Time{}

	for _, t := range sys.terminals {
		t.idleSince = time.Time{}
	}
}

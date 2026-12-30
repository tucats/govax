package corevms

import "github.com/tucats/govax/internal/sched"

// CTRL/C and CTRL/Y ASTs (docs/planning/PHASE-26 - more system services.md
// subtask 27).
//
// # What they're for
//
// When a VMS user types CTRL/Y at the terminal, the command interpreter
// interrupts whatever program is running ("*INTERRUPT*"); CTRL/C does the
// same unless something asks for it. A program that wants to handle these
// keys itself — to stop a long listing cleanly, say — asks the terminal
// driver for an AST when one is typed:
//
//	$QIOW chan=..., func=IO$_SETMODE!IO$M_CTRLCAST,
//	      p1=astadr, p2=astprm, p3=acmode
//
// (IO$M_CTRLYAST for CTRL/Y). The AST is *one-shot*: once delivered, the
// program must ask again to catch the next key. p1 of 0 cancels the
// request. VMS's rules for a typed key are:
//
//   - CTRL/C: every CTRL/C AST enabled on the terminal is delivered. If
//     there are none, CTRL/C acts as CTRL/Y.
//   - CTRL/Y: every CTRL/Y AST is delivered. If there are none, the
//     command interpreter interrupts the program.
//
// A channel's requests are cancelled by $DASSGN on it (and so by image
// rundown, which deassigns user-mode channels). $CANCEL cancels only
// some: on VMS 7.1, with a CTRL/C AST and a CTRL/Y AST enabled on a
// channel, $CANCEL gave back one of the two ASTs they held and $DASSGN
// the other (testdata/quo212, the case TT). govax takes the CTRL/C AST
// as the one that $CANCEL cancels; which of the two it is on VMS is
// unconfirmed.
//
// # How govax does it
//
// The terminal driver's IO$_SETMODE (ttdriver.go) records requests with
// armAttentionAST. The host's CTRL/C reaches the engine as an attention
// key (internal/cpu/attention.go); before stopping the machine, the
// engine asks Attention — through the console — whether the program
// takes it. Attention queues the ASTs as the rules above say and reports
// whether it did. The AST is delivered at the next instruction boundary
// like any other.
//
// Every terminal is the console, so the requests are the Environment's,
// not a device's.

// attentionAST is one CTRL/C or CTRL/Y AST request.
type attentionAST struct {
	key     byte   // AttentionCtrlC or AttentionCtrlY
	channel uint16 // the channel it was requested on

	// terminal is the Terminal the channel reaches (channelTerminal):
	// the key must be typed there. Nil for a device with no line.
	terminal *Terminal
	routine uint32
	param   uint32
	mode    uint32
}

// The attention keys, as the engine reports them (the control
// characters). They equal cpu.AttentionCtrlC and cpu.AttentionCtrlY; this
// package doesn't import internal/cpu, and a console test checks they
// agree.
const (
	AttentionCtrlC = 0x03
	AttentionCtrlY = 0x19
)

// armAttentionAST records an AST request for key on channel: routine
// with param, delivered in mode. It replaces the channel's earlier
// request for the same key. routine 0 just cancels that request.
func (env *Environment) armAttentionAST(key byte, c *channel, routine, param, mode uint32) {
	env.disarmAttentionASTs(func(a attentionAST) bool { return a.key == key && a.channel == c.Number })

	if routine != 0 {
		env.attentionASTs = append(env.attentionASTs, attentionAST{
			key: key, channel: c.Number, terminal: env.channelTerminal(c), routine: routine, param: param, mode: mode,
		})
	}
}

// disarmAttentionASTs removes every request match accepts.
func (env *Environment) disarmAttentionASTs(match func(attentionAST) bool) {
	kept := env.attentionASTs[:0]

	for _, a := range env.attentionASTs {
		if !match(a) {
			kept = append(kept, a)
		}
	}

	env.attentionASTs = kept
}

// disarmChannel removes channel's requests: $DASSGN's.
func (env *Environment) disarmChannel(channel uint16) {
	env.disarmAttentionASTs(func(a attentionAST) bool { return a.channel == channel })
}

// Attention is the question when the user types key (CTRL/C or CTRL/Y)
// at the terminal t (nil: at any terminal): does the program take it? If
// it has ASTs enabled for the key on a channel to t, or, for CTRL/C with
// none, for CTRL/Y, they are queued and disabled (they're one-shot), and
// Attention returns true. Otherwise it returns false: the machine stops,
// or the terminal's command interpreter acts.
func (env *Environment) Attention(t *Terminal, key byte) bool {
	if key == AttentionCtrlC && env.deliverAttentionASTs(t, AttentionCtrlC) {
		return true
	}

	return env.deliverAttentionASTs(t, AttentionCtrlY)
}

// AttentionAt is Attention for the whole system
// (docs/planning/PHASE-46 - interprocess comm.md, subtask 7; PHASE-141, subtask
// 6): a key typed at the terminal t goes to the process that enabled an AST for
// it on a channel to t, first the running one (current, or nil), then the
// others in PID order; one waiting (for a terminal line, say) is told at once,
// so it runs its AST. It returns false if no process takes it.
func (sys *System) AttentionAt(t *Terminal, current *Environment, key byte) bool {
	envs := []*Environment{current}

	for _, e := range sys.procs.slots {
		if e != nil && e != current {
			envs = append(envs, e)
		}
	}

	for _, e := range envs {
		if e == nil || e.Deleted || !e.Attention(t, key) {
			continue
		}

		if e.waiting != nil {
			e.reportEvent(sched.ClassTerminalInput)
		}

		return true
	}

	return false
}

// typedAt reports whether a, an AST request, is for keys typed at t: its
// channel reaches t, or t is nil (any terminal). A channel of a process
// on a terminal in no table reaches that terminal, which stands for the
// console's (channelTerminal), so its request is the console's too.
func (sys *System) typedAt(a attentionAST, t *Terminal) bool {
	switch {
	case t == nil || a.terminal == t:
		return true
	case a.terminal == nil || a.terminal.device != "":
		return false
	}

	return t.device == sys.ConsoleDevice()
}

// deliverAttentionASTs queues and removes every request for key typed at
// t, reporting whether there were any.
func (env *Environment) deliverAttentionASTs(t *Terminal, key byte) bool {
	match := func(a attentionAST) bool { return a.key == key && env.System.typedAt(a, t) }
	found := false

	for _, a := range env.attentionASTs {
		if match(a) {
			env.queueAST(a.routine, a.param, a.mode)

			found = true
		}
	}

	if found {
		env.disarmAttentionASTs(match)
	}

	return found
}

// AttentionASTs reports how many CTRL/C and CTRL/Y AST requests are
// enabled.
func (env *Environment) AttentionASTs() int { return len(env.attentionASTs) }

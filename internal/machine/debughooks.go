package machine

import "github.com/tucats/govax/internal/corevms"

// A debugger session reaches into the machine in two ways that the
// machine can't import back (internal/debugger imports this package):
// the expression evaluator asks it for the names it knows (%CURLOC, a
// FORTRAN variable, a register of the scope it chose), and the condition
// handling tells it of each condition signaled and each one no handler
// continued. Those calls are the session's DebugHooks.
//
// Each session has its own, kept by the process it debugs
// (docs/planning/PHASE-149 - debugger in any process.md, Decision 1): the
// machine debugger's are process 1's, and a process debugger's are its
// process's. A condition goes to the hooks of the process it happened in;
// a name is looked up with the hooks of the session running a command
// (FocusDebugger), which for the machine debugger may be looking at
// another process's context (SET PROCESS) while its names stay its own.

// DebugHooks are what the machine calls of one debugger session. A nil
// hook is one the session doesn't have.
type DebugHooks struct {
	// OnUnhandled is told of every condition no handler continued, before
	// VMS's catch-all acts on it. Returning true pauses the program
	// there.
	OnUnhandled func(UnhandledException) bool

	// OnSignal is told of every condition as it starts being dispatched
	// to the program's handlers, handled or not (SET BREAK/EXCEPTION).
	OnSignal func(UnhandledException)

	// Builtins resolves the debugger's built-in symbols in expressions
	// (%CURLOC, %CURVAL, "^", "\\", ...; Evaluator.Builtins).
	Builtins func(name string) (uint32, bool, error)

	// Register and Scoped are the evaluator's Register and Scoped hooks:
	// the registers and names of the call level SET SCOPE chose.
	Register func(name string) (uint32, bool, error)
	Scoped   func(name string) (string, bool)

	// Names is the Evaluator's Names: the debugger's names for what a
	// program's symbols don't say (a FORTRAN variable's address).
	Names func(name string) (uint32, bool)

	// Image is the image SET IMAGE made current, "" for the main image
	// (libsymbols.go).
	Image func() string
}

// SetDebugHooks makes h the hooks of the session that debugs env's
// process; env nil is the machine debugger's, process 1's. A nil h
// removes them.
func (m *Machine) SetDebugHooks(env *corevms.Environment, h *DebugHooks) {
	if env == m.processOne {
		env = nil
	}

	if h == nil {
		delete(m.debugHooks, env)

		return
	}

	if m.debugHooks == nil {
		m.debugHooks = map[*corevms.Environment]*DebugHooks{}
	}

	m.debugHooks[env] = h

	if env != nil {
		m.routeConditions(env, env)
	}
}

// hooksOf returns the hooks of the session debugging env's process
// (process 1's for nil or process 1), or an empty set when it has none.
func (m *Machine) hooksOf(env *corevms.Environment) *DebugHooks {
	if env == m.processOne {
		env = nil
	}

	if h := m.debugHooks[env]; h != nil {
		return h
	}

	return &DebugHooks{}
}

// FocusDebugger makes env's session the one whose names expressions use,
// while it runs a command; the call it returns puts the one before back.
// env nil is the machine debugger.
func (m *Machine) FocusDebugger(env *corevms.Environment) (restore func()) {
	saved := m.debugFocus
	m.debugFocus = env

	return func() { m.debugFocus = saved }
}

// DebugContext is what a debugger session's command has set of the
// machine (FocusDebugger) on the goroutine that runs it. A process's
// session runs its commands on its command interpreter's goroutine, a
// turn at a time, other processes (and their sessions) running between
// the turns; so each interpreter keeps its own context, swapped in for
// each of its turns and out after it (SwapDebugContext), as a
// goroutine's own variable would be. The zero value is no session's
// command: the machine debugger's names, and the console's access.
type DebugContext struct {
	focus *corevms.Environment
}

// SwapDebugContext makes c the machine's debug context and returns the
// one it replaces.
func (m *Machine) SwapDebugContext(c DebugContext) DebugContext {
	prev := DebugContext{focus: m.debugFocus}
	m.debugFocus = c.focus

	return prev
}

// processDebugging reports whether the command running now is a process
// debugger's, whose reads and writes of memory are its program's
// (debugAccessMode).
func (m *Machine) processDebugging() bool {
	return m.debugFocus != nil && m.debugFocus != m.processOne
}

// focusedHooks are the hooks of the session running a command now.
func (m *Machine) focusedHooks() *DebugHooks { return m.hooksOf(m.debugFocus) }

// routeConditions sends env's conditions to the hooks kept for key's
// session (nil: process 1's, whichever Environment process 1 is when the
// condition comes). The hooks are read each time, so a session made
// later still hears of them.
func (m *Machine) routeConditions(env, key *corevms.Environment) {
	env.OnSignal = func(u corevms.UnhandledCondition) {
		if h := m.hooksOf(key); h.OnSignal != nil {
			h.OnSignal(UnhandledException{Condition: u.Condition, PC: u.PC, Preceding: u.Preceding, Message: u.Message, Stop: u.Stop})
		}
	}

	env.OnUnhandled = func(u corevms.UnhandledCondition) bool {
		h := m.hooksOf(key)

		return h.OnUnhandled != nil && h.OnUnhandled(UnhandledException{
			Condition: u.Condition, PC: u.PC, Preceding: u.Preceding, Message: u.Message, Stop: u.Stop,
		})
	}
}

// debugImages is the image state of the process whose session is running
// a command (FocusDebugger): process 1's for the machine debugger, and
// when no session is. What the debugger shows of a program (its symbols,
// its lines, its images) comes from here.
func (m *Machine) debugImages() *ImageProcess { return m.ImageState(m.debugFocus) }

package edt

// This file is EDT's macros (docs/planning/PHASE-171 - EDT startup macros
// journal help.md, Decision 5, from testdata/edt171's C13 and M01 to M11).
//
// A macro is a buffer of line-mode commands that DEFINE MACRO has made a
// command of the buffer's name. The name typed in full, in any case, runs
// it, before line mode's own commands: a macro named TYPE is run by TYPE,
// while T and TY are still TYPE. A word after the name is "Unexpected
// characters after end of command"; a ";" runs the next command.
//
// The macro's lines are read from its buffer's first, one at a time, through
// the buffer's own current line, which each read moves on (M06: MNH, run in
// its own buffer, inserted above the line it was to read next, and then
// read that line). Each is a line-mode command done in the current buffer
// at its current line, as a startup file's are (startup.go): an error is
// shown with its command, and the macro goes on; a bare INSERT takes the
// rest of its lines as text; SET VERIFY writes each line as it is read. A
// macro may run another. CLEAR of its buffer deletes the macro, and ends
// it if it runs.
//
// VMS's EDT faults on a macro that calls itself (M11's
// %SYSTEM-F-OPCDEC); govax's stops when macros run 64 deep, says so, and
// stops every macro running and the rest of the line that ran them.

// maxMacroDepth is how many macros may run one inside another (govax's
// limit, Decision 5).
const maxMacroDepth = 64

// msgMacroDepth is govax's message for a macro run past maxMacroDepth.
const msgMacroDepth = "%EDT-E-MACRODEPTH, Macros nested too deeply"

// defineMacro is DEFINE MACRO name (M02, M04): the name a buffer name,
// the buffer made if there is none, and the name a command. MAIN and
// PASTE may be macros; defining one again changes nothing.
func (s *session) defineMacro(sc *scanner) *cmdError {
	sc.blanks()

	name, err := bufferName(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.buffers.Keep(s.buffers.Lookup(name))

	if s.macros == nil {
		s.macros = map[string]bool{}
	}

	s.macros[name] = true

	return nil
}

// forgetMacro is CLEAR's for a macro: the name is no longer a command.
func (s *session) forgetMacro(name string) { delete(s.macros, name) }

// macroAt reads a macro's name at the scanner, in full: the buffer name
// there, if DEFINE MACRO made it a macro. Otherwise it reads nothing.
func (s *session) macroAt(sc *scanner) (string, bool) {
	if len(s.macros) == 0 {
		return "", false
	}

	start := sc.pos

	name, err := bufferName(sc)
	if err != nil || !s.macros[name] {
		sc.pos = start

		return "", false
	}

	// Shown in capitals above a caret, as a command's word is.
	sc.text = sc.text[:start] + name + sc.text[sc.pos:]

	return name, true
}

// runMacro runs the macro name, reporting whether one of its commands
// ended the session.
func (s *session) runMacro(name string) bool {
	if s.macroDepth >= maxMacroDepth {
		s.write(msgMacroDepth + "\n")
		s.macroAbort = true

		return false
	}

	b := s.buffers.Get(name)
	if b == nil {
		return false
	}

	b.SetCurrent(0)

	src := &lineSource{name: name, macro: b, under: s.src}
	s.src = src
	s.macroDepth++

	defer func() {
		s.src = src.under
		s.macroDepth--

		// The outermost macro ends the stop, and the line that ran it
		// stops too.
		if s.macroDepth == 0 && s.macroAbort {
			s.macroAbort, s.macroStopped = false, true
		}
	}()

	for !s.macroAbort {
		in := s.read("")
		if in.Kind != InputLine {
			return false
		}

		if s.commandLine(in.Text) {
			return true
		}
	}

	return false
}

// nextMacroLine is a macro's next line: its buffer's current line, the
// current line moved on past it. Its end is the buffer's; a macro whose
// buffer CLEAR deleted, or one stopped too deep, has ended.
func (s *session) nextMacroLine(src *lineSource) (string, bool) {
	b := src.macro
	if s.macroAbort || !s.macros[src.name] || s.buffers.Get(src.name) != b {
		return "", false
	}

	i := b.Current()

	l, ok := b.Line(i)
	if !ok {
		return "", false
	}

	b.SetCurrent(i + 1)

	return l.Text, true
}

// macroStop reports whether the macros a command ran were stopped too
// deep, so that the rest of the line isn't done.
func (s *session) macroStop() bool {
	if s.macroAbort {
		return true
	}

	stopped := s.macroStopped
	s.macroStopped = false

	return stopped
}

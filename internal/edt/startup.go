package edt

import "github.com/tucats/govax/internal/edt/buffer"

// This file is EDT's startup files (docs/planning/PHASE-171 - EDT startup
// macros journal help.md, Decisions 1 to 4, from testdata/edt171's C01 to
// C17): the file of line-mode commands EDT reads when a session starts,
// before it shows the input's first line.
//
// Only one is read, the first found of:
//
//   - the file /COMMAND names, what it leaves out from SYS$DISK:[].EDT; one
//     that isn't there ends EDT ("Command file does not exist", then
//     EDITORABO);
//   - the name EDTSYS, what it leaves out from SYS$LIBRARY:.EDT: the file
//     SYS$LIBRARY:EDTSYS.EDT, or the one the logical name EDTSYS names;
//   - the name EDTINI, what it leaves out from SYS$DISK:[].EDT: EDTINI.EDT
//     in the default directory, or the one the logical name EDTINI names.
//
// /NOCOMMAND reads none. A missing EDTSYS file goes on to EDTINI; a
// missing EDTINI file is the end of the search. RMS's name rules translate
// the logical names, as VMS's EDT opens the names EDTSYS and EDTINI.
//
// The file's lines are line-mode commands, read as at the "*" prompt with
// no prompt and no echo (lineSource): an error is shown with the command,
// and the file goes on; a blank line is Return; a bare INSERT takes the
// rest of the file as its text; SET VERIFY writes each line as it is read.
// SET COMMAND in the file is a transfer: the named file is read in its
// place.

// The startup files' names, and the defaults for what they leave out.
const (
	systemStartup  = "EDTSYS"
	userStartup    = "EDTINI"
	systemDefault  = "SYS$LIBRARY:.EDT"
	commandDefault = "SYS$DISK:[].EDT"
)

// The messages about startup files (C03, C11).
const (
	msgNoCommandFile = "Command file does not exist"
	msgEditorAborted = "%EDT-F-EDITORABO, Editor aborted"
	msgChangeNotHere = "Change mode can be entered only from a terminal"

	// msgCommandFailed is a /COMMAND file that is there but can't be read
	// (unconfirmed: the probe tried only a missing one; INCLUDE's word).
	msgCommandFailed = "Command file could not be opened"

	// msgTransferLimit is govax's: a startup file whose SET COMMAND
	// transfers go on past maxTransfers (Decision 3).
	msgTransferLimit = "%EDT-E-CMDLOOP, too many SET COMMAND transfers, the startup file ended"
)

// StatusEditorAborted is $STATUS after a /COMMAND file that couldn't be
// read ended EDT: EDT's EDITORABO, fatal (edt171b's C17: %X008580A4).
const StatusEditorAborted uint32 = 0x008580A4

// maxTransfers is how many SET COMMAND transfers one session's startup
// files may make. VMS's EDT has no limit: a file that names itself is read
// again until Ctrl/Y (C14, some 58,000 times in 90 seconds). govax's EDT
// runs in DCL's own process, where a loop that never reads would never see
// the Ctrl/Y, so it stops (govax's rule, unconfirmed by nature).
const maxTransfers = 64

// lineSource is where EDT reads line-mode commands in place of the
// terminal: a startup file, or a macro's buffer (macro.go). Sources stack:
// a macro run from a startup file reads its buffer, and then the file goes
// on.
type lineSource struct {
	// name is a startup file as it was named (/COMMAND's file, EDTSYS,
	// EDTINI, SET COMMAND's file), which SHOW COMMAND shows while it is
	// read, or a macro's name.
	name string

	// lines and next are a startup file's lines and the next to read.
	lines []string
	next  int

	// macro is a macro's buffer, read through its current line, nil for
	// a startup file.
	macro *buffer.Buffer

	// ended says its end has been read once: a second read of it writes
	// nothing under SET VERIFY.
	ended bool

	// under is the source this one was read from, nil for the terminal.
	under *lineSource
}

// startup runs the session's startup file, if there is one. It reports
// false, with the status to leave, when EDT ends there because the file
// /COMMAND named couldn't be read.
func (s *session) startup() (uint32, bool) {
	if s.files == nil || s.opts.Command.Negated {
		return 0, true
	}

	if spec := s.opts.Command.Spec; spec != "" {
		lines, err := s.files.Command(spec, commandDefault)
		if err != nil {
			s.commandFileError(spec, err)

			return StatusEditorAborted, false
		}

		s.runStartup(spec, lines)

		return 0, true
	}

	for _, f := range []struct{ name, def string }{
		{systemStartup, systemDefault},
		{userStartup, commandDefault},
	} {
		if lines, err := s.files.Command(f.name, f.def); err == nil {
			s.runStartup(f.name, lines)

			break
		}
	}

	return 0, true
}

// commandFileError says why the file /COMMAND named couldn't be read, its
// name as the command gave it (C03):
//
//	Command file does not exist
//	File name:NOSUCH
//	%RMS-E-FNF, file not found
//	%EDT-F-EDITORABO, Editor aborted
func (s *session) commandFileError(spec string, err error) {
	msg, text := msgCommandFailed, err.Error()

	if e, ok := err.(*IncludeError); ok {
		text = e.Text

		if e.Missing {
			msg = msgNoCommandFile
		}
	}

	s.write(msg + "\n" + msgFileName + spec + "\n" + text + "\n" + msgEditorAborted + "\n")
}

// runStartup reads a startup file's lines as line-mode commands, until its
// end or a command that ends the session (QUIT, EXIT), which it notes in
// s.ended.
func (s *session) runStartup(name string, lines []string) {
	src := &lineSource{name: name, lines: lines, under: s.src}
	s.src = src

	defer func() { s.src = src.under }()

	for {
		in := s.read("")
		if in.Kind != InputLine {
			return
		}

		if s.commandLine(in.Text) {
			s.ended = true

			return
		}
	}
}

// readSource is a read while a startup file or a macro is read: its next
// line, or InputEnd at its end. Under SET VERIFY each line is written as it
// is read, a blank one as an empty line, and so is the end (C07, C16, and
// M06's and M09's macros). On the screen a line is written on the command
// row instead, where the next drawing clears it, and the end isn't (M10).
func (s *session) readSource() Input {
	src := s.src

	text, ok := s.nextSourceLine(src)
	if !ok {
		if !src.ended && s.set.Verify && !s.onScreen() {
			s.write("\n")
		}

		src.ended = true

		return Input{Kind: InputEnd}
	}

	switch {
	case !s.set.Verify:
	case s.onScreen():
		s.scr.verifyLine(text)
	default:
		s.write(text + "\n")
	}

	s.noteRead(text)

	return Input{Kind: InputLine, Text: text}
}

// nextSourceLine is the next line of src, false at its end.
func (s *session) nextSourceLine(src *lineSource) (string, bool) {
	if src.ended {
		return "", false
	}

	if src.macro != nil {
		return s.nextMacroLine(src)
	}

	if src.next >= len(src.lines) {
		return "", false
	}

	src.next++

	return src.lines[src.next-1], true
}

// commandTransfer is SET COMMAND file in a startup file (C08): the named file,
// what it leaves out from SYS$DISK:[].EDT, read in place of the one being
// read. One that can't be read is passed over, and the current file goes
// on.
func (s *session) commandTransfer(spec string) {
	lines, err := s.files.Command(spec, commandDefault)
	if err != nil {
		return
	}

	src := s.startupSource()

	s.transfers++
	if s.transfers > maxTransfers {
		s.write(msgTransferLimit + "\n")

		src.lines, src.ended = nil, true

		return
	}

	src.name, src.lines, src.next, src.ended = spec, lines, 0, false
}

// commandShown is SHOW COMMAND's text: in a startup file, its name as it
// was opened (C02 to C08: EDTINI, EDTSYS, B, [.SUB]C); otherwise the file
// a SET COMMAND at the prompt named, or nothing.
func (s *session) commandShown() string {
	if src := s.startupSource(); src != nil {
		return src.name
	}

	return s.set.Command
}

// startupSource is the startup file being read, under any macros it
// runs, or nil.
func (s *session) startupSource() *lineSource {
	for src := s.src; src != nil; src = src.under {
		if src.macro == nil {
			return src
		}
	}

	return nil
}

// inStartup reports whether EDT is reading a startup file.
func (s *session) inStartup() bool { return s.startupSource() != nil }

// fromSource reports whether the command being done was read from a
// startup file, a macro, or a journal replayed, rather than typed.
func (s *session) fromSource() bool { return s.src != nil || s.replay != nil }

// showCurrent shows line i of b as the current line a command leaves
// (INSERT, REPLACE, DELETE): at the prompt only. A startup file's and a
// macro's commands leave it unshown (C10's INSERT and REPLACE, C13's MEMO,
// M01's SINCY, M04's BAD).
func (s *session) showCurrent(b *buffer.Buffer, i int) {
	if s.fromSource() {
		return
	}

	s.showLine(b, i, 0)
}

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

// lineSource is a file of line-mode commands that EDT reads in place of
// the terminal: a startup file.
type lineSource struct {
	// name is the file as it was named (/COMMAND's file, EDTSYS, EDTINI,
	// SET COMMAND's file), which SHOW COMMAND shows while it is read.
	name string

	lines []string
	next  int

	// ended says its end has been read once: a second read of it writes
	// nothing under SET VERIFY.
	ended bool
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
	s.src = &lineSource{name: name, lines: lines}

	defer func() { s.src = nil }()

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

// readSource is a read while a startup file is read: its next line, or
// InputEnd at its end. Under SET VERIFY each line is written as it is read,
// a blank one as an empty line, and so is the file's end (C07, C16).
func (s *session) readSource() Input {
	src := s.src

	if src.next >= len(src.lines) {
		if !src.ended && s.set.Verify {
			s.write("\n")
		}

		src.ended = true

		return Input{Kind: InputEnd}
	}

	text := src.lines[src.next]
	src.next++

	if s.set.Verify {
		s.write(text + "\n")
	}

	s.noteRead(text)

	return Input{Kind: InputLine, Text: text}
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

	s.transfers++
	if s.transfers > maxTransfers {
		s.write(msgTransferLimit + "\n")

		*s.src = lineSource{name: s.src.name, ended: true}

		return
	}

	*s.src = lineSource{name: spec, lines: lines}
}

// commandShown is SHOW COMMAND's text: in a startup file, its name as it
// was opened (C02 to C08: EDTINI, EDTSYS, B, [.SUB]C); otherwise the file
// a SET COMMAND at the prompt named, or nothing.
func (s *session) commandShown() string {
	if s.src != nil {
		return s.src.name
	}

	return s.set.Command
}

// inStartup reports whether EDT is reading a startup file.
func (s *session) inStartup() bool { return s.src != nil }

// showCurrent shows line i of b as the current line a command leaves
// (INSERT, REPLACE, DELETE): at the prompt only. A startup file's commands
// leave it unshown (C10's INSERT and REPLACE, C13's MEMO).
func (s *session) showCurrent(b *buffer.Buffer, i int) {
	if s.inStartup() {
		return
	}

	s.showLine(b, i, 0)
}

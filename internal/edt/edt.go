package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// InputKind says how a Terminal's read ended (the package's doc).
type InputKind int

const (
	// InputLine is a line read: Input.Text.
	InputLine InputKind = iota

	// InputEnd is the input's end: Ctrl/Z at a terminal, or the end of a
	// command procedure's lines.
	InputEnd

	// InputCancelled is a read a Ctrl/C cancelled: EDT takes it as an
	// empty line, and then says "CTRL/C ignored".
	InputCancelled

	// InputResumed is a read a Ctrl/Y interrupted, after which DCL's
	// CONTINUE let EDT go on: EDT takes it as an empty line.
	InputResumed

	// InputStopped is a read that ended EDT: a Ctrl/Y followed by
	// anything but CONTINUE (EXIT, STOP, a command that runs an image),
	// or the terminal hung up.
	InputStopped
)

// Input is what a Terminal's read gave: a line's text, or how the read
// ended without one.
type Input struct {
	Kind InputKind
	Text string
}

// Terminal is where EDT reads its commands and writes what it shows: the
// terminal it runs at, or, in a command procedure, the procedure's lines
// as its input and SYS$OUTPUT as its output.
type Terminal interface {
	// ReadLine reads a line. At a terminal it writes prompt first; where
	// the input isn't a terminal no prompt is written.
	ReadLine(prompt string) Input

	// Write writes text, each "\n" ending a line.
	Write(text string)

	// Interactive reports whether the input is a terminal, where EDT
	// prompts, rather than a command procedure's lines.
	Interactive() bool

	// Verify reports whether DCL's verification is on, so that EDT
	// writes each line it reads from a procedure before acting on it.
	Verify() bool

	// Size is the terminal's width in columns and its page length in
	// lines.
	Size() (width, height int)
}

// FileOption is one of the command's qualifiers that names a file or is
// negated: /COMMAND, /JOURNAL, /OUTPUT.
type FileOption struct {
	// Given says the qualifier was given; Negated, that it was given
	// with NO (/NOOUTPUT). Spec is the file it named, "" for none.
	Given   bool
	Negated bool
	Spec    string
}

// Options is how EDT was started: EDIT/EDT's parameter and qualifiers
// (the DCL Dictionary's EDIT/EDT).
type Options struct {
	// Input is the file to edit, as the command gave it.
	Input string

	Command FileOption // /[NO]COMMAND[=file]: the startup file
	Journal FileOption // /[NO]JOURNAL[=file]
	Output  FileOption // /[NO]OUTPUT[=file]: the file EXIT writes

	// NoCreate is /NOCREATE: a missing input file ends EDT rather than
	// starting an empty buffer.
	NoCreate bool

	// ReadOnly is /READ_ONLY: /NOJOURNAL and /NOOUTPUT together.
	ReadOnly bool

	// Files reads and writes the session's files. With none, MAIN starts
	// empty and nothing is shown of it (the frame's own tests).
	Files FileSystem
}

// Status values Run returns, as EDT leaves $STATUS (the phase doc's
// Decision 17).
const (
	// StatusSuccess is $STATUS after EXIT or QUIT.
	StatusSuccess uint32 = 1
)

// Run is an EDT session: it reads commands from t until one ends it, and
// returns the status EDT leaves in $STATUS.
func Run(t Terminal, opts Options) uint32 {
	s := &session{term: t, opts: opts, files: opts.Files, buffers: buffer.NewSet(), summary: true}

	if status, ok := s.start(); !ok {
		return status
	}

	return s.lineMode()
}

// session is one run of EDT.
type session struct {
	term  Terminal
	opts  Options
	files FileSystem

	// input is the file read into MAIN, nil with no FileSystem.
	input *InputFile

	buffers *buffer.Set

	// summary is SET [NO]SUMMARY: whether EXIT and WRITE show the file
	// they wrote and its count of lines.
	summary bool
}

// writeLine shows a line as line mode does: its number in twelve columns
// and its text, or "[EOB]" at the buffer's end.
func (s *session) writeLine(l buffer.Line, eob bool) {
	if eob {
		s.term.Write("[EOB]\n")

		return
	}

	s.term.Write(l.Num.Column() + l.Text + "\n")
}

// linePrompt is line mode's prompt.
const linePrompt = "*"

// exitCount is how many Ctrl/Z in a row at the prompt end EDT, as
// QUIT/SAVE does (the manual's 1.5; testdata/edt166's B05).
const exitCount = 3

// lineMode is line mode's loop: a command read at the "*" prompt and
// done, until one ends the session.
func (s *session) lineMode() uint32 {
	ends := 0

	for {
		in := s.term.ReadLine(linePrompt)

		switch in.Kind {
		case InputStopped:
			return StatusSuccess

		case InputEnd:
			// In a procedure the input's end is the session's.
			if !s.term.Interactive() {
				return StatusSuccess
			}

			ends++
			if ends == exitCount {
				return StatusSuccess
			}

			continue

		case InputCancelled, InputResumed:
			// An empty line, as Return alone.
			ends = 0

			s.command("")

			if in.Kind == InputCancelled {
				s.term.Write("CTRL/C ignored\n")
			}

			continue
		}

		ends = 0

		if !s.term.Interactive() && s.term.Verify() {
			s.term.Write(in.Text + "\n")
		}

		if done := s.command(in.Text); done {
			return StatusSuccess
		}
	}
}

// command does one line-mode command, reporting whether it ended the
// session. Subtask 4 knows QUIT, EXIT, and SET [NO]SUMMARY; subtask 5
// gives line mode its parser.
func (s *session) command(text string) (done bool) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return false
	}

	verb := strings.ToUpper(words[0])

	switch {
	case verb == "QUIT":
		return true

	case verb == "EX" || verb == "EXI" || verb == "EXIT":
		spec, seq, ok := exitArguments(words[1:])
		if ok {
			return s.exit(spec, seq)
		}

	case verb == "SET" && len(words) == 2:
		switch strings.ToUpper(words[1]) {
		case "SUMMARY":
			s.summary = true

			return false
		case "NOSUMMARY":
			s.summary = false

			return false
		}
	}

	s.term.Write("Unrecognized command\n")

	return false
}

// exitArguments reads EXIT's file and /SEQUENCE[:initial[:increment]] and
// /SAVE, a stand-in for subtask 5's parser.
func exitArguments(words []string) (spec string, seq Sequence, ok bool) {
	for _, w := range words {
		upper := strings.ToUpper(w)

		switch {
		case strings.HasPrefix(upper, "/SA"):
		case strings.HasPrefix(upper, "/SE"):
			seq.Given = true

			parts := strings.Split(upper, ":")
			for i, p := range parts[1:] {
				n, err := strconv.Atoi(p)
				if err != nil || i > 1 {
					return "", Sequence{}, false
				}

				if i == 0 {
					seq.Initial, seq.HasInitial = n, true
				} else {
					seq.Increment, seq.HasIncrement = n, true
				}
			}
		case spec == "" && !strings.HasPrefix(w, "/"):
			spec = w
		default:
			return "", Sequence{}, false
		}
	}

	return spec, seq, true
}

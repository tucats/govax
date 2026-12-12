package edt

import (
	"time"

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

	// Size is the terminal's width in columns and its page length in
	// lines.
	Size() (width, height int)
}

// RawWriter is a Terminal that can write unformatted, as a VMS write
// with IO$M_NOFORMAT: the screen's writes, whose escape sequences move
// the cursor where the terminal driver's column doesn't follow, so that
// its wrapping at the width would break the screen's rows. A Terminal
// that isn't one has its Write used.
type RawWriter interface {
	WriteRaw(text string)
}

// KeyReader is a Terminal that can read a key at a time, as the screen
// reads (docs/planning/PHASE-169 - EDT screen.md, Decision 8): a
// terminal govax drives. Without one, a key read is a line's first
// character, the rest of the line left typed ahead (readKey).
type KeyReader interface {
	// ReadKey reads one key, unechoed: an InputLine whose Text is the
	// key's bytes (a character, a control character, or a whole escape
	// sequence), or how the read ended without one, as ReadLine's.
	ReadKey() Input

	// KeyReads reports whether the terminal reads keys now.
	KeyReads() bool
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

	// Recover is /RECOVER: the journal a lost session left replayed
	// before the session goes on (recover.go).
	Recover bool

	// Version is govax's version, which SHOW VERSION shows.
	Version string

	// Now is the session's clock, which DATE reads; time.Now if nil.
	Now func() time.Time

	// Terminal is the kind of terminal EDT starts at, as SHOW TERMINAL
	// names it: "VT100" (or "" for it), "VT52", or "Hardcopy" for any
	// other (testdata/edt168's E03: an LA36 starts as "Hardcopy,
	// noscroll", and CHANGE is hardcopy change mode).
	Terminal string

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
	width, height := t.Size()
	if width <= 0 {
		width = 80
	}

	s := &session{term: t, opts: opts, files: opts.Files, buffers: buffer.NewSet(),
		set: defaultSettings(width, height), startScreen: width}

	switch opts.Terminal {
	case hardcopyKind:
		s.set.Terminal.Kind, s.set.Terminal.Scroll = hardcopyKind, false
	case "VT52":
		s.set.Terminal.Kind = "VT52"
	}

	s.startKind = s.set.Terminal.Kind

	if t.Interactive() {
		s.lead = leadCR
	}

	s.findHelp()

	if status, ok := s.openInput(); !ok {
		return status
	}

	// The journal is made before the startup file runs, and kept or
	// deleted as the session ends (journal.go); /RECOVER opens the one a
	// lost session left, to replay after the startup file (recover.go).
	open := s.openJournal
	if opts.Recover {
		open = s.openRecovery
	}

	if status, ok := open(); !ok {
		return status
	}

	defer s.closeJournal()

	if status, ok := s.startup(); !ok {
		return status
	}

	// A startup file's QUIT or EXIT ends EDT once the start is shown
	// (testdata/edt171's C12).
	if s.ended {
		s.showStart()
		s.leave("")

		return StatusSuccess
	}

	// SET MODE CHANGE in the startup file starts the session in change
	// mode (C11); in a procedure, in line mode (unconfirmed). A replay's
	// keys go to it.
	if s.set.Mode == "Change" && t.Interactive() {
		s.showInputState()

		if s.commandLine("CHANGE") || s.replayJournal() {
			return StatusSuccess
		}

		return s.lineMode()
	}

	if s.replayJournal() {
		return StatusSuccess
	}

	// A replay that ended on the screen gave back to line mode at its
	// prompt.
	if s.replayScreened {
		return s.lineMode()
	}

	s.showStart()

	return s.lineMode()
}

// session is one run of EDT.
type session struct {
	term  Terminal
	opts  Options
	files FileSystem

	// helpStandard says SET HELP's library is EDT's own,
	// SYS$HELP:EDTHELP.HLB (help.go's HelpReader).
	helpStandard bool

	// input is the file read into MAIN, nil with no FileSystem.
	input *InputFile

	buffers *buffer.Set

	// previous names the buffer that was current before the last change
	// of buffer, "" before the first: LAST's (ranges.go).
	previous string

	// The search state (ranges.go's lookAfter): found is where the
	// command's last string search found its string, match the place a
	// FIND kept for the next command, after the place this command's
	// searches begin after.
	found, match, after place

	// searchString is the last string a command searched for, and
	// replacement the last SUBSTITUTE's s2: what SUBSTITUTE and NEXT take
	// when theirs are left out (search.go).
	searchString, replacement string

	// set is the settings SET sets (settings.go); startScreen is SET
	// SCREEN's width when the session began, which leaving puts back.
	set         Settings
	startScreen int

	// startKind is the kind of terminal EDT started at (Options.Terminal),
	// whatever SET TERMINAL says since.
	startKind string

	// keys are DEFINE KEY's definitions, by the key's name (keys.go).
	keys map[string]string

	// readBuf is the terminal's read buffer: each line read is written
	// over its start, and what an earlier, longer line left after it
	// stays, which "^" at a nokeypad line's end takes (nokeypad.go).
	readBuf []byte

	// nk is the nokeypad engine's state (nkrun.go), and kp keypad mode's
	// between keys (keypadmode.go).
	nk nkState
	kp kpState

	// scr is the screen while a screen mode runs (screen.go), nil
	// otherwise.
	scr *screen

	// lead is what goes before EDT's next output, or its next prompt, at
	// a terminal (output.go): a CR after a line read, CR LF after a read
	// a Ctrl/C cancelled, nothing once written.
	lead string

	// cancelled says a Ctrl/C cancelled a read since the last prompt
	// for a command, so that "CTRL/C ignored" is said when the command
	// is done (Decision 18).
	cancelled bool

	// src is the startup file or macro being read in place of the
	// terminal, nil otherwise (startup.go); transfers counts the startup
	// files' SET COMMAND transfers.
	src       *lineSource
	transfers int

	// macros are DEFINE MACRO's names (macro.go); macroDepth is how many
	// macros run now, one inside another, and macroAbort says one went
	// too deep, which ends them all.
	macros     map[string]bool
	macroDepth int
	macroAbort bool

	// macroStopped says the macros a command ran were stopped too deep,
	// so the rest of its line isn't done.
	macroStopped bool

	// ended says a startup file's QUIT or EXIT ended the session: its
	// leaving sequence waits until the start is shown (output.go's leave).
	ended bool

	// journal is the session's journal, nil with none (journal.go);
	// dropJournal says EXIT or QUIT without /SAVE ended the session, so
	// that it is deleted.
	journal     Journal
	dropJournal bool

	// replay is the journal /RECOVER replays, nil once it is all read
	// (recover.go); replayScreened says it ended on the screen.
	replay         *replay
	replayScreened bool
}

// linePrompt is line mode's default prompt, after its CR (output.go).
const linePrompt = "*"

// exitCount is how many Ctrl/Z in a row at the prompt end EDT, as
// QUIT/SAVE does (the manual's 1.5; testdata/edt166's B05).
const exitCount = 3

// lineMode is line mode's loop: a command read at the "*" prompt and
// done, until one ends the session.
func (s *session) lineMode() uint32 {
	ends := 0

	for {
		in := s.read(s.prompt("LINE"))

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
				// QUIT/SAVE (A.6: CR LF, then the leaving sequence).
				s.leave("\n")

				return StatusSuccess
			}

			continue

		case InputCancelled, InputResumed:
			// An empty line, as Return alone.
			in.Text = ""
		}

		ends = 0

		done := s.commandLine(in.Text)

		if s.cancelled {
			s.cancelled = false
			s.write("CTRL/C ignored\n")
		}

		if done {
			return StatusSuccess
		}
	}
}

// read reads a line after prompt, noting how the read ended for what EDT
// writes next (output.go). A procedure's line read under DCL's
// verification is shown by DCL, as it shows every data line an image
// reads.
func (s *session) read(prompt string) Input {
	if s.src != nil {
		return s.readSource()
	}

	if s.replay != nil {
		if in, ok := s.readReplay(); ok {
			return in
		}
	}

	lead := s.lead
	if lead == "" {
		lead = leadCR
	}

	s.lead = ""

	in := s.term.ReadLine(lead + prompt)

	if in.Kind == InputLine {
		s.noteRead(in.Text)
	}

	s.journalLine(in)

	if !s.term.Interactive() {
		return in
	}

	s.lead = leadCR

	if in.Kind == InputCancelled {
		s.lead = leadCancelled
		s.cancelled = true
	}

	return in
}

// noteRead writes a line read over the start of the read buffer.
func (s *session) noteRead(text string) {
	if len(text) > len(s.readBuf) {
		s.readBuf = append(s.readBuf, make([]byte, len(text)-len(s.readBuf))...)
	}

	copy(s.readBuf, text)
}

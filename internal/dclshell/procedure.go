package dclshell

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Command procedures and command levels (docs/planning/PHASE-50 - DCL command
// procedures.md), as the OpenVMS User's Manual describes them.
//
// A command level is an input stream for the command interpreter. The
// terminal is command level 0. "@file" runs the command procedure in file
// one level deeper: it pushes a level onto the console's input stack,
// with the file as its source and a local symbol table of its own, runs
// the file's commands, and pops the level when the file ends, at an
// EXIT, or when a command fails with an error. The level's local symbols
// go with it, so "=" and ":=" (local) and "==" and ":==" (global) differ
// in how long a symbol lasts, not only in which table holds it.
//
//	@filespec[/OUTPUT=filespec] [p1 [p2 ... p8]]
//
// The procedure's parameters are the local symbols P1 to P8 at its level,
// "" for those not given. /OUTPUT sends what the procedure writes to a
// file instead of the terminal.
//
// The stack is explicit (Console.levels), not just Go's call stack. The
// procedure runs synchronously: whoever dispatched "@file" (the prompt,
// another procedure, TIME, a symbol's value, the debugger's @, cmd/govax
// running STARTUP.COM) gets control back when the procedure ends. The
// commands that act on the current level find it there: EXIT, ON, GOTO,
// GOSUB, block IF, CALL, and later F$ENVIRONMENT. A level's source keeps
// its file's records and a cursor, so GOTO moves the cursor (Seek) and
// the level's loop reads on from there.

// MaxCommandLevels is how many command levels may be active above level
// 0, the terminal: DCL's limit is 32 levels, the terminal's among them
// (CLI$_STKOVF's "limit to 32 levels"; VMS 7.3 refused the @ that would
// have made a 32nd, in testdata/dcl50's probe).
const MaxCommandLevels = 31

// maxProcedureParameters is how many parameters a command procedure takes:
// P1 to P8 (User's Manual, 14.2).
const maxProcedureParameters = 8

// commandLevel is one command level above the terminal: a command
// procedure being run.
type commandLevel struct {
	// source is where the level's commands come from.
	source *procedureSource

	// exiting is set by EXIT: the level ends after the command that's
	// running now, with exit as its status.
	exiting bool
	exit    procedureExit

	// on is the level's error handling: ON's and SET [NO]ON's
	// (dclstatus.go).
	on onAction

	// flow is the level's labels, IF blocks, and GOSUB returns
	// (dcllabel.go, dclif.go, dclcall.go).
	flow flowState

	// dispatch runs a command at this level: its lines, its ON action,
	// and what is typed at the Ctrl/Y level (dclcontroly.go).
	dispatch func(string) error

	// output is the level's /OUTPUT file, nil without one. restoreOut is
	// the Console.Out it replaced, put back when the level ends.
	output     *procedureOutput
	restoreOut io.Writer

	// sysCommand is the terminal: level 0's Console.Out (a session's
	// SYS$ERROR, cliErrorOutput). redirected says
	// this level's output, or an outer level's, goes to an /OUTPUT file,
	// so an error message goes to sysCommand too, as DCL sends one both
	// to the file and to the terminal (User's Manual, 13.6.4).
	sysCommand io.Writer
	redirected bool
}

// currentLevel returns the innermost command level, or nil at the
// terminal (level 0).
func (s *Shell) currentLevel() *commandLevel {
	if len(s.levels) == 0 {
		return nil
	}

	return s.levels[len(s.levels)-1]
}

// CommandLevel is the current command level: 0 at the terminal, 1 in a
// command procedure run from it, and so on.
func (c *Interpreter) CommandLevel() int { return len(c.levels) }

// procedureSource is a command procedure's text: its records (lines),
// read whole when the procedure starts, and a cursor at the next one to
// read. A CALL subroutine's level (dclcall.go) reads part of its
// file's records: from the line after its SUBROUTINE to its
// ENDSUBROUTINE, which is end, its end of file.
type procedureSource struct {
	// name is the file that was read, for messages.
	name string

	// device is the volume's device the file is on ("DUA1"), "" for a
	// host file: what the process-permanent file string of SYS$INPUT
	// names while the procedure runs (dclppf.go).
	device string

	// file is the procedure's file, held open while it runs, as VMS's
	// DCL holds it: what an indirect open of SYS$INPUT describes
	// (dclppf.go); nil for a host file. ownsFile says this source opened
	// it (a CALL subroutine's shares its procedure's).
	file     *rms.DCLFile
	ownsFile bool

	// records are the file's lines, as they are in the file.
	records []string

	// called says this is a CALL level's source: its records are its
	// caller's, and a CALL inside it may reach the caller's labels
	// (dclcall.go's callTarget).
	called bool

	// next is the index of the next record Read looks at, and end the
	// index of the record Read stops at: len(records) for a whole file.
	next int
	end  int

	// lineStart is the index of the first record of the line Read
	// returned last: where a label on it is (dcllabel.go).
	lineStart int

	// plain says the file is a debugger command procedure, whose lines
	// are all commands, rather than a DCL one, whose commands start with
	// "$".
	plain bool

	// passed are the comment and blank lines' records the last Read
	// passed over, before its line, for verification (dclverify.go).
	passed []string

	// deck is the DECK in effect, if any: until its end of file
	// indicator every record is data (dclinput.go). deckData says the
	// line Read returned last was one of a deck's records.
	deck     *procedureDeck
	deckData bool
}

// newProcedureSource returns the source for a procedure whose text is
// text: one record per line, whether lines end in LF, CR LF, or CR.
func newProcedureSource(name, text string) *procedureSource {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")

	var records []string
	if text != "" {
		records = strings.Split(text, "\n")
	}

	return &procedureSource{name: name, records: records, end: len(records)}
}

// Read returns the next line of the procedure, and false at its end.
//
// In a DCL procedure (User's Manual, 13.1 to 13.3), a record whose first
// character is "$" is a command line: Read returns the command, without
// the "$", joined with the records after it while it ends in a hyphen
// (continuation lines have no "$"). A "$" line that is empty or starts
// with "!" is a comment, and is skipped. Any other record is a data line,
// for whatever reads the procedure's input (data is true): Read returns
// it as it is.
//
// After a DECK, every record is a data line, up to the deck's end of
// file indicator, which is passed over (dclinput.go).
//
// In a debugger command procedure (plain), every record is a command,
// with the same continuations, and blank lines and "!" comments are
// skipped; data is always false.
func (p *procedureSource) Read() (line string, data bool, ok bool) {
	p.deckData = false

	if p.deck != nil && p.next < p.end {
		record := p.records[p.next]
		p.passed = nil

		if !p.deck.ends(record) {
			p.lineStart = p.next
			p.next++
			p.deckData = true

			return record, true, true
		}

		p.deck = nil
		p.next++
	}

	line, data, start, next, ok := p.lineAt(p.next)
	if ok {
		p.lineStart = start
	}

	p.passed = p.records[p.next:start]
	if !ok {
		p.passed = p.records[p.next:p.end]
	}

	p.next = next

	return line, data, ok
}

// lineAt reads the line that starts at record pos or after it, as Read
// does, without moving the cursor: the line, whether it's a data line,
// the index of its first record, and the index of the record after it.
// ok is false at the end of the source; next is then the end.
func (p *procedureSource) lineAt(pos int) (line string, data bool, start, next int, ok bool) {
	next = pos

	for next < p.end {
		start = next
		record := p.records[next]
		next++

		if p.plain {
			line = strings.TrimSpace(record)
		} else if rest, isCommand := strings.CutPrefix(record, "$"); isCommand {
			line = strings.TrimSpace(rest)
		} else {
			return record, true, start, next, true
		}

		if line == "" || line[0] == '!' {
			continue
		}

		for {
			head, more := continuation(line)
			if !more || next >= p.end {
				break
			}

			line = head + " " + strings.TrimSpace(p.records[next])
			next++
		}

		return line, false, start, next, true
	}

	return "", false, p.end, p.end, false
}

// Position returns the cursor: where the next Read starts.
func (p *procedureSource) Position() int { return p.next }

// Seek moves the cursor to pos, a value Position returned (or 0, the
// first record). Seeking to the end, or past it, makes the next Read
// the end of the source.
func (p *procedureSource) Seek(pos int) { p.next = min(max(pos, 0), p.end) }

// Rewind moves the cursor back to the first record.
func (p *procedureSource) Rewind() { p.Seek(0) }

// continuation reports whether line goes on in the next record: whether
// its last character, outside quotes and before any comment, is a
// hyphen. It returns the line without the hyphen and the comment.
func continuation(line string) (string, bool) {
	end := len(line)
	quoted := false

	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '"':
			quoted = !quoted
		case line[i] == '!' && !quoted:
			end = i
		}

		if end < len(line) {
			break
		}
	}

	text := strings.TrimRight(line[:end], " \t")
	if quoted || !strings.HasSuffix(text, "-") {
		return line, false
	}

	return strings.TrimRight(text[:len(text)-1], " \t"), true
}

// JoinContinued is what DCL makes of a line read from the terminal, as a
// procedure's records are joined (User's Manual, 13.1 to 13.3), with held the
// text of the lines before it: complete says the command is whole, and otherwise
// its text so far is to be held, for the next line, read with the prompt "_" and
// the command prompt.
func JoinContinued(held, line string) (text string, complete bool) {
	if held != "" {
		line = held + " " + line
	}

	text, more := continuation(line)

	return text, !more
}

// TypedCommand returns a whole command read from the terminal without
// its surrounding blanks and without one "$" at its front, as a
// procedure's record loses the "$" that marks it a command. A command
// copied with its prompt ("$ DIR LOGIN.COM") so runs as typed at the
// "$ " prompt. Only the one "$" goes, whatever follows it, as on VMS 7.3
// ("$SHOW TIME" runs; "$ $ SHOW TIME" and "$$ SHOW TIME" are IVVERB
// \$\): what's left is the command's. Blanks before it don't matter
// ("        $ SHOW TIME" runs), and an assignment loses it too: "$X == 1"
// defines X (VMS 7.3, the author's runs, 2026-12-10).
func TypedCommand(line string) string {
	line = strings.TrimSpace(line)

	return strings.TrimSpace(strings.TrimPrefix(line, "$"))
}

// procedureCommand is what an @ command says: the procedure's file, its
// /OUTPUT file, and its parameters. host says the file is on the host
// whatever the default device (RunHostProcedure), and plain that it's a
// debugger command procedure (RunDebuggerProcedure).
type procedureCommand struct {
	file      string
	host      bool
	plain     bool
	output    string
	hasOutput bool
	params    []string

	// before, when set, runs once the new level is there and before its
	// first line: a login's SYLOGIN, run above the account's own login
	// procedure (dclloginproc.go).
	before func()
}

// parseProcedureCommand reads an @ command's text after the "@". The file
// specification comes first, ended by a blank or a "/". Qualifiers follow
// it, directly or after blanks, up to the first parameter: the User's
// Manual (13.6.4) says that DCL takes a qualifier after a blank for a
// parameter, but VMS 7.1 sent the output of "@D211P2 /OUTPUT=D211P2A X"
// to D211P2A.LIS, with X as P1 (testdata/dcl211's P02), and refused
// "@D211BP /NOSUCH" and "@D211BP /OUTPUT=D211BPC /NOSUCH" with
// CLI$_IVQUAL, as it did "@D211BP/NOSUCH", the second before it made
// any file (testdata/dcl211b's P11). /OUTPUT is the only qualifier.
// After the first parameter, a word that starts with "/" is a parameter
// ("@D211BP X /OUTPUT=D211BPA" has it as P2). A "/" alone after a blank
// is taken for a parameter (unconfirmed). The rest are the parameters,
// read by DCL's rules (dclWord).
func parseProcedureCommand(text string) (procedureCommand, error) {
	var cmd procedureCommand

	file, i, _ := dclWord(text, 0, true)
	if file == "" {
		return cmd, vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, "file")
	}

	cmd.file = file

	// A directory left open is CLI$_DIRECT, which VMS 7.1 gave for @ with no
	// segment line (testdata/err113's round 2, DCL2). A quoted name is the
	// host's, taken as it is.
	if raw := strings.TrimLeft(text, " \t"); !strings.HasPrefix(raw, "\"") && !dcl.DirectoryClosed(file) {
		return cmd, vmserrors.New(vmserrors.CLI_DIRECT)
	}

	for {
		// attached says the "/" follows the file, or the qualifier
		// before it, with no blank between them.
		attached := i < len(text) && text[i] == '/'
		if !attached {
			k := len(text) - len(strings.TrimLeft(text[i:], " \t"))
			if k >= len(text) || text[k] != '/' {
				break
			}

			i = k
		}

		j := i + 1
		for j < len(text) && text[j] != '=' && text[j] != '/' && text[j] != ' ' && text[j] != '\t' {
			j++
		}

		name := strings.ToUpper(text[i+1 : j])
		if name == "" && !attached {
			break // a parameter
		}

		// VMS's message has no line that names the qualifier.
		if name == "" || !strings.HasPrefix("OUTPUT", name) {
			return cmd, vmserrors.New(vmserrors.CLI_IVQUAL)
		}

		cmd.hasOutput = true
		i = j

		// DCL allows blanks around the "=".
		if k := len(text) - len(strings.TrimLeft(text[i:], " \t")); k < len(text) && text[k] == '=' {
			i = k
		}

		if i < len(text) && text[i] == '=' {
			cmd.output, i, _ = dclWord(text, i+1, true)
		}

		if cmd.output == "" {
			return cmd, vmserrors.New(vmserrors.CLI_NEEDQUALIFIERVALUE, "OUTPUT")
		}
	}

	for {
		word, next, present := dclWord(text, i, false)
		if !present {
			break
		}

		cmd.params = append(cmd.params, word)
		i = next
	}

	if len(cmd.params) > maxProcedureParameters {
		return cmd, vmserrors.New(vmserrors.CLI_DEFOVF)
	}

	if !rms.IsODSFileName(cmd.file) {
		cmd.host = true
	}

	return cmd, nil
}

// dclWord reads the word of text that starts at i, after any blanks, by
// DCL's rules for a parameter: it ends at a blank or tab outside quotes
// (or at a "/", with stopAtSlash), and a "!" outside quotes ends the
// text. Outside quotes, letters are uppercased; quoted text keeps its
// case and blanks, the quotes are removed, and "" inside quotes is one
// quote. So "" alone is an empty word, which is still present. It
// returns the word, where the text after it starts, and whether there
// was a word at all.
func dclWord(text string, i int, stopAtSlash bool) (string, int, bool) {
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}

	if i >= len(text) || text[i] == '!' {
		return "", len(text), false
	}

	var b strings.Builder

	quoted := false

	for ; i < len(text); i++ {
		ch := text[i]

		if quoted {
			switch {
			case ch == '"' && i+1 < len(text) && text[i+1] == '"':
				b.WriteByte('"')

				i++
			case ch == '"':
				quoted = false
			default:
				b.WriteByte(ch)
			}

			continue
		}

		switch {
		case ch == '"':
			quoted = true
		case ch == ' ' || ch == '\t' || ch == '!' || (stopAtSlash && ch == '/'):
			return b.String(), i, true
		case ch >= 'a' && ch <= 'z':
			b.WriteByte(ch - ('a' - 'A'))
		default:
			b.WriteByte(ch)
		}
	}

	return b.String(), i, true
}

// atCommand is the @ command: text is what follows the "@".
func (c *Interpreter) atCommand(text string) error {
	cmd, err := parseProcedureCommand(text)
	if err != nil {
		return err
	}

	return c.procedureCommand(cmd, c.route)
}

// RunProcedure runs the DCL command procedure in file, with no
// parameters, at a new command level, sending each of its lines to
// dispatch: what "@file" does, for callers outside the console's own
// dispatcher.
func (c *Interpreter) RunProcedure(file string, dispatch func(string) error) error {
	return c.procedureCommand(procedureCommand{file: file}, dispatch)
}

// RunHostProcedure is RunProcedure for a host file, whatever the default
// device: govax's own startup procedure, STARTUP.COM, found through the
// search path (c.Paths) even when SET DEFAULT is on a volume.
func (c *Interpreter) RunHostProcedure(file string, dispatch func(string) error) error {
	return c.procedureCommand(procedureCommand{file: file, host: true}, dispatch)
}

// RunDebuggerProcedure is the debugger's @: a debugger command
// procedure, whose lines are all commands, with no "$" (the VMS
// debugger's format). It runs at a new command level, like any other.
func (c *Interpreter) RunDebuggerProcedure(file string, dispatch func(string) error) error {
	return c.procedureCommand(procedureCommand{file: file, plain: true}, dispatch)
}

// procedureExit is how a command procedure ended: its status, which
// becomes $STATUS at the level above, and whether that level shows the
// status's message (show), as it does for EXIT with a status. cause is
// the error behind the status, when it is a command's ($STATUS's
// statusErr), so @ fails with that error and its message.
type procedureExit struct {
	status uint32
	show   bool
	cause  error
}

// procedureCommand runs the procedure cmd names (runProcedure) as a
// command, @ (finishProcedure).
func (c *Interpreter) procedureCommand(cmd procedureCommand, dispatch func(string) error) error {
	return c.finishProcedure(c.runProcedure(cmd, dispatch))
}

// finishProcedure ends @ or CALL, the command that ran a procedure or a
// subroutine at a new level, which ended with exit (or couldn't run,
// err): the command's status is the procedure's (setCommandStatus), and
// a failure is returned as an error, whose message is shown only when
// the procedure ended with EXIT and a status that asks for it.
func (c *Interpreter) finishProcedure(exit procedureExit, err error) error {
	if err != nil {
		return err
	}

	// A command typed at the Ctrl/Y level that ended every procedure
	// runs now, at level 0, and its status is the command's
	// (dclcontroly.go).
	if after := c.afterStop; after != nil && len(c.levels) == 0 {
		c.afterStop = nil
		c.keepStatus()

		return after()
	}

	c.SetCommandStatus(exit.status, exit.cause)

	if exit.status&1 != 0 {
		return nil
	}

	failure := exit.cause
	if failure == nil {
		failure = c.statusFailure(exit.status)
	}

	if !exit.show {
		return vmserrors.InhibitMessage(failure)
	}

	return failure
}

// runProcedure runs the procedure cmd names at a new command level
// (runLevel).
func (c *Interpreter) runProcedure(cmd procedureCommand, dispatch func(string) error) (procedureExit, error) {
	if len(c.levels) >= MaxCommandLevels {
		return procedureExit{}, vmserrors.New(vmserrors.CLI_STKOVF)
	}

	source, err := c.openProcedure(cmd.file, cmd.host)
	if err != nil {
		return procedureExit{}, err
	}

	source.plain = cmd.plain

	// DCL's entry for the procedures that it runs is one of the job's
	// open files, one however deep they call each other
	// (noteProcedureFile). The first of them makes it one, so the job
	// needs one left of its open file limit: without it VMS's DCL can't
	// open the procedure (unconfirmed: the message is the one for any
	// procedure that DCL can't open, over RMS$_ACC and the quota's
	// status).
	if !source.plain && c.procedureDepth() == 0 {
		if st := c.fileQuota(); st != 0 {
			if source.ownsFile && source.file != nil {
				_ = source.file.Close()
			}

			return procedureExit{}, procedureNotFound(&rms.DCLFileError{Name: source.name, Status: rmsACC, STV: st})
		}
	}

	return c.runLevel(source, cmd, dispatch)
}

// fileQuota asks whether the process's job may have one more file open:
// 0, or the status that says which quota is used up
// (corevms.Environment.ChargeFile). A console with no process has no
// limit.
func (c *Interpreter) fileQuota() uint32 {
	if env := c.currentEnvironment(); env != nil {
		return env.ChargeFile()
	}

	return 0
}

// runLevel runs the lines of source, a procedure or a CALL subroutine,
// at a new command level, with cmd's parameters as P1 to P8 and its
// /OUTPUT, until its last command, an EXIT, or a
// command whose status the level's error handling ends it on (onAction):
// by default an error or a severe error, DCL's ON ERROR THEN EXIT (User's
// Manual, 13.8). Each command's message is shown as it fails. The
// procedure ends with a status (procedureExit), as VMS 7.3 ended them in
// testdata/dcl50:
//
//   - at the end of the file, $STATUS as it is, its message not shown
//     again;
//   - at EXIT, the status EXIT gives, or $STATUS marked as shown
//     (STS$M_INHIB_MSG) when it gives none;
//   - by the error action, $STATUS marked as shown (13.8).
//
// An error is returned only when the procedure couldn't start, or its
// /OUTPUT file couldn't be written.
func (c *Interpreter) runLevel(source *procedureSource, cmd procedureCommand, dispatch func(string) error) (exit procedureExit, err error) {
	level := &commandLevel{source: source, sysCommand: c.Out, dispatch: dispatch}

	// A session's Out is its SYS$OUTPUT, which an /OUTPUT file will name:
	// its terminal, for the second copy of a message, is SYS$ERROR.
	if c.subCLI != nil {
		level.sysCommand = cliErrorOutput{c.subCLI}
	}
	level.flow.source = source

	if outer := c.currentLevel(); outer != nil {
		level.sysCommand, level.redirected = outer.sysCommand, outer.redirected
	}

	// The procedure's process-permanent files: its input first, as
	// VMS 7.1 numbered them, then its /OUTPUT file (dclppf.go).
	if !source.plain {
		if err := c.openProcedureInput(); err != nil {
			c.Printf("%%GOVAX-W-PPF, procedure not opened as SYS$INPUT\n%s\n", rms.CauseLines(err, false))
		}
	}

	if cmd.hasOutput {
		out, err := c.openProcedureOutput(cmd.output)
		if err != nil {
			_ = c.closeProcedureInput()

			return exit, err
		}

		level.output, level.restoreOut, level.redirected = out, c.Out, true
		c.Out = out
	}

	c.levels = append(c.levels, level)
	c.dclSymbols.push()
	c.noteProcedureFile()

	// SYS$INPUT and SYS$OUTPUT name them (dclppf.go).
	c.defineProcedureNames()

	// The level starts, and ends, as after one of DCL's own commands
	// (@ or CALL): a data line after it is a command (dclinput.go).
	c.imageRan = false

	defer func() {
		c.imageRan = false

		if closeErr := c.endLevel(level); err == nil {
			err = closeErr
		}

		// STOP has ended every level, or a Ctrl/Y's unwinding has
		// (dclcontroly.go).
		if len(c.levels) == 0 {
			c.stopping, c.stopExit, c.controlYUnwind = false, procedureExit{}, nil
		}
	}()

	locals := c.dclSymbols.local()

	for i := range maxProcedureParameters {
		name := fmt.Sprintf("P%d", i+1)

		value := ""
		if i < len(cmd.params) {
			value = cmd.params[i]
		}

		locals[name] = dclSymbol{name: name, minLength: len(name), value: value}
	}

	if cmd.before != nil {
		cmd.before()
	}

	// skipping is set while DCL skips a run of data lines.
	skipping := false

	for !level.exiting && !c.stopping && c.Running() {
		line, data, ok := source.Read()

		// The comments passed over are shown, with verification on,
		// unless they're in an IF branch that doesn't run.
		if !source.plain && !level.flow.skip.active {
			c.comments(source.passed)
		}

		// A "$" record, even a blank one or a comment, ends the run of
		// an image's data DCL skips: VMS 7.3 read a data line after a
		// lone "$" as a command (testdata/dcl50's I8; a comment is
		// taken to act as the blank line does, unconfirmed).
		if len(source.passed) > 0 {
			c.imageRan, skipping = false, false
		}

		if !ok {
			// A CALL level ends at its ENDSUBROUTINE, which is run, and
			// so shown, as the command that ends it (unconfirmed
			// against VMS).
			if source.end < len(source.records) && !source.plain && c.Verify {
				c.showVerified(source.records[source.end : source.end+1])
			}

			c.thenNeverCame(level)

			break
		}

		// A data line nothing reads is skipped after an image, or in a
		// deck, and read as a command after one of DCL's own commands
		// (dclinput.go).
		if data && !level.flow.skip.active && !c.readingInput() && !skipping && !c.imageRan && !source.deckData {
			data = false

			// A record whose dollar sign comes after blanks is a data
			// line, and one read as a command is the command after the
			// dollar sign, as a line typed with one is (TypedCommand):
			// VMS 7.1 ran "  $ WRITE SYS$OUTPUT ..." (testdata/dcl211's
			// P01).
			if typed := strings.TrimLeft(line, " \t"); strings.HasPrefix(typed, "$") {
				line = TypedCommand(line)
			}
		}

		switch {
		case data && level.flow.skip.active:
			// Data in a branch of an IF block that doesn't run.
			continue

		case data && !c.readingInput():
			// Nothing reads the procedure's input, so DCL skips the data,
			// with one warning for each run of data lines.
			wasSkipping := skipping
			skipping = true

			if wasSkipping {
				continue
			}

			skipped := func() error {
				return c.statusOf(func() error { return vmserrors.New(vmserrors.CLI_SKPDAT) })
			}

			if ended, stop := c.procedureLine(level, dispatch, skipped); stop {
				return ended, nil
			}

			continue

		case data:
			skipping = false

			c.showData(line)

		default:
			skipping = false

			// What was reading the procedure's input has come to its end.
			if !source.plain {
				if ended, stop := c.procedureLine(level, dispatch, func() error { return c.endInput(dispatch) }); stop {
					return ended, nil
				}
			}
		}

		// An image the line runs reads the procedure's data lines as
		// SYS$INPUT (dclinput.go, dclppf.go).
		run := func() error { return dispatch(line) }

		// A command line is shown once it has been scanned
		// (dclverify.go). Whether it runs an image is known when it
		// has run.
		if !data && !source.plain {
			records := source.records[source.lineStart:source.next]

			run = func() error {
				c.echo = newPendingEcho(records)
				defer c.dropEcho()

				c.imageRan = false

				return dispatch(line)
			}
		}

		if ended, stop := c.procedureLine(level, dispatch, run); stop {
			return ended, nil
		}

		// A command is done: the other processes have their turn
		// (dcllend.go).
		if !data && !level.exiting && !c.stopping {
			c.commandBoundary()
		}
	}

	switch {
	case c.stopping:
		return c.stopExit, nil
	case level.exiting:
		return level.exit, nil
	}

	return procedureExit{status: c.endStatus, cause: c.endStatusErr}, nil
}

// procedureLine runs one of level's lines (run) and what its status
// makes the level do: its message is shown, and its status may run the
// ON command's action (which is handled the same way, being a command
// at this level) or end the procedure, with the status the procedure
// ends with (stop true). LOGOUT in process 1 ends it too, and govax with
// it, and STOP
// every level; a Ctrl/Y typed during the line takes its action in place
// of the status's (dclcontroly.go). The action goes to dispatch, as the
// level's lines do.
func (c *Interpreter) procedureLine(level *commandLevel, dispatch func(string) error, run func() error) (exit procedureExit, stop bool) {
	for run != nil {
		c.statusSet, c.statusHandled = false, false

		err := run()
		run = nil

		var ve vmserrors.VMSError
		if errors.As(err, &ve) && ve.Status == vmserrors.GOVAX_QUIT {
			c.quit = true

			return procedureExit{status: c.status, cause: c.statusErr}, true
		}

		if err != nil && !vmserrors.MessageInhibited(err) {
			c.procedureMessage(level, err)
		}

		// A Ctrl/Y typed during the line, STOP, and EXIT come before
		// the line's status (dclcontroly.go).
		interrupted := c.takeControlY()

		switch {
		case c.stopping:
			return c.stopExit, true
		case level.exiting:
			return procedureExit{}, false
		case c.controlYUnwind == level:
			// A Ctrl/Y's unwinding has come back to this level, which
			// goes on with its next line.
			c.controlYUnwind = nil

			return procedureExit{}, false
		case c.controlYUnwind != nil:
			return c.unwindExit(), true
		case interrupted:
			exit, stop, next := c.controlYAction(level)
			if stop {
				return exit, true
			}

			if c.stopping {
				return c.stopExit, true
			}

			run = next

			continue
		}

		// The command's status: what it set $STATUS to, or, for a line
		// that didn't go through DCL (a debugger command), its error's.
		var (
			status uint32
			cause  error
		)

		switch {
		case c.statusSet && c.statusHandled:
			continue
		case c.statusSet:
			status, cause = c.status, c.statusErr
		case err != nil:
			status, cause = ConditionValue(err), err
		default:
			continue
		}

		command, exits, act := level.on.take(status)

		// The data lines after an image that failed are skipped before
		// the ON action, as after one that didn't (skipImageData).
		if act {
			c.skipImageData(level)
		}

		switch {
		case !act:
		case exits:
			return procedureExit{status: status | stsInhibitMsg, cause: cause}, true
		default:
			run = func() error { return dispatch(command) }
		}
	}

	return procedureExit{}, false
}

// skipImageData skips the data lines that come next in level's
// procedure after an image that left them unread, with one CLI$_SKPDAT
// warning, when the image's status sets off the level's ON action: VMS
// 7.1 warned of CREATE's data line before its error ended the
// subroutine (testdata/vol194's F02, %CREATE-E-OPENOUT then
// %DCL-W-SKPDAT). Where the action goes on in the procedure, the lines
// are gone, as the loop in runLevel would skip them. $STATUS stays the
// image's.
func (c *Interpreter) skipImageData(level *commandLevel) {
	source := level.source
	if !c.imageRan || source == nil || source.plain || source.deck != nil || c.readingInput() {
		return
	}

	skipped := false

	for source.next < source.end && !strings.HasPrefix(source.records[source.next], "$") {
		source.next++
		skipped = true
	}

	if skipped {
		c.procedureMessage(level, vmserrors.New(vmserrors.CLI_SKPDAT))
	}
}

// readingInput reports whether something other than DCL reads the
// console's input now: the debugger, or the interactive assembler. In a
// DCL procedure, its data lines are their input, as a VMS image run from
// a procedure reads the procedure's data lines (User's Manual, 14.1): a
// procedure that starts the debugger gives it its commands that way.
func (c *Interpreter) readingInput() bool {
	return c.machine.InDebugger() || c.machine.InAssemblerMode()
}

// endInput ends the input of whatever reads it (readingInput), as a VMS
// image reading a procedure's data lines comes to end of file at the
// next command line: the debugger EXITs, and the interactive assembler
// takes it as .END, as each does for Ctrl/Z at its prompt.
func (c *Interpreter) endInput(dispatch func(string) error) error {
	switch {
	case c.machine.InAssemblerMode():
		return dispatch(".END")
	case c.machine.InDebugger():
		return dispatch("EXIT")
	}

	return nil
}

// endLevel pops level, the innermost command level: its local symbols
// go, its /OUTPUT file, if it has one, is closed and the console's
// output put back, and the procedure's SYS$INPUT and SYS$OUTPUT are the
// outer level's again.
func (c *Interpreter) endLevel(level *commandLevel) error {
	c.dclSymbols.pop()
	c.levels = c.levels[:len(c.levels)-1]

	// The procedure entry closes with the last procedure, and the names
	// are the outer level's again (dclppf.go).
	inputErr := c.closeProcedureInput()
	c.noteProcedureFile()
	c.defineProcedureNames()

	if source := level.source; source.ownsFile {
		inputErr = errors.Join(inputErr, source.file.Close())
		source.file = nil
	}

	if level.output == nil {
		return inputErr
	}

	c.Out = level.restoreOut

	return errors.Join(level.output.close(), inputErr)
}

// procedureMessage shows the message for a command in a procedure that
// failed: on the procedure's output, and on the terminal too when that
// output is an /OUTPUT file.
func (c *Interpreter) procedureMessage(level *commandLevel, err error) {
	text := "%" + err.Error() + "\n"

	fmt.Fprint(c.Out, text)

	if level.redirected && level.sysCommand != nil {
		fmt.Fprint(level.sysCommand, text)
	}
}

// Exit is the console's EXIT [status]: in a command procedure it ends
// the procedure, and the level above goes on (User's Manual, 13.7.1),
// with status (nil for none) as the procedure's status (13.14.2). With
// none, the procedure's status is $STATUS, marked as shown (VMS 7.3 gave
// %X10038028 after a procedure whose last command had failed with
// %X00038028, testdata/dcl50). At the terminal it ends govax, as LOGOUT
// does.
func (c *Interpreter) Exit(status *uint32) error {
	level := c.currentLevel()
	if level == nil {
		// At command level 0 a status is $STATUS, and so a subprocess's
		// final status (subcli.go).
		if status != nil {
			c.SetCommandStatus(*status, nil)
		}

		// At LIB$PAUSE's Ctrl/Y level, the paused image ends instead
		// (dclpause.go).
		if prompt := c.controlYLevelActive; prompt != nil {
			if status == nil {
				c.keepStatus()
			}

			prompt.end = true

			return nil
		}

		// In a subprocess's or a session's DCL reading a terminal, EXIT at
		// command level 0 has no effect but $STATUS: only LOGOUT ends an
		// interactive process. From a noninteractive one (input from a
		// file, a batch job), it ends the process (the DCL Dictionary,
		// EXIT).
		if cli := c.subCLI; cli != nil {
			if cli.input != nil && cli.input.Interactive() {
				if status == nil {
					c.keepStatus()
				}

				return nil
			}

			return c.Quit()
		}

		// Can EXIT be used to silently exit govax? IF the vax.console.exit setting is
		// set to false, then EXIT will not exit the console. The default is true if the
		// setting is not present.
		canExit := true

		if settings.Exists("vax.console.exit") {
			canExit = settings.GetBool("vax.console.exit")
		}

		if canExit {
			return c.Quit()
		}

		// EXIT with no status leaves $STATUS as it was (DCL Dictionary,
		// EXIT: "the current value of $STATUS is used").
		if status == nil {
			c.keepStatus()
		}

		return nil
	}

	level.exiting = true
	level.exit = procedureExit{status: c.endStatus | stsInhibitMsg, cause: c.endStatusErr}

	if status != nil {
		level.exit = procedureExit{status: *status, show: *status&stsInhibitMsg == 0}
	}

	// EXIT itself leaves $STATUS alone: the procedure's status is set
	// when @ ends.
	c.keepStatus()

	return nil
}

// openProcedure reads the command procedure file names. Where the file is,
// on the host (always, with host) or on a mounted volume, follows
// rms.Session.Locate's rules,
// and a name with no file type gets .COM (User's Manual, 13.1.1). A host
// file is looked for as every console file is, through c.Paths (the
// search path, then govax's built-in files), with .COM and then as given.
// A file that isn't there is DCL's OPENIN (procedureNotFound).
func (c *Interpreter) openProcedure(file string, host bool) (*procedureSource, error) {
	loc, err := c.ContainerSession.Locate(file, host)
	if fe := hostDeniedFile(err); fe != nil {
		return nil, procedureNotFound(fe)
	}

	if fe := c.missingDevice(err, file, ".COM"); fe != nil {
		return nil, procedureNotFound(fe)
	}

	if err != nil {
		return nil, dclcmd.FileFailure(err, file)
	}

	if loc.Host {
		var firstErr error

		for _, name := range procedureHostNames(loc.Name) {
			data, err := c.machine.Paths.ReadFile(name)
			if err == nil {
				return newProcedureSource(name, string(data)), nil
			}

			if firstErr == nil {
				firstErr = err
			}
		}

		// A host file that isn't there is OPENIN over RMS$_FNF, or over
		// RMS$_DNF (SS$_NOSUCHFILE) when its directory isn't either, the
		// name in quotes, as every message names a host file
		// (docs/planning/PHASE-157 - normalized messages.md, D.3).
		name := procedureHostNames(loc.Name)[0]

		var notFound *respath.NotFoundError
		if errors.As(firstErr, &notFound) {
			fe := &rms.DCLFileError{Name: rms.QuoteHost(name), Status: rmsFNF}
			if _, err := c.ContainerSession.HostStat(filepath.Dir(name)); err != nil {
				fe.Status, fe.STV = rmsDNF, ssNoSuchFile
			}

			return nil, procedureNotFound(fe)
		}

		// Any other failure is RMS's condition for the host file.
		cond := c.ContainerSession.Condition(firstErr, name, "", false)

		return nil, procedureNotFound(&rms.DCLFileError{Name: rms.QuoteHost(name), Status: cond.Status, STV: cond.STV})
	}

	// A name that is a device alone, a logical name such as SYS$SYLOGIN:,
	// takes its file's name and type from the translation, so the default
	// type is RMS's default name there, not text added to the name (which
	// would put a type on both sides of the translation).
	if strings.HasSuffix(loc.Name, ":") {
		if p, _, err := c.ContainerSession.Parse(loc.Name, ".COM", "", true, false); err == nil {
			loc.Name = p.String()
		}
	}

	loc = loc.WithDefaultType("COM")

	records, found, err := c.ContainerSession.ReadProcedure(loc)
	if err != nil {
		var notFound *rms.NotFoundError
		if errors.As(err, &notFound) {
			return nil, procedureNotFound(c.ContainerSession.NotFound(loc.Name))
		}

		if fe := c.missingDevice(err, loc.Name, ""); fe != nil {
			return nil, procedureNotFound(fe)
		}

		// One the process's protection refuses is OPENIN over RMS$_PRV,
		// the name expanded (VMS 7.1: the probe's A.4, answer 4).
		if denied := c.ContainerSession.DeniedFileError(err, loc.Name, true); denied != nil {
			return nil, procedureNotFound(denied)
		}

		// One another process has open to write is OPENIN over RMS$_FLK,
		// the name expanded, as VMS 7.1 said it (testdata/shr155's C1).
		if locked := c.ContainerSession.LockedFileError(err, loc.Name); locked != nil {
			return nil, procedureNotFound(locked)
		}

		return nil, dclcmd.FileFailure(err, file)
	}

	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = string(r)
	}

	device, _, _ := strings.Cut(found.Name, ":")
	source := &procedureSource{name: found.Name, device: device, records: lines, end: len(lines)}

	// The file stays open, shared, for what SYS$INPUT's file looks like
	// to an image (dclppf.go); a procedure runs without it if it can't.
	if c.RTL != nil {
		access := rms.DCLAccess{Read: true, ShareRead: true, ShareWrite: true}
		if f, err := c.ContainerSession.OpenDCLFile(rms.FileLocation{Name: found.Name}, access); err == nil {
			source.file, source.ownsFile = f, true
		}
	}

	return source, nil
}

// missingDevice is rms.Session.MissingDevice, a device with no volume
// as the file DCL couldn't open (testdata/msg157's F15, F16, and O18).
func (c *Interpreter) missingDevice(err error, spec, dna string) *rms.DCLFileError {
	return c.ContainerSession.MissingDevice(err, spec, dna)
}

// procedureNotFound is @'s message for a procedure file that isn't
// there, as VMS 7.3 showed it (testdata/dcl50's round 1): OPENIN with the
// name expanded, then RMS's status (and its secondary status), which is
// the command's status, an error, marked shown.
//
//	%DCL-E-OPENIN, error opening DUA1:[000000]NOSUCH.COM; as input
//	-RMS-E-FNF, file not found
func procedureNotFound(fe *rms.DCLFileError) error {
	return openFailure(fe, rms.DCLAccess{})
}

// procedureHostNames are the host names a procedure's file name may mean,
// in the order they're tried: a name with no extension with .COM added
// (in the name's case), then as given. DCL uppercases a name that isn't
// quoted, so a name with no lowercase letters is tried in lowercase too,
// after each of those: "@STARTUP" finds startup.com.
func procedureHostNames(name string) []string {
	names := []string{name}
	if filepath.Ext(name) == "" {
		names = []string{name + "." + rms.MatchCase("", "com", filepath.Base(name)), name}
	}

	if strings.ToUpper(name) != name {
		return names
	}

	for _, n := range names {
		names = append(names, strings.ToLower(n))
	}

	return names
}

// procedureOutput is a command procedure's /OUTPUT file: what the
// procedure writes goes to it, and close finishes it.
type procedureOutput struct {
	io.Writer

	close func() error

	// entry is the file as a process-permanent file, in env's process,
	// which DCL's own output goes through and SYS$OUTPUT names
	// (dclppf.go); nil for a console with no process to keep one.
	entry *rms.PermanentEntry
	env   *corevms.Environment
}

// openProcedureOutput opens the /OUTPUT file name names, made at once (so
// the procedure's own DIRECTORY lists it, as VMS's does) as OPEN/WRITE
// makes one and written a record per line as the procedure writes: on a
// mounted volume, a VFC print file; on the host, a text file through the
// host file layer (internal/hfs), one of its openers, sharing reading. A name with no file type gets .LIS. The null
// device, NL:, discards the output. With a process, the file is one of
// its process-permanent files (openOutputEntry), which images reach
// through SYS$OUTPUT too.
func (c *Interpreter) openProcedureOutput(name string) (*procedureOutput, error) {
	if isNullDevice(name) {
		if c.RTL != nil {
			return c.openOutputEntry(nil)
		}

		return &procedureOutput{Writer: io.Discard, close: func() error { return nil }}, nil
	}

	loc, err := c.ContainerSession.LocateOutput(name, false)
	if fe := hostDeniedFile(err); fe != nil {
		return nil, openFailure(fe, rms.DCLAccess{Write: true})
	}

	if err != nil {
		return nil, dclcmd.FileFailure(err, name)
	}

	loc = loc.WithDefaultType("LIS")

	access := rms.DCLAccess{Write: true, ShareRead: true}

	f, err := c.ContainerSession.OpenDCLFile(loc, access)
	if err != nil {
		var fe *rms.DCLFileError
		if errors.As(err, &fe) {
			return nil, openFailure(fe, access)
		}

		return nil, dclcmd.FileFailure(err, name)
	}

	if c.RTL != nil {
		return c.openOutputEntry(f)
	}

	w := &recordWriter{put: f.Put, done: f.Close}

	return &procedureOutput{Writer: w, close: w.close}, nil
}

// recordWriter writes text to a file a record per line, through put:
// each line goes to the file when its newline is written, and a last line
// without one when the file is closed, through done.
type recordWriter struct {
	put     func(record []byte) uint32
	done    func() error
	partial []byte
}

func (w *recordWriter) Write(p []byte) (int, error) {
	w.partial = append(w.partial, p...)

	for {
		line, rest, found := bytes.Cut(w.partial, []byte("\n"))
		if !found {
			break
		}

		if sts := w.put(line); sts&1 == 0 {
			return 0, rmsStatusFailure(sts, 0)
		}

		w.partial = append(w.partial[:0], rest...)
	}

	return len(p), nil
}

// close writes the last line, if it has no newline, and closes the file.
func (w *recordWriter) close() error {
	if len(w.partial) > 0 {
		if sts := w.put(w.partial); sts&1 == 0 {
			_ = w.done()

			return rmsStatusFailure(sts, 0)
		}
	}

	return w.done()
}

// isNullDevice reports whether name is the null device, NL: (or NLA0:,
// with or without the "_" of a physical name).
func isNullDevice(name string) bool {
	switch strings.TrimPrefix(strings.ToUpper(name), "_") {
	case "NL:", "NLA0:":
		return true
	}

	return false
}

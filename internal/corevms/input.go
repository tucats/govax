package corevms

import (
	"bufio"
	"strings"
)

// consoleReader is the buffer env's terminal's input is read through
// (Terminal.reader), kept so successive reads don't lose bytes already
// buffered ahead. Every process reading the same terminal shares its
// one buffer, so what one process's read took ahead is there for the next
// process's (docs/planning/PHASE-46 - interprocess comm.md, subtask 7). A process with no terminal reads
// the end of the input.
func (env *Environment) consoleReader() *bufio.Reader {
	if env.terminal == nil {
		return bufio.NewReader(strings.NewReader(""))
	}

	return env.terminal.reader(env.System)
}

// TerminalBuffer is the buffer the processes reading env's terminal
// share, or nil when none has read it yet (or it has no input): what is in
// it has been taken from the input already, so a reader of the input
// itself (the console's DCL) reads it first.
func (env *Environment) TerminalBuffer() *bufio.Reader {
	if env.consoleIn() == nil {
		return nil
	}

	return env.terminal.buf
}

// ctrlZ is CTRL/Z, the character a terminal user types to end input.
const ctrlZ = 0x1A

// readTerminalLine reads one line from the terminal, as RMS's $GET of a
// terminal does (internal/rms/terminal.go): the line ends at a carriage
// return or line feed (a host "\r\n" pair is one end), neither of which
// is part of it, or when maxLen bytes have been read. CTRL/Z ends a line
// too, but with nothing read before it, it is end of file (ok false), as is
// the end of the host's input with nothing read. (Typed after text, CTRL/Z
// is followed by another for the next read: cmd/govax/attention.go.)
func readTerminalLine(env *Environment, maxLen int) (line string, ok bool) {
	r := env.consoleReader()

	var buf []byte

	for len(buf) < maxLen {
		b, err := readTerminalByte(r)
		if err != nil {
			return string(buf), len(buf) > 0
		}

		switch b {
		case ttCarriageReturn:
			return string(buf), true

		case ctrlZ:
			return string(buf), len(buf) > 0
		}

		buf = append(buf, b)
	}

	return string(buf), true
}

// readConsoleLine reads at most maxLen bytes from the console input stream,
// stopping after a newline (inclusive) if one comes first — matching
// fgets(buf, maxLen+1, stdin)'s own behavior (fgets' size parameter counts
// the NUL terminator it also writes; readConsoleLine has no such
// terminator to budget for, so it takes the content length directly).
func readConsoleLine(env *Environment, maxLen int) (string, error) {
	r := env.consoleReader()
	buf := make([]byte, 0, maxLen)

	for len(buf) < maxLen {
		b, err := r.ReadByte()
		if err != nil {
			if len(buf) == 0 {
				return "", err
			}

			break
		}

		buf = append(buf, b)

		if b == '\n' {
			break
		}
	}

	return string(buf), nil
}

// newlineEnd is the end of a line readConsoleLine reads: a newline.
func newlineEnd(b byte) bool { return b == '\n' }

// readSharedConsoleLine is readConsoleLine on the terminal every process
// shares (terminal.go): with the scheduler on, the read waits its turn,
// and for a whole line, in LEF (ErrWait, the shim run again later), so
// other processes run meanwhile rather than the machine stopping in the
// host's read.
//
// SYS$INPUT that leads to another process-permanent file (a command
// procedure's data records) is read instead: its next record, with a
// newline, as a line from the terminal has one; "" at its end.
func readSharedConsoleLine(env *Environment, maxLen int) (string, error) {
	if line, ok, handled, err := env.inputRecord("SYS$INPUT", maxLen-1); handled {
		if err != nil || !ok {
			return "", err
		}

		return line + "\n", nil
	}

	if err := env.awaitTerminal(readSpec{maxLen: maxLen, gets: true}, newlineEnd); err != nil {
		return "", err
	}

	line, err := readConsoleLine(env, maxLen)
	env.terminalDone()
	env.countIO(false)

	if err != nil {
		line = ""
	}

	return line, nil
}

// shimDeccGets is DECC$GETS: reads one line (including its trailing
// newline, if any — unlike exe_input below, decc_gets doesn't strip it)
// into a caller buffer, returning that same buffer's address.
func shimDeccGets(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) != 1 {
		return 0, nil
	}

	line, err := readSharedConsoleLine(env, 511)
	if err != nil {
		return 0, err // waiting for the line: called again
	}

	if err := storeString(env, line+"\x00", argv[0], len(line)+1); err != nil {
		return 0, err
	}

	return argv[0], nil
}

// shimExeInput is EXE$INPUT: reads one line, stripping exactly one trailing
// \r or \n (matching exe_input's own single-character strip, not a full
// \r\n pair), returning the byte count actually copied.
func shimExeInput(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) != 2 {
		return 0, nil
	}

	buffAddr, buffLen := argv[0], argv[1]

	line, err := readSharedConsoleLine(env, int(buffLen))
	if err != nil {
		return 0, err // waiting for the line: called again
	}

	n := len(line)
	if n > 0 && (line[n-1] == '\r' || line[n-1] == '\n') {
		n--
	}

	for i := 0; i < n; i++ {
		if err := env.mem.StoreByte(env.cpu, buffAddr+uint32(i), line[i]); err != nil {
			return 0, nil
		}
	}

	return uint32(n), nil
}

func registerInputShims(t *ShimTable) {
	t.Register(3, "EXE$INPUT", shimExeInput)
	t.Register(14, "DECC$GETS", shimDeccGets)
}

// ReadCommandLine reads a line from SYS$COMMAND, as ReadInputLine reads
// SYS$INPUT: the terminal, while a command procedure is SYS$INPUT, for
// LIB$GET_COMMAND and DCL's reads of the terminal during a procedure
// (INQUIRE, READ SYS$COMMAND, the Ctrl/Y level) in a subprocess's CLI.
func (env *Environment) ReadCommandLine(prompt string, maxLen int) (line string, ok bool, err error) {
	return env.readPermanentLine("SYS$COMMAND", prompt, maxLen, TerminalReadOptions{})
}

// ReadCommandLineWith is ReadCommandLine with the CLI's recall buffer and
// starting text for a read of the terminal (TerminalReadOptions).
func (env *Environment) ReadCommandLineWith(prompt string, maxLen int, opts TerminalReadOptions) (line string, ok bool, err error) {
	return env.readPermanentLine("SYS$COMMAND", prompt, maxLen, opts)
}

// ReadLine reads one line from SYS$INPUT: its process-permanent file's
// next record (inputRecord), or a line from the terminal as
// readTerminalLine reads one, without waiting its turn among other
// processes' terminal reads: for the console's own commands (TYPE
// SYS$INPUT), which read while no image runs. ok is false at the end of
// the input.
func (env *Environment) ReadLine(maxLen int) (line string, ok bool) {
	if line, ok, handled, _ := env.inputRecord("SYS$INPUT", maxLen); handled {
		return line, ok
	}

	return readTerminalLine(env, maxLen)
}

// ReadInputRecord reads SYS$INPUT's next line when SYS$INPUT isn't the
// terminal: a command procedure's data record, a mailbox's or file's
// process-permanent record, or a record of a file SYS$INPUT names in the
// process table (DEFINE/USER_MODE SYS$INPUT file), at most maxLen bytes.
// handled is false when SYS$INPUT is the terminal, which the caller reads
// itself, with a prompt if it has one (DCL's HELP). ok is false at the
// input's end.
func (env *Environment) ReadInputRecord(maxLen int) (line string, ok, handled bool) {
	if line, ok, handled, err := env.inputRecord("SYS$INPUT", maxLen); handled {
		return line, ok && err == nil, true
	}

	return env.inputFileRecord("SYS$INPUT", maxLen)
}

// InputIsTerminal reports whether SYS$INPUT is the process's terminal,
// which a command prompts at, rather than a command procedure's data
// records, a mailbox, or a file, whose lines ReadInputRecord reads: by the
// same tests ReadInputRecord makes, without reading. A process with no
// terminal (a batch job's) has none to prompt at.
func (env *Environment) InputIsTerminal() bool {
	if e, found := env.permanentEntry("SYS$INPUT"); found {
		return e.IsTerminal()
	}

	if env.Session != nil {
		if spec := env.processName("SYS$INPUT"); spec != "" && !isPermanentString(env.processValue("SYS$INPUT")) {
			if device, st := env.deviceName("SYS$INPUT"); st != 0 || env.isFileDevice(device) {
				return false
			}
		}
	}

	return env.terminal != nil
}

// OutputIsTerminal reports whether SYS$OUTPUT is the process's terminal,
// rather than a file that a procedure's /OUTPUT names, a mailbox, or a
// file the name was defined as: by the tests InputIsTerminal makes of
// SYS$INPUT. VMS's MACRO ends what it shows of an assembly's errors with
// a summary there (dclcmd's MACRO).
func (env *Environment) OutputIsTerminal() bool {
	if e, found := env.permanentEntry("SYS$OUTPUT"); found {
		return e.IsTerminal()
	}

	if env.Session != nil {
		if spec := env.processName("SYS$OUTPUT"); spec != "" && !isPermanentString(env.processValue("SYS$OUTPUT")) {
			if device, st := env.deviceName("SYS$OUTPUT"); st != 0 || env.isFileDevice(device) {
				return false
			}
		}
	}

	return env.terminal != nil
}

// CloseInputFile closes the file ReadInputRecord opened for a SYS$INPUT
// the process table names, as an image's rundown does: a command DCL
// runs in Go where VMS runs an image (HELP) calls it at its end, so the
// next one reads the file from its start.
func (env *Environment) CloseInputFile() {
	if env.input != nil {
		_ = env.input.file.Close()
		env.input = nil
	}
}

// inputRecord reads the next record of the process-permanent file name
// (SYS$INPUT, SYS$COMMAND) leads to, when that isn't the terminal (a
// command procedure's data records, a mailbox, a file), truncated to
// maxLen bytes. handled is false for the terminal, or a name that leads
// to no process-permanent file: the caller reads the terminal. ok is
// false at the file's end, or when it can't be read; err is a mailbox's
// wait for a message (the caller is called again).
func (env *Environment) inputRecord(name string, maxLen int) (line string, ok, handled bool, err error) {
	e, found := env.permanentEntry(name)
	if !found || e.IsTerminal() {
		return "", false, false, nil
	}

	record, sts, err := env.rmsContext().GetPermanent(e)
	if err != nil || sts&1 == 0 {
		return "", false, true, err
	}

	if len(record) > maxLen {
		record = record[:maxLen]
	}

	return string(record), true, true, nil
}

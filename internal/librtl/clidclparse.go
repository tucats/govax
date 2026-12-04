package librtl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// CLI$DCL_PARSE and CLI$DISPATCH (the Utility Routines manual, 4.3;
// docs/planning/PHASE-142 - DCL API support.md, Decision 11 and Part B's
// B.8): a program parses commands of its own by a table SET COMMAND/OBJECT
// made, and calls the routine the command's verb names.
//
// The table is govax's (internal/dclcmd's setcommandobj.go): its text is
// parsed with the CLD reader, and a verb's routine is its address in the
// table's vector, in the order the definitions give the routines
// (dcl.CLDTable.Routines). The parse is the program's (cliProgramParse),
// kept for the image: the CLI$ routines answer from it until a "0, 0"
// call gives the command that ran the image back.

var (
	cliNormal  = vmsdef.LibrarySymbols["CLI$_NORMAL"]
	cliNoComd  = vmsdef.LibrarySymbols["CLI$_NOCOMD"]
	cliInsfPrm = vmsdef.LibrarySymbols["CLI$_INSFPRM"]
	cliInvRout = vmsdef.LibrarySymbols["CLI$_INVROUT"]
)

// cliSegmentText is the message a signal's segment line is: SHR$_TEXT,
// "!AS", in CLI's facility, shown with its text alone (" \B\" under
// "%CLI-W-MAXPARM, ...", as VMS 7.1 showed CLI$DCL_PARSE's).
const (
	cliSegmentText = 3<<16 | 0x1130 | 3
	putmsgTextOnly = 1 << 16
)

// cliDefaultPrompt is the prompt for a command when the program gives none
// (the Utility Routines manual; VMS 7.1's wasn't seen, B.8).
const cliDefaultPrompt = "COMMAND> "

// cliPromptBuffer is the longest line a prompt routine is given room for:
// a command continued is at most 1024 characters (the manual).
const cliPromptBuffer = 1024

// cliProgramParse is the command the image's CLI$DCL_PARSE parsed last,
// and the address of its verb's routine (0 for none): image data, gone
// when the image is.
type cliProgramParse struct {
	query   *dcl.Query
	routine uint32
}

type cliProgramParseKey struct{}

func programParse(env *corevms.Environment) *cliProgramParse {
	return env.ImageData(cliProgramParseKey{}, func() any { return &cliProgramParse{} }).(*cliProgramParse)
}

// cliDCLParse is CLI$DCL_PARSE:
//
//	CLI$DCL_PARSE [command_string], table [,param_routine] [,prompt_routine] [,prompt_string]
//
// It parses command_string by the table, or with none a line it reads with
// prompt_routine, prompt_string its prompt; a line ending in "-" goes on
// with the next, read with "_" before the prompt. A comment is dropped and
// no symbol is substituted. A required parameter the line leaves out is
// asked for with param_routine, by its prompt ("_String: "); once one
// was, the optional ones after it too. Both routines take LIB$GET_INPUT's
// arguments. It returns CLI$_NORMAL, the parse kept for the CLI$ routines
// and CLI$DISPATCH; CLI$_NOCOMD for a line with no command, or Ctrl/Z at a
// parameter's prompt; the prompt routine's failure (RMS$_EOF for Ctrl/Z)
// at the command's; and for a command DCL refuses, DCL's condition,
// signaled with its segment and returned (VMS 7.1: MAXPARM, IVQUAL,
// IVVERB, ABVERB, NOQUAL, INSFPRM with no parameter routine). A failed
// parse leaves the last good one. With neither command_string nor
// prompt_routine, the command that ran the image is the CLI$ routines'
// again. CLI$_INVREQTYP with no CLI, or a table govax's SET COMMAND/OBJECT
// didn't make (unconfirmed: a table VMS's CDU made is DCL's own layout,
// which govax doesn't read).
func cliDCLParse(env *corevms.Environment, argv []uint32) (uint32, error) {
	if env.CLI == nil {
		return cliInvReqTyp, nil
	}

	cmdAddr, tableAddr, paramRoutine, promptRoutine, promptAddr := arg(argv, 0), arg(argv, 1), arg(argv, 2), arg(argv, 3), arg(argv, 4)
	p := programParse(env)

	if cmdAddr == 0 && promptRoutine == 0 {
		p.query, p.routine = nil, 0

		return cliNormal, nil
	}

	table, vector, err := readCommandTable(env, tableAddr)
	if err != nil {
		if isMemoryError(err) {
			return memoryFault(env, err)
		}

		return cliInvReqTyp, nil
	}

	prompt := cliDefaultPrompt
	if promptAddr != 0 {
		if prompt, err = readString(env, promptAddr); err != nil {
			return stringFailure(env, err)
		}
	}

	var line string

	if cmdAddr != 0 {
		if line, err = readString(env, cmdAddr); err != nil {
			return stringFailure(env, err)
		}
	} else {
		var status uint32

		if line, status, err = promptLine(env, promptRoutine, prompt); err != nil || status&1 == 0 {
			return status, err
		}
	}

	// A line ending in "-" goes on, read with the prompt routine.
	if promptRoutine != 0 {
		var status uint32

		if line, status, err = continueLine(env, promptRoutine, prompt, line); err != nil || status&1 == 0 {
			return status, err
		}
	}

	line = uncommented(line)
	if strings.TrimSpace(line) == "" {
		return cliNoComd, nil
	}

	opts := dcl.ParseOptions{}

	var askErr error

	if paramRoutine != 0 {
		opts.Ask = func(prompt string) (string, bool) {
			reply, status, err := promptLine(env, paramRoutine, prompt)
			if err == nil && status&1 != 0 {
				reply, status, err = continueLine(env, paramRoutine, prompt, reply)
			}

			if err != nil {
				askErr = err
			}

			return reply, err == nil && status&1 != 0
		}
	}

	r, err := table.Grammar.ParseWith(line, opts)
	if askErr != nil {
		return 0, askErr
	}

	switch {
	case errors.Is(err, dcl.ErrCanceled):
		return cliNoComd, nil

	case errors.Is(err, vmserrors.New(vmserrors.CLI_MISSINGPARAMETER)):
		return env.SignalFailure([]uint32{cliInsfPrm, 0}, cliInsfPrm)

	case err != nil:
		return cliParseFailure(env, dcl.CommandError(err))
	}

	p.query = dcl.NewQuery(r)
	p.routine = 0

	for i, name := range table.Routines {
		if name == r.Routine && i < len(vector) {
			p.routine = vector[i]
		}
	}

	return cliNormal, nil
}

// cliParseFailure signals and returns err's condition, as DCL's message
// shows it: the condition, then its segment on a line of its own.
func cliParseFailure(env *corevms.Environment, err error) (uint32, error) {
	status, segment := dcl.Condition(err)
	signal := []uint32{status, 0}

	if segment != "" {
		desc, err := stackString(env, vmserrors.SegmentLine(segment))
		if err == nil {
			signal = append(signal, cliSegmentText, putmsgTextOnly|1, desc)
		}
	}

	return env.SignalFailure(signal, status)
}

// readCommandTable reads the table SET COMMAND/OBJECT made at addr (its
// header, routine vector, and text) and parses its text, returning the
// table and the vector's addresses. A table without govax's header is an
// error.
func readCommandTable(env *corevms.Environment, addr uint32) (*dcl.CLDTable, []uint32, error) {
	mem, cpu := env.Memory(), env.CPU()

	magic := make([]byte, 8)
	for i := range magic {
		b, err := mem.LoadByte(cpu, addr+uint32(i))
		if err != nil {
			return nil, nil, err
		}

		magic[i] = b
	}

	words := make([]uint32, 3)
	for i := range words {
		w, err := mem.LoadLongword(cpu, addr+8+4*uint32(i))
		if err != nil {
			return nil, nil, err
		}

		words[i] = w
	}

	version, routines, length := words[0], words[1], words[2]
	if string(magic) != "GOVAXCLD" || version != 1 || routines > 4096 || length > 1<<20 {
		return nil, nil, errors.New("not a govax command table")
	}

	vector := make([]uint32, routines)
	for i := range vector {
		w, err := mem.LoadLongword(cpu, addr+20+4*uint32(i))
		if err != nil {
			return nil, nil, err
		}

		vector[i] = w
	}

	start := addr + 20 + 4*routines
	text := make([]byte, length)

	for i := range text {
		b, err := mem.LoadByte(cpu, start+uint32(i))
		if err != nil {
			return nil, nil, err
		}

		text[i] = b
	}

	table, err := dcl.ParseCLD(string(text), dcl.CLDOptions{Object: true})
	if err != nil {
		return nil, nil, err
	}

	return table, vector, nil
}

// promptLine calls routine, which takes LIB$GET_INPUT's arguments
// (get-str, prompt-str, out-len), with prompt, and returns the line it
// read and its status: a fixed buffer of cliPromptBuffer characters, the
// prompt, and the length are put below SP, which the stub's RET gives
// back.
func promptLine(env *corevms.Environment, routine uint32, prompt string) (string, uint32, error) {
	mem, cpu := env.Memory(), env.CPU()

	buf, err := stackString(env, strings.Repeat(" ", cliPromptBuffer))
	if err != nil {
		return "", 0, err
	}

	promptDesc, err := stackString(env, prompt)
	if err != nil {
		return "", 0, err
	}

	lenDesc, err := stackString(env, "\x00\x00\x00\x00")
	if err != nil {
		return "", 0, err
	}

	lenAddr, err := mem.LoadLongword(cpu, lenDesc+4)
	if err != nil {
		return "", 0, err
	}

	status, err := env.Callback(routine, buf, promptDesc, lenAddr)
	if err != nil || status&1 == 0 {
		return "", status, err
	}

	n, err := mem.LoadWord(cpu, lenAddr)
	if err != nil {
		return "", 0, err
	}

	text, err := readString(env, buf)
	if err != nil {
		return "", 0, err
	}

	if int(n) < len(text) {
		text = text[:n]
	}

	return text, status, nil
}

// continueLine reads, while line ends in "-", the next line with routine,
// "_" before the prompt, and joins it in the "-"'s place.
func continueLine(env *corevms.Environment, routine uint32, prompt, line string) (string, uint32, error) {
	for {
		trimmed := strings.TrimRight(line, " \t")
		if !strings.HasSuffix(trimmed, "-") {
			return line, ssNormal, nil
		}

		more, status, err := promptLine(env, routine, "_"+prompt)
		if err != nil || status&1 == 0 {
			return "", status, err
		}

		// The pieces are joined with a blank, but before a qualifier:
		// "SEND X -" and "/EDIT" are "SEND X/EDIT" (VMS 7.1, round 2's R41
		// and its terminal part).
		head := strings.TrimRight(strings.TrimSuffix(trimmed, "-"), " \t")
		more = strings.TrimLeft(more, " \t")

		if strings.HasPrefix(more, "/") || head == "" {
			line = head + more
		} else {
			line = head + " " + more
		}
	}
}

// uncommented is line without a "!" comment outside quotation marks.
func uncommented(line string) string {
	quoted := false

	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case '!':
			if !quoted {
				return line[:i]
			}
		}
	}

	return line
}

// cliDispatch is CLI$DISPATCH:
//
//	CLI$DISPATCH [userarg]
//
// It calls the routine the command CLI$DCL_PARSE parsed last names (a
// syntax's, when the command changed to one), with userarg as its one
// argument, by value, or with none when it was called with none (VMS
// 7.1: "args=0"), and returns the routine's status: the routine is the
// shim's tail call, so its R0 is CLI$DISPATCH's. A command with no
// routine, or none parsed, is CLI$_INVROUT, signaled and returned.
func cliDispatch(env *corevms.Environment, argv []uint32) (uint32, error) {
	if env.CLI == nil {
		return cliInvReqTyp, nil
	}

	p := programParse(env)
	if p.query == nil || p.routine == 0 {
		return env.SignalFailure([]uint32{cliInvRout, 0}, cliInvRout)
	}

	args := []uint32{0}
	if len(argv) > 0 {
		args = []uint32{1, argv[0]}
	}

	mem, cpu := env.Memory(), env.CPU()
	argList := cpu.GPR(registers.SP) - 4*uint32(len(args))

	for i, v := range args {
		if err := mem.StoreLongword(cpu, argList+4*uint32(i), v); err != nil {
			return memoryFault(env, writing(err))
		}
	}

	cpu.SetGPR(registers.SP, argList)

	return 0, &corevms.CallRequest{Routine: p.routine, ArgList: argList, Tail: true}
}

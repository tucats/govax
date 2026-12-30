package corevms

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// $GETMSG and $PUTMSG (docs/planning/PHASE-26 - more system services.md subtask
// 25): the text of a condition value.
//
// # Messages
//
// Every VMS condition value — the status a service returns in R0, the
// code an exception is signaled with — has a *message*: a line of text
// saying what it means. SS$_ACCVIO (12) is
//
//	%SYSTEM-F-ACCVIO, access violation, reason mask=04, virtual address=00000000, PC=00001234, PSL=0000001B
//
// The line has four parts:
//
//   - the *facility* that defines the message (SYSTEM, RMS, CLI, ...),
//     from bits 16-27 of the condition value;
//   - a *severity* letter, from bits 0-2: W (warning), S (success), E
//     (error), I (informational), or F (fatal);
//   - the message's short *identifier* (ACCVIO);
//   - the *text*, which is a $FAO control string (fao.go). Its
//     directives (!XB, !XH, ...) are filled in with values describing
//     this particular occurrence — which address, which PC.
//
// VMS keeps the definitions in message files. govax has the CLI, LIB,
// MTH, OTS, RMS, and SYSTEM facilities of VMS 7.3's system message file,
// generated into vmsdef.Messages.
//
// $GETMSG returns a message's definition, unformatted (the directives
// left in). $PUTMSG takes a *message vector* — one or more condition
// values, each with the $FAO parameters its text needs — formats each
// message, and writes the lines to the terminal: this is how VMS reports
// an error. The first line starts with "%", the rest with "-".
//
// A program can choose which parts appear with four *message flags*: 1
// text, 2 identifier, 4 severity, 8 facility. A program that gives none
// is shown the fields of its process's message mask (messagemask.go),
// which is all four (15) for a process that hasn't changed it with SET
// MESSAGE.

// Message flags, the bits of $GETMSG's flags and $PUTMSG's message
// options.
const (
	msgText     = 1
	msgIdent    = 2
	msgSeverity = 4
	msgFacility = 8

	// defaultMessageFlags is all of them: the message mask that a
	// process starts with.
	defaultMessageFlags = msgText | msgIdent | msgSeverity | msgFacility
)

// Status codes the message services return.
var ssMsgNotFnd = vmsdef.Symbols["SS$_MSGNOTFND"]

// severityLetters are the letters for a condition value's severity (bits
// 0-2). Values 5-7 are reserved; VMS shows them as "?".
var severityLetters = [8]string{"W", "S", "E", "I", "F", "?", "?", "?"}

// Facility numbers $PUTMSG treats specially (bits 16-27 of a condition
// value).
const (
	facilitySystem = 0
	facilityRMS    = 1
)

// messageFor returns the message definition for condition value code,
// from the first place that has one (findMessage, imagemessages.go). A
// code that no place has gets the stand-in VMS 7.3 uses, with found
// false:
//
//	%FACILITY-S-NOMSG, Message number XXXXXXXX
//
// where FACILITY is the facility's name if it's one of the system's, and
// NONAME otherwise. A facility that only an image's message section
// names is NONAME here too: VMS 7.1 showed a number that the section
// doesn't have as %NONAME-E-NOMSG (testdata/msg214b's G05).
func (env *Environment) messageFor(code uint32) (m vmsdef.Message, found bool) {
	if m, ok := env.findMessage(code); ok {
		return m, true
	}

	// The system facility's message 0, in a severity other than
	// SS$_NORMAL's, is NONAME's: VMS 7.3 showed EXIT 0, 2, and 4 so
	// (testdata/dcl50).
	facility, ok := vmsdef.FacilityName(code >> 16 & 0xFFF)
	if !ok || code&0x0FFFFFF8 == 0 {
		facility = "NONAME"
	}

	return vmsdef.Message{Facility: facility, Ident: "NOMSG", Text: fmt.Sprintf("Message number %08X", code)}, false
}

// messageLine assembles one message line from its parts, as flags
// select them: "%FACILITY-S-IDENT, text", or any subset ("%SYSTEM-F-ACCVIO"
// with the text left out, just the text with the rest left out). prefix
// is the line's first character, "%" or "-". facility replaces the
// definition's facility name if it isn't empty.
func messageLine(code uint32, m vmsdef.Message, text string, flags uint32, prefix, facility string) string {
	if facility == "" {
		facility = m.Facility
	}

	var parts []string

	if flags&msgFacility != 0 {
		parts = append(parts, facility)
	}

	if flags&msgSeverity != 0 {
		parts = append(parts, severityLetters[code&7])
	}

	if flags&msgIdent != 0 {
		parts = append(parts, m.Ident)
	}

	head := ""
	if len(parts) > 0 {
		head = prefix + strings.Join(parts, "-")
	}

	switch {
	case flags&msgText == 0:
		return head
	case head == "":
		return text
	}

	return head + ", " + text
}

// serviceSysGetmsg is SYS$GETMSG:
//
//	SYS$GETMSG msgid ,msglen ,bufadr ,[flags] ,[outadr]
//
// It stores the message for condition value msgid in the buffer bufadr
// describes, with the parts flags selects (0 or omitted: all of them),
// and its length at msglen (a word). The text isn't formatted: its $FAO
// directives are left for the caller to fill in. If outadr isn't 0, four
// bytes are stored there: 0, the number of $FAO parameters the text
// takes, the message's user value (what its source gave with
// /USER_VALUE), and 0.
//
// It returns SS$_BUFFEROVF if the line didn't fit (it's truncated),
// SS$_MSGNOTFND (a success) with a stand-in line for a code there's no
// message for (see messageFor), SS$_INSFARG for fewer than three
// arguments, and SS$_ACCVIO for an argument it can't access.
func serviceSysGetmsg(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) < 3 {
		return ssInsfArg, nil
	}

	msgid, msglen, bufadr := argv[0], argv[1], argv[2]
	flags, outadr := optArg(argv, 3)&0xF, optArg(argv, 4)

	// With no flags of its own, the caller is given the fields of the
	// process's message mask, which may be none of them: after SET
	// MESSAGE with all four off, VMS 7.1 returned a length of 0
	// (testdata/msg214b's Q06).
	if flags == 0 {
		flags = env.MessageMask()
	}

	m, found := env.messageFor(msgid)
	line := messageLine(msgid, m, m.Text, flags, "%", "")

	n, truncated, err := storeDescriptor(env, bufadr, line)
	if err != nil {
		return ssAccVio, nil
	}

	if err := env.mem.StoreWord(env.cpu, msglen, n); err != nil {
		return ssAccVio, nil
	}

	if outadr != 0 {
		out := uint32(m.FAOCount&0xFF)<<8 | uint32(m.UserValue&0xFF)<<16

		if err := env.mem.StoreLongword(env.cpu, outadr, out); err != nil {
			return ssAccVio, nil
		}
	}

	switch {
	case truncated:
		return ssBufferOvf, nil
	case !found:
		return ssMsgNotFnd, nil
	}

	return ssNormal, nil
}

// putmsgCall is the progress of one $PUTMSG with an action routine,
// kept while the routine runs (see serviceSysPutmsg). fp identifies the
// call: it's the frame pointer of the SYS$PUTMSG stub's frame, which is
// the same each time the stub's XFC runs.
type putmsgCall struct {
	fp uint32

	// lines are the formatted message lines, and next the one whose
	// action routine is running; cond is the vector's first condition,
	// whose severity decides where they go (putMessage).
	lines []string
	next  int
	cond  uint32

	// sp is where $PUTMSG put the routine's argument list, and savedSP
	// the stack pointer before that, restored when the routine returns.
	sp, savedSP uint32
}

// serviceSysPutmsg is SYS$PUTMSG:
//
//	SYS$PUTMSG msgvec ,[actrtn] ,[facnam] ,[actprm]
//
// It formats each message in the message vector msgvec (see
// parseMessageVector) and writes the lines to the terminal, the first
// starting "%" and the rest "-". facnam (a descriptor) replaces the
// first message's facility name.
//
// With an action routine actrtn, each line is first passed to it,
// before it's written: the routine is called with a descriptor of the
// line and actprm, and the line is written only if the low bit of the
// R0 it returns is set. This uses the same mechanism as $EXIT's exit
// handlers: $PUTMSG puts the routine's argument list, the descriptor,
// and the text on the stack, and returns a *CallRequest. The engine calls
// the routine with $PUTMSG's own XFC as its return address, so when the
// routine returns, this service runs again; it recognizes the call in
// progress (putmsgCall, matched by frame pointer and stack pointer),
// writes the line if R0 says so, removes what it put on the stack, and
// goes on to the next line.
//
// It returns SS$_NORMAL, or SS$_ACCVIO if the vector can't be read or
// the stack can't be written.
func serviceSysPutmsg(env *Environment, argv []uint32) (uint32, error) {
	c := env.cpu
	actrtn := optArg(argv, 1)
	p := env.Process

	// A routine returning to an existing call?
	var call *putmsgCall

	if n := len(p.putmsg); n > 0 {
		top := p.putmsg[n-1]
		if top.fp == c.GPR(registers.FP) && top.sp == c.GPR(registers.SP) {
			call = top

			if c.GPR(registers.R0)&1 != 0 {
				env.putMessage(call.cond, call.lines[call.next:call.next+1])
			}

			c.SetGPR(registers.SP, call.savedSP)

			call.next++
		}
	}

	if call == nil {
		lines, st := env.parseMessageVector(optArg(argv, 0), optArg(argv, 2))
		if st != 0 {
			return st, nil
		}

		// The first condition's severity decides where the lines go
		// (msgout.go); the vector was readable, so it's there.
		cond, _ := env.mem.LoadLongword(c, optArg(argv, 0)+4)

		if actrtn == 0 {
			env.putMessage(cond, lines)

			return ssNormal, nil
		}

		call = &putmsgCall{fp: c.GPR(registers.FP), lines: lines, cond: cond}
		p.putmsg = append(p.putmsg, call)
	}

	if call.next >= len(call.lines) {
		p.putmsg = p.putmsg[:len(p.putmsg)-1]

		return ssNormal, nil
	}

	// Lay out, below SP: the argument list (a count, the descriptor's
	// address, and actprm unless it was omitted), the descriptor, and
	// the text, rounded up to a longword.
	line := call.lines[call.next]
	argc := uint32(2)

	if len(argv) < 4 {
		argc = 1
	}

	call.savedSP = c.GPR(registers.SP)
	sp := call.savedSP - (12 + 8 + (uint32(len(line))+3)&^3)
	desc, text := sp+12, sp+20

	stored := env.mem.StoreLongword(c, sp, argc) == nil &&
		env.mem.StoreLongword(c, sp+4, desc) == nil &&
		env.mem.StoreLongword(c, sp+8, optArg(argv, 3)) == nil &&
		env.mem.StoreLongword(c, desc, uint32(len(line))|dscTextStatic) == nil &&
		env.mem.StoreLongword(c, desc+4, text) == nil &&
		storeString(env, line, text, len(line)) == nil

	if !stored {
		p.putmsg = p.putmsg[:len(p.putmsg)-1]

		return ssAccVio, nil
	}

	c.SetGPR(registers.SP, sp)
	call.sp = sp

	return 0, &CallRequest{Routine: actrtn, ArgList: sp}
}

// dscTextStatic is a string descriptor's second word for a fixed-length
// ("static") text string: type DSC$K_DTYPE_T (14) and class DSC$K_CLASS_S
// (1), in the descriptor's first longword's high bytes.
const dscTextStatic = 14<<16 | 1<<24

// parseMessageVector reads the message vector at msgvec and returns its
// formatted lines (0), or SS$_ACCVIO if it can't be read.
//
// The vector's first longword holds the number of longwords after it
// (low word), and the default message flags (bits 16-19; 0 means all).
// Then come the messages, each a condition value followed by what its
// facility says:
//
//   - A SYSTEM message (facility 0): as many $FAO parameters as its text
//     takes (none for most; four for SS$_ACCVIO). So the longword after a
//     parameterless one is the next message.
//   - An RMS message (facility 1): one longword, the "status value" (STV)
//     that RMS returns alongside its status. If the text takes a
//     parameter, the STV is it; otherwise a nonzero STV is a SYSTEM
//     condition value explaining the RMS one, written as a message of its
//     own.
//   - Any other facility: a longword whose low word is the number of $FAO
//     parameters that follow, and whose high word, if not 0, is new
//     message flags for this and the remaining messages.
//
// If a message's text can't be formatted (a parameter missing from the
// vector, or a string parameter that can't be read), its text is written
// unformatted, as the manual says ("FAO parameters ... do not appear").
func (env *Environment) parseMessageVector(msgvec, facnam uint32) ([]string, uint32) {
	if msgvec == 0 {
		return nil, ssAccVio
	}

	head, err := env.mem.LoadLongword(env.cpu, msgvec)
	if err != nil {
		return nil, ssAccVio
	}

	// A vector with no flags of its own is written with the fields of
	// the process's message mask (messagemask.go).
	count, flags := int(head&0xFFFF), head>>16&0xF
	if flags == 0 {
		flags = env.MessageMask()
	}

	facility := ""

	if facnam != 0 {
		name, _, err := strGet(env, facnam, maxFAOOutput)
		if err != nil {
			return nil, ssAccVio
		}

		facility = name
	}

	vec := make([]uint32, count)

	for i := range vec {
		if vec[i], err = env.mem.LoadLongword(env.cpu, msgvec+uint32(4*(i+1))); err != nil {
			return nil, ssAccVio
		}
	}

	// What follows the vector in the caller's memory, for a text that
	// takes more arguments than the vector holds (formatMessageVector).
	end := msgvec + uint32(4*(count+1))
	beyond := func(k int) (uint32, bool) {
		if k < 0 || k >= maxFAOParameters {
			return 0, false
		}

		v, err := env.mem.LoadLongword(env.cpu, end+uint32(4*k))

		return v, err == nil
	}

	return env.formatMessageVector(vec, nil, beyond, flags, facility), 0
}

// formatMessageVector formats the messages in vec, a message vector
// without its leading count longword (see parseMessageVector for its
// layout), with message flags flags. facility, if not empty, replaces
// the first message's facility name.
//
// tail is what follows the vector in memory, for a caller that knows:
// the last message's $FAO parameters may run on into it. VMS's $PUTMSG
// hands $FAOL a pointer into the vector, so a text that wants more
// parameters than the vector has left simply reads on. The catch-all
// condition handler (condition.go) relies on this: it formats a signal
// array without its PC and PSL, as VMS's does, and the system exception
// messages (SS$_ACCVIO, ...) pick the PC and PSL up from here.
//
// beyond reads the longwords that follow the vector and its tail in the
// caller's memory, the first being number 0, and reports whether it
// could. $PUTMSG gives one, so that a message of a facility other than
// SYSTEM and RMS has the arguments that its text asks for however many
// its FAO count says (see otherFacility below). With nil, a missing
// parameter leaves the text unformatted.
func (env *Environment) formatMessageVector(vec, tail []uint32, beyond func(int) (uint32, bool), flags uint32, facility string) []string {
	var lines []string

	first := true // no message has been formatted yet

	// add formats one message and appends its line. params are its $FAO
	// parameters, and more, if not nil, gives those after the last of
	// params.
	add := func(code uint32, params []uint32, more func(int) (uint32, bool)) {
		m, _ := env.messageFor(code)

		text, st := env.formatFAO(m.Text, func(i int) (uint32, bool) {
			if i < len(params) {
				return params[i], true
			}

			if more != nil {
				return more(i - len(params))
			}

			return 0, false
		})
		if st != 0 {
			text = m.Text
		}

		// A line after the first begins with "-" only beside its
		// facility's name. With the facility off it begins with "%" as
		// the first does: VMS 7.1 wrote "%E-FNF, file not found" under
		// "%W-SEARCHFAIL, ..." (testdata/msg214b's Q01).
		prefix := "-"
		if first || flags&msgFacility == 0 {
			prefix = "%"
		}

		first = false

		// A message of which the flags select nothing is not written:
		// with all four fields off, VMS 7.1 wrote no line (Q06).
		line := capitalizeTextAlone(messageLine(code, m, text, flags, prefix, facility), flags)
		if line != "" {
			lines = append(lines, line)
		}

		facility = "" // facnam is only for the first message
	}

	// take returns the next n longwords of the vector (fewer at its end).
	i := 0
	take := func(n int) []uint32 {
		n = min(max(n, 0), len(vec)-i)
		out := vec[i : i+n]
		i += n

		return out
	}

	// params is take for a message's $FAO parameters, which, at the end
	// of the vector, run on into tail (see above).
	params := func(n int) []uint32 {
		out := take(n)
		if short := n - len(out); short > 0 && i == len(vec) && tail != nil {
			out = append(append([]uint32(nil), out...), tail[:min(short, len(tail))]...)

			// A system message with too little to show runs on past the
			// signal array, into the stack: LIB$SIGNAL of a bare SS$_ACCVIO
			// has its PC and PSL as the reason mask and address, and
			// whatever is there as the rest (the LIB$ manual's examples).
			// govax shows zeros there.
			out = append(out, make([]uint32, n-len(out))...)
		}

		return out
	}

	for i < len(vec) {
		code := take(1)[0]

		// A zero condition value after the first message is passed over, as
		// VMS 7.1's $PUTMSG passed over the two zero longwords FORRTL's
		// conditions carry where an RMS status and value go when there are
		// none (testdata/for80, round 1's run 3). As the first message it's
		// shown, NOMSG (testdata/dcl50's EXIT 0).
		if code == 0 && !first {
			continue
		}

		m, _ := env.messageFor(code)

		switch code >> 16 & 0xFFF {
		case facilitySystem:
			add(code, params(m.FAOCount), nil)

		case facilityRMS:
			stv := take(1)

			switch {
			case m.FAOCount > 0:
				add(code, stv, nil)
			case len(stv) == 1 && code == rmsFileNotFound && stv[0] == ssNoSuchFile:
				add(code, nil, nil)
			case len(stv) == 1 && stv[0] != 0:
				add(code, nil, nil)
				add(stv[0], nil, nil)
			default:
				add(code, nil, nil)
			}

		default:
			// Another facility's message. With no longword after it,
			// the vector gives it no arguments, and its text is shown
			// as it is written: VMS 7.1 showed "with !AS and !UL" for
			// such a vector and for a signal of the value alone
			// (testdata/msg214b's P02 and S01).
			w := take(1)
			if len(w) == 0 {
				add(code, nil, nil)

				break
			}

			if options := w[0] >> 16 & 0xF; options != 0 {
				flags = options
			}

			// The longword's low word is the FAO count: how many
			// longwords of the vector are this message's, so where the
			// next message is. It doesn't limit what the text may take.
			// $PUTMSG hands $FAOL the address of the first argument,
			// and a text that takes more than the count reads on, into
			// the rest of the vector and past its end: VMS 7.1 printed
			// both arguments of a text that takes two with a count of
			// 0, 1, 2, and 3 (P02).
			rest := vec[i:]
			take(int(w[0] & 0xFFFF))

			add(code, rest, func(k int) (uint32, bool) {
				if k < len(tail) {
					return tail[k], true
				}

				if beyond != nil {
					return beyond(k - len(tail))
				}

				return 0, false
			})
		}
	}

	return lines
}

// maxFAOParameters limits how far past a message vector's end $PUTMSG
// reads for a text's $FAO parameters. No text takes more: a message's
// text is 255 characters at most, and a directive is two characters at
// least.
const maxFAOParameters = 128

// capitalizeTextAlone makes the first letter of a message line a capital
// when the flags select the text alone, as VMS 7.1's $PUTMSG does for
// each line that it writes: "The second message, ..." and, for the two
// lines of a file error, "Error searching for ..." and "File not found"
// (testdata/msg214b's P03 and Q05). $GETMSG returns the text as it is
// written.
func capitalizeTextAlone(line string, flags uint32) string {
	if flags&(msgFacility|msgSeverity|msgIdent) != 0 || line == "" {
		return line
	}

	if c := line[0]; c >= 'a' && c <= 'z' {
		return string(c-'a'+'A') + line[1:]
	}

	return line
}

// RMS$_FNF's usual status value, SS$_NOSUCHFILE, is one VMS 7.1 has but doesn't
// show, where it does under RMS$_DNF (testdata/lib58's values; testdata/dcl50's
// probe50f and testdata/for83's part B the messages). What it does with another
// value is unconfirmed, and it's shown as any status value is.
var rmsFileNotFound = vmsdef.Symbols["RMS$_FNF"]

// cancelPutmsgCalls is image rundown's $PUTMSG step: a $PUTMSG whose
// action routine never returned (it called $EXIT, say) is forgotten.
func (env *Environment) cancelPutmsgCalls() {
	env.Process.putmsg = nil
}

func registerMessageServices(t *ServiceTable) {
	t.Register("SYS$GETMSG", serviceSysGetmsg)
	t.Register("SYS$PUTMSG", serviceSysPutmsg)
}

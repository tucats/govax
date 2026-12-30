package dclshell

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// $STATUS, $SEVERITY, and ON (docs/planning/PHASE-50 - DCL command procedures.md,
// subtask 10), as the OpenVMS User's Manual describes them (13.8 to
// 13.15), with what VMS 7.3 showed in testdata/dcl50's probe.
//
// Each command a DCL command interpreter runs ends with a condition value:
// a longword whose low three bits are a severity (0 warning, 1 success, 2
// error, 3 informational, 4 severe), bits 3 to 27 the message and the
// facility that defined it, and bit 28 (STS$M_INHIB_MSG) a flag saying
// the message has already been shown. DCL keeps it in the reserved global
// symbol $STATUS, and its severity in $SEVERITY, both as strings:
//
//	$STATUS == "%X00030001"
//	$SEVERITY == "1"
//
// A command the console's grammar runs reports success with nil, and
// failure with a Go error (most often a vmserrors.VMSError). govax's
// status codes are its own, not VMS's, so ConditionValue turns an error
// into the condition value VMS has for the same message, found by name
// (CLI_IVVERB is CLI$_IVVERB, %X00038090), keeping govax's severity. A
// message with no VMS counterpart keeps govax's own code. Success is
// CLI$_NORMAL (%X00030001), DCL's own success status; a few commands
// leave $STATUS as it was when they succeed (13.15: SHOW SYMBOL, IF,
// CONTINUE), and some name the status themselves: @ (the procedure's
// exit status) and RUN (the image's).
//
// In a command procedure, DCL looks at each command's status. By default
// an error or severe error ends the procedure (13.8); ON chooses the
// severity that acts and the command run instead, once (13.9), and SET
// NOON turns the checking off (13.10). Each command level has its own
// (onAction); the terminal's never acts.

// stsInhibitMsg is STS$M_INHIB_MSG, bit 28 of a condition value: its
// message has already been shown, so nothing shows it again.
const stsInhibitMsg = 0x10000000

// cliMessageBase is the first of the CLI facility's own condition values,
// %X00038000: facility 3, with the bit that marks a message as the
// facility's own.
const cliMessageBase = 0x00038000

// imageStatus is the condition value that DCL keeps in $STATUS for an
// image that exited with status. It is the status itself unless bit 31 is
// set. VMS 7.1's DCL takes such a status for the negative of one of its
// own message numbers: $STATUS is %X00038000 with the status, negated
// and multiplied by four, set in it. So -1 is %X00038004, -2 %X00038008,
// %X80000000 %X00038000, and %X80000004 %XFFFFFFF0 (testdata/svc211's X
// cases, nine values with bit 31 set, and testdata/exit175's E11). The
// message that DCL shows when the image ends is still the image's own
// status's, unless that status has STS$M_INHIB_MSG set.
func imageStatus(status uint32) uint32 {
	if status&0x80000000 == 0 {
		return status
	}

	return cliMessageBase | (-status)<<2
}

// The condition values DCL gives a command: CLI$_NORMAL for one that
// succeeded, SS$_NORMAL for $STATUS before any command, and SS$_ABORT
// for a failure govax has no status for (a plain Go error).
var (
	CLINormal = vmsdef.LibrarySymbols["CLI$_NORMAL"]
	ssNormal  = vmsdef.Symbols["SS$_NORMAL"]
	ssAbort   = vmsdef.Symbols["SS$_ABORT"]
	rmsNormal = vmsdef.Symbols["RMS$_NORMAL"]
)

// conditionPrefixes are the prefixes of VMS's names for the condition
// values of govax's facilities (vmsdef's tables): a govax status whose
// message identifier is IVVERB, in the CLI facility, is CLI$_IVVERB.
var conditionPrefixes = map[uint32]string{
	vmserrors.SYSFacility:   "SS$_",
	vmserrors.RMSFacility:   "RMS$_",
	vmserrors.CLIFacility:   "CLI$_",
	vmserrors.DBGFacility:   "DBG$_",
	vmserrors.LIBFacility:   "LIB$_",
	vmserrors.MOUNTFacility: "MOUNT$_",
}

// VMSCondition returns VMS's condition value for status, a govax status
// code: the value of VMS's symbol for the same message, with govax's
// severity, or status itself if VMS has none.
func VMSCondition(status uint32) uint32 {
	prefix, ok := conditionPrefixes[(status&vmserrors.Facility)>>vmserrors.FacilityPosition]
	ident, named := vmserrors.MessageNames[status]

	if !ok || !named {
		return status
	}

	for _, table := range []map[string]uint32{vmsdef.Symbols, vmsdef.LibrarySymbols} {
		if v, found := table[prefix+ident]; found {
			return v&^vmserrors.Severity | status&vmserrors.Severity
		}
	}

	return status
}

// ConditionValue returns the condition value of err, a command's
// failure: a vmserrors.ConditionError's own, a VMSError's (VMSCondition), or SS$_ABORT
// for any other error. One whose message has been shown
// (vmserrors.InhibitMessage) has STS$M_INHIB_MSG set.
func ConditionValue(err error) uint32 {
	var (
		se vmserrors.ConditionError
		ve vmserrors.VMSError
		v  uint32
	)

	switch {
	case errors.As(err, &se):
		v = se.Status
	case errors.As(err, &ve):
		v = VMSCondition(ve.Status)
	default:
		v = ssAbort
	}

	if vmserrors.MessageInhibited(err) {
		v |= stsInhibitMsg
	}

	return v
}

// statusFailure returns the error for a command that failed with
// condition value v: a vmserrors.ConditionError, whose message is the
// system message file's text for the value (statusText), marked as shown when v has
// STS$M_INHIB_MSG set.
func (c *Interpreter) statusFailure(v uint32) error {
	err := vmserrors.ConditionError{Status: v, Text: c.statusText(v)}
	if v&stsInhibitMsg != 0 {
		return vmserrors.InhibitMessage(err)
	}

	return err
}

// statusText is the message for condition value v, without its leading
// "%": "SYSTEM-F-ABORT, abort", or, for a value the message file doesn't
// have, "NONAME-E-NOMSG, Message number 00000002", as VMS 7.3 showed for
// EXIT 2 (testdata/dcl50).
//
// The CLI facility's messages are shown as DCL's, as VMS shows them
// (VMS 7.3 showed IVVERB as %DCL-W-IVVERB after a subprocess ended with
// it, testdata/dcl50's round 5).
func (c *Interpreter) statusText(v uint32) string {
	text := messageText(v)
	if c.RTL != nil {
		text = strings.TrimPrefix(c.RTL.StatusText(v), "%")
	}

	if rest, ok := strings.CutPrefix(text, "CLI-"); ok {
		return "DCL-" + rest
	}

	return text
}

// messageText is the system message file's text for condition value v,
// as $GETMSG returns it (its FAO directives, if any, left as they are),
// without the leading "%": "SYSTEM-S-NORMAL, normal successful
// completion", or "NONAME-E-NOMSG, Message number 00000002" for a value
// the file doesn't have.
func messageText(v uint32) string {
	facility, severity, ident, text := messageParts(nil, v)

	return facility + "-" + severity + "-" + ident + ", " + text
}

// messageParts is the four components of condition value v's message,
// as $GETMSG returns them: the facility's name, the severity's letter,
// the identification, and the text. env is the process that asks, whose
// own places for messages are searched before the system's
// (Environment.FindMessage). With no process, nil, the message is the
// system's.
func messageParts(env *corevms.Environment, v uint32) (facility, severity, ident, text string) {
	severity = [8]string{"W", "S", "E", "I", "F", "?", "?", "?"}[v&vmserrors.Severity]

	if m, ok := env.FindMessage(v); ok {
		return m.Facility, severity, m.Ident, m.Text
	}

	facility, ok := vmsdef.FacilityName(v >> 16 & 0xFFF)
	if !ok || v&0x0FFFFFF8 == 0 {
		facility = "NONAME"
	}

	// The number is the whole value, STS$M_INHIB_MSG and all: VMS 7.1's
	// F$MESSAGE(%X106C8064) was "%DIFF-F-NOMSG, Message number 106C8064"
	// (testdata/dif116's N03).
	return facility, severity, "NOMSG", fmt.Sprintf("Message number %08X", v)
}

// commandStatus is what the command being dispatched says about
// $STATUS, besides its error: set when it names its status (value, and
// cause, the error behind it, if any), keep when, succeeding, it leaves
// $STATUS alone. handled says the command has acted on its status
// itself, by an /ERROR or /END_OF_FILE branch (dclfile.go), so the
// level's ON action isn't taken.
type commandStatus struct {
	set     bool
	value   uint32
	cause   error
	keep    bool
	handled bool
}

// Status returns $STATUS: the condition value of the last command that
// set it.
func (c *Interpreter) Status() uint32 { return c.status }

// setStatus sets $STATUS to v, and $SEVERITY to its severity: reserved
// global symbols, whose values are strings (VMS 7.3 showed
// $STATUS == "%X00030001" and $SEVERITY == "1"). cause is the error the
// status came from, nil for none: a procedure that ends with the status
// fails with it, so its message is govax's, arguments and all.
func (c *Interpreter) setStatus(v uint32, cause error) {
	c.status, c.statusErr = v, cause
	c.endStatus, c.endStatusErr = v, cause
	c.statusSet = true

	g := c.dclSymbols.globals()
	g["$STATUS"] = dclSymbol{name: "$STATUS", minLength: len("$STATUS"), value: fmt.Sprintf("%%X%08X", v), global: true}
	g["$SEVERITY"] = dclSymbol{name: "$SEVERITY", minLength: len("$SEVERITY"), value: strconv.Itoa(int(v & vmserrors.Severity)), global: true}
}

// SetCommandStatus says the command being dispatched ends with condition
// value v, whatever error it returns; cause is the error v came from, if
// any (setStatus).
func (c *Interpreter) SetCommandStatus(v uint32, cause error) {
	c.commandStatus = commandStatus{set: true, value: v, cause: cause}
}

// branchStatus says the command being dispatched ends with condition
// value v, which it has acted on already by going to its /ERROR or
// /END_OF_FILE label: $STATUS is v, and the level's ON action isn't
// taken, as the DCL Dictionary says of each such qualifier ("overrides
// any ON condition action specified"). The status a procedure that ends
// now ends with is CLI$_NORMAL (endStatus).
func (c *Interpreter) branchStatus(v uint32, cause error) {
	c.commandStatus = commandStatus{set: true, value: v, cause: cause, handled: true}
}

// keepStatus says the command being dispatched, if it succeeds, leaves
// $STATUS as it was (the User's Manual's 13.15: SHOW SYMBOL, IF, ...).
func (c *Interpreter) keepStatus() { c.commandStatus.keep = true }

// KeepCommandStatus is keepStatus for a utility command (dclcmd's
// Context.KeepStatus): an operator-assisted MOUNT a Ctrl/Y ended.
func (c *Interpreter) KeepCommandStatus() { c.keepStatus() }

// statusOf runs one command line (run) and sets $STATUS from what it
// did. Each line DispatchConsole reads goes through it, so a command
// inside another (IF's THEN, an alias) is part of the same command, and a
// procedure's commands, each a line of their own, set $STATUS one after
// another, before @ sets it last.
func (c *Interpreter) statusOf(run func() error) error {
	saved := c.commandStatus
	c.commandStatus = commandStatus{}

	err := run()

	cs := c.commandStatus
	c.commandStatus = saved

	switch {
	case cs.set:
		c.setStatus(cs.value, cs.cause)
		c.statusHandled = cs.handled
		c.ownStatus = cs.value

		// A branch is a success to the procedure: one that ends now
		// ends with CLI$_NORMAL, whatever $STATUS holds (VMS 7.3's EXIT
		// after an /END_OF_FILE branch gave %X10030001, testdata/
		// dcl50's F7).
		if cs.handled {
			c.endStatus, c.endStatusErr = CLINormal, nil
		}
	case err != nil:
		c.setStatus(ConditionValue(err), err)
		c.ownStatus = c.status
	case !cs.keep:
		c.setStatus(CLINormal, nil)
		c.ownStatus = c.status
	default:
		// The command succeeded and left $STATUS alone.
		c.ownStatus = ssNormal
	}

	return err
}

// DebuggerStatus runs one of the debugger's commands (run) at process 1,
// and sets $STATUS if the command ended the session's image: the status
// is that of the RUN command that began the session, which returned when
// the session opened. EXIT with the image still running leaves
// %X10028009, as VMS 7.1's did (testdata/dcl211's D01 and D04). A
// command that ends no image leaves $STATUS alone.
func (c *Interpreter) DebuggerStatus(run func() error) error {
	saved := c.commandStatus
	c.commandStatus = commandStatus{}

	err := run()

	cs := c.commandStatus
	c.commandStatus = saved

	if cs.set {
		c.setStatus(cs.value, cs.cause)
		c.ownStatus = cs.value
	}

	return err
}

// Severity ranks for ON: how bad a condition value's severity is, for
// comparing it with ON's. Success and informational statuses rank 0
// (never acted on).
const (
	rankNone = iota
	rankWarning
	rankError
	rankSevere
)

// severityRank returns v's severity's rank.
func severityRank(v uint32) int {
	switch v & vmserrors.Severity {
	case vmserrors.StatusWarning:
		return rankWarning
	case vmserrors.StatusError:
		return rankError
	case vmserrors.StatusSevere:
		return rankSevere
	}

	return rankNone
}

// onAction is a command level's error handling: what ON and SET [NO]ON
// set (the User's Manual, 13.9 to 13.12). The zero value is DCL's
// default: an error or a severe error ends the procedure.
type onAction struct {
	// rank and command are the last ON's: a status of rank or worse runs
	// command. command "" is the default action, EXIT at rankError.
	rank    int
	command string

	// off is SET NOON: no status is acted on, until SET ON or an ON.
	off bool

	// controlY is ON CONTROL_Y's command, "" for none: what a Ctrl/Y
	// during the procedure runs in place of the default (13.12).
	controlY string
}

// take returns what a command that ended with status v makes the level
// do: run command, or (exit) end the procedure, or nothing (act false).
// An ON's command is run only once: taking it puts the default action
// back (13.9.1).
func (a *onAction) take(v uint32) (command string, exit, act bool) {
	rank := severityRank(v)
	if a.off || rank == rankNone {
		return "", false, false
	}

	if a.command == "" {
		return "", true, rank >= rankError
	}

	if rank < a.rank {
		return "", false, false
	}

	command = a.command
	a.rank, a.command = 0, ""

	return command, false, true
}

// onKeywords are ON's conditions, and the rank each acts at; CONTROL_Y
// is rankNone.
var onKeywords = map[string]int{
	"WARNING":      rankWarning,
	"ERROR":        rankError,
	"SEVERE_ERROR": rankSevere,
	"CONTROL_Y":    rankNone,
}

// onCommand is ON condition THEN [$] command. In a command procedure it
// sets the level's action for statuses of the condition's severity or
// worse (and turns SET NOON's off), or, for CONTROL_Y, its Ctrl/Y
// action; at the terminal, where no status is acted on (13.10), it is
// accepted and does nothing. Without THEN it is CLI_NOTHEN, as DCL has
// it, and with nothing after THEN CLI_INSFPRM. A condition may be
// shortened to any prefix that names one; any other is CLI_ONERR, its
// segment the condition after a blank (VMS 7.3: " \ FOO\",
// testdata/dcl50's round 5; the prefix rule is unconfirmed).
func (c *Interpreter) onCommand(r *dcl.Result) error {
	word := strings.ToUpper(strings.TrimSpace(r.String("CONDITION")))

	condition := ""

	for k := range onKeywords {
		if word != "" && strings.HasPrefix(k, word) {
			if condition != "" {
				condition = ""

				break
			}

			condition = k
		}
	}

	if condition == "" {
		return vmserrors.NewSegment(vmserrors.CLI_ONERR, " "+word)
	}

	rank := onKeywords[condition]

	then, command := readCommandVerb(strings.TrimSpace(r.String("COMMAND")))
	if !strings.EqualFold(then, "THEN") {
		return vmserrors.New(vmserrors.CLI_NOTHEN)
	}

	command = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(command), "$"))
	if command == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	level := c.currentLevel()
	if level == nil {
		return nil
	}

	if condition == "CONTROL_Y" {
		level.on.controlY = command

		return nil
	}

	level.on.rank, level.on.command, level.on.off = rank, command, false

	return nil
}

// SetOn is SET ON (on true) and SET NOON: whether the current command
// procedure acts on the statuses of its commands (13.10). At the
// terminal it has no meaning, and does nothing.
func (c *Interpreter) SetOn(on bool) error {
	if level := c.currentLevel(); level != nil {
		level.on.off = !on
	}

	return nil
}

// ControlYAction is the current command level's ON CONTROL_Y command,
// "" for none.
func (c *Interpreter) ControlYAction() string {
	if level := c.currentLevel(); level != nil {
		return level.on.controlY
	}

	return ""
}

// exitCommand is EXIT [status] (Console.Exit): status is a DCL
// expression, whose integer value is the procedure's status. An empty
// one, as "EXIT 'P1'" is when P1 is "", gives none (VMS 7.3 kept $STATUS
// for it, testdata/dcl50).
func (c *Interpreter) exitCommand(r *dcl.Result) error {
	text := strings.TrimSpace(r.String("STATUS"))
	if text == "" {
		return c.Exit(nil)
	}

	v, err := evaluateDCLExpression(text, &c.dclSymbols, c)
	if err != nil {
		return err
	}

	status := uint32(v.Int())

	return c.Exit(&status)
}

// DCL's displays and the message mask.
//
// VMS writes nearly every message through $PUTMSG, which leaves out the
// fields that the process has turned off with SET MESSAGE. DCL's own
// messages and the utilities' are written so, and so are shaped: after
// SET MESSAGE/NOFACILITY, VMS 7.1 showed "%W-IVVERB, unrecognized command
// verb - check validity and spelling" (testdata/msg214b's Q01).
//
// govax's DCL and its Go commands put their messages together as text,
// with every field. Two functions take that text through the process's
// mask: FailureText, for a command's failure, and shapedMessage, for a
// line that Printf writes. Both leave the text as it is for a process
// that hasn't changed its mask.

// FailureText is the display of a command's failure, err: its message
// after "%", with the lines under it, ended by a newline, and with the
// fields of the process's message mask. It is empty when the mask shows
// no field at all.
func (c *Interpreter) FailureText(err error) string {
	return c.shapeMessage("%" + err.Error() + "\n")
}

// shapeMessage is block, lines of messages with every field, as the
// process's message mask shows them. With no process there is no mask,
// and block is returned as it is.
func (c *Interpreter) shapeMessage(block string) string {
	if c.RTL == nil {
		return block
	}

	return c.RTL.ShapeMessage(block)
}

// shapedMessage is what Printf writes for format and args when they are
// a message and the process's message mask leaves a field out: the text,
// and true. A format is a message's when it begins with "%%", a percent
// sign written as it is. For anything else, and for a process that shows
// all four fields, it returns false, and Printf writes as fmt does.
func (c *Interpreter) shapedMessage(format string, args []any) (string, bool) {
	if c.RTL == nil || !strings.HasPrefix(format, "%%") || c.RTL.MessageMask() == vmserrors.AllFields {
		return "", false
	}

	return c.RTL.ShapeMessage(fmt.Sprintf(format, args...)), true
}

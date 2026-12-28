package corevms

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// OPCOM per terminal (docs/planning/PHASE-150 - operators and users.md,
// Decision 7).
//
// # Operator terminals
//
// Any terminal can be an operator terminal: REPLY/ENABLE, typed at it by a
// user with OPER, makes it one for some operator classes (CENTRAL, TAPES,
// DISKS, ...), and REPLY/DISABLE takes classes away again. OPCOM keeps
// the classes each terminal is enabled for. The console starts enabled
// for every class but REPLY and SOFTWARE (the classes VMS 7.1's status
// message listed for it), and keeps what it has across a login, as it
// did on VMS 7.1 (the probe's A.11); any other terminal starts with none,
// and loses what it has when its session ends, since every one of them
// is a remote (SSH) line and the manual disables a remote operator at
// logout. A batch job has no terminal, so its REPLY/ENABLE does nothing.
//
// # OPCOM's messages
//
// A message from OPCOM names the classes it is for; it goes to every
// terminal enabled for any of them, as a broadcast of class OPCOM
// (broadcast.go), so a terminal's SET BROADCAST=NOOPCOM keeps it off that
// terminal. An answer to one terminal (REPLY/STATUS's, say) goes to that
// terminal alone. Each message is written under OPCOM's banner, as VMS 7.1
// wrote it:
//
//	%%%%%%%%%%%  OPCOM   6-DEC-2026 22:26:01.53  %%%%%%%%%%%
//	Message from user SYSTEM on SIMVAX
//	_SIMVAX$OPA0:, o05 a message for the operator
//
// with a BEL before the banner, on a row of its own, and a blank line
// after the last line (VMS 7.1 ended that line with a bare LF, then the
// broadcast's CR LF; govax's CR LF, CR LF looks the same). A system with
// no console terminal (a
// headless one) gives the console's messages to System.ConsoleLog
// instead, its standard output.
//
// # The operator log
//
// OPCOM also writes every message it sends, banner and all, to
// SYS$MANAGER:OPERATOR.LOG on the system volume (operatorLog). The log is
// begun, as a new version, by the first message after the system starts,
// and REPLY/LOG closes it and begins another; REPLY/NOLOG closes it and
// begins none. A message is written, and the file closed, as it is sent,
// so a crash loses none. A system with no system volume has no log.
//
// A version begun so opens with the records VMS's OPCOM writes when the
// system starts: "Logfile has been initialized by operator _NODE$OPA0:"
// and "Logfile is name", then the log's status message (VMS V7.1's
// console showed the three at boot; the author saw the first in VMS's
// file). VMS names the file NODE::name; govax leaves the node off, so
// that the name in the log is one RMS can open (the author's choice,
// DEVIATIONS.md's Phase 150 entry). VMS begins the log at boot; govax waits for a message, so that a
// run that sends none makes no version, and writes those records to the
// file alone. A multiuser system's shutdown (OperatorShutdown) sends
// VMS's last messages, which close the log; single-user govax's end
// closes it quietly (CloseOperatorLog).

// Operator classes by bit (OPC$M_NM_).
const (
	opcClassCentral  uint32 = 1 << 0
	opcClassPrinter  uint32 = 1 << 1
	opcClassDisks    uint32 = 1 << 3
	opcClassDevices  uint32 = 1 << 4
	opcClassSecurity uint32 = 1 << 8
	opcClassReply    uint32 = 1 << 9
	opcClassSoftware uint32 = 1 << 10
)

// defaultOperatorClasses are the classes the console starts enabled for,
// and those REPLY/ENABLE enables with no keyword: every class but REPLY
// and SOFTWARE, which VMS 7.1's status message never listed.
const defaultOperatorClasses = allOperatorClasses &^ (opcClassReply | opcClassSoftware)

// operatorLogSpec is the operator log's file.
const operatorLogSpec = "SYS$MANAGER:OPERATOR.LOG"

// illegalRequest is OPCOM's answer to an operator function the operator
// may not use (no OPER, or SECURITY for the class): the probe's O04.
const illegalRequest = "An illegal operator request was made"

// noSuchRequest is OPCOM's answer to REPLY/TO, /PENDING, or /ABORT of a
// request that isn't outstanding (testdata/mu151, case O04).
const noSuchRequest = "No such request"

// operatorState is OPCOM's state: the classes each operator terminal is
// enabled for, the outstanding requests, and the log. It's system state,
// so INIT, VMINIT, and ZERO start afresh.
type operatorState struct {
	// console is the console's classes; units the other terminals', by
	// device name ("TTA1"), each one enabled for some class.
	console uint32
	units   map[string]uint32

	requests    []*operatorRequest
	nextRequest uint32

	log operatorLog
}

// takeNumber is the next request's number, taken: a request no operator
// covers takes one too, as VMS 7.1's did (testdata/mu151's cases O05 and
// O07: requests 1 and 2).
func (o *operatorState) takeNumber() uint32 {
	n := o.nextRequest
	o.nextRequest++

	return n
}

// operatorLog is the operator log file's state.
type operatorLog struct {
	// off is REPLY/NOLOG's: no log until a REPLY/LOG.
	off bool

	// name is the version being written, as rms names it, or "" when
	// none is begun.
	name string

	// classes are the log's own operator classes, which its status
	// message lists.
	classes uint32
}

// newOperatorState returns OPCOM as it starts: the console enabled for
// the default classes, no other operator terminal, no requests, the log
// not yet begun.
func newOperatorState() *operatorState {
	return &operatorState{
		console: defaultOperatorClasses, units: map[string]uint32{}, nextRequest: 1,
		log: operatorLog{classes: defaultOperatorClasses},
	}
}

// OperatorClassMask is the mask of the operator classes names (keywords
// of REPLY/ENABLE or REQUEST/TO, any case, each a class's name or a
// unique beginning of one). bad is the first that names no class, "" if
// none.
func OperatorClassMask(names []string) (mask uint32, bad string) {
	for _, name := range names {
		w := strings.ToUpper(strings.TrimSpace(name))
		if w == "" {
			continue
		}

		bit := -1

		for i, class := range operatorClasses {
			if class == w {
				bit = i

				break
			}

			if strings.HasPrefix(class, w) {
				if bit >= 0 {
					return 0, w // ambiguous
				}

				bit = i
			}
		}

		if bit < 0 {
			return 0, w
		}

		mask |= 1 << bit
	}

	return mask, ""
}

// operatorClassesAt are the classes the terminal device (a device name
// with no underscore or colon) is enabled for.
func (sys *System) operatorClassesAt(device string) uint32 {
	if device == sys.ConsoleDevice() {
		return sys.Operator.console
	}

	return sys.Operator.units[device]
}

// setOperatorClassesAt makes mask the classes device is enabled for.
func (sys *System) setOperatorClassesAt(device string, mask uint32) {
	opr := sys.Operator

	switch {
	case device == sys.ConsoleDevice():
		opr.console = mask
	case mask == 0:
		delete(opr.units, device)
	default:
		opr.units[device] = mask
	}
}

// endOperator disables t's terminal as an operator terminal at its
// session's end (this file's opening comment), unless it is the console.
func (sys *System) endOperator(t *Terminal) {
	if t != nil && t.device != sys.ConsoleDevice() {
		delete(sys.Operator.units, t.device)
	}
}

// operatorCovered reports whether some operator terminal is enabled for
// any of classes.
func (sys *System) operatorCovered(classes uint32) bool {
	opr := sys.Operator
	if opr.console&classes != 0 {
		return true
	}

	for _, m := range opr.units {
		if m&classes != 0 {
			return true
		}
	}

	return false
}

// operatorConsoleTerminal is the console's Terminal: the one in the
// System's table under the console's device, or else process 1's own when
// process 1 isn't a multiuser job controller (single-user govax's
// console). Nil for a multiuser system with no console session: a
// headless one.
func (sys *System) operatorConsoleTerminal() *Terminal {
	if t := sys.ConsoleTerminal(); t != nil {
		return t
	}

	if jc := sys.jobController(); jc != nil && !jc.IsJobController() {
		return jc.terminal
	}

	return nil
}

// operatorName is env's terminal as OPCOM names an operator,
// "_NODE$OPA0:".
func (env *Environment) operatorName() string {
	return "_" + env.NodeName + "$" + env.ownTerminalDevice() + ":"
}

// opcomBanner is OPCOM's banner, stamped with the time now.
func (env *Environment) opcomBanner() string {
	stamp, _ := formatVMSTime(env.Clock(), false)

	return "%%%%%%%%%%%  OPCOM  " + stamp + "  %%%%%%%%%%%"
}

// opcomTimeOfDay is the time now as OPCOM's replies give it,
// "hh:mm:ss.cc".
func (env *Environment) opcomTimeOfDay() string {
	stamp, _ := formatVMSTime(env.Clock(), true)

	return stamp
}

// opcomSend sends an OPCOM message, lines under the banner, to every
// operator terminal enabled for any of classes, and to also, when not
// nil (an answer to that terminal), each once; and writes it to the
// operator log. It reports whether some operator terminal was enabled
// for the classes.
func (env *Environment) opcomSend(classes uint32, also *Terminal, lines ...string) (covered bool) {
	return env.opcomSendLogged(classes, also, lines, lines)
}

// opcomSendLogged is opcomSend, the operator log given logLines in place
// of lines: what only the log, the host user's, may hold (a container's
// host path).
func (env *Environment) opcomSendLogged(classes uint32, also *Terminal, lines, logLines []string) (covered bool) {
	// What a message says is often a user's to choose (see opcomLines).
	lines, logLines = opcomLines(lines), opcomLines(logLines)

	sys := env.System
	opr := sys.Operator
	banner := env.opcomBanner()
	text := "\a" + banner + "\n" + strings.Join(lines, "\n") + "\n\n"
	sent := map[*Terminal]bool{}

	send := func(t *Terminal) {
		if t != nil && !sent[t] {
			sent[t] = true
			sys.notice(t, text, BroadcastOPCOM)
		}
	}

	if opr.console&classes != 0 {
		covered = true

		if t := sys.operatorConsoleTerminal(); t != nil {
			send(t)
		} else if t := sys.idleConsoleTerminal(); t != nil {
			send(t)
		} else if sys.ConsoleLog != nil {
			sys.ConsoleLog("OPCOM " + strings.Join(lines, "\n    "))
		}
	}

	for _, device := range slices.Sorted(maps.Keys(opr.units)) {
		if opr.units[device]&classes != 0 {
			covered = true

			send(sys.Terminal(device))
		}
	}

	send(also)
	env.writeOperatorLog(banner, logLines)

	return covered
}

// opcomLines are a message's lines as OPCOM sends and logs them: each
// line of lines by itself (a sender may give several in one string, with
// line feeds between), its control characters replaced.
//
// Much of what a message says is a user's to choose, with no privilege:
// the text of a request ($SNDOPR, the REQUEST command), a MOUNT command's
// comment, a process's name or a file's in a security alarm. The
// operators' terminals are other people's, and the console is a terminal
// of the host, or on a headless system the log that the host's tools
// read. So nothing in a message may command a terminal (an escape
// sequence, which could clear the screen, or redraw it as a message that
// OPCOM never sent) or begin a line of the log (docs/SECURITY.md,
// finding S6-1). A line feed stays a line break, after which a headless
// system's log indents. A carriage return before one, or at a line's
// end, is dropped. A tab becomes a space, and every other control
// character "?": the C0 set, DEL, and the C1 set, where a terminal that
// takes 8-bit controls reads 9B as ESC [.
//
// Unconfirmed against VMS, whose OPCOM may send the characters as they
// are (docs/DEVIATIONS.md).
func opcomLines(lines []string) []string {
	out := make([]string, 0, len(lines))

	for _, text := range lines {
		for _, line := range strings.Split(text, "\n") {
			out = append(out, opcomLine(strings.TrimSuffix(line, "\r")))
		}
	}

	return out
}

// opcomLine is one line of a message, its control characters replaced
// (opcomLines). The text is bytes in the terminal's character set, not
// UTF-8, so the look is at each byte.
func opcomLine(line string) string {
	clean := func(c byte) bool { return c >= ' ' && c != 0x7F && (c < 0x80 || c > 0x9F) }

	if !strings.ContainsFunc(line, func(r rune) bool { return r > 0x7E || r < ' ' }) {
		return line
	}

	b := []byte(line)

	for i, c := range b {
		switch {
		case c == '\t':
			b[i] = ' '
		case !clean(c):
			b[i] = '?'
		}
	}

	return string(b)
}

// operatorStatusLines are the status message for the operator called
// name, enabled for mask: the classes' names, separated by ", " and
// wrapped so that no line passes 79 columns, as VMS 7.1 wrapped them.
func operatorStatusLines(name string, mask uint32) []string {
	lines := []string{"Operator status for operator " + name}

	var names []string

	for i, class := range operatorClasses {
		if mask&(1<<i) != 0 {
			names = append(names, class)
		}
	}

	line := ""

	for i, class := range names {
		word := class
		if i < len(names)-1 {
			word += ","
		}

		switch {
		case line == "":
			line = word
		case len(line)+1+len(word) <= 79:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines
}

// operatorLogSession is the rms session the operator log is written
// through: process 1's. Nil when it has none.
func (sys *System) operatorLogSession() *rms.Session {
	if jc := sys.jobController(); jc != nil {
		return jc.Session
	}

	return nil
}

// writeOperatorLog writes a message, the banner and its lines, to the
// operator log: beginning a new version first if none is begun, unless
// REPLY/NOLOG turned the log off. A log that can't be written (no system
// volume) is left unwritten.
func (env *Environment) writeOperatorLog(banner string, lines []string) {
	lg := &env.System.Operator.log
	if lg.off {
		return
	}

	if lg.name == "" {
		if !env.beginOperatorLog() {
			return
		}

		// The records a version begins with, as at VMS's boot.
		sys := env.System
		operator := "_" + env.NodeName + "$" + sys.ConsoleDevice() + ":"

		env.System.appendOperatorLog(banner, "Logfile has been initialized by operator "+operator, "Logfile is "+lg.name)
		env.System.appendOperatorLog(banner, operatorStatusLines(lg.name, lg.classes)...)
	}

	env.System.appendOperatorLog(banner, lines...)
}

// appendOperatorLog writes a message, the banner and its lines, to the
// end of the operator log's version being written, and closes the file.
func (sys *System) appendOperatorLog(banner string, lines ...string) {
	lg := &sys.Operator.log

	s := sys.operatorLogSession()
	if s == nil || lg.name == "" {
		return
	}

	loc, err := s.Locate(lg.name, false)
	if err != nil || loc.Host {
		return
	}

	f, err := s.OpenDCLFile(loc, rms.DCLAccess{Append: true, ShareRead: true})
	if err != nil {
		return
	}

	f.Put([]byte(banner))

	for _, line := range lines {
		f.Put([]byte(line))
	}

	_ = f.Close()
}

// OperatorShutdown is OPCOM's part of a multiuser system's shutdown, as
// VMS V7.1's SHUTDOWN showed it at the console (testdata/tt143's log):
// from SYSTEM, process 1, to the operators and the log, "Message from
// user SYSTEM on NODE" and "_NODE$OPA0:, NODE shutdown was requested by
// the operator."; then the log closed, "Logfile was closed by operator
// _NODE$OPA0:" and "Logfile was name", and kept no more; then, at
// the console, if it is an operator terminal, "Operator _NODE$OPA0: has
// been disabled, username SYSTEM". A log not yet begun is begun by the
// first message, so every shutdown leaves its records, as VMS's does.
func (sys *System) OperatorShutdown() {
	env := sys.jobController()
	if env == nil {
		return
	}

	lg := &sys.Operator.log
	operator := "_" + env.NodeName + "$" + sys.ConsoleDevice() + ":"

	// A SHUTDOWN NODE's countdown has said so already, as its own
	// process (nodeshutdown.go's ShutdownMessages).
	if !sys.nodeShutdown.requested {
		env.opcomSend(opcClassCentral, nil, "Message "+env.requesterLine(),
			operator+", "+env.NodeName+" shutdown was requested by the operator.")
	}

	if lg.name != "" {
		env.opcomSend(opcClassCentral, nil, "Logfile was closed by operator "+operator, "Logfile was "+lg.name)
	}

	lg.name, lg.off = "", true

	if sys.Operator.console != 0 {
		sys.Operator.console = 0
		env.opcomSend(0, sys.operatorConsoleTerminal(),
			fmt.Sprintf("Operator %s has been disabled, username %s", operator, env.Process.Username))
	}
}

// CloseOperatorLog closes the operator log as single-user govax ends: a
// version begun gets the record VMS's shutdown ends one with, "Logfile
// was closed by operator _NODE$OPA0:" and "Logfile was name", in the
// file alone, since no operator is told of the end of single-user govax.
func (sys *System) CloseOperatorLog() {
	env := sys.jobController()
	lg := &sys.Operator.log

	if env == nil || lg.name == "" {
		return
	}

	operator := "_" + env.NodeName + "$" + sys.ConsoleDevice() + ":"

	sys.appendOperatorLog(env.opcomBanner(), "Logfile was closed by operator "+operator, "Logfile was "+lg.name)
	lg.name, lg.off = "", true
}

// beginOperatorLog begins a new version of the operator log, and reports
// whether it could: not for a system whose SYS$MANAGER is no directory of
// a volume.
func (env *Environment) beginOperatorLog() bool {
	lg := &env.System.Operator.log

	s := env.System.operatorLogSession()
	if s == nil {
		return false
	}

	loc, err := s.Locate(operatorLogSpec, false)
	if err != nil || loc.Host {
		return false
	}

	f, err := s.OpenDCLFile(loc, rms.DCLAccess{Write: true, ShareRead: true, Variable: true})
	if err != nil {
		return false
	}

	lg.name = f.Name
	_ = f.Close()

	return true
}

// newOperatorLog is REPLY/LOG (begin) or REPLY/NOLOG (!begin), and
// $SNDOPR's OPC$_RQ_LOGI, by the operator at env's terminal: the log
// being written is closed, with OPCOM's two lines about it, and, for
// REPLY/LOG, a new version begun, with A.11's two messages, the second
// the log's status. The messages go to the operators enabled for CENTRAL
// and to the operator's own terminal (to, nil for none).
func (env *Environment) newOperatorLog(begin bool, to *Terminal) {
	lg := &env.System.Operator.log
	operator := env.operatorName()

	if lg.name != "" {
		env.opcomSend(opcClassCentral, to, "Logfile was closed by operator "+operator, "Logfile was "+lg.name)
	}

	lg.name = ""
	lg.off = !begin

	if !begin {
		return
	}

	if !env.beginOperatorLog() {
		// No log can be kept: the system has no system volume (govax's
		// message; VMS has no such case).
		lg.off = true
		env.opcomSend(opcClassCentral, to, "Logfile could not be initialized by operator "+operator)

		return
	}

	env.opcomSend(opcClassCentral, to, "Logfile has been initialized by operator "+operator, "Logfile is "+lg.name)
	env.opcomSend(opcClassCentral, to, operatorStatusLines(lg.name, lg.classes)...)
}

// operatorEnable enables (or, !enable, disables) the terminal device for
// the classes mask, and answers at the terminal t (nil for none): with
// the status message, the classes it now has; when it becomes an
// operator terminal, "Operator ... has been enabled" first; and when it
// stops being one, "Operator ... has been disabled" alone (the manual's
// REPLY/DISABLE, in the words VMS 7.1 used when the console became an
// operator at boot; unconfirmed for REPLY/DISABLE).
func (env *Environment) operatorEnable(device string, t *Terminal, enable bool, mask uint32) {
	sys := env.System
	old := sys.operatorClassesAt(device)

	now := old &^ mask
	if enable {
		now = old | mask
	}

	sys.setOperatorClassesAt(device, now)

	name := "_" + env.NodeName + "$" + device + ":"

	switch {
	case now == 0 && old != 0:
		env.opcomSend(0, t, fmt.Sprintf("Operator %s has been disabled, username %s", name, env.Process.Username))
	case now != 0 && old == 0:
		env.opcomSend(0, t, fmt.Sprintf("Operator %s has been enabled, username %s", name, env.Process.Username))

		fallthrough
	default:
		env.opcomSend(0, t, operatorStatusLines(name, now)...)
	}
}

package corevms

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// Broadcasts (docs/planning/PHASE-150 - operators and users.md, Decisions
// 1 to 5).
//
// A broadcast is a message written to a terminal *through* whatever the
// terminal is doing: a SHUTDOWN warning, REPLY's message from the
// operator, OPCOM's message to an operator terminal, the notice that a
// batch job has ended. On VMS each of them is $BRKTHRU, which writes the
// message to each terminal it is for with IO$_WRITEVBLK and three
// modifiers (VSI's $BRKTHRU page):
//
//   - IO$M_BREAKTHRU: a read in progress doesn't hold the write back;
//   - IO$M_CANCTRLO: Ctrl/O, if it is on, is turned off first, so the
//     message is seen;
//   - IO$M_REFRESH (unless the caller asks BRK$M_NOREFRESH): after the
//     message, the prompt and what has been typed of the line are written
//     again, so that the user can go on typing.
//
// govax's driven terminal (driven.go, outq.go) has the three, so a
// broadcast is a driver write with all three (breakThrough). A terminal
// that isn't driven, single-user govax's console, gets an ordinary
// write, as it always has.
//
// # Who refuses a broadcast
//
// Each broadcast has a class (BRK$C_GENERAL, BRK$C_QUEUE, ...: $BRKTHRU's
// reqid). A terminal refuses it, and the sender's I/O status block counts
// the refusal in its fourth word, when
//
//   - the terminal is set NOBROADCAST (TT$M_NOBRDCST in its device
//     record, SET TERMINAL/NOBROADCAST), whatever the class; or
//   - SET BROADCAST has disabled the class at it (unconfirmed that VMS
//     counts these in the fourth word: the manual names only
//     NOBROADCAST).
//
// The disabled classes belong to the Terminal, as NOBROADCAST does, so a
// sender checks the target's own setting. A login starts with every
// class enabled (the probe: SET BROADCAST=NOMAIL did not survive a
// logout and a new login at the console), which govax gets by making a
// new Terminal for each session.

// The broadcast classes, BRK$C_ values: $BRKTHRU's reqid, and SET
// BROADCAST's keywords. USER1 to USER16 are 32 to 47.
const (
	BroadcastGeneral  uint32 = 0
	BroadcastPhone    uint32 = 1
	BroadcastMail     uint32 = 2
	BroadcastQueue    uint32 = 3
	BroadcastShutdown uint32 = 4
	BroadcastUrgent   uint32 = 5
	BroadcastDCL      uint32 = 6
	BroadcastOPCOM    uint32 = 7
	broadcastUser1    uint32 = 32
)

// BroadcastClass is one class SET BROADCAST names: its keyword and its
// BRK$C_ value.
type BroadcastClass struct {
	Name  string
	Class uint32
}

// BroadcastClasses are the classes in BRK$C_ order, the order SHOW
// BROADCAST lists them in.
var BroadcastClasses = func() []BroadcastClass {
	list := []BroadcastClass{
		{"GENERAL", BroadcastGeneral}, {"PHONE", BroadcastPhone}, {"MAIL", BroadcastMail},
		{"QUEUE", BroadcastQueue}, {"SHUTDOWN", BroadcastShutdown}, {"URGENT", BroadcastUrgent},
		{"DCL", BroadcastDCL}, {"OPCOM", BroadcastOPCOM},
	}

	for i := range uint32(16) {
		list = append(list, BroadcastClass{"USER" + strconv.Itoa(int(i)+1), broadcastUser1 + i})
	}

	return list
}()

// AllBroadcastClasses is the mask of every class's bit (bit n is class n).
var AllBroadcastClasses = func() uint64 {
	var mask uint64
	for _, c := range BroadcastClasses {
		mask |= 1 << c.Class
	}

	return mask
}()

// ttNoBrdcst is TT$M_NOBRDCST, a terminal set NOBROADCAST.
var ttNoBrdcst = vmsdef.Symbols["TT$M_NOBRDCST"]

// brkNoRefresh is BRK$M_NOREFRESH: no redisplay of the line being typed.
var brkNoRefresh = vmsdef.Symbols["BRK$M_NOREFRESH"]

// noBroadcast reports whether t is set NOBROADCAST: its device record's
// TT$M_NOBRDCST. A terminal with no record never is.
func (t *Terminal) noBroadcast(sys *System) bool {
	if t.device == "" || sys == nil || sys.Devices == nil {
		return false
	}

	d, found := sys.Devices.Find(t.device)

	return found && d.DevDepend&ttNoBrdcst != 0
}

// refusesBroadcast reports whether t refuses a broadcast of class: it is
// set NOBROADCAST, or the class is disabled at it.
func (t *Terminal) refusesBroadcast(sys *System, class uint32) bool {
	return class < 64 && t.brkOff&(1<<class) != 0 || t.noBroadcast(sys)
}

// breakThrough writes text, its carriage control applied, to t as a
// broadcast of class (this file's opening comment), with the line being
// typed written again after it if refresh. It reports whether t took it:
// false if t refuses the class, or its queue is backed up past
// noticeBacklog, and the message isn't written.
func (sys *System) breakThrough(t *Terminal, text []byte, class uint32, refresh bool) bool {
	if t.refusesBroadcast(sys, class) {
		return false
	}

	if t.drv != nil {
		if !t.drv.takesNotice() {
			return false
		}

		_, _ = t.drv.write(text, writeOpts{breakthru: true, canCtrlO: true, refresh: refresh}, true)

		return true
	}

	t.write(string(text))

	return true
}

// notice writes text, which ends its own line ("...\r\n"), to t as a
// broadcast of class from the system itself: a batch job's or a
// subprocess's end, Ctrl/T's line, OPCOM's messages, REPLY's message and
// its notice to the sender. Unlike breakThrough's, it starts on a row of
// its own even when no line is being typed: after a new line if the
// cursor is mid-row, after a carriage return if not, as VMS 7.1's
// broadcasts did (the opr150 probe's N01, C02, S00, B09, and B14, tt143's
// G02); a line being typed is written again after it. It reports whether
// t took it: not when it refuses the class or its queue is backed up
// past noticeBacklog. A terminal that isn't driven gets text as it is.
func (sys *System) notice(t *Terminal, text string, class uint32) bool {
	if t.refusesBroadcast(sys, class) {
		return false
	}

	if t.drv != nil {
		if !t.drv.takesNotice() {
			return false
		}

		_, _ = t.drv.write([]byte(text), writeOpts{breakthru: true, canCtrlO: true, refresh: true, ownRow: true}, true)

		return true
	}

	t.write(text)

	return true
}

// userTerminal is the terminal of an interactive job, and its user.
type userTerminal struct {
	t    *Terminal
	user string
}

// interactiveTerminals are the terminals of the interactive jobs logged in
// now, in the order of their devices' names: each session's (the console
// session's among them), and, in a system whose process 1 isn't a
// multiuser job controller, process 1's, which is single-user govax's
// console.
func (sys *System) interactiveTerminals() []userTerminal {
	byDevice := map[*Terminal]string{}

	for _, env := range sys.sessions() {
		byDevice[env.session] = env.Process.Username
	}

	if jc := sys.jobController(); jc != nil && !jc.IsJobController() && jc.terminal != nil {
		if _, seen := byDevice[jc.terminal]; !seen {
			byDevice[jc.terminal] = jc.Process.Username
		}
	}

	list := make([]userTerminal, 0, len(byDevice))
	for t, user := range byDevice {
		list = append(list, userTerminal{t: t, user: user})
	}

	slices.SortFunc(list, func(a, b userTerminal) int { return strings.Compare(a.t.device, b.t.device) })

	return list
}

// UserTerminals are the terminals at which user (a username, any case) is
// logged in now, in the order of their devices' names: BRK$C_USERNAME's
// targets.
func (sys *System) UserTerminals(user string) []*Terminal {
	var list []*Terminal

	for _, ut := range sys.interactiveTerminals() {
		if strings.EqualFold(ut.user, strings.TrimSpace(user)) {
			list = append(list, ut.t)
		}
	}

	return list
}

// broadcastTargets are the terminals of a broadcast: the Terminals to
// write to, and the terminal devices with no Terminal (no line, an idle
// unit) that are among them, by name.
type broadcastTargets struct {
	terminals []*Terminal
	idle      []string
}

// allTerminals is BRK$C_ALLTERMS's targets: every Terminal in the
// System's table and env's own, and every other terminal device, which has
// no line (an idle unit).
func (env *Environment) allTerminals() broadcastTargets {
	sys := env.System
	seen := map[*Terminal]bool{}

	var b broadcastTargets

	add := func(t *Terminal) {
		if t != nil && !seen[t] {
			seen[t] = true
			b.terminals = append(b.terminals, t)
		}
	}

	for _, ut := range sys.interactiveTerminals() {
		add(ut.t)
	}

	for _, name := range slices.Sorted(maps.Keys(sys.terminals)) {
		add(sys.terminals[name])
	}

	add(env.terminal)

	// The console, with no one logged in there, takes the message as a
	// terminal does (consoleline.go).
	idle := sys.idleConsoleTerminal()
	add(idle)

	if env.Devices == nil {
		return b
	}

	for _, d := range env.Devices.All() {
		name := terminalName(d.Name)
		if d.DevClass != iodev.DeviceClassTT || sys.terminals[name] != nil || idle != nil && name == idle.device {
			continue
		}

		if env.terminal != nil && name == env.ownTerminalDevice() {
			continue
		}

		b.idle = append(b.idle, name)
	}

	slices.Sort(b.idle)

	return b
}

// broadcastText is msg with $BRKTHRU's carriage control carcon applied
// (as a terminal $QIO's p4, 0 for none), for a terminal other than the
// writer's own, at whose cursor nothing is known.
func broadcastText(msg []byte, carcon uint32) []byte {
	if carcon == 0 {
		return msg
	}

	prefix, postfix := byte(carcon>>16), byte(carcon>>24)
	if c := byte(carcon); c != 0 {
		prefix, postfix = rms.FortranPrintControl(c)
	}

	text, _ := rms.PrintTerminalText(msg, prefix, postfix, false)

	return text
}

// Broadcast sends text, a message of one or more lines (separated by
// newlines), to each of terminals as a broadcast of class: on a row of
// its own, the line being typed written again after it. It returns how
// many took it and how many refused it (set NOBROADCAST, or the class
// disabled). For govax's own senders (REPLY, OPCOM, the notices).
func (sys *System) Broadcast(terminals []*Terminal, text string, class uint32) (sent, refused int) {
	data := []byte("\n" + text + "\n")

	for _, t := range terminals {
		if sys.breakThrough(t, data, class, true) {
			sent++
		} else {
			refused++
		}
	}

	return sent, refused
}

// BroadcastSettings are the classes SET BROADCAST has disabled at env's
// terminal (bit n is class n), and whether the terminal is set
// NOBROADCAST. ok is false when env has no terminal: SET and SHOW
// BROADCAST need SYS$COMMAND to be one (a batch job's isn't).
func (env *Environment) BroadcastSettings() (disabled uint64, noBroadcast, ok bool) {
	t := env.terminal
	if t == nil {
		return 0, false, false
	}

	return t.brkOff, t.noBroadcast(env.System), true
}

// SetBroadcastDisabled makes disabled the classes disabled at env's
// terminal (SET BROADCAST). It reports false, changing nothing, when env
// has no terminal.
func (env *Environment) SetBroadcastDisabled(disabled uint64) bool {
	if env.terminal == nil {
		return false
	}

	env.terminal.brkOff = disabled & AllBroadcastClasses

	return true
}

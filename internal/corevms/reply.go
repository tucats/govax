package corevms

import (
	"fmt"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmserrors"
)

// REPLY's messages (docs/planning/PHASE-150 - operators and users.md,
// Decision 6).
//
// REPLY/ALL, REPLY/USERNAME, and REPLY/TERMINAL send a message from the
// operator to users' terminals. Each is a broadcast (broadcast.go) of
// class GENERAL, or URGENT with /URGENT, or SHUTDOWN with /SHUTDOWN, so a
// terminal can refuse it with SET BROADCAST or SET TERMINAL/NOBROADCAST.
// The terminal shows it under a header that names the node, the sender,
// and the sender's terminal, as VMS 7.1 wrote it (the probe's B01 to
// B04):
//
//	Reply received on SIMVAX from user SYSTEM at _SIMVAX$OPA0:   22:21:43
//	b01 to my user
//
// /URGENT's header begins "*URGENT* message on", and /SHUTDOWN's
// "SHUTDOWN message on". /BELL rings the terminal's bell before the
// header; with /URGENT once more after it, and with /SHUTDOWN once after
// it and twice after the text.
//
// Unless /NONOTIFY, the sender is then told, by a broadcast to its own
// terminal, who was reached: "User SYSTEM has been notified on SIMVAX."
// for each user named, "Terminal _SIMVAX$TTA1: has been notified." for
// each terminal, or "1 terminal has been notified on SIMVAX." for /ALL and
// /USERNAME without a name. A REPLY that reaches no terminal says nothing
// at all (B07, B08, B14), and a terminal device with no line, an idle
// unit, counts as reached (B14). Every REPLY broadcast needs OPER, to the
// sender's own user and terminal too (B06): without it the command fails
// with %OPCOM-F-NOOPER.

// ReplyRequest is the broadcast a REPLY command asks for.
type ReplyRequest struct {
	// Text is the message.
	Text string

	// All is /ALL: every terminal with a line. AllUsers is /USERNAME with
	// no name: every interactive job's terminal. Users is /USERNAME's
	// names, Terminals /TERMINAL's.
	All, AllUsers bool
	Users         []string
	Terminals     []string

	// Bell, Urgent, and Shutdown are the qualifiers of those names.
	Bell, Urgent, Shutdown bool

	// Notify is /NOTIFY, the default: the sender is told who was reached.
	Notify bool

	// From is the sender's terminal as the header names it, "" for the
	// sender's own (senderTerminal): SHUTDOWN NODE's "NODE Batch".
	From string
}

// ErrReplyNoOper is REPLY's refusal without OPER: OPCOM's NOOPER, a
// fatal error, whose text the probe showed (B06) but not its value
// (OPCOM's facility, 5, with a message number of govax's choosing).
var ErrReplyNoOper = vmserrors.ConditionError{Status: 5<<16 | 0x8000 | 9<<3 | 4, Text: "OPCOM-F-NOOPER, operation requires OPER privilege"}

// replyTarget is one terminal REPLY's message is for: its Terminal (nil
// for one with no line), its device name, and the notice it gives.
type replyTarget struct {
	t      *Terminal
	device string
}

// Reply sends r's message (see this file's opening comment), and the
// notice to the sender unless !r.Notify. It returns nil, ErrReplyNoOper
// without OPER, or, for /TERMINAL naming a device that doesn't exist,
// SS$_NOSUCHDEV as a fatal error (%SYSTEM-F-NOSUCHDEV, as VMS V7.1's
// REPLY showed it: testdata/mu151, case O01), sending nothing.
func (env *Environment) Reply(r ReplyRequest) error {
	if st := env.CommandPrivilege("REPLY"); st != 0 {
		return ErrReplyNoOper
	}

	sys := env.System
	class := BroadcastGeneral

	switch {
	case r.Shutdown:
		class = BroadcastShutdown
	case r.Urgent:
		class = BroadcastUrgent
	}

	text := env.replyText(r)

	var notices []string

	// Each terminal written is a buffered I/O of the sender's, as VMS's
	// REPLY's $BRKTHRU counts one; a terminal that refused it is none
	// (testdata/io162's second run). An idle unit counts as written, as
	// $BRKTHRU's does (unconfirmed).
	sendTo := func(targets []replyTarget) int {
		sent := 0

		for _, tg := range targets {
			if tg.t == nil || sys.notice(tg.t, "\n"+text+"\n\n", class) {
				sent++

				env.countIO(false)
			}
		}

		return sent
	}

	switch {
	case len(r.Terminals) > 0:
		var targets []replyTarget

		for _, name := range r.Terminals {
			tg, st := env.replyTerminal(name)
			if st != 0 {
				return sys.statusError(env, st&^vmserrors.Severity|vmserrors.StatusSevere)
			}

			if tg.device != "" {
				targets = append(targets, tg)
			}
		}

		for _, tg := range targets {
			if sendTo([]replyTarget{tg}) > 0 {
				notices = append(notices, fmt.Sprintf("Terminal _%s$%s: has been notified.", env.NodeName, tg.device))
			}
		}

	case len(r.Users) > 0:
		for _, user := range r.Users {
			user = strings.ToUpper(strings.TrimSpace(user))

			var targets []replyTarget
			for _, t := range sys.UserTerminals(user) {
				targets = append(targets, replyTarget{t: t, device: t.device})
			}

			if sendTo(targets) > 0 {
				notices = append(notices, fmt.Sprintf("User %s has been notified on %s.", user, env.NodeName))
			}
		}

	default: // /ALL, or /USERNAME with no name
		var targets []replyTarget

		if r.All {
			for _, t := range env.allTerminals().terminals {
				targets = append(targets, replyTarget{t: t, device: t.device})
			}
		} else {
			for _, ut := range sys.interactiveTerminals() {
				targets = append(targets, replyTarget{t: ut.t, device: ut.t.device})
			}
		}

		if n := sendTo(targets); n == 1 {
			notices = append(notices, fmt.Sprintf("1 terminal has been notified on %s.", env.NodeName))
		} else if n > 1 {
			notices = append(notices, fmt.Sprintf("%d terminals have been notified on %s.", n, env.NodeName))
		}
	}

	// The notices are REPLY's own lines, a buffered I/O each, as any line
	// written to the terminal is.
	if r.Notify && env.terminal != nil {
		for _, notice := range notices {
			if sys.notice(env.terminal, notice+"\n", BroadcastGeneral) {
				env.countIO(false)
			}
		}
	}

	return nil
}

// replyText is the message as a terminal shows it: the header, the bells
// /BELL asks for, and the text.
func (env *Environment) replyText(r ReplyRequest) string {
	kind := "Reply received"

	switch {
	case r.Shutdown:
		kind = "SHUTDOWN message"
	case r.Urgent:
		kind = "*URGENT* message"
	}

	stamp, _ := formatVMSTime(env.Clock(), true)
	stamp, _, _ = strings.Cut(stamp, ".")

	from := r.From
	if from == "" {
		from = env.senderTerminal()
	}

	header := fmt.Sprintf("%s on %s from user %s at %s   %s", kind, env.NodeName, env.Process.Username, from, stamp)
	text := replyShown(r.Text)

	if r.Bell {
		header = "\a" + header

		switch {
		case r.Shutdown:
			header += "\a"
			text += "\a\a"
		case r.Urgent:
			header += "\a"
		}
	}

	return header + "\n" + text
}

// replyShown is REPLY's text as a terminal is sent it: a control
// character that could change the terminal's state is sent as a period,
// so that one user's message can't set another's terminal. VMS 7.1 sent
// a period for an escape, a form feed, a delete, and the 8-bit CSI, and
// sent a bell, a tab, a line feed, a return, and an 8-bit letter as
// they were; its message ended before a null (testdata/tty211's R01).
// Unconfirmed: the control characters that the probe didn't send (a
// backspace and a vertical tab among them), which are periods here, and
// whether it is REPLY or DCL that ends the text at a null.
func replyShown(text string) string {
	if i := strings.IndexByte(text, 0); i >= 0 {
		text = text[:i]
	}

	shown := []byte(text)

	for i, c := range shown {
		switch {
		case c == '\a', c == '\t', c == '\n', c == '\r':
			// Sent as it is.

		case c < ' ', c == 0x7F, c >= 0x80 && c < 0xA0:
			shown[i] = '.'
		}
	}

	return string(shown)
}

// senderTerminal is the sender's terminal as REPLY's header names it,
// _NODE$OPA0:, or, for a process with no terminal (a batch job's), its
// process name (govax's choice).
func (env *Environment) senderTerminal() string {
	if env.terminal == nil {
		return env.Process.Name
	}

	return "_" + env.NodeName + "$" + env.ownTerminalDevice() + ":"
}

// replyTerminal is the terminal REPLY/TERMINAL's name gives: a device or a
// logical name for one, with or without its colon. A terminal device
// with no line is an idle unit, with no Terminal. The status is
// SS$_NOSUCHDEV for no such device (O01). A device that isn't a terminal
// is no target (an empty device name): nothing is sent there and nothing
// said, as VMS V7.1's REPLY/TERMINAL=NLA0 said nothing (O01).
func (env *Environment) replyTerminal(name string) (replyTarget, uint32) {
	physical, st := env.deviceName(strings.TrimSpace(name))
	if st != 0 {
		return replyTarget{}, ssNoSuchDev
	}

	device := terminalName(physical)

	t := env.System.Terminal(device)
	if t == nil && env.terminal != nil && device == env.ownTerminalDevice() {
		t = env.terminal
	}

	if t == nil {
		t = env.System.idleTerminalFor(device)
	}

	if t != nil {
		return replyTarget{t: t, device: device}, 0
	}

	d, found := env.Devices.Find(device)

	switch {
	case !found:
		return replyTarget{}, ssNoSuchDev
	case d.DevClass != iodev.DeviceClassTT:
		return replyTarget{}, 0
	}

	return replyTarget{device: device}, 0
}

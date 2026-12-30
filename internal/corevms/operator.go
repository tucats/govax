package corevms

import (
	"fmt"
	"slices"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Operator and broadcast messages (docs/planning/PHASE-26 - more system
// services.md subtask 39): $SNDOPR, $BRKTHRU, and $BRKTHRUW.
//
// # Operators
//
// A VMS system has *operators*: people at designated terminals who mount
// tapes, load printers, and watch for trouble. Programs talk to them
// through OPCOM, the operator communication process, by calling $SNDOPR
// with a message buffer whose first byte is a request code:
//
//	OPC$_RQ_RQST    a request ("please mount tape 17"), shown on the
//	                operator terminals enabled for the classes it names
//	OPC$_RQ_CANCEL  cancel an earlier request
//	OPC$_RQ_REPLY   an operator's reply to a request
//	OPC$_RQ_TERME   enable or disable a terminal as an operator terminal
//	                for some classes
//	OPC$_RQ_STATUS  show which classes an operator terminal has
//	OPC$_RQ_LOGI    start a new operator log file
//
// Operator *classes* (CENTRAL, TAPES, DISKS, ...) say what a request is
// about; a request goes to the terminals enabled for any of its classes.
// A program that wants an answer passes a mailbox channel: the request
// stays outstanding, numbered, and OPCOM puts the operator's reply in the
// mailbox. A message on an operator terminal looks like
//
//	%%%%%%%%%%%  OPCOM   6-DEC-2026 22:26:24.28  %%%%%%%%%%%
//	Request 1, from user SYSTEM on SIMVAX
//	BATCH_2, O08 please answer
//
// Which terminals are operator terminals, for which classes, how the
// messages reach them, and the operator log are opcom.go's; the
// operator's REPLY and the user's REQUEST are opcomreply.go's.
//
// # Broadcasts
//
// $BRKTHRU writes a message to terminals *through* whatever they're doing
// — interrupting a read, say — which is how SHUTDOWN, MAIL's "new mail"
// notice, and REPLY/ALL reach users. The message goes to one terminal,
// one user's terminals, all users' terminals, or every terminal (sndtyp,
// $BRKDEF), with carriage control like a terminal write's, and completes
// like a $QIO: event flag, I/O status block, AST. Each terminal gets the
// message as a breakthrough write (broadcast.go); the I/O status block
// counts the terminals it was sent to and those that refused it.

// $OPCMSG request codes: the first byte of a $SNDOPR message buffer.
// Only OPC$_RQ_RQST's value (3) appears in the VMS 7.3 source archive's
// listings; OPCOM's own dispatch (opcom/lis/opcommain.lis) lists the six
// in this order in a CASE running from 1, which gives the others.
const (
	opcRqTerme  = 1
	opcRqLogi   = 2
	opcRqRqst   = 3
	opcRqReply  = 4
	opcRqCancel = 5
	opcRqStatus = 6
)

// opcNoOperator is OPC$_NOPERATOR, the reply status "no operator terminal
// is enabled for the request" (its value is in the archive's listings).
const opcNoOperator = 0x00058061

// maxOperatorMessage is the longest $SNDOPR message buffer, in bytes.
const maxOperatorMessage = 986

// operatorClasses are the operator classes (OPC$M_NM_), in bit order, as
// OPCOM's status display names them. CENTRL, TAPES, DISKS, DEVICE,
// NTWORK, and CLUSTER have their values confirmed by the archive's
// listings; the rest are in VMS's documented order. OPER1-OPER12 are
// bits 12-23.
var operatorClasses = []string{
	"CENTRAL", "PRINTER", "TAPES", "DISKS", "DEVICES", "CARDS", "NETWORK",
	"CLUSTER", "SECURITY", "REPLY", "SOFTWARE", "LICENSE",
	"OPER1", "OPER2", "OPER3", "OPER4", "OPER5", "OPER6",
	"OPER7", "OPER8", "OPER9", "OPER10", "OPER11", "OPER12",
}

// allOperatorClasses is every class bit: the 24-bit target mask.
const allOperatorClasses = 1<<24 - 1

// operatorRequest is an outstanding request, waiting for a reply: a
// program's OPC$_RQ_RQST with a reply mailbox, or a REQUEST/REPLY.
type operatorRequest struct {
	number  uint32   // OPCOM's request number, shown to the operator
	rqstid  uint32   // the requester's own code, OPC$L_MS_RQSTID
	channel *channel // the mailbox channel the reply goes to ($SNDOPR's)
	classes uint32   // the operator classes it is for
	lines   []string // its message, as the operators were shown it

	// dcl is REQUEST's or MOUNT's, which its DCL waits on; nil for
	// $SNDOPR's.
	dcl *OperatorRequest

	// owner is the process whose MOUNT made the request, which its
	// deletion withdraws (withdrawMountRequests); nil for the rest.
	owner *Environment

	// need is what a request for a volume needs (vaultneed.go), which
	// the vault reads; nil for any other request.
	need *VaultNeed
}

// serviceSysSndopr is SYS$SNDOPR:
//
//	SYS$SNDOPR msgbuf ,[chan]
//
// msgbuf describes the message buffer (see this file's opening comment
// and the request functions below). chan, if not 0, is a channel to a
// mailbox for the reply.
//
// It returns SS$_NORMAL; SS$_BADPARAM for a buffer of 0 or more than 986
// bytes, too short for its request, or an unknown request code; SS$_ACCVIO
// if the buffer can't be read; SS$_IVCHAN, SS$_NOPRIV, or SS$_DEVNOTMBX
// for a bad chan; SS$_NOPRIV for a request that needs the OPER privilege
// (reply, enable, status, log file) without it.
func serviceSysSndopr(env *Environment, argv []uint32) (uint32, error) {
	desc := optArg(argv, 0)
	if desc == 0 {
		return ssAccVio, nil
	}

	msg, ok, err := strGet(env, desc, maxOperatorMessage)

	switch {
	case err != nil:
		return ssAccVio, nil
	case !ok || msg == "":
		return ssBadParam, nil
	}

	var mbx *channel

	if number := optArg(argv, 1) & 0xFFFF; number != 0 {
		c, found := env.findChannel(number)
		if !found || c.Mode < uint32(env.callerMode()) {
			return ssNoPriv, nil
		}

		if _, isMailbox := env.Mailboxes.For(c.Device); !isMailbox {
			return ssDevNotMbx, nil
		}

		mbx = c
	}

	b := []byte(msg)

	switch b[0] {
	case opcRqRqst:
		return env.operatorRequest(b, mbx), nil
	case opcRqCancel:
		return env.operatorCancel(b, mbx), nil
	}

	// The rest are the operator's own functions.
	if st := env.requirePrivilege(ruleSndoprOperator); st != 0 {
		return st, nil
	}

	switch b[0] {
	case opcRqReply:
		return env.operatorReply(b), nil
	case opcRqTerme:
		return env.operatorTerme(b), nil
	case opcRqStatus:
		device, t := env.operatorBufferTerminal(b)
		env.opcomSend(0, t, operatorStatusLines("_"+env.NodeName+"$"+device+":", env.System.operatorClassesAt(device))...)

		return ssNormal, nil
	case opcRqLogi:
		env.newOperatorLog(true, env.terminal)

		return ssNormal, nil
	}

	return ssBadParam, nil
}

// le32 reads a little-endian longword from b at offset i.
func le32(b []byte, i int) uint32 {
	return uint32(b[i]) | uint32(b[i+1])<<8 | uint32(b[i+2])<<16 | uint32(b[i+3])<<24
}

// operatorRequest is OPC$_RQ_RQST:
//
//	+0  OPC$B_MS_TYPE    OPC$_RQ_RQST
//	+1  OPC$B_MS_TARGET  the classes to send it to (3 bytes)
//	+4  OPC$L_MS_RQSTID  the requester's code for it
//	+8  OPC$L_MS_TEXT    the text
//
// Sent to the operator terminals enabled for any of the classes
// (opcom.go), as "Request n, from user ..." if a reply mailbox was given
// (the request is then outstanding, numbered n) or "Message from user ..."
// if not. With a mailbox and no terminal enabled for the classes, the
// reply is OPC$_NOPERATOR at once.
func (env *Environment) operatorRequest(b []byte, mbx *channel) uint32 {
	if len(b) < 8 {
		return ssBadParam
	}

	target, rqstid, text := le32(b, 0)>>8, le32(b, 4), string(b[8:])

	if mbx == nil {
		env.opcomSend(target, nil, "Message "+env.requesterLine(), text)

		return ssNormal
	}

	if !env.System.operatorCovered(target) {
		env.System.Operator.takeNumber()
		env.operatorReplyTo(mbx, opcNoOperator, rqstid, "")

		return ssNormal
	}

	env.newOperatorRequest(target, text, &operatorRequest{rqstid: rqstid, channel: mbx})

	return ssNormal
}

// requesterLine is a request's "from user NAME on NODE".
func (env *Environment) requesterLine() string {
	return fmt.Sprintf("from user %s on %s", env.Process.Username, env.NodeName)
}

// newOperatorRequest numbers r, a request for the classes with text,
// makes it outstanding, and sends it to the operators.
func (env *Environment) newOperatorRequest(classes uint32, text string, r *operatorRequest) {
	opr := env.System.Operator

	r.number = opr.takeNumber()
	r.classes = classes
	r.lines = []string{fmt.Sprintf("Request %d, %s", r.number, env.requesterLine()), text}
	opr.requests = append(opr.requests, r)

	env.opcomSend(classes, nil, r.lines...)
}

// operatorCancel is OPC$_RQ_CANCEL:
//
//	+0  OPC$B_MS_TYPE    OPC$_RQ_CANCEL
//	+1  OPC$B_MS_TARGET  the classes (3 bytes)
//	+4  OPC$L_MS_RQSTID  the code of the request to cancel
//
// It needs the mailbox the requests were made with: each outstanding
// request with that code and mailbox is withdrawn, and the operators are
// told.
func (env *Environment) operatorCancel(b []byte, mbx *channel) uint32 {
	if len(b) < 8 || mbx == nil {
		return ssBadParam
	}

	rqstid := le32(b, 4)

	for _, r := range slices.Clone(env.System.Operator.requests) {
		if r.channel == mbx && r.rqstid == rqstid {
			env.withdrawRequest(r)
			env.opcomSend(r.classes, nil, fmt.Sprintf("Request %d was canceled", r.number))
		}
	}

	return ssNormal
}

// withdrawRequest takes r from the outstanding requests.
func (env *Environment) withdrawRequest(r *operatorRequest) {
	opr := env.System.Operator
	opr.requests = slices.DeleteFunc(opr.requests, func(x *operatorRequest) bool { return x == r })
}

// findRequest is the outstanding request numbered number, or nil.
func (sys *System) findRequest(number uint32) *operatorRequest {
	for _, r := range sys.Operator.requests {
		if r.number == number {
			return r
		}
	}

	return nil
}

// operatorReply is OPC$_RQ_REPLY, an operator's answer:
//
//	+0  OPC$B_MS_TYPE    OPC$_RQ_REPLY
//	+2  OPC$W_MS_STATUS  the reply status's low word
//	+4  OPC$L_MS_RPLYID  the number of the request answered
//	+8  OPC$W_MS_OUNIT, OPC$T_MS_ONAME, OPC$L_MS_OTEXT: the terminal, and
//	    the operator's text
//
// The request is answered (answerRequest), as REPLY/TO answers it: its
// mailbox gets the reply with the status, whose facility and severity
// come from OPCOM's (the high word of OPC$_NOPERATOR's), and the text. A
// number with no outstanding request is ignored, as OPCOM would.
func (env *Environment) operatorReply(b []byte) uint32 {
	if len(b) < 10 {
		return ssBadParam
	}

	status := uint32(b[2]) | uint32(b[3])<<8 | opcNoOperator&0xFFFF0000
	number := le32(b, 4)

	// The text follows the counted terminal name.
	text := ""

	if len(b) > 10 {
		if end := 11 + int(b[10]); end <= len(b) {
			text = string(b[end:])
		}
	}

	if r := env.System.findRequest(number); r != nil {
		env.answerRequest(r, OperatorComplete, status, text)
	}

	return ssNormal
}

// operatorReplyTo puts OPCOM's reply in the mailbox channel c is assigned
// to, in the OPC$_RQ_REPLY layout the manual gives for "the reply found
// in the user's mailbox": the request code, a reserved byte, the status's
// low word, the requester's code (rqstid), the operator terminal's unit
// and counted name, then the text.
func (env *Environment) operatorReplyTo(c *channel, status, rqstid uint32, text string) {
	m, ok := env.Mailboxes.For(c.Device)
	if !ok {
		return
	}

	name := strings.TrimPrefix(env.operatorName(), "_")

	var b []byte
	b = append(b, opcRqReply, 0, byte(status), byte(status>>8))
	b = append(b, byte(rqstid), byte(rqstid>>8), byte(rqstid>>16), byte(rqstid>>24))
	b = append(b, 0, 0, byte(len(name)))
	b = append(b, name...)
	b = append(b, text...)

	env.postMailboxMessage(m, string(b))
}

// operatorTerme is OPC$_RQ_TERME:
//
//	+0  OPC$B_MS_TYPE   OPC$_RQ_TERME
//	+1  OPC$B_MS_ENAB   nonzero to enable, 0 to disable (3 bytes)
//	+4  OPC$L_MS_MASK   the classes
//	+8  OPC$W_MS_OUNIT, OPC$T_MS_ONAME: the terminal, a counted name;
//	    the caller's own when none is named
//
// The terminal is enabled or disabled for the classes, and OPCOM answers
// there as it answers REPLY/ENABLE (operatorEnable).
func (env *Environment) operatorTerme(b []byte) uint32 {
	if len(b) < 8 {
		return ssBadParam
	}

	device, t := env.operatorBufferTerminal(b)
	env.operatorEnable(device, t, le32(b, 0)>>8 != 0, le32(b, 4)&allOperatorClasses)

	return ssNormal
}

// operatorBufferTerminal is the terminal an operator function's buffer
// names at +8 (OPC$W_MS_OUNIT, then OPC$T_MS_ONAME, a counted name), by
// device name and Terminal (nil for one with no line); the caller's own
// when the buffer names none, or names no device.
func (env *Environment) operatorBufferTerminal(b []byte) (string, *Terminal) {
	if len(b) > 10 {
		if end := 11 + int(b[10]); b[10] > 0 && end <= len(b) {
			if physical, st := env.deviceName(string(b[11:end])); st == 0 {
				device := terminalName(physical)

				if device != env.ownTerminalDevice() || env.terminal == nil {
					return device, env.System.Terminal(device)
				}
			}
		}
	}

	return env.ownTerminalDevice(), env.terminal
}

// postMailboxMessage puts a message from the system (OPCOM's reply) in
// mailbox m, as an IO$M_NOW write would: a waiting read gets it, or it's
// queued. It never waits; a full mailbox loses it.
func (env *Environment) postMailboxMessage(m *Mailbox, data string) {
	req := &ioRequest{modifiers: ioModNow | ioModNoRSWait}
	_, _ = env.send(m, req, &mailboxMessage{data: data})
}

// $BRKDEF values.
var (
	brkDevice    = vmsdef.Symbols["BRK$C_DEVICE"]
	brkUsername  = vmsdef.Symbols["BRK$C_USERNAME"]
	brkAllUsers  = vmsdef.Symbols["BRK$C_ALLUSERS"]
	brkAllTerms  = vmsdef.Symbols["BRK$C_ALLTERMS"]
	brkMaxSendTy = vmsdef.Symbols["BRK$C_MAXSENDTYPE"]
)

// Limits $BRKTHRU checks.
const (
	maxBreakthroughMessage = 16350 // bytes of message text
	maxBreakthroughReqID   = 63    // the highest requestor class
	defaultBreakthroughCC  = 32    // carcon: a space, "new line, text, return"
)

// ssNoOper is SS$_NOOPER, a broadcast to several terminals or another
// user without OPER; ssDevOffline is the IOSB's status for a user with no
// terminal.
var (
	ssNoOper     = vmsdef.Symbols["SS$_NOOPER"]
	ssDevOffline = vmsdef.Symbols["SS$_DEVOFFLINE"]
)

// serviceSysBrkthru is SYS$BRKTHRU:
//
//	SYS$BRKTHRU [efn] ,msgbuf [,sendto] [,sndtyp] [,iosb] [,carcon]
//	            [,flags] [,reqid] [,timout] [,astadr] [,astprm]
//
// It sends the message msgbuf describes (by descriptor) to terminals
// chosen by sndtyp (0 or omitted is the caller's own terminal, as
// BRK$C_DEVICE with its name would be):
//
//	BRK$C_DEVICE    the terminal sendto names (SS$_NOSUCHDEV if it isn't
//	                a terminal)
//	BRK$C_USERNAME  the terminals of the user sendto names; another
//	                user's needs OPER (SS$_NOOPER)
//	BRK$C_ALLUSERS  every logged-in user's terminal; needs OPER
//	BRK$C_ALLTERMS  every terminal; needs OPER
//
// carcon is carriage control, as for a terminal $QIO's p4 (default 32: a
// new line, the message, a return). reqid is the broadcast's class
// (BRK$C_GENERAL by default), which a terminal may refuse (SET
// BROADCAST). flags' BRK$M_NOREFRESH leaves the line being typed
// unwritten after the message; the screen flags are accepted and
// ignored. The request completes at once: efn (cleared first) is set,
// iosb gets SS$_NORMAL, the terminals sent to, 0 timed out, and the
// terminals that refused it, and astadr's AST is queued with astprm.
//
// It returns SS$_NORMAL; SS$_BADPARAM for a message over 16,350 bytes, a
// timout of 1-4, a reqid over 63, or an unknown sndtyp; SS$_ACCVIO for a
// message, sendto, or iosb it can't access; SS$_NOOPER or SS$_NOPRIV for a
// missing privilege; SS$_NOSUCHDEV; or $QIO's event-flag errors.
func serviceSysBrkthru(env *Environment, argv []uint32) (uint32, error) {
	return env.breakthrough(argv)
}

// serviceSysBrkthruw is SYS$BRKTHRUW: $BRKTHRU, returning once the
// message has been written — which, with every message written during
// the call, is the same thing.
func serviceSysBrkthruw(env *Environment, argv []uint32) (uint32, error) {
	return env.breakthrough(argv)
}

// breakthrough is the body of $BRKTHRU and $BRKTHRUW (see serviceSysBrkthru).
func (env *Environment) breakthrough(argv []uint32) (uint32, error) {
	efn, msgbuf, sendto, sndtyp := optArg(argv, 0), optArg(argv, 1), optArg(argv, 2), optArg(argv, 3)
	iosb, carcon, flags, reqid, timout := optArg(argv, 4), optArg(argv, 5), optArg(argv, 6), optArg(argv, 7), optArg(argv, 8)
	astadr, astprm := optArg(argv, 9), optArg(argv, 10)

	if msgbuf == 0 {
		return ssAccVio, nil
	}

	msg, ok, err := strGet(env, msgbuf, maxBreakthroughMessage)

	switch {
	case err != nil:
		return ssAccVio, nil
	case !ok, timout > 0 && timout < 5, reqid > maxBreakthroughReqID, sndtyp > brkMaxSendTy:
		return ssBadParam, nil
	}

	targets, st := env.breakthroughTargets(sndtyp, sendto)
	if st != 0 {
		return st, nil
	}

	// Complete it as a $QIO would: clear the flag and the IOSB, write,
	// then set the flag, fill in the IOSB, and queue the AST.
	word, bit, st := env.eventFlagWord(efn)
	if st != 0 {
		return st, nil
	}

	*word &^= 1 << bit

	// A request with an AST needs one left of the AST limit.
	if astadr != 0 {
		if st := env.chargeAST("SYS$BRKTHRU"); st != 0 {
			return st, nil
		}
	}

	// The message needs its bytes of the job's byte limit while the
	// service writes it. Without them the process waits and the service
	// is run again, unless resource wait mode is off.
	switch st := env.chargeBytes("SYS$BRKTHRU", uint32(len(msg)), env.Process.ResourceWaitDisabled); st {
	case 0:
	case ioResourceWait:
		return 0, ErrWait
	default:
		return st, nil
	}

	if iosb != 0 && !env.storeQuad(iosb, 0) {
		return ssAccVio, nil
	}

	if carcon == 0 {
		carcon = defaultBreakthroughCC
	}

	// Each terminal is written once; an idle unit, which has no line,
	// takes the message unseen (as the probe's REPLY to TTA1 counted it).
	// BRK$C_ALLTERMS counts the idle units as refusing it instead, as VMS
	// 7.1 counted its 32 idle lines in the fourth word (testdata/priv94's
	// case 254; unconfirmed why). The screen flags (BRK$M_SCREEN,
	// BRK$M_BOTTOM, the erase lines) are ignored: every terminal gets the
	// carcon form, as one without DEC_CRT does (Decision 4).
	refresh := flags&brkNoRefresh == 0
	sent, refused := 0, 0

	for _, t := range targets.terminals {
		text := broadcastText([]byte(msg), carcon)
		if t == env.terminal && t.drv == nil {
			text = env.terminalText([]byte(msg), carcon)
		}

		if env.System.breakThrough(t, text, reqid, refresh) {
			sent++
		} else {
			refused++
		}
	}

	if sndtyp == brkAllTerms {
		refused += len(targets.idle)
	} else {
		sent += len(targets.idle)
	}

	// Each terminal written is a buffered I/O of the caller's, as the
	// $QIO VMS's $BRKTHRU makes for it; a terminal that refused the
	// message is none (VMS 7.1: testdata/io162's second run, the
	// Phase 162 doc's A.5). An idle unit, taken as sent, counts as
	// written (unconfirmed).
	for range sent {
		env.countIO(false)
	}

	env.postFlag(efn, sched.ClassIOCompletion)

	if iosb != 0 {
		// Status, terminals sent to; terminals timed out (none: a
		// terminal Ctrl/S stops gets the message at Ctrl/Q, Decision 3),
		// terminals that refused it. Sent to none, the status is
		// SS$_DEVOFFLINE, as VMS 7.1 gave it for a user with no terminal
		// (testdata/priv94's case 259, as PRIV94) and for a terminal that
		// refused the message (testdata/io162's second run, B02 and B03);
		// for some sent and some refused, SS$_NORMAL (unconfirmed).
		status := uint32(ssNormal)
		if sent == 0 {
			status = ssDevOffline
		}

		_ = env.mem.StoreLongword(env.cpu, iosb, status|uint32(sent)<<16)
		_ = env.mem.StoreLongword(env.cpu, iosb+4, uint32(refused)<<16)
	}

	if astadr != 0 {
		env.queueAST(astadr, astprm, uint32(env.callerMode()))
	}

	return ssNormal, nil
}

// breakthroughTargets are the terminals a broadcast of type sndtyp
// reaches (sendto naming the device or user where the type needs one),
// after the privileges the type needs are checked (Decision 2):
//
//   - 0, the caller's own terminal: none for a process without one;
//   - BRK$C_DEVICE, the terminal sendto names: one another user's job
//     owns needs OPER; a terminal device with no line is an idle unit;
//   - BRK$C_USERNAME, the terminal of each interactive job of the user
//     sendto names: another user's need OPER (not WORLD; testdata/
//     priv94's cases 257 to 259);
//   - BRK$C_ALLUSERS, every interactive job's terminal; needs OPER;
//   - BRK$C_ALLTERMS, every terminal, and every terminal device with no
//     line; needs OPER.
func (env *Environment) breakthroughTargets(sndtyp, sendto uint32) (broadcastTargets, uint32) {
	sys := env.System

	var b broadcastTargets

	switch sndtyp {
	case 0:
		if env.terminal != nil {
			b.terminals = []*Terminal{env.terminal}
		}

		return b, 0

	case brkDevice:
		name, st := env.breakthroughName(sendto)
		if st != 0 {
			return b, st
		}

		device, st := env.deviceName(name)
		if st != 0 {
			return b, ssNoSuchDev
		}

		device = terminalName(device)

		t := sys.Terminal(device)
		if t == nil && env.terminal != nil && device == env.ownTerminalDevice() {
			t = env.terminal
		}

		if t == nil {
			t = sys.idleTerminalFor(device)
		}

		if t == nil {
			if d, found := env.Devices.Find(device); !found || d.DevClass != iodev.DeviceClassTT {
				return b, ssNoSuchDev
			}

			b.idle = []string{device}

			return b, 0
		}

		if owner := t.ownerName(sys); owner != "" && !strings.EqualFold(owner, env.Process.Username) {
			if st := env.requirePrivilege(ruleBrkthruUser); st != 0 {
				return b, st
			}
		}

		b.terminals = []*Terminal{t}

		return b, 0

	case brkUsername:
		name, st := env.breakthroughName(sendto)
		if st != 0 {
			return b, st
		}

		if !strings.EqualFold(strings.TrimSpace(name), env.Process.Username) {
			if st := env.requirePrivilege(ruleBrkthruUser); st != 0 {
				return b, st
			}
		}

		b.terminals = sys.UserTerminals(name)

		return b, 0

	case brkAllUsers:
		if st := env.requirePrivilege(ruleBrkthruAll); st != 0 {
			return b, st
		}

		for _, ut := range sys.interactiveTerminals() {
			b.terminals = append(b.terminals, ut.t)
		}

		return b, 0

	case brkAllTerms:
		if st := env.requirePrivilege(ruleBrkthruAll); st != 0 {
			return b, st
		}

		return env.allTerminals(), 0
	}

	return b, ssBadParam
}

// ownerName is the username of the job that owns t, or "" for a terminal
// no job owns.
func (t *Terminal) ownerName(sys *System) string {
	if t.owner == nil {
		return ""
	}

	if master, ok := sys.FindProcess(t.owner.MasterPID); ok {
		return master.Process.Username
	}

	return ""
}

// breakthroughName reads $BRKTHRU's sendto descriptor: SS$_ACCVIO if it's
// missing or can't be read, SS$_BADPARAM if it's too long for a name.
func (env *Environment) breakthroughName(sendto uint32) (string, uint32) {
	if sendto == 0 {
		return "", ssAccVio
	}

	name, ok, err := strGet(env, sendto, maxOperatorMessage)

	switch {
	case err != nil:
		return "", ssAccVio
	case !ok:
		return "", ssBadParam
	}

	return name, 0
}

func registerOperatorServices(t *ServiceTable) {
	t.Register("SYS$SNDOPR", serviceSysSndopr)
	t.Register("SYS$BRKTHRU", serviceSysBrkthru)
	t.Register("SYS$BRKTHRUW", serviceSysBrkthruw)
}

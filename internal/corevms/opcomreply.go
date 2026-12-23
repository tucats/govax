package corevms

import (
	"fmt"
)

// REPLY's operator functions and REQUEST (docs/planning/PHASE-150 -
// operators and users.md, Decisions 7 and 8).
//
// # The operator's REPLY
//
// REPLY/ENABLE[=classes] and REPLY/DISABLE[=classes] make the terminal
// REPLY is typed at an operator terminal for the classes, or take them
// away (opcom.go). OPCOM answers each with the status message, the
// classes the terminal now has. REPLY/STATUS asks for it alone, and for
// the requests still outstanding for those classes. REPLY/LOG begins a
// new operator log, REPLY/NOLOG ends the log.
//
// An operator function OPCOM refuses gets no error from the command:
// OPCOM answers at the terminal with "An illegal operator request was
// made" (the probe's O04). That is its answer to REPLY/ENABLE without
// OPER, to /ENABLE=SECURITY without SECURITY, to REPLY/STATUS at a
// terminal that isn't enabled as an operator (Phase 151's probe,
// testdata/mu151, O03), and (unconfirmed) to /TO, /ABORT, /PENDING,
// /LOG, and /NOLOG without OPER or from a terminal not enabled as an
// operator. A request number that isn't outstanding is "No such request"
// (mu151's O04). REPLY/STATUS needs no privilege (O03). REPLY/DISABLE
// with no classes, without the SECURITY privilege, leaves SECURITY
// enabled, OPCOM answering with the status message (mu151's O06). In a
// batch job, which has no terminal, each of them does nothing.
//
// REPLY/TO=n, REPLY/ABORT=n, and REPLY/PENDING=n answer request n: /TO
// completes it, /ABORT refuses it, and /PENDING tells the requester to
// wait on. The requester is told, after "%OPCOM-S-OPREPLY, ", the text and
// then
//
//	22:26:32.43, request 1 was completed by operator _SIMVAX$OPA0:
//
// ("is pending by", "was aborted by"); the operator sees a BEL, the text,
// and the same line, except for /PENDING, which shows the operator
// nothing (O08, O09).
//
// # REQUEST
//
// REQUEST "text" sends the operators enabled for /TO's classes (CENTRAL
// by default) a message: "Message from user NAME on NODE", then the
// requester's terminal (or, for a process with none, its name), a comma,
// and the text. REQUEST/REPLY makes it a numbered request and waits for
// the answer (OperatorRequest), A.11's messages telling the requester
// what happens.

// OperatorReplyKind is how REPLY answers a request: /TO, /PENDING,
// /ABORT, /INITIALIZE_TAPE, or /BLANK_TAPE.
type OperatorReplyKind int

// The ways a request is answered. /INITIALIZE_TAPE and /BLANK_TAPE
// complete a request as /TO does ("was completed by", testdata/rms200b's
// X02 and X03), the tape ACP initializing the reel loaded with the
// reply's text as its label (tapevolume.go).
const (
	OperatorComplete OperatorReplyKind = iota
	OperatorPending
	OperatorAbort
	OperatorInitialize
	OperatorBlank
)

// The reply statuses REPLY/TO, /PENDING, and /ABORT put in a $SNDOPR
// requester's mailbox, and REQUEST's status after /ABORT: OPCOM's
// facility, with message numbers of govax's choosing (unconfirmed: VMS's
// values).
const (
	opcRqstCmplte uint32 = 0x00058009
	opcRqstAbort  uint32 = 0x00058012
	opcRqstPend   uint32 = 0x0005801B
)

// opReplyPrefix begins each answer a REQUEST/REPLY's requester is shown.
const opReplyPrefix = "%OPCOM-S-OPREPLY, "

// OperatorRequest is a REQUEST/REPLY's request, which its DCL waits on:
// Notice is the line DCL shows first, OPRNOTIF; the answers come as the
// operator gives them (TakeAnswers).
type OperatorRequest struct {
	Notice string

	r       *operatorRequest
	answers []OperatorAnswer
}

// OperatorAnswer is an answer to a REQUEST/REPLY: Text, the lines to
// show, the last of them empty (VMS 7.1 ended an answer's last line with
// a bare LF, then the record's CR LF: a blank line on the screen);
// whether it ends the request (Final, all but /PENDING's); and, when it
// does, REQUEST's status.
type OperatorAnswer struct {
	Text   string
	Final  bool
	Status uint32

	// Kind, Reply, and Line are the answer as MOUNT reads it: how REPLY
	// answered, the operator's text as typed, and the line saying what
	// was done ("22:26:32.43, request 1 was completed by operator
	// _SIMVAX$OPA0:").
	Kind  OperatorReplyKind
	Reply string
	Line  string
}

// Answered reports whether q has answers waiting.
func (q *OperatorRequest) Answered() bool { return len(q.answers) > 0 }

// TakeAnswers returns the answers waiting, in the order given, and
// forgets them.
func (q *OperatorRequest) TakeAnswers() []OperatorAnswer {
	a := q.answers
	q.answers = nil

	return a
}

// notifyLine is OPRNOTIF's line, stamped with the time now.
func (env *Environment) notifyLine() string {
	return "%OPCOM-S-OPRNOTIF, operator has been notified, waiting... " + env.opcomTimeOfDay()
}

// Request is REQUEST: text, from env's process, to the operators enabled
// for classes. Without reply it is a message, and Request returns nil.
// With reply it is a request, which the caller waits on; a request no
// operator terminal is enabled for is numbered as any request is, and
// answered at once, "No operator coverage for request n" (VMS 7.1,
// testdata/mu151's case O07).
func (env *Environment) Request(text string, classes uint32, reply bool) *OperatorRequest {
	body := env.senderTerminal() + ", " + text

	if !reply {
		env.opcomSend(classes, nil, "Message "+env.requesterLine(), body)

		return nil
	}

	q := &OperatorRequest{Notice: env.notifyLine()}

	if !env.System.operatorCovered(classes) {
		number := env.System.Operator.takeNumber()

		q.answers = []OperatorAnswer{{
			Text:  fmt.Sprintf("%s\n%s\nNo operator coverage for request %d\n", opReplyPrefix, env.opcomBanner(), number),
			Final: true, Status: ssNormal,
		}}

		return q
	}

	q.r = &operatorRequest{dcl: q}
	env.newOperatorRequest(classes, body, q.r)

	return q
}

// AddToRequest is a further message for q's request, typed at REQUEST's
// "Message?" prompt: sent to the request's operators under its number
// (unconfirmed: VMS's form for it). It returns OPRNOTIF's line, which
// REQUEST shows again as it waits on.
func (env *Environment) AddToRequest(q *OperatorRequest, text string) string {
	if r := q.r; r != nil && env.System.findRequest(r.number) == r {
		env.opcomSend(r.classes, nil, fmt.Sprintf("Request %d, %s", r.number, env.requesterLine()),
			env.senderTerminal()+", "+text)
	}

	return env.notifyLine()
}

// CancelRequest is Ctrl/Z at REQUEST's "Message?" prompt: q's request is
// withdrawn, the operators are told "Request n was canceled", and the
// requester is answered with the same message (without its BEL), as VMS
// 7.1 answered it (the probe's O10).
func (env *Environment) CancelRequest(q *OperatorRequest) {
	r := q.r
	if r == nil || env.System.findRequest(r.number) != r {
		return
	}

	env.withdrawRequest(r)

	line := fmt.Sprintf("Request %d was canceled", r.number)
	env.opcomSend(r.classes, nil, line)

	q.answers = append(q.answers, OperatorAnswer{
		Text:  opReplyPrefix + "\n" + env.opcomBanner() + "\n" + line + "\n",
		Final: true, Status: ssNormal,
	})
}

// answerRequest answers r, as the operator at env's terminal, with text:
// the requester is told (a REQUEST's DCL by an answer, a $SNDOPR's
// mailbox by a reply with status), the answer is logged, and r is
// withdrawn unless the answer is /PENDING's. It returns what the
// operator is shown: BEL and the text, the line saying what was done, and
// a blank line, or nothing for /PENDING.
func (env *Environment) answerRequest(r *operatorRequest, kind OperatorReplyKind, status uint32, text string) []string {
	return env.answerRequestBy(r, kind, status, text, env.operatorName())
}

// answerRequestBy is answerRequest by the operator named operator: the
// operator at env's terminal, or the vault (vault.go), whose answers
// env, the requester's, carries.
func (env *Environment) answerRequestBy(r *operatorRequest, kind OperatorReplyKind, status uint32, text, operator string) []string {
	verb := "was completed by"

	switch kind {
	case OperatorPending:
		verb = "is pending by"
	case OperatorAbort:
		verb = "was aborted by"
	}

	line := fmt.Sprintf("%s, request %d %s operator %s", env.opcomTimeOfDay(), r.number, verb, operator)

	if kind != OperatorPending {
		env.withdrawRequest(r)
	}

	switch {
	case r.dcl != nil:
		a := OperatorAnswer{
			Text: opReplyPrefix + "\n" + text + "\n" + line + "\n", Final: kind != OperatorPending, Status: ssNormal,
			Kind: kind, Reply: text, Line: line,
		}

		switch kind {
		case OperatorPending:
			a.Text += "\n" + env.notifyLine()
		case OperatorAbort:
			// REQUEST then fails with no message of its own: VMS 7.1's
			// batch job ended there (O09).
			a.Status = opcRqstAbort&^7 | 2 | stsInhibitMsg
		}

		r.dcl.answers = append(r.dcl.answers, a)

	case r.channel != nil:
		env.operatorReplyTo(r.channel, status, r.rqstid, text)
	}

	env.writeOperatorLog(env.opcomBanner(), []string{text, line})

	if kind == OperatorPending {
		return nil
	}

	return []string{"\a" + text, line, ""}
}

// operatorMay reports whether env's process may use the operator
// functions at its terminal: it has OPER, and the terminal is enabled
// for some class.
func (env *Environment) operatorMay() bool {
	return env.CommandPrivilege("REPLY/ENABLE") == 0 && env.System.operatorClassesAt(env.ownTerminalDevice()) != 0
}

// ReplyEnable is REPLY/ENABLE (enable) or REPLY/DISABLE: the classes in
// mask, or, for 0, every class /ENABLE enables (but SECURITY without the
// SECURITY privilege) or every class /DISABLE disables.
func (env *Environment) ReplyEnable(enable bool, mask uint32) {
	t := env.terminal
	if t == nil {
		return
	}

	if env.CommandPrivilege("REPLY/ENABLE") != 0 {
		env.opcomSend(0, t, illegalRequest)

		return
	}

	noSecurity := env.CommandPrivilege("REPLY/ENABLE=SECURITY") != 0

	switch {
	case mask == 0 && !enable && noSecurity:
		mask = allOperatorClasses &^ opcClassSecurity
	case mask == 0 && !enable:
		mask = allOperatorClasses
	case mask == 0 && noSecurity:
		mask = defaultOperatorClasses &^ opcClassSecurity
	case mask == 0:
		mask = defaultOperatorClasses
	case mask&opcClassSecurity != 0 && noSecurity:
		env.opcomSend(0, t, illegalRequest)

		return
	}

	env.operatorEnable(env.ownTerminalDevice(), t, enable, mask)
}

// ReplyStatus is REPLY/STATUS: the status message for env's terminal,
// then each outstanding request for its classes again (unconfirmed: VMS's
// form for them).
func (env *Environment) ReplyStatus() {
	t := env.terminal
	if t == nil {
		return
	}

	mask := env.System.operatorClassesAt(env.ownTerminalDevice())
	if mask == 0 {
		env.opcomSend(0, t, illegalRequest)

		return
	}

	env.opcomSend(0, t, operatorStatusLines(env.operatorName(), mask)...)

	for _, r := range env.System.Operator.requests {
		if r.classes&mask != 0 {
			env.opcomSend(0, t, r.lines...)
		}
	}
}

// ReplyLog is REPLY/LOG (begin) or REPLY/NOLOG.
func (env *Environment) ReplyLog(begin bool) {
	t := env.terminal
	if t == nil {
		return
	}

	if !env.operatorMay() {
		env.opcomSend(0, t, illegalRequest)

		return
	}

	env.newOperatorLog(begin, t)
}

// ReplyAnswer is REPLY/TO, /PENDING, /ABORT, /INITIALIZE_TAPE, or
// /BLANK_TAPE of request number, with
// text. It returns what the operator is shown (answerRequest), nothing
// when OPCOM refused it (with its answer at the terminal).
func (env *Environment) ReplyAnswer(kind OperatorReplyKind, number uint32, text string) []string {
	t := env.terminal
	if t == nil {
		return nil
	}

	if !env.operatorMay() {
		env.opcomSend(0, t, illegalRequest)

		return nil
	}

	// REPLY/BLANK_TAPE needs VOLPRO (the DCL Dictionary); OPCOM's
	// answer without it is unconfirmed.
	if kind == OperatorBlank && env.CommandPrivilege("REPLY/BLANK_TAPE") != 0 {
		env.opcomSend(0, t, illegalRequest)

		return nil
	}

	r := env.System.findRequest(number)
	if r == nil {
		env.opcomSend(0, t, noSuchRequest)

		return nil
	}

	status := opcRqstCmplte

	switch kind {
	case OperatorPending:
		status = opcRqstPend
	case OperatorAbort:
		status = opcRqstAbort
	}

	return env.answerRequest(r, kind, status, text)
}

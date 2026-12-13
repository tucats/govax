package dclshell

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmserrors"
)

// REQUEST (docs/planning/PHASE-150 - operators and users.md, Decision 8):
// a message to the operators, or, with /REPLY, a request that waits for
// one of them to answer it with REPLY/TO, /PENDING, or /ABORT.
//
//	REQUEST "message-text" [/TO=(class[,...])] [/REPLY]
//
// The message goes to the operator terminals enabled for /TO's classes,
// CENTRAL by default (corevms's opcomreply.go has OPCOM's side). With
// /REPLY, REQUEST shows that the operator has been notified, then waits,
// the other processes running meanwhile, as SYNCHRONIZE waits
// (syncInterrupted); each answer is shown as it comes, and REPLY/TO or
// /ABORT ends the wait. In VMS 7.1's words (the probe's O08 and O10):
//
//	%OPCOM-S-OPRNOTIF, operator has been notified, waiting... 22:26:24.28
//	%OPCOM-S-OPREPLY,
//	o08 done
//	22:26:32.43, request 1 was completed by operator _SIMVAX$OPA0:
//
// A Ctrl/C (or Ctrl/Y: govax's DCL can't tell them apart here) during the
// wait asks for another message, which is sent to the operators, or for
// Ctrl/Z, which cancels the request. After /ABORT, REQUEST fails with no
// message of its own, as VMS 7.1's did (a batch job's procedure ended).

// maxRequestText is the longest message REQUEST sends (the DCL
// Dictionary); a longer one is cut (unconfirmed: what VMS does).
const maxRequestText = 128

// requestCommand is REQUEST.
func (c *Interpreter) requestCommand(r *dcl.Result) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	text := r.String("TEXT")
	if len(text) > maxRequestText {
		text = text[:maxRequestText]
	}

	var names []string

	for _, v := range r.List("TO") {
		names = append(names, strings.Split(strings.Trim(v, "()"), ",")...)
	}

	classes, bad := corevms.OperatorClassMask(names)

	switch {
	case bad != "":
		return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, bad)
	case classes == 0:
		classes, _ = corevms.OperatorClassMask([]string{"CENTRAL"})
	}

	q := c.RTL.Request(text, classes, r.Present("REPLY"))
	if q == nil {
		c.SetCommandStatus(1, nil)

		return nil
	}

	c.Printf("%s\n", q.Notice)

	for {
		for _, a := range q.TakeAnswers() {
			c.Printf("%s\n", a.Text)

			if !a.Final {
				continue
			}

			// The failure has no message: its status carries
			// STS$M_INHIB_MSG, and DCL shows nothing.
			if a.Status&1 == 0 {
				return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: a.Status | stsInhibitMsg})
			}

			c.SetCommandStatus(a.Status, nil)

			return nil
		}

		if c.syncInterrupted(q.Answered) {
			c.requestDialogue(q)
		}
	}
}

// requestDialogue is REQUEST's answer to a Ctrl/C during its wait: it
// asks for a message to send the operators, or Ctrl/Z to cancel the
// request.
func (c *Interpreter) requestDialogue(q *corevms.OperatorRequest) {
	c.forgetAttention()

	if cli := c.subCLI; cli != nil {
		cli.interrupted = false
	}

	c.Printf("%%OPCOM-I-RQST_PROMPT, REQUEST - Enter message or cancel request with control/Z.\n")

	line, ok := c.readTerminalAs("REQUEST - Message? ", PromptPlain)

	switch {
	case !ok:
		c.RTL.CancelRequest(q)
	case strings.TrimSpace(line) != "":
		c.Printf("%s\n", c.RTL.AddToRequest(q, strings.TrimSpace(line)))
	}
}

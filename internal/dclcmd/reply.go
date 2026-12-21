package dclcmd

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// REPLY (docs/planning/PHASE-150 - operators and users.md, Decisions 6
// and 7): the operator's command. With /ALL, /USERNAME, or /TERMINAL it
// broadcasts a message to users' terminals (corevms's reply.go has the
// rules and the texts). /ENABLE, /DISABLE, /STATUS, /LOG, /NOLOG, /TO,
// /PENDING, and /ABORT are the operator's functions (corevms's
// opcomreply.go), which OPCOM answers at the terminal. REPLY with none of
// its qualifiers is DCL's VALREQ, as on VMS 7.1 (the probe's B05).

// ReplyOptions are REPLY's parameter and qualifiers.
type ReplyOptions struct {
	// Text is the message.
	Text string

	// All is /ALL; Username is /USERNAME, Users its names (none for every
	// user); Terminals are /TERMINAL's names.
	All, Username bool
	Users         []string
	Terminals     []string

	// Bell, Urgent, Shutdown, and Notify are the qualifiers of those
	// names; Notify is true unless /NONOTIFY.
	Bell, Urgent, Shutdown, Notify bool

	// Enable and Disable are /ENABLE and /DISABLE, Classes their keywords
	// (none for their default). /TEMPORARY changes nothing: every
	// terminal but the console is disabled at its session's end anyway.
	Enable, Disable bool
	Classes         []string

	// Status is /STATUS. Log is /LOG and NoLog /NOLOG.
	Status, Log, NoLog bool

	// Answer is /TO, /PENDING, /ABORT, /INITIALIZE_TAPE, or /BLANK_TAPE,
	// when HasAnswer is set: Request
	// is the request answered. A request number of 0, which no request
	// has, is OPCOM's "No such request", as VMS 7.1 answered REPLY/ABORT=0
	// (testdata/mnt193b's G08).
	HasAnswer bool
	Answer    corevms.OperatorReplyKind
	Request   uint32
}

// maxReplyText is the longest message REPLY sends (the DCL Dictionary).
const maxReplyText = 511

// Reply is REPLY.
func (c *Context) Reply(opts ReplyOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	// An operator function that succeeds leaves $STATUS SS$_NORMAL, the
	// REPLY image's, not DCL's CLI$_NORMAL (testdata/mnt191's G01:
	// REPLY/STATUS of an operator disabled).
	if done, err := c.replyOperator(opts); done || err != nil {
		if err == nil {
			c.setStatus(ssNormal)
		}

		return err
	}

	if !opts.All && !opts.Username && len(opts.Terminals) == 0 {
		return vmserrors.New(vmserrors.CLI_VALREQ)
	}

	// A message too long is cut to 511 characters (unconfirmed: what
	// VMS's REPLY does with one).
	text := opts.Text
	if len(text) > maxReplyText {
		text = text[:maxReplyText]
	}

	return c.RTL.Reply(corevms.ReplyRequest{
		Text: text, All: opts.All, AllUsers: opts.Username && len(opts.Users) == 0,
		Users: opts.Users, Terminals: opts.Terminals,
		Bell: opts.Bell, Urgent: opts.Urgent, Shutdown: opts.Shutdown, Notify: opts.Notify,
	})
}

// replyOperator does REPLY's operator functions that opts asks for, and
// reports whether it asked for any. A keyword of /ENABLE or /DISABLE
// that names no class is CLI$_IVKEYW.
func (c *Context) replyOperator(opts ReplyOptions) (bool, error) {
	done := false

	if opts.Enable || opts.Disable {
		mask, bad := corevms.OperatorClassMask(opts.Classes)
		if bad != "" {
			return true, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, bad)
		}

		c.RTL.ReplyEnable(opts.Enable, mask)

		done = true
	}

	if opts.Status {
		c.RTL.ReplyStatus()

		done = true
	}

	if opts.Log || opts.NoLog {
		c.RTL.ReplyLog(opts.Log)

		done = true
	}

	if opts.HasAnswer {
		for _, line := range c.RTL.ReplyAnswer(opts.Answer, opts.Request, opts.Text) {
			c.Printf("%s\n", line)
		}

		done = true
	}

	return done, nil
}

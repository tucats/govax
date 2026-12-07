package dclcmd

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// REPLY (docs/planning/PHASE-150 - operators and users.md, Decisions 6
// and 7): the operator's command. With /ALL, /USERNAME, or /TERMINAL it
// broadcasts a message to users' terminals (corevms's reply.go has the
// rules and the texts). REPLY with none of its qualifiers is DCL's
// VALREQ, as on VMS 7.1 (the probe's B05).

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
}

// maxReplyText is the longest message REPLY sends (the DCL Dictionary).
const maxReplyText = 511

// Reply is REPLY.
func (c *Context) Reply(opts ReplyOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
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

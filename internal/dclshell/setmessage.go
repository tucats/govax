package dclshell

import (
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/vmserrors"
)

// The message mask as DCL shows it.
//
// A message has four fields:
//
//	%FACILITY-S-IDENT, text
//
// SET MESSAGE (internal/dclcmd's setmessage.go) says which of them the
// process is shown, a qualifier a field: /FACILITY, /SEVERITY,
// /IDENTIFICATION, and /TEXT, each of which may be negated. The process
// keeps the answer as its message mask (corevms's messagemask.go), four
// bits that $GETMSG and $PUTMSG read.

// messageQualifiers is F$ENVIRONMENT("MESSAGE"): the process's message
// mask as the qualifiers of the SET MESSAGE command that would set it,
// such as "/FACILITY/SEVERITY/IDENTIFICATION/TEXT" for a process that
// hasn't changed it, or "/NOFACILITY/SEVERITY/IDENTIFICATION/TEXT".
func (c *Interpreter) messageQualifiers() string {
	mask := uint32(vmserrors.AllFields)
	if c.RTL != nil {
		mask = c.RTL.MessageMask()
	}

	text := ""

	for _, f := range dclcmd.MessageFields {
		if mask&f.Bit == 0 {
			text += "/NO" + f.Qualifier
		} else {
			text += "/" + f.Qualifier
		}
	}

	return text
}

package dclshell

import (
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET MESSAGE's field qualifiers.
//
// A message has four fields:
//
//	%FACILITY-S-IDENT, text
//
// SET MESSAGE says which of them the process is shown, a qualifier a
// field: /FACILITY, /SEVERITY, /IDENTIFICATION, and /TEXT, each of which
// may be negated. The process keeps the answer as its message mask
// (corevms's messagemask.go), four bits that $GETMSG and $PUTMSG read.

// messageFields are SET MESSAGE's field qualifiers and the mask's bit of
// each, in the order that F$ENVIRONMENT("MESSAGE") lists them.
var messageFields = []struct {
	qualifier string
	bit       uint32
}{
	{"FACILITY", vmserrors.FieldFacility},
	{"SEVERITY", vmserrors.FieldSeverity},
	{"IDENTIFICATION", vmserrors.FieldIdent},
	{"TEXT", vmserrors.FieldText},
}

// setMessageCommand is SET MESSAGE with the qualifiers of r. Each
// qualifier turns its own field on, or off when it is negated, and a
// field that no qualifier names stays as it was: after SET
// MESSAGE/NOFACILITY, VMS 7.1's SET MESSAGE/NOTEXT left
// "/NOFACILITY/SEVERITY/IDENTIFICATION/NOTEXT", and SET MESSAGE with no
// qualifier changed nothing (testdata/msg214b's Q09).
func setMessageCommand(c *Interpreter, r *dcl.Result) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	mask := c.RTL.MessageMask()

	for _, f := range messageFields {
		switch {
		case !r.Present(f.qualifier):
		case r.Negated(f.qualifier):
			mask &^= f.bit
		default:
			mask |= f.bit
		}
	}

	c.RTL.SetMessageMask(mask)

	return nil
}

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

	for _, f := range messageFields {
		if mask&f.bit == 0 {
			text += "/NO" + f.qualifier
		} else {
			text += "/" + f.qualifier
		}
	}

	return text
}

package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// CauseLines are the lines that go under one of govax's own messages to
// say why something failed (a page file that wasn't opened, a batch job
// that couldn't be ended). VMS shows the reason for a failure as a
// second condition under the message, and these lines do the same. They
// never hold Go's own error text (docs/planning/PHASE-157 - normalized
// messages.md, D.4):
//
//	%GOVAX-W-NOPAGEFILE, page file SYS$SYSTEM:PAGEFILE.SYS not opened - paging continues without one
//	-RMS-E-PRV, insufficient privilege or file protection violation
//
// err is one of:
//
//   - lines already written for a message (a vmserrors.Detail): those;
//   - a message already (a VMSError or a ConditionError): its own lines,
//     the first starting with "-" as a second condition's does;
//   - a Reason (vmserrors.Reason), a fact in words: -GOVAX-I-REASON;
//   - any other error: RMS's condition for it (Condition), and the
//     secondary condition under it when there is one.
//
// write says the failure was in writing something, which makes an error
// RMS has no condition for RMS$_WER rather than RMS$_RER. When
// vax.messages.cause is on (vmserrors.ShowCause), Go's text of an error
// of the last kind follows on a -GOVAX-I-CAUSE line, for debugging.
func CauseLines(err error, write bool) string {
	if err == nil {
		return ""
	}

	var (
		reason    vmserrors.Reason
		condition vmserrors.ConditionError
		message   vmserrors.VMSError
		detail    vmserrors.Detail
	)

	switch {
	case errors.As(err, &detail):
		return detail.Lines
	case errors.As(err, &message):
		// The message's Error text already holds the lines it shows
		// under itself (a Reason, a segment); only its first line needs
		// the "-" of a second condition.
		return "-" + strings.TrimPrefix(message.Error(), "%")
	case errors.As(err, &condition):
		return "-" + strings.TrimPrefix(condition.Text, "%")
	case errors.As(err, &reason):
		return "-GOVAX-I-REASON, " + string(reason)
	}

	// A nil Session classifies err by its type alone.
	var s *Session

	c := s.Condition(err, "", "", write)

	lines := conditionLine(c.Status)
	if c.STV != 0 {
		lines += "\n" + conditionLine(c.STV)
	}

	if vmserrors.CauseShown() {
		lines += "\n-GOVAX-I-CAUSE, " + err.Error()
	}

	return lines
}

// conditionLine is the line a condition value shows as a second
// condition under a message: "-RMS-E-FNF, file not found". A value with
// no message is shown by number, as VMS shows one.
func conditionLine(code uint32) string {
	severity := [8]string{"W", "S", "E", "I", "F", "?", "?", "?"}[code&7]

	m, ok := vmsdef.LookupMessage(code)
	if !ok {
		return fmt.Sprintf("-NONAME-%s-NOMSG, Message number %08X", severity, code)
	}

	return "-" + m.Facility + "-" + severity + "-" + m.Ident + ", " + m.Text
}

// Explain is err as the cause of one of govax's messages (vmserrors.Wrap):
// a vmserrors.Detail whose lines are CauseLines', and which errors.Is and
// errors.As see through to err. A nil err is nil.
func Explain(err error, write bool) error {
	if err == nil {
		return nil
	}

	return vmserrors.Detail{Lines: CauseLines(err, write), Err: err}
}

// ExplainOwn is Explain for an error from one of govax's own packages
// (lbr, obj, link, the assembler), whose texts are sentences written for
// the user ("lbr: module X is already in the library"). A file's failure
// is RMS's condition, as Explain shows it; an error RMS has no condition
// for, which Explain would show as RMS$_RER or RMS$_WER, is shown as a
// Reason instead (vmserrors.AsReason). A message or a Reason already is
// returned as it is. As Explain's, the result reaches err through
// errors.Is and errors.As.
func ExplainOwn(err error, write bool) error {
	if err == nil || vmserrors.IsMessage(err) {
		return err
	}

	var s *Session

	c := s.Condition(err, "", "", write)
	if c.Host || (c.Status != rmsReadError && c.Status != rmsWriteError) {
		return Explain(err, write)
	}

	return vmserrors.AsReason(err)
}

// Lines are c's condition and the secondary condition under it, if it
// has one, as they go under a message that names the file.
func (c FileCondition) Lines() string {
	lines := conditionLine(c.Status)
	if c.STV != 0 {
		lines += "\n" + conditionLine(c.STV)
	}

	return lines
}

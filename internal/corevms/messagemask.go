package corevms

import "github.com/tucats/govax/internal/vmserrors"

// The process's message mask.
//
// Every process has a mask of four bits that says which fields of a
// message it is shown: 8 the facility, 4 the severity, 2 the
// identification, 1 the text (the message flags of message.go). A process
// starts with all four, 15. DCL's SET MESSAGE changes it, a qualifier a
// bit: SET MESSAGE/NOFACILITY leaves 7. $GETJPI's JPI$_MSGMASK reports
// it.
//
// The mask is what $GETMSG and $PUTMSG use when their caller gives no
// flags of its own (a flags argument of 0, a message vector whose flags
// are 0). So it shapes nearly every message that a process sees: the
// ones an image writes with $PUTMSG or signals with LIB$SIGNAL, the
// catch-all handler's, and those that DCL and the utilities write, since
// they write theirs the same way. A caller that gives flags is given
// those fields whatever the mask says, which is why F$MESSAGE's result
// never changes.
//
// What VMS 7.1 did with each setting is testdata/msg214b's cases Q00 to
// Q12.

// MessageMask returns the process's message mask: the fields of a
// message that the process is shown. It is 15, all four, for a process
// that hasn't changed it, and for an Environment with no process.
func (env *Environment) MessageMask() uint32 {
	if env == nil || env.Process == nil {
		return defaultMessageFlags
	}

	return defaultMessageFlags &^ env.Process.messageOff
}

// SetMessageMask makes mask the process's message mask. Only the four
// fields' bits count.
func (env *Environment) SetMessageMask(mask uint32) {
	if env == nil || env.Process == nil {
		return
	}

	env.Process.messageOff = defaultMessageFlags &^ mask
}

// ShapeMessage returns block, one or more lines of messages with every
// field, as the process's message mask shows them (vmserrors.Shape). It
// is for the messages that Go code has already put together as text:
// DCL's display of a command's failure, and the lines that a command
// writes itself.
func (env *Environment) ShapeMessage(block string) string {
	return vmserrors.Shape(block, env.MessageMask())
}

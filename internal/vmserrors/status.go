package vmserrors

// ConditionError is a failure given as a VMS condition value rather than
// as one of govax's statuses: an image's exit status, a procedure's EXIT
// status, a message an image would have signaled. Status is the value,
// which DCL makes $STATUS, and Text its message.
type ConditionError struct {
	Status uint32
	Text   string
}

func (e ConditionError) Error() string { return e.Text }

// Utility is the CLI facility's message status, with args, as a utility
// signals it, "%CLI-F-QUALMISS, ...": VMS's commands signal CLI$_
// conditions of their own (DIRECTORY's /EXPIRED alone, testdata/sel139),
// which show the facility as CLI, where DCL shows its own as DCL. Its
// Status is status, which DCL makes $STATUS as for any govax status.
func Utility(status uint32, args ...any) ConditionError {
	text := New(status, args...).Error()
	if name := FacilityNames[CLIFacility] + "-"; len(text) > len(name) && text[:len(name)] == name {
		text = "CLI-" + text[len(name):]
	}

	return ConditionError{Status: status, Text: text}
}

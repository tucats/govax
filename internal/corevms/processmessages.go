package corevms

import "github.com/tucats/govax/internal/message/section"

// The process message file
// (docs/planning/PHASE-214 - message utility.md, Decision 13).
//
// DCL's SET MESSAGE names a file of messages for the process: an image
// that holds nothing but a message section, which the Message utility
// and the linker make. From then on the messages of that file are the
// process's own. $GETMSG searches them after the message sections of
// the image that is running and before the system's messages, so the
// file can add messages and can replace the system's text for a value:
// with a file that gave RMS$_FNF a text of its own, VMS 7.1's TYPE
// showed that text (testdata/msg214b's M04).
//
// A process has one such file. A second SET MESSAGE replaces the first
// file, and SET MESSAGE/DELETE takes the file away. The file belongs to
// the process that named it: a subprocess starts with none (M07).
//
// VMS maps the file's section into the process's control region. govax
// keeps the parsed table with the process (Process.messageFile), as it
// keeps an image's sections, and adds nothing to P1.

// SetMessageFile makes entries, the message vector of a file that SET
// MESSAGE has read, the process message file. It replaces the one that
// the process had. With nil the process has no message file.
func (env *Environment) SetMessageFile(entries []section.Entry) {
	if env == nil || env.Process == nil {
		return
	}

	env.Process.messageFile = entries
}

// HasMessageFile reports whether the process has a process message
// file.
func (env *Environment) HasMessageFile() bool {
	return env != nil && env.Process != nil && env.Process.messageFile != nil
}

package corevms

import (
	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/vmsdef"
)

// Where a message's text is found
// (docs/planning/PHASE-214 - message utility.md, Decisions 8 and 9).
//
// # Message sections
//
// A program brings its own messages with it. The Message utility
// compiles a source file of messages into an object module, and the
// linker puts the module's *message section* in the image: a table of
// each message's identification, text, and $FAO argument count, by
// condition value (docs/planning/MESSAGE-FORMAT.md). A shareable image
// may hold one too, so a library's messages come with the library.
//
// When VMS activates an image it notes the image's message sections,
// and $GETMSG searches them before the system's own messages, in the
// order that the images were activated and, within an image, the order
// that its modules were linked. When the image exits they go with it.
//
// govax does the same with a list in the process's Environment. The
// image activator (internal/machine) reads each image's sections from
// the image file as it activates the image and gives the list here
// (SetImageMessages). Every service and command that shows a condition
// value's text asks findMessage, so $GETMSG, $PUTMSG, a signal's report,
// DCL's report of an image's final status, and F$MESSAGE agree.
//
// The search reads the list, not the process's memory. The sections are
// mapped with the image as any image section is, so a program that
// looks at its own address space sees them, but a program that writes
// over them changes nothing that $GETMSG shows.

// # Message pointers
//
// A message section may hold, in place of messages, the specification of
// a message file: a *pointer*, which MESSAGE/FILE_NAME makes. The image
// then needs no relinking when its messages change. VMS opens the file
// the first time that a message is looked for and not found before the
// pointer, and from then on the file's messages are searched where the
// pointer stands in the image's list (testdata/msg214b's T01 to T04):
//
//   - The file serves the image as a section of its own does, before the
//     process message file.
//   - A file that is not there is no error. The value has no message,
//     and a later run of the image finds the file when it is back.
//   - A pointer with a file name only is looked for in SYS$MESSAGE, with
//     the type EXE. The highest version is the one read.
//
// govax does the same with a reader that the image activator gives the
// process (SetMessagePointerReader), which finds and reads the file
// through RMS. The file is read once for each list of images: the
// result is kept, a failure too, until the list is replaced. Whether
// VMS looks again for a file that it did not find, within one run of an
// image, is unconfirmed.
//
// A pointer's file must be a message file by SET MESSAGE's rule, and
// only its own messages are used: a pointer inside it is not followed,
// so the search opens at most one file for each pointer of the image.
// Both are govax's choices, unconfirmed.

// MessagePointerReader reads the message file that a message pointer
// names, file, and returns the file's message vector, or nil when the
// file can't be found, can't be read by the process, or is not a message
// file. It reports no error: a pointer whose file is missing is no
// error to the message services.
type MessagePointerReader func(file string) []section.Entry

// SetMessagePointerReader gives the process the reader of its message
// pointers' files. The image activator calls it with the reader of the
// process's own RMS session.
func (env *Environment) SetMessagePointerReader(read MessagePointerReader) {
	env.messagePointer = read
}

// SetImageMessages gives the process the message sections of its
// activated images: the main image's first, then each shareable image's
// in the order of activation, and within an image the order of its
// message vector. The image activator calls it each time the process's
// list of images changes. Each call replaces the list, and forgets the
// files that the old list's pointers named.
func (env *Environment) SetImageMessages(entries []section.Entry) {
	env.imageMessages, env.imageMessagesEnded = entries, false
	env.pointerFiles = nil
}

// pointerEntries returns the message vector of the file that a pointer
// names, reading the file the first time.
func (env *Environment) pointerEntries(file string) []section.Entry {
	if entries, ok := env.pointerFiles[file]; ok {
		return entries
	}

	var entries []section.Entry
	if env.messagePointer != nil {
		entries = env.messagePointer(file)
	}

	if env.pointerFiles == nil {
		env.pointerFiles = map[string][]section.Entry{}
	}

	env.pointerFiles[file] = entries

	return entries
}

// imageMessage finds condition value code in the message sections of
// the process's activated images, in their order. A pointer's file is
// searched where the pointer stands.
func (env *Environment) imageMessage(code uint32) (vmsdef.Message, bool) {
	for _, e := range env.imageMessages {
		switch {
		case e.Messages != nil:
			if m, ok := vmsdef.SectionMessage(e.Messages, code); ok {
				return m, true
			}

		case e.Pointer != nil:
			// entriesMessage passes over a pointer inside the file.
			if m, ok := entriesMessage(env.pointerEntries(e.Pointer.File), code); ok {
				return m, true
			}
		}
	}

	return vmsdef.Message{}, false
}

// findMessage finds the message for condition value code in the places
// that the process has, in VMS's order (testdata/msg214b's G06, H01,
// M02, M03, and M04):
//
//  1. The message sections of the process's activated images, and the
//     files that their message pointers name.
//  2. The process message file, which SET MESSAGE names
//     (processmessages.go).
//  3. The system's messages.
//
// The value's severity and control bits are not part of the search.
func (env *Environment) findMessage(code uint32) (vmsdef.Message, bool) {
	if env != nil {
		if m, ok := env.imageMessage(code); ok {
			return m, true
		}

		if env.Process != nil {
			if m, ok := entriesMessage(env.Process.messageFile, code); ok {
				return m, true
			}
		}
	}

	return vmsdef.SystemMessage(code)
}

// entriesMessage finds condition value code in the message sections of
// entries, a message file's vector, in their order. An entry that is a
// pointer to another file is passed over: only an image's own pointers
// are followed (imageMessage).
func entriesMessage(entries []section.Entry, code uint32) (vmsdef.Message, bool) {
	for _, e := range entries {
		if e.Messages == nil {
			continue
		}

		if m, ok := vmsdef.SectionMessage(e.Messages, code); ok {
			return m, true
		}
	}

	return vmsdef.Message{}, false
}

// FindMessage is findMessage for the packages that show a process's
// messages themselves: DCL's F$MESSAGE.
func (env *Environment) FindMessage(code uint32) (vmsdef.Message, bool) {
	return env.findMessage(code)
}

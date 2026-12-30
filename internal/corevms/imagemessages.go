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

// SetImageMessages gives the process the message sections of its
// activated images: the main image's first, then each shareable image's
// in the order of activation, and within an image the order of its
// message vector. The image activator calls it each time the process's
// list of images changes. Each call replaces the list.
func (env *Environment) SetImageMessages(entries []section.Entry) {
	env.imageMessages, env.imageMessagesEnded = entries, false
}

// findMessage finds the message for condition value code in the places
// that the process has, in VMS's order (testdata/msg214b's G06, H01,
// M02, M03, and M04):
//
//  1. The message sections of the process's activated images.
//  2. The process message file, which SET MESSAGE names
//     (processmessages.go).
//  3. The system's messages.
//
// The value's severity and control bits are not part of the search.
func (env *Environment) findMessage(code uint32) (vmsdef.Message, bool) {
	if env != nil {
		if m, ok := entriesMessage(env.imageMessages, code); ok {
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
// entries, a message vector's, in their order. An entry that is a
// pointer to a file is passed over.
func entriesMessage(entries []section.Entry, code uint32) (vmsdef.Message, bool) {
	for _, e := range entries {
		if e.Messages == nil {
			continue
		}

		if m, ok := sectionMessage(e.Messages, code); ok {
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

// sectionMessage finds condition value code in one message section, as
// the definition that the message services use.
//
// The facility's name is the section's own: the section's facility
// table has a row for each facility that its source declared. A section
// with no row for the facility is not one that the Message utility
// makes. For such a section the name is the system's for the facility
// number, or NONAME.
func sectionMessage(s *section.Section, code uint32) (vmsdef.Message, bool) {
	m, ok := s.Lookup(code)
	if !ok {
		return vmsdef.Message{}, false
	}

	number := code >> 16 & 0xFFF

	facility, ok := s.FacilityName(uint16(number))
	if !ok {
		if facility, ok = vmsdef.FacilityName(number); !ok {
			facility = "NONAME"
		}
	}

	return vmsdef.Message{
		Facility:  facility,
		Ident:     m.Name,
		Text:      m.Text,
		FAOCount:  int(m.FAOCount),
		UserValue: int(m.UserValue),
	}, true
}

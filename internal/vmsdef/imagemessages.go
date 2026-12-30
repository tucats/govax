package vmsdef

import (
	"fmt"
	"sync"

	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsimage"
)

// Messages that are compiled into images
// (docs/planning/PHASE-214 - message utility.md, Decisions 9, 15, and 19).
//
// # Where a library's messages are
//
// On VMS a library brings its own messages. The Message utility compiles
// a source file of messages into an object module, the linker puts the
// module's message section in the library's image, and a program that
// uses the library finds the text there while it runs. govax's libraries
// do the same: HFSRTL.EXE holds the messages of the HFS facility,
// compiled from HFSMSG.MSG. A VAX program finds them as it does on VMS,
// through the image activator and $GETMSG (internal/corevms's
// findMessage).
//
// The source file is the one definition of each message. No table in
// this package repeats the texts. Where Go code needs one of them, this
// file reads it out of the library's image, which govax embeds.
//
// # Go code that reports a library's condition
//
// Some of govax's commands are Go code, not images, and they report the
// conditions of a library too: the Go TYPE reports HFS$_ISDIR for a
// host directory, and RMS's host branches report what package hfs
// returns. On VMS such a command would be an image linked with HFSRTL,
// so it would have the messages. LookupMessage, the lookup that Go
// commands use for their own lines, therefore also looks in the message
// sections of librarySections.
//
// SystemMessage, the last place that the message services look, does
// not. A status of the HFS facility that a program leaves in $STATUS
// has no text for F$MESSAGE once the program's image is gone, as on
// VMS, unless SET MESSAGE has named SYS$MESSAGE:HFSMSG.
//
// # The FORTRAN and PL/I libraries
//
// FTNRTL.EXE and PLIGRTL.EXE hold the messages of the FOR and PLI
// facilities in the same way, compiled from FTNMSG.MSG and PLIGMSG.MSG.
// Those two facilities are also among the system's messages on VMS:
// VMS 7.1's F$MESSAGE found the text of a FOR or PLI value with no image
// running (testdata/msg214b, R01 to R03). So systemLookup looks in the
// message sections of systemSections, and SystemMessage finds them.

// ImageMessageSections returns the message sections of image, a VMS
// image's bytes, in the order that $GETMSG searches them: the order of
// the image's message vectors and, within each, of the vector's
// entries. An entry that points to a message file is left out. An image
// with no messages has none, and that is no error.
func ImageMessageSections(image []byte) ([]*section.Section, error) {
	img, err := vmsimage.ReadImage(image)
	if err != nil {
		return nil, err
	}

	var found []*section.Section

	for _, v := range img.Messages {
		if v.Err != nil {
			return nil, fmt.Errorf("image section %d: %w", v.ISD, v.Err)
		}

		for _, e := range v.Entries {
			if e.Messages != nil {
				found = append(found, e.Messages)
			}
		}
	}

	return found, nil
}

// SectionMessage finds condition value code in one message section and
// returns it as a Message. The value's severity and control bits are
// not part of the search.
//
// The facility's name is the section's own: the section's facility
// table has a row for each facility that its source declared. A section
// with no row for the facility is not one that the Message utility
// makes. For such a section the name is the system's for the facility
// number, or NONAME.
func SectionMessage(s *section.Section, code uint32) (Message, bool) {
	m, ok := s.Lookup(code)
	if !ok {
		return Message{}, false
	}

	// A condition value's facility number is its bits 16 to 27.
	number := code >> 16 & 0xFFF

	facility, ok := s.FacilityName(uint16(number))
	if !ok {
		if facility, ok = FacilityName(number); !ok {
			facility = "NONAME"
		}
	}

	return Message{
		Facility:  facility,
		Ident:     m.Name,
		Text:      m.Text,
		FAOCount:  int(m.FAOCount),
		UserValue: int(m.UserValue),
	}, true
}

// LibraryMessageImages are the libraries of internal/rtlimage whose
// conditions govax's Go code reports, by image name. A library joins
// the list when Go code first raises one of its conditions.
var LibraryMessageImages = []string{"HFSRTL"}

// librarySections are the message sections of LibraryMessageImages,
// read the first time that a lookup finds a value nowhere else.
//
// An image that can't be read, or that has no message section, gives
// nothing here and no panic: the generator that rebuilds a library runs
// with the image as it was before. The tests hold each committed image
// to its message source (TestMessageImages).
var librarySections = sync.OnceValue(func() []*section.Section {
	var found []*section.Section

	for _, name := range LibraryMessageImages {
		if data, ok := rtlimage.Image(name); ok {
			list, _ := ImageMessageSections(data)
			found = append(found, list...)
		}
	}

	return found
})

// libraryMessage finds code in the message sections of the libraries
// that Go code stands linked with.
func libraryMessage(code uint32) (Message, bool) {
	return sectionsMessage(librarySections(), code)
}

// sectionsMessage finds code in the first of sections that has it.
func sectionsMessage(sections []*section.Section, code uint32) (Message, bool) {
	for _, s := range sections {
		if m, ok := SectionMessage(s, code); ok {
			return m, true
		}
	}

	return Message{}, false
}

// SystemMessageImages names the images whose compiled messages are
// among the system's messages: the FORTRAN and PL/I run-time libraries.
var SystemMessageImages = []string{ftnrtl.Name, plirtl.Name}

// systemImage returns the embedded image named name, one of
// SystemMessageImages.
func systemImage(name string) ([]byte, bool) {
	if data, ok := ftnrtl.Image(name); ok {
		return data, true
	}

	return plirtl.Image(name)
}

// systemSections are the message sections of SystemMessageImages, read
// the first time that a lookup needs them. As librarySections does, an
// image with no message section gives nothing and no panic.
var systemSections = sync.OnceValue(func() []*section.Section {
	var found []*section.Section

	for _, name := range SystemMessageImages {
		if data, ok := systemImage(name); ok {
			list, _ := ImageMessageSections(data)
			found = append(found, list...)
		}
	}

	return found
})

// compiledSystemMessage finds code among the system's messages that are
// compiled into images.
func compiledSystemMessage(code uint32) (Message, bool) {
	// Only FOR's and PLI's own messages are there. The test keeps every
	// other lookup, most of them, from reading the two images.
	if code&facilitySpecific == 0 {
		return Message{}, false
	}

	if fac := code >> 16 & 0xFFF; fac != FORFacility && fac != PLIFacility {
		return Message{}, false
	}

	return sectionsMessage(systemSections(), code)
}

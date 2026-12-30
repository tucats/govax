package libmsg

import (
	"fmt"
	"sync"

	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
)

// Libraries are the libraries of internal/rtlimage whose messages Go
// code reports, by image name. A library joins the list when Go code
// first raises one of its conditions.
var Libraries = []string{"HFSRTL"}

// init offers the libraries' messages to vmsdef.LookupMessage.
// Registering costs nothing: an image is read the first time that a
// lookup finds no message anywhere else.
func init() {
	vmsdef.RegisterLibraryMessages(Find)
}

// Find returns the message for condition value code from the message
// sections of Libraries, and true, or false if none of them has it. The
// value's severity and control bits are not part of the search.
func Find(code uint32) (vmsdef.Message, bool) {
	for _, s := range sections() {
		if m, ok := FromSection(s, code); ok {
			return m, true
		}
	}

	return vmsdef.Message{}, false
}

// sections returns the message sections of Libraries' images, read once.
// The images are embedded in govax and checked by the tests, so one
// that has no message section is a mistake in the build, and panics.
var sections = sync.OnceValue(func() []*section.Section {
	var found []*section.Section

	for _, name := range Libraries {
		data, ok := rtlimage.Image(name)
		if !ok {
			panic("libmsg: no library " + name)
		}

		list, err := Sections(data)
		if err != nil {
			panic(fmt.Sprintf("libmsg: %s: %v", name, err))
		}

		if len(list) == 0 {
			panic("libmsg: " + name + " has no message section")
		}

		found = append(found, list...)
	}

	return found
})

// Sections returns the message sections of image, a VMS image's bytes,
// in the order that $GETMSG searches them: the order of the image's
// message vectors and, within each, of the vector's entries. An entry
// that points to a message file is left out.
func Sections(image []byte) ([]*section.Section, error) {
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

// FromSection finds condition value code in one message section and
// returns it as the definition that govax's message formatting takes.
//
// The facility's name is the section's own: the section's facility
// table has a row for each facility that its source declared. A section
// with no row for the facility is not one that the Message utility
// makes. For such a section the name is the system's for the facility
// number, or NONAME.
func FromSection(s *section.Section, code uint32) (vmsdef.Message, bool) {
	m, ok := s.Lookup(code)
	if !ok {
		return vmsdef.Message{}, false
	}

	// A condition value's facility number is its bits 16 to 27.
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

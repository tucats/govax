package vmsimage

import "github.com/tucats/govax/internal/message/section"

// MessageFileEntries returns the message vector of data, a message
// file's bytes, and whether data is a message file.
//
// A message file is an image whose first image section is a message
// section. That is what LINK/SHAREABLE makes of a message object module
// alone, and VMS 7.1's SET MESSAGE accepted three such files. It refused
// a program that has a message section among its sections, a program
// whose message section points to another file, and a shareable image
// whose message section follows a section of code (testdata/msg214b's
// M06). Which test of the image VMS makes is unconfirmed; this one
// agrees with every case of the probe.
//
// The file's own messages are what its user is given. A file whose
// vector holds only pointers to other files has none, and is refused.
//
// Two things read a message file by this rule: SET MESSAGE, for the
// process message file, and the message services, for the file that a
// message pointer in an image names
// (docs/planning/PHASE-214 - message utility.md, Decisions 11 and 13).
func MessageFileEntries(data []byte) ([]section.Entry, bool) {
	img, err := ReadImage(data)
	if err != nil || len(img.Messages) == 0 {
		return nil, false
	}

	first := img.Messages[0]
	if first.ISD != 0 || first.Err != nil {
		return nil, false
	}

	for _, e := range first.Entries {
		if e.Messages != nil {
			return first.Entries, true
		}
	}

	return nil, false
}

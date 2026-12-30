package machine

import (
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/vmsimage"
)

// An image's messages (docs/planning/PHASE-214 - message utility.md,
// Decision 8). The image activator reads an image's message sections
// from the image file when it loads the image (finishLoad, ICB.Messages)
// and tells the process, whose message services search them
// (corevms's imagemessages.go).

// noteMessages gives p's process the message sections of the images that
// are on its list now: the main image's first, then each shareable
// image's in the order that the images were activated. It is called
// whenever the list changes: an image loaded, an image that
// LIB$FIND_IMAGE_SYMBOL activated and that failed taken off, and the list
// emptied for the next image.
func (p *ImageProcess) noteMessages() {
	env := p.process()
	if env == nil {
		return
	}

	var entries []section.Entry

	for _, icb := range p.ICBList {
		entries = append(entries, icb.Messages...)
	}

	env.SetImageMessages(entries)
	env.SetMessagePointerReader(p.readMessagePointer)
}

// readMessagePointer reads the message file that a message pointer in
// one of p's images names, file, and returns its message vector, or nil
// (corevms.MessagePointerReader). The message services call it the first
// time that a message is not found before the pointer.
//
// The file is found on the mounted volumes, with the default
// SYS$MESSAGE:.EXE (rms.FindMessageFile), and it must be a message file
// by SET MESSAGE's rule (vmsimage.MessageFileEntries).
//
// It is read with the process's own access, never with the privileges
// of an installed image
// (docs/planning/PHASE-214 - message utility.md, Decision 11): the
// pointer's text is the image's, but logical names that the user defines
// may lead it to any file, and what the file holds is then shown to the
// user. So the credentials are the process's without the image's
// privileges (OwnCredentials), and for an image installed with
// privileges only executive- and kernel-mode logical names lead to the
// file, as they do to its shareable images (findShareable). Both rules
// are govax's own, unconfirmed.
//
// A file of more than limit bytes is not read (corevms.MaxPointerFiles).
// The size returned is the size of a file that was read, 0 otherwise.
func (p *ImageProcess) readMessagePointer(file string, limit int64) ([]section.Entry, int64) {
	session := p.session()
	if session == nil {
		return nil, 0
	}

	if p.privilegedMain() {
		session = session.InnerModes(lnm.Executive)
	}

	if env := p.process(); env != nil {
		// A copy of the session, so that the process's own is as it was.
		view := *session
		view.Credentials = env.OwnCredentials
		session = &view
	}

	loc, err := session.FindMessageFile(file)
	if err != nil {
		return nil, 0
	}

	data, _, err := session.ReadRawFileUpTo(loc, limit)
	if err != nil {
		return nil, 0
	}

	// A file that is not a message file was read all the same, so its
	// size counts.
	entries, ok := vmsimage.MessageFileEntries(data)
	if !ok {
		return nil, int64(len(data))
	}

	return entries, int64(len(data))
}

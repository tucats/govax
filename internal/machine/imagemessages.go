package machine

import "github.com/tucats/govax/internal/message/section"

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
}

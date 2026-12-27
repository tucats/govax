package anl

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
)

// This file is ANALYZE/IMAGE's report of an image's fixup section
// (docs/planning/PHASE-40 - ANALYZE IMAGE.md): what the image activator patches
// once it has mapped the shareable images the program uses.

// refsPerLine is how many references a reference fixup list shows on a
// line. The fixtures show up to four on one line and never more
// (unconfirmed: four fits ANALYZE's 80 columns with room to spare, so
// the real limit may be higher).
const refsPerLine = 4

// fixupSection describes the fixup section, which starts a new page.
func (a *imageAnalyzer) fixupSection() {
	f := a.img.Fixups
	if f == nil && a.img.IAFVA != 0 {
		// The header names a fixup section that couldn't be found.
		a.problems(vmsimage.PartFixups)

		return
	}

	a.page("IMAGE ACTIVATOR FIXUP SECTION")
	a.blank()
	a.blank()

	// An image whose header names none (a based shareable image with
	// nothing to fix up: testdata/link68's SHR3.ANI).
	if f == nil {
		a.line("\tThere is no fixup section in this image.")
		a.blank()

		return
	}

	a.part("Fixed Information")
	a.flagList("\t\t", "Flags:", iafFlagBits, f.Flags)
	a.line(fmt.Sprintf("\t\tshareable image count: %d", f.ShareCount))
	a.line(fmt.Sprintf("\t\textra image count: %d", f.Extra))
	a.blank()

	if f.ShlOffset != 0 {
		a.part("Shareable Image List")

		for i, name := range f.Shared {
			if i == 0 {
				a.line("\t\t0)  this image")
			} else {
				a.line(fmt.Sprintf("\t\t%d)  %s", i, quote(name)))
			}
		}

		a.blank()
	}

	if f.GFixOffset != 0 {
		a.part("G^ Reference Fixups")
		a.refLists(f.GRefs, false)
	}

	if f.DotAddrOffset != 0 {
		a.part(fmt.Sprintf(".ADDRESS Reference Fixups (relative to %%X'%08X')", f.Base))
		a.refLists(f.DotAddrRefs, a.img.Type == imageTypeShareable)
	}

	if f.ChgPrtOffset != 0 {
		a.part(fmt.Sprintf("Protection Change Fixups (relative to %%X'%08X')", f.Base))

		for i, p := range f.Protections {
			if i > 0 {
				a.blank()
			}

			a.line(fmt.Sprintf("\t\taddress: %%X'%08X', page count: %d", p.Address, p.Pages))
			a.line("\t\tprotection: " + protectionName(p.Code))

			if !strings.HasPrefix(protectionName(p.Code), "PRT$C_") {
				a.fail("Protection code %d is undefined.", p.Code)
			}
		}

		a.blank()
	}

	if a.hasProblems(vmsimage.PartFixups) {
		a.problems(vmsimage.PartFixups)
		a.blank()
	}
}

// hasProblems reports whether part of the image has problems to show.
func (a *imageAnalyzer) hasProblems(part vmsimage.Part) bool {
	for _, p := range a.img.Problems {
		if p.Part == part {
			return true
		}
	}

	return false
}

// refLists shows each shareable image's references, each list followed
// by a blank line. self allows a list for image 0, the image itself: a
// shareable image's .ADDRESS longwords that hold its own addresses
// (testdata/link68's SHR1.ANI, "3 references to image 0").
func (a *imageAnalyzer) refLists(lists []vmsimage.RefList, self bool) {
	for _, l := range lists {
		n := len(l.Values)
		a.keep(keepImageItem, fmt.Sprintf("\t\t%d reference%s to image %d:", n, plural(n), l.Image))

		if l.Image == 0 && !self || int(l.Image) >= len(a.img.Fixups.Shared) {
			a.fail("Image %d is not a shareable image in the shareable image list.", l.Image)
		}

		for i := 0; i < n; i += refsPerLine {
			var b strings.Builder

			b.WriteString("\t\t\t")

			for _, v := range l.Values[i:min(i+refsPerLine, n)] {
				fmt.Fprintf(&b, "  %08X", v)
			}

			a.line(b.String())
		}

		a.blank()
	}
}

// protectionName names a page protection code from PRT$C_.
func protectionName(code uint16) string {
	for name, v := range vmsdef.Symbols {
		if strings.HasPrefix(name, "PRT$C_") && v == uint32(code) && name != "PRT$C_RESERVED" {
			return name
		}
	}

	return fmt.Sprintf("unknown (%d)", code)
}

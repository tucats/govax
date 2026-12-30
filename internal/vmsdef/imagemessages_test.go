package vmsdef_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/message"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestHFSMessages: Go code finds each of HFS's messages through
// vmsdef.LookupMessage, with the text of HFSMSG.MSG, and the system's
// messages have none of them: a status of HFS's left in $STATUS has no
// text once its image is gone, as on VMS
// (docs/planning/PHASE-214 - message utility.md, Decision 18).
func TestHFSMessages(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		code        uint32
		ident, text string
	}{
		{vmsdef.HFSHostFile, "HOSTFILE", "file specification is a host file"},
		{vmsdef.HFSNotHostFile, "NOTHOSTFILE", "file specification is not a host file"},
		{vmsdef.HFSIsDir, "ISDIR", "file is a directory"},
	} {
		m, ok := vmsdef.LookupMessage(c.code)
		if !ok || m.Facility != "HFS" || m.Ident != c.ident || m.Text != c.text || m.FAOCount != 0 {
			t.Errorf("LookupMessage(%#x) = %+v, %v; want HFS-%s, %q", c.code, m, ok, c.ident, c.text)
		}

		// The severity is not part of the search: the same message with
		// its severity changed to fatal (4) is found.
		if m, ok := vmsdef.LookupMessage(c.code&^7 | 4); !ok || m.Ident != c.ident {
			t.Errorf("LookupMessage(%#x as fatal) = %+v, %v", c.code, m, ok)
		}

		if m, ok := vmsdef.SystemMessage(c.code); ok {
			t.Errorf("SystemMessage(%#x) = %+v: the system's messages have a library's", c.code, m)
		}
	}

	// A message that the library doesn't have, in its facility, and a
	// message of a library that no Go code stands for.
	for _, code := range []uint32{vmsdef.HFSFacility<<16 | 1<<15 | 100<<3, vmsdef.JSONSyntax} {
		if m, ok := vmsdef.LookupMessage(code); ok {
			t.Errorf("LookupMessage(%#x) = %+v, want none", code, m)
		}
	}
}

// TestMessageImages: each library whose messages Go code reads has a
// message source, and its image has one message section.
func TestMessageImages(t *testing.T) {
	t.Parallel()

	for _, name := range vmsdef.LibraryMessageImages {
		lib, ok := rtlimage.Find(name)
		if !ok || lib.Messages == "" {
			t.Errorf("%s: a library of rtlimage's with messages? %v, %q", name, ok, lib.Messages)

			continue
		}

		data, _ := rtlimage.Image(name)

		list, err := vmsdef.ImageMessageSections(data)
		if err != nil || len(list) != 1 {
			t.Errorf("%s: %d message sections, %v; want 1", name, len(list), err)
		}
	}

	// An image with no messages has no sections, and no error.
	data, _ := rtlimage.Image("LIBRTL")
	if list, err := vmsdef.ImageMessageSections(data); err != nil || len(list) != 0 {
		t.Errorf("LIBRTL: %d message sections, %v; want none", len(list), err)
	}

	// Bytes that are no image are an error, not a panic.
	if _, err := vmsdef.ImageMessageSections([]byte("not an image")); err == nil {
		t.Error("ImageMessageSections of bytes that are no image: no error")
	}
}

// TestConstantsMatchSource holds vmsdef's HFS$_ constants to HFSMSG.MSG,
// the definition (Decision 16): every symbol that the Message utility
// defines from the source is a constant of the same name and value, and
// every HFS$_ constant is such a symbol. The image's section has each
// message of the source, so the committed library is the source's.
func TestConstantsMatchSource(t *testing.T) {
	t.Parallel()

	lib, _ := rtlimage.Find("HFSRTL")

	text, err := fs.ReadFile(rtlimage.Files, lib.MessageSource())
	if err != nil {
		t.Fatal(err)
	}

	r := message.Compile([]message.Source{{Name: lib.MessageName(), Spec: lib.MessageSource(), Text: text}})
	if !r.OK() {
		t.Fatalf("%s: %v", lib.MessageSource(), r.Diagnostics)
	}

	defined := map[string]uint32{}

	for _, s := range r.Symbols {
		defined[s.Name] = s.Value

		if want, ok := vmsdef.HFSDefinitions[s.Name]; !ok || want != s.Value {
			t.Errorf("%s is %#x in %s, and %#x in vmsdef.HFSDefinitions (there: %v)", s.Name, s.Value, lib.MessageSource(), want, ok)
		}
	}

	for name, want := range vmsdef.HFSDefinitions {
		if !strings.HasPrefix(name, "HFS$_") {
			continue // an item code or a flag, not a condition
		}

		if value, ok := defined[name]; !ok || value != want {
			t.Errorf("%s is %#x in vmsdef.HFSDefinitions, and %#x in %s (there: %v)", name, want, value, lib.MessageSource(), ok)
		}
	}

	// The committed image's section holds the source's messages.
	data, _ := rtlimage.Image(lib.Name)

	list, err := vmsdef.ImageMessageSections(data)
	if err != nil || len(list) != 1 {
		t.Fatalf("%s: %d message sections, %v", lib.Name, len(list), err)
	}

	if got, want := len(list[0].Messages), len(r.Section.Messages); got != want {
		t.Errorf("%s has %d messages, its source %d", lib.Name, got, want)
	}

	for _, m := range r.Section.Messages {
		if got, ok := list[0].Lookup(m.Code); !ok || got != m {
			t.Errorf("%s: message %#x is %+v (found: %v), the source's %+v", lib.Name, m.Code, got, ok, m)
		}
	}
}

// govaxFORConditions are the FOR conditions that are govax's own, for
// Fortran 90's statements: VMS's symbols have none of these names.
// Every other symbol of FTNMSG.MSG must be one of VMS's.
var govaxFORConditions = map[string]bool{
	"FOR$_NOTCONFOR": true, "FOR$_ALREADYALLOC": true, "FOR$_NOTALLOC": true,
	"FOR$_BADARRDESC": true, "FOR$_BADDEALLOC": true, "FOR$_BADREPEAT": true,
	"FOR$_REAWRIFIL": true, "FOR$_EORDURREA": true, "FOR$_BADADVANCE": true,
	"FOR$_NONADVUNIT": true, "FOR$_RECTOOSHO": true, "FOR$_NOTASSOC": true,
	"FOR$_UNALLOCATED": true,
}

// TestSystemMessageSources holds FTNMSG.MSG and PLIGMSG.MSG, the
// definitions of the FOR and PLI facilities' messages (Decision 19), to
// VMS's symbols, and the committed libraries to the sources:
//
//   - Every symbol that the Message utility defines from a source has
//     the value, severity included, of VMS's symbol of the same name
//     (vmsdef.LibrarySymbols), or is one of govax's own FOR conditions.
//   - Every PLI$_ symbol of VMS's is defined by PLIGMSG.MSG. (VMS has
//     FOR$_ symbols for messages that govax has no text of.)
//   - The library's message section holds the source's messages, and
//     vmsdef.SystemMessage finds each: the two facilities are among the
//     system's messages, as on VMS.
func TestSystemMessageSources(t *testing.T) {
	t.Parallel()

	ftnImage, _ := ftnrtl.Image(ftnrtl.Name)
	pliImage, _ := plirtl.Image(plirtl.Name)

	for _, c := range []struct {
		facility string // the facility's name
		number   uint32 // and its number
		files    fs.FS
		source   string
		image    []byte
		complete bool // every symbol of VMS's is defined
		own      map[string]bool
	}{
		{"FOR", vmsdef.FORFacility, ftnrtl.Files, ftnrtl.SourceDir + "/ftnmsg.msg", ftnImage, false, govaxFORConditions},
		{"PLI", vmsdef.PLIFacility, plirtl.Files, plirtl.SourceDir + "/pligmsg.msg", pliImage, true, nil},
	} {
		text, err := fs.ReadFile(c.files, c.source)
		if err != nil {
			t.Fatal(err)
		}

		r := message.Compile([]message.Source{{Name: c.facility, Spec: c.source, Text: text}})
		if !r.OK() {
			t.Fatalf("%s: %v", c.source, r.Diagnostics)
		}

		prefix := c.facility + "$_"
		defined := map[string]bool{}

		for _, s := range r.Symbols {
			defined[s.Name] = true

			want, ok := vmsdef.LibrarySymbols[s.Name]

			switch {
			case s.Name == prefix+"FACILITY":
				// The facility's number, which the utility defines
				// with every facility. VMS's symbols have FOR's.
				if s.Value != c.number || ok && want != c.number {
					t.Errorf("%s is %d in %s, want %d (VMS's symbol: %d, %v)", s.Name, s.Value, c.source, c.number, want, ok)
				}

			case c.own[s.Name]:
				if ok {
					t.Errorf("%s is listed as govax's own, and VMS has it (%#x)", s.Name, want)
				}

			case !ok:
				t.Errorf("%s defines %s (%#x), which VMS's symbols don't have", c.source, s.Name, s.Value)

			case want != s.Value:
				t.Errorf("%s is %#x in %s, and VMS's %#x", s.Name, s.Value, c.source, want)
			}
		}

		if !defined[prefix+"FACILITY"] {
			t.Errorf("%s defines no %sFACILITY", c.source, prefix)
		}

		if c.complete {
			for name := range vmsdef.LibrarySymbols {
				if strings.HasPrefix(name, prefix) && !defined[name] {
					t.Errorf("%s does not define VMS's %s", c.source, name)
				}
			}
		}

		// The committed image's section holds the source's messages.
		list, err := vmsdef.ImageMessageSections(c.image)
		if err != nil || len(list) != 1 {
			t.Fatalf("%s: %d message sections in the library, %v", c.facility, len(list), err)
		}

		if got, want := len(list[0].Messages), len(r.Section.Messages); got != want {
			t.Errorf("%s: the library has %d messages, its source %d", c.facility, got, want)
		}

		for _, m := range r.Section.Messages {
			if got, ok := list[0].Lookup(m.Code); !ok || got != m {
				t.Errorf("%s: message %#x is %+v in the library (found: %v), the source's %+v", c.facility, m.Code, got, ok, m)
			}

			// The system's messages have it, under the facility's name,
			// by any severity.
			for sev := uint32(0); sev < 8; sev++ {
				got, ok := vmsdef.SystemMessage(m.Code&^7 | sev)
				if !ok || got.Facility != c.facility || got.Ident != m.Name || got.Text != m.Text || got.FAOCount != int(m.FAOCount) {
					t.Errorf("%s: SystemMessage(%#x) = %+v, %v; the source's %+v", c.facility, m.Code&^7|sev, got, ok, m)
				}
			}
		}

		// A number of the facility that has no message has none.
		if m, ok := vmsdef.SystemMessage(c.number<<16 | 1<<15 | 2000<<3 | 4); ok {
			t.Errorf("%s: a message for number 2000: %+v", c.facility, m)
		}
	}
}

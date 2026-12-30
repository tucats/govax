package libmsg

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/message"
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
		if m, ok := Find(c.code&^7 | 4); !ok || m.Ident != c.ident {
			t.Errorf("Find(%#x as fatal) = %+v, %v", c.code, m, ok)
		}

		if m, ok := vmsdef.SystemMessage(c.code); ok {
			t.Errorf("SystemMessage(%#x) = %+v: the system's messages have a library's", c.code, m)
		}
	}

	// A message that the library doesn't have, in its facility and in
	// another.
	for _, code := range []uint32{vmsdef.HFSFacility<<16 | 1<<15 | 100<<3, vmsdef.JSONSyntax} {
		if m, ok := Find(code); ok {
			t.Errorf("Find(%#x) = %+v, want none", code, m)
		}
	}
}

// TestLibraries: each library that this package reads has a message
// source, and its image has one message section.
func TestLibraries(t *testing.T) {
	t.Parallel()

	for _, name := range Libraries {
		lib, ok := rtlimage.Find(name)
		if !ok || lib.Messages == "" {
			t.Errorf("%s: a library of rtlimage's with messages? %v, %q", name, ok, lib.Messages)

			continue
		}

		data, _ := rtlimage.Image(name)

		list, err := Sections(data)
		if err != nil || len(list) != 1 {
			t.Errorf("%s: %d message sections, %v; want 1", name, len(list), err)
		}
	}

	// An image with no messages has no sections, and no error.
	data, _ := rtlimage.Image("LIBRTL")
	if list, err := Sections(data); err != nil || len(list) != 0 {
		t.Errorf("LIBRTL: %d message sections, %v; want none", len(list), err)
	}

	// Bytes that are no image are an error, not a panic.
	if _, err := Sections([]byte("not an image")); err == nil {
		t.Error("Sections of bytes that are no image: no error")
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

	list, err := Sections(data)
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

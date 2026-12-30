package build

import (
	"bytes"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/libmsg"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/message"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestCommittedImage checks that the committed jsonrtl.exe is what its
// sources build. Run "go generate ./internal/jsonrtl" after a change to
// them.
func TestCommittedImage(t *testing.T) {
	committed, ok := jsonrtl.Image("jsonrtl")
	if !ok {
		t.Fatal("no built-in JSONRTL")
	}

	// The committed image is built again with the version that it names
	// (buildver.Committed), so a new build of govax breaks nothing.
	built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
		return Build(jsonrtl.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(built, committed) {
		t.Error("jsonrtl.exe isn't what its sources build; run go generate ./internal/jsonrtl")
	}

	// The message file, in the same way.
	committed = jsonrtl.MessageImage()

	built, err = buildver.Committed(committed, func(version string) ([]byte, error) {
		return BuildMessageFile(jsonrtl.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(built, committed) {
		t.Error("jsonmsg.exe isn't what its source builds; run go generate ./internal/jsonrtl")
	}
}

// TestImage checks the global symbol table of the image: its name, its
// match control, and that each routine in vmsdef.JSONRoutines is a
// universal symbol at its offset in the transfer vector. An entry is 8
// bytes, and the list is in the order of the vector, so routine i is at
// offset 8*i. Those offsets must never change: add a routine at the end of
// the vector and of the list, and raise the minor number here and in
// jsonrtl.opt.
func TestImage(t *testing.T) {
	data, _ := jsonrtl.Image(jsonrtl.Name)

	src, name, err := link.ReadShareableImage(data)
	if err != nil || name != jsonrtl.Name {
		t.Fatalf("ReadShareableImage: %q, %v", name, err)
	}

	image, ok := src.Image(jsonrtl.Name)
	if !ok || image.Match != link.MatchLEQ || image.MajorID != 1 || image.MinorID != 0 {
		t.Errorf("image %+v", image)
	}

	for i, symbol := range vmsdef.JSONRoutines {
		if !strings.HasPrefix(symbol, jsonrtl.Prefix) {
			t.Errorf("%s doesn't start with %s, so LINK would never ask the image about it", symbol, jsonrtl.Prefix)
		}

		d, ok, _ := src.Lookup(symbol)
		if want := uint32(8 * i); !ok || d.Image != jsonrtl.Name || d.Value != want {
			t.Errorf("%s: %+v, want offset %d in JSONRTL", symbol, d, want)
		}
	}

	if _, ok := jsonrtl.Image("LIBRTL"); ok {
		t.Error("Image answered for LIBRTL")
	}
}

// TestDefinitionsAgree checks that the library's own macro $JSONDEF
// (src/jsonmac.mar) gives every public name the value that package vmsdef
// gives it, and defines no other. The sources carry their own copy of the
// names so that their directory builds without the system macro library
// of govax; everything else (the system macro library, the FORTRAN and
// PL/I definition modules, LINK, $GETMSG) takes the names from vmsdef
// (docs/planning/PHASE-213 - JSON library.md, Decision 20).
func TestDefinitionsAgree(t *testing.T) {
	text, err := fs.ReadFile(jsonrtl.Files, path.Join(jsonrtl.SourceDir, jsonrtl.MacroFile))
	if err != nil {
		t.Fatal(err)
	}

	// The lines between ".MACRO $JSONDEF" and its ".ENDM", each
	// "NAME = value", the value decimal or ^X and hexadecimal digits.
	definition := regexp.MustCompile(`^(JSON\$\w+)\s*=\s*(\^X)?([0-9A-F]+)\b`)
	inMacro := false
	got := map[string]uint32{}

	for _, line := range strings.Split(string(text), "\n") {
		fields := strings.Fields(line)

		switch {
		case len(fields) >= 2 && fields[0] == ".MACRO":
			inMacro = fields[1] == "$JSONDEF"
		case len(fields) >= 1 && fields[0] == ".ENDM":
			inMacro = false
		case inMacro:
			m := definition.FindStringSubmatch(line)
			if m == nil {
				continue
			}

			base := 10
			if m[2] != "" {
				base = 16
			}

			value, err := strconv.ParseUint(m[3], base, 32)
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}

			got[m[1]] = uint32(value)
		}
	}

	for name, want := range vmsdef.JSONDefinitions {
		if value, ok := got[name]; !ok || value != want {
			t.Errorf("%s is %#x in %s (defined: %v), and %#x in vmsdef", name, value, jsonrtl.MacroFile, ok, want)
		}
	}

	for name := range got {
		if _, ok := vmsdef.JSONDefinitions[name]; !ok {
			t.Errorf("%s defines %s, which vmsdef.JSONDefinitions doesn't have", jsonrtl.MacroFile, name)
		}
	}

	// Each condition has a message in the library's image, in the JSON
	// facility, and the system's messages have none of them: the
	// messages are the library's own (TestConstantsMatchSource).
	committed, _ := jsonrtl.Image("jsonrtl")

	sections, err := libmsg.Sections(committed)
	if err != nil || len(sections) != 1 {
		t.Fatalf("jsonrtl.exe: %d message sections, %v; want 1", len(sections), err)
	}

	for name, value := range vmsdef.JSONDefinitions {
		if !strings.HasPrefix(name, "JSON$_") || name == "JSON$_FACILITY" {
			continue
		}

		m, ok := libmsg.FromSection(sections[0], value)
		if !ok || m.Facility != "JSON" || "JSON$_"+m.Ident != name {
			t.Errorf("%s (%#x): message %+v, %v", name, value, m, ok)
		}

		if m, ok := vmsdef.LookupMessage(value); ok {
			t.Errorf("%s (%#x): vmsdef has the message %+v", name, value, m)
		}
	}
}

// TestConstantsMatchSource holds vmsdef's JSON$_ constants to
// JSONMSG.MSG, the definition
// (docs/planning/PHASE-214 - message utility.md, Decision 16): every
// symbol that the Message utility defines from the source is a constant
// of the same name and value, and every JSON$_ constant is such a
// symbol. Both the library's section and the message file's hold the
// source's messages.
func TestConstantsMatchSource(t *testing.T) {
	source := path.Join(jsonrtl.SourceDir, jsonrtl.MessageSource)

	text, err := fs.ReadFile(jsonrtl.Files, source)
	if err != nil {
		t.Fatal(err)
	}

	r := message.Compile([]message.Source{{Name: jsonrtl.MessageName, Spec: source, Text: text}})
	if !r.OK() {
		t.Fatalf("%s: %v", source, r.Diagnostics)
	}

	defined := map[string]uint32{}

	for _, s := range r.Symbols {
		defined[s.Name] = s.Value

		if want, ok := vmsdef.JSONDefinitions[s.Name]; !ok || want != s.Value {
			t.Errorf("%s is %#x in %s, and %#x in vmsdef.JSONDefinitions (there: %v)", s.Name, s.Value, source, want, ok)
		}
	}

	for name, want := range vmsdef.JSONDefinitions {
		if !strings.HasPrefix(name, "JSON$_") {
			continue // a type code, not a condition
		}

		if value, ok := defined[name]; !ok || value != want {
			t.Errorf("%s is %#x in vmsdef.JSONDefinitions, and %#x in %s (there: %v)", name, want, value, source, ok)
		}
	}

	library, _ := jsonrtl.Image("jsonrtl")

	for name, image := range map[string][]byte{"jsonrtl.exe": library, jsonrtl.MessageFile: jsonrtl.MessageImage()} {
		list, err := libmsg.Sections(image)
		if err != nil || len(list) != 1 {
			t.Errorf("%s: %d message sections, %v; want 1", name, len(list), err)

			continue
		}

		if got, want := len(list[0].Messages), len(r.Section.Messages); got != want {
			t.Errorf("%s has %d messages, the source %d", name, got, want)
		}

		for _, m := range r.Section.Messages {
			if got, ok := list[0].Lookup(m.Code); !ok || got != m {
				t.Errorf("%s: message %#x is %+v (found: %v), the source's %+v", name, m.Code, got, ok, m)
			}
		}
	}
}

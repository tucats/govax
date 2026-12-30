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
	"github.com/tucats/govax/internal/link"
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

	// Each condition has a message, in the JSON facility.
	for name, value := range vmsdef.JSONDefinitions {
		if !strings.HasPrefix(name, "JSON$_") || name == "JSON$_FACILITY" {
			continue
		}

		m, ok := vmsdef.LookupMessage(value)
		if !ok || m.Facility != "JSON" || "JSON$_"+m.Ident != name {
			t.Errorf("%s (%#x): message %+v, %v", name, value, m, ok)
		}
	}
}

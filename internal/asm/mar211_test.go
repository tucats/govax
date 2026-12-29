package asm

import (
	"os"
	"path/filepath"
	"testing"
)

// mar211Dir is Phase 211's MACRO fixtures probe: ten sources, each
// asking one rule that govax's MACRO had chosen by analogy, with VMS
// 7.1's MACRO's object, listing, and ANALYZE/OBJECT report for each in
// vax/ (testdata/mar211/README.md).
var mar211Dir = filepath.Join("..", "..", "testdata", "mar211")

// TestMar211Objects assembles each fixture and holds govax's object to
// VMS's, record for record. Fixtures G and I assemble with errors, which
// is what they ask about; VMS's MACRO writes their objects all the same,
// marked as having errors, and so does govax.
func TestMar211Objects(t *testing.T) {
	failing := map[string]bool{"ma211g": true, "ma211i": true}

	for _, name := range []string{"ma211a", "ma211b", "ma211c", "ma211d", "ma211e", "ma211f", "ma211g", "ma211h", "ma211i", "ma211j"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join(mar211Dir, name+".mar"))
			if err != nil {
				t.Fatal(err)
			}

			a := macroAssembler()

			switch _, err := a.Assemble(string(src)); {
			case failing[name] && err == nil:
				t.Fatal("assembly succeeded, want errors")
			case !failing[name] && err != nil:
				t.Fatalf("assemble: %v", err)
			}

			requireSameObject(t, a, readObjectFile(t, filepath.Join(mar211Dir, "vax", name+".obj")))
		})
	}
}

// TestMar211Listings holds govax's listing of each fixture to VMS's,
// line for line, as TestFixtureListings does for the older fixtures.
// Fixtures G and I assemble with errors, which is what they ask about:
// the line that each error is listed on, and its text.
func TestMar211Listings(t *testing.T) {
	for _, name := range []string{"ma211a", "ma211b", "ma211c", "ma211d", "ma211e", "ma211f", "ma211g", "ma211h", "ma211i", "ma211j"} {
		t.Run(name, func(t *testing.T) {
			listing := filepath.Join(mar211Dir, "vax", name+".lis")

			var libs []MacroLibrary

			for _, lib := range listedLibraries(readListing(t, listing)) {
				libs = append(libs, NamedMacroLibrary(newMapLibrary(nil), lib))
			}

			check := listingCheck{fails: name == "ma211g" || name == "ma211i"}

			checkListing(t, filepath.Join(mar211Dir, name+".mar"), listing, libs, check)
		})
	}
}

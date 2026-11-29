package vmsdef

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestCVTMessagesAsVMS holds the CVT facility's messages to VMS 7.1's: each
// of FOR114M's lines in testdata/for114/vax/for114.log ("CVT$_NAME = value:
// %CVT-s-IDENT, text") must be LibrarySymbols' value for the name and
// LookupMessage's identifier and text for the value.
func TestCVTMessagesAsVMS(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "for114", "vax", "for114.log"))
	if err != nil {
		t.Fatal(err)
	}

	re := regexp.MustCompile(`(?m)^(CVT\$_[A-Z]+) = ([0-9A-F]{8}): %CVT-[SEWIF]-([A-Z]+), (.*)$`)
	found := re.FindAllStringSubmatch(string(data), -1)

	if len(found) != len(cvtMessages) {
		t.Fatalf("%d CVT lines in the log, %d messages", len(found), len(cvtMessages))
	}

	for _, f := range found {
		var value uint32

		fmt.Sscanf(f[2], "%X", &value)

		if LibrarySymbols[f[1]] != value {
			t.Errorf("%s is %#x in LibrarySymbols, VMS's %#x", f[1], LibrarySymbols[f[1]], value)
		}

		m, ok := LookupMessage(value)
		if !ok || m.Facility != "CVT" || m.Ident != f[3] || m.Text != f[4] {
			t.Errorf("%s: LookupMessage gives %+v, VMS %s, %q", f[1], m, f[3], f[4])
		}
	}
}

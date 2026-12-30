package vmsdef

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// pliProbeLines returns the lines of Phase 127's PLIMSG probe's file in
// testdata/pli127/vax that start with prefix, split into fields.
func pliProbeLines(t *testing.T, file, prefix string) [][]string {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "..", "testdata", "pli127", "vax", file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var out [][]string

	s := bufio.NewScanner(f)
	for s.Scan() {
		if strings.HasPrefix(s.Text(), prefix) {
			out = append(out, strings.Fields(s.Text()))
		}
	}

	if err := s.Err(); err != nil {
		t.Fatal(err)
	}

	return out
}

// hexValue reads a condition value the probe wrote in hexadecimal.
func hexValue(t *testing.T, s string) uint32 {
	t.Helper()

	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		t.Fatalf("%q isn't hexadecimal", s)
	}

	return uint32(v)
}

// pliKnownShared are stage 1's shared messages govax differs on
// (docs/DEVIATIONS.md, "Shared messages under another facility's name"):
// three system identifications VMS 7.1 shows shorter than govax's VMS
// 7.3 table has them. The shared (SHR$) messages govax lacks, numbers
// ^X200 to ^X27F, are passed over by number.
var pliKnownShared = map[uint32]bool{
	0x001E0AD8: true, // TARGET_GOTO_UNW
	0x001E0FB0: true, // WAIT_CALLERS_MO
	0x001E2570: true, // SLICING_DISABLE
}

// TestPLIMessagesAsVMS holds the PLI facility's messages to VMS 7.1's
// (testdata/pli127, Phase 127's probe). Stage 1's lines ("M number value
// fao user %IDENT") give every message $GETMSG found for facility 30: the
// facility-specific ones must be PLIGMSG.MSG's, with the same
// identification and $FAO count, and the others, the shared messages
// $GETMSG shows under any facility's name, LookupMessage's under PLI's.
// Stage 2's lines ("S PLI$_IDENT value") give each PLI$_ symbol's value,
// severity included, which LibrarySymbols must have.
func TestPLIMessagesAsVMS(t *testing.T) {
	if f := pliProbeLines(t, "pli127-vax.txt", "F "); len(f) != 1 || f[0][2] != "30" {
		t.Fatalf("the probe's facility line is %v, not PLI's 30", f)
	}

	own := map[string]uint32{}

	for _, f := range pliProbeLines(t, "pli127-vax.txt", "M ") {
		value, ident := hexValue(t, f[2]), strings.TrimPrefix(f[5], "%")
		fao, _ := strconv.Atoi(f[3])

		m, ok := LookupMessage(value)

		if value&facilitySpecific == 0 && (pliKnownShared[value] || !ok && value&0x7FF8 >= 0x1000 && value&0x7FF8 < 0x1400) {
			continue
		}

		switch {
		case !ok:
			t.Errorf("%08X (%s): no message", value, ident)
		case m.Facility != "PLI" || m.Ident != ident:
			t.Errorf("%08X: LookupMessage gives %s-%s, VMS PLI-%s", value, m.Facility, m.Ident, ident)
		case value&facilitySpecific != 0 && m.FAOCount != fao:
			t.Errorf("%08X (%s): %d $FAO arguments, VMS %d", value, ident, m.FAOCount, fao)
		}

		if value&facilitySpecific != 0 {
			own["PLI$_"+ident] = value
		}
	}

	// The messages that govax has are those of PLIGMSG.MSG, compiled
	// into PLIGRTL.EXE: as many as VMS has, each found above.
	compiled := 0

	for _, s := range systemSections() {
		if _, ok := s.FacilityName(PLIFacility); ok {
			compiled += len(s.Messages)
		}
	}

	if len(own) != compiled {
		t.Errorf("VMS has %d PLI messages, PLIGMSG.MSG %d", len(own), compiled)
	}

	for _, f := range pliProbeLines(t, "pli127s.txt", "S ") {
		name, value := f[1], hexValue(t, f[2])

		if _, ok := own[name]; !ok {
			continue // a shared message's name: no library defines it
		}

		if LibrarySymbols[name] != value {
			t.Errorf("%s is %#x in LibrarySymbols, VMS's %#x", name, LibrarySymbols[name], value)
		}
	}
}

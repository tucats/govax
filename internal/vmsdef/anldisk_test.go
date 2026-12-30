package vmsdef

import (
	"strings"
	"testing"
)

// TestGovaxFacilitiesDistinct checks that the facility numbers govax
// chose for itself (VMS's own come from its definition files) are each
// used once: two message tables on one facility would give two messages
// the same condition value.
func TestGovaxFacilitiesDistinct(t *testing.T) {
	facilities := map[string]int{
		"GOVAX":    GovaxFacility,
		"HFS":      HFSFacility,
		"JSON":     JSONFacility,
		"FORT":     FORTFacility,
		"PLIG":     PLIGFacility,
		"ANALDISK": AnaldiskFacility,
		"SYSMAN":   SysmanFacility,
		"SMI":      SMIFacility,
		"DISKQ":    DiskqFacility,
	}

	seen := map[int]string{}
	for name, number := range facilities {
		if other, ok := seen[number]; ok {
			t.Errorf("%s and %s are both facility %#x", name, other, number)
		}

		seen[number] = name
	}
}

// TestAnaldiskVMSCodes checks the condition values VMS 7.1 left in
// $STATUS after a fatal error, the inhibit bit taken off (the Phase 163
// probe, V0A).
func TestAnaldiskVMSCodes(t *testing.T) {
	for ident, want := range map[string]uint32{
		"GETDVI":    0x00A58034,
		"INVDEVICE": 0x00A5803C,
		"OPENINDEX": 0x00A58054,
	} {
		if got, ok := AnaldiskCode(ident); !ok || got != want {
			t.Errorf("%s is %#08x, want %#08x", ident, got, want)
		}
	}
}

// TestAnaldiskMessage checks one two-line message: its code, and its
// text with !/ and !_ as a new line and a tab.
func TestAnaldiskMessage(t *testing.T) {
	code, ok := AnaldiskCode("ALLOCCLR")
	if !ok || code>>16 != AnaldiskFacility || code&7 != 0 {
		t.Fatalf("ALLOCCLR is %#x", code)
	}

	got := FormatMessage(code, 10, 20, 1)
	want := "ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 10 to 20, RVN 1"

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	m, ok := LookupMessage(code)
	if !ok || m.Facility != "ANALDISK" || !strings.Contains(m.Text, "incorrectly marked allocated") {
		t.Errorf("LookupMessage(%#x) is %+v, %v", code, m, ok)
	}
}

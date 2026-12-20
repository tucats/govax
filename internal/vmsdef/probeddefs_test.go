package vmsdef

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// probedLists are the probes' lists ProbedDefinitions is made from, each
// "NAME = 0xVALUE" lines (a line "NAME undefined" is a name VMS lacks).
var probedLists = []string{
	filepath.Join("..", "..", "testdata", "get190", "defined.txt"),
	filepath.Join("..", "..", "testdata", "mnt193", "defined.txt"),
	filepath.Join("..", "..", "testdata", "tp197", "defined.txt"),
}

// readProbedList returns the names and values one list gives.
func readProbedList(t *testing.T, path string) map[string]uint32 {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	listed := map[string]uint32{}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		name, value, ok := strings.Cut(scanner.Text(), " = 0x")
		if !ok {
			continue
		}

		v, err := strconv.ParseUint(value, 16, 32)
		if err != nil {
			t.Fatalf("%s: %s: %v", path, name, err)
		}

		listed[name] = uint32(v)
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	return listed
}

// TestProbedDefinitionValues holds ProbedDefinitions to the lists the
// probes gave (Phase 190's testdata/get190/defined.txt, Phase 193's
// testdata/mnt193/defined.txt, Phase 197's testdata/tp197/defined.txt): the same names, the same values, and none
// of them already in the generated tables or govax's own.
func TestProbedDefinitionValues(t *testing.T) {
	listed := map[string]uint32{}

	for _, path := range probedLists {
		for name, value := range readProbedList(t, path) {
			if _, dup := listed[name]; dup {
				t.Errorf("%s is in two lists", name)
			}

			listed[name] = value
		}
	}

	if len(listed) != len(ProbedDefinitions) {
		t.Errorf("the probes list %d names, ProbedDefinitions has %d", len(listed), len(ProbedDefinitions))
	}

	for name, want := range listed {
		got, ok := ProbedDefinitions[name]
		if !ok || got != want {
			t.Errorf("%s: ProbedDefinitions has %#x (%v), the probe %#x", name, got, ok, want)
		}
	}

	for name := range ProbedDefinitions {
		if _, ok := Symbols[name]; ok {
			t.Errorf("%s is in Symbols already", name)
		}

		if _, ok := LibrarySymbols[name]; ok {
			t.Errorf("%s is in LibrarySymbols already", name)
		}

		if _, ok := GovaxDefinitions[name]; ok {
			t.Errorf("%s is govax's own too", name)
		}
	}
}

// TestProbedDefinitionModules checks that each probe's names are in the
// module VMS defines them in.
func TestProbedDefinitionModules(t *testing.T) {
	for name, want := range map[string]string{
		"TRM$_PROMPT":      "$TRMDEF",
		"MNT$_DEVNAM":      "$MNTDEF",
		"MNT$M_SYSTEM":     "$MNTDEF",
		"MNT2$M_DISKQ":     "$MNTDEF",
		"DMT$M_OVR_CHECKS": "$DMTDEF",
		"MT$M_BOT":         "$MTDEF",
		"MT$K_PE_1600":     "$MTDEF",
		"MT2$M_WBC_ENABLE": "$MT2DEF",
	} {
		if got := DefinitionModuleOf(name); got != want {
			t.Errorf("%s's module is %q, want %s", name, got, want)
		}
	}
}

// TestMNTDEFValues spot-checks $MNTDEF's and $DMTDEF's values against the
// probe's capture as read by hand (testdata/mnt193/vax/mnt193.capture,
// case B01), and the V_ names their M_ names imply.
func TestMNTDEFValues(t *testing.T) {
	for name, want := range map[string]uint32{
		"MNT$_DEVNAM":      1,
		"MNT$_FLAGS":       4,
		"MNT$_COMMENT":     0x14,
		"MNT$_UCS":         0x29,
		"MNT$M_SYSTEM":     0x4000,
		"MNT$M_MESSAGE":    0x2000,
		"MNT$V_MESSAGE":    13,
		"MNT$M_MULTI_VOL":  0x80000000,
		"MNT$V_MULTI_VOL":  31,
		"MNT2$M_DISKQ":     1,
		"DMT$M_OVR_CHECKS": 0x20,
		"DMT$V_OVR_CHECKS": 5,
	} {
		if got, ok := ProbedDefinitions[name]; !ok || got != want {
			t.Errorf("%s = %#x (%v), want %#x", name, got, ok, want)
		}
	}

	for _, name := range []string{"MNT$M_INCLUDE", "DMT$M_FORCE", "DMT$M_MINICOPY_REQUIRED"} {
		if _, ok := ProbedDefinitions[name]; ok {
			t.Errorf("%s is defined; VMS 7.1 doesn't define it", name)
		}
	}
}

// TestMTDEFValues spot-checks $MTDEF's and $MT2DEF's values against the
// probe's capture as read by hand (testdata/tp197/vax/tp197.capture, case
// S01), and against what the same capture's drives showed: DEVDEPEND
// %X4C0 for a drive at 1600 bits/inch in Normal-11 format, and %X8105C0
// once the tape had been read at 6250, at the beginning of the tape.
func TestMTDEFValues(t *testing.T) {
	for name, want := range map[string]uint32{
		"MT$M_BOT":          0x10000,
		"MT$V_HWL":          19,
		"MT$M_LOST":         0x100000,
		"MT$V_DENSITY":      8,
		"MT$S_DENSITY":      5,
		"MT$K_GCR_6250":     5,
		"MT$K_NORMAL11":     12,
		"MT2$M_RDC_DISABLE": 0x20000,
	} {
		if got, ok := ProbedDefinitions[name]; !ok || got != want {
			t.Errorf("%s = %#x (%v), want %#x", name, got, ok, want)
		}
	}

	field := func(value uint32, v, s string) uint32 {
		return value >> ProbedDefinitions[v] & (1<<ProbedDefinitions[s] - 1)
	}

	d := ProbedDefinitions

	if field(0x4C0, "MT$V_DENSITY", "MT$S_DENSITY") != d["MT$K_PE_1600"] ||
		field(0x4C0, "MT$V_FORMAT", "MT$S_FORMAT") != d["MT$K_NORMAL11"] {
		t.Error("DEVDEPEND 0x4C0 isn't 1600 bits/inch, Normal-11")
	}

	if field(0x8105C0, "MT$V_DENSITY", "MT$S_DENSITY") != d["MT$K_GCR_6250"] || 0x8105C0&d["MT$M_BOT"] == 0 {
		t.Error("DEVDEPEND 0x8105C0 isn't 6250 bits/inch at the beginning of the tape")
	}
}

package vmsdef

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestTRMDEFValues holds ProbedDefinitions to the list Phase 190's probe
// gave (testdata/get190/defined.txt): the same names, the same values,
// and none of them already in the generated tables.
func TestTRMDEFValues(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "testdata", "get190", "defined.txt"))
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
			t.Fatalf("%s: %v", name, err)
		}

		listed[name] = uint32(v)
	}

	if len(listed) != len(ProbedDefinitions) {
		t.Errorf("the probe lists %d names, ProbedDefinitions has %d", len(listed), len(ProbedDefinitions))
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

	if got := DefinitionModuleOf("TRM$_PROMPT"); got != "$TRMDEF" {
		t.Errorf("TRM$_PROMPT's module is %q, want $TRMDEF", got)
	}
}

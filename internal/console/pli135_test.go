package console

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Phase 135 probe round (testdata/pli135/README.md): P2, complex
// products and quotients, and P3, the shared messages' texts. P1 is
// testdata/pli130's, TestPLI130Probe.

// pli135Lines runs one of the round's MACRO programs on govax and returns
// its lines, and VMS's from testdata/pli135/vax if the round has run.
func pli135Lines(t *testing.T, name string) (got, vms []string) {
	t.Helper()

	dir := filepath.Join("..", "..", "testdata", "pli135")

	src, err := os.ReadFile(filepath.Join(dir, name+".mar"))
	if err != nil {
		t.Fatal(err)
	}

	r0, out := runMacroProgram(t, string(src))
	if r0 != 1 {
		t.Errorf("the program's status = %#x, want 1", r0)
	}

	got = strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r", ""), "\n"), "\n")

	want, err := os.ReadFile(filepath.Join(dir, "vax", name+"-vax.txt"))
	if os.IsNotExist(err) {
		return got, nil
	} else if err != nil {
		t.Fatal(err)
	}

	return got, strings.Split(strings.TrimRight(strings.ReplaceAll(string(want), "\r", ""), "\n"), "\n")
}

// TestPLI135Complex is P2: govax's OTS$MULCG_R3 and OTS$DIVCG_R3 on the 96
// pairs of cmplx135.mar, line for line against VMS 7.1's once the round
// has run; until then, the lines' form.
func TestPLI135Complex(t *testing.T) {
	t.Parallel()

	got, vms := pli135Lines(t, "cmplx135")

	if vms == nil {
		if len(got) != 2*96+1 || got[len(got)-1] != "E 96" {
			t.Fatalf("%d lines, the last %q; want 193, the last \"E 96\"", len(got), at(got, len(got)-1))
		}

		for i, line := range got[:len(got)-1] {
			if want := fmt.Sprintf("%c %d ", "MD"[i%2], i/2); !strings.HasPrefix(line, want) {
				t.Errorf("line %d is %q, want it to begin %q", i+1, line, want)
			}
		}

		return
	}

	for i := range max(len(got), len(vms)) {
		if at(got, i) != at(vms, i) {
			t.Errorf("line %d: govax %q, VMS %q", i+1, at(got, i), at(vms, i))
		}
	}
}

// TestPLI135Messages is P3: shr135.mar runs on govax and asks $GETMSG about
// each of the 128 shared message numbers, under PLI's facility. govax's
// sharedMessages were taken from VMS 7.1's answers, and are held to them
// here, line for line; without the VAX's output, the lines' form.
func TestPLI135Messages(t *testing.T) {
	t.Parallel()

	got, vms := pli135Lines(t, "shr135")

	if len(got) != 129 || got[128] != "E 128" {
		t.Fatalf("%d lines, the last %q; want 129, the last \"E 128\"", len(got), at(got, len(got)-1))
	}

	for i, line := range got[:128] {
		if want := fmt.Sprintf("S %04X ", 0x200+i); !strings.HasPrefix(line, want) {
			t.Errorf("line %d is %q, want it to begin %q", i+1, line, want)
		}
	}

	for i := range max(len(got), len(vms)) {
		if vms != nil && at(got, i) != at(vms, i) {
			t.Errorf("line %d: govax %q, VMS %q", i+1, at(got, i), at(vms, i))
		}
	}
}

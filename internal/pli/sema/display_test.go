package sema

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/sysdef"
)

// TestDisplayOffsets holds govax's PLI_FILE_DISPLAY module and
// GOVAX$PLIRTL's DISPLAY together (PHASE-129's A.12): every level-2
// member's offset as this pass lays the structure out is the D_ symbol of
// its name in PLIRTL_FILEBIF.MAR, and D_SIZE is the structure's size.
func TestDisplayOffsets(t *testing.T) {
	t.Parallel()

	module, ok := sysdef.Module("PLI_FILE_DISPLAY")
	if !ok {
		t.Fatal("no PLI_FILE_DISPLAY module")
	}

	lines := append([]string{"P: PROCEDURE;"}, module...)
	lines = append(lines, "END P;")

	prog, messages := analyzeLines(lines...)
	for _, m := range messages {
		t.Errorf("the module: %s", m)
	}

	text := golden(prog, nil)

	member := regexp.MustCompile(`^\S+\s+2 (\w+)\s.*\+(\d+)$`)
	whole := regexp.MustCompile(`PLI_FILE_DISPLAY  structure of (\d+) bytes`)

	laid := map[string]int{}

	for _, line := range strings.Split(text, "\n") {
		if m := member.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			laid[m[1]], _ = strconv.Atoi(m[2])
		}

		if m := whole.FindStringSubmatch(line); m != nil {
			laid["SIZE"], _ = strconv.Atoi(m[1])
		}
	}

	source, err := os.ReadFile("../../plirtl/mar/plirtl_filebif.mar")
	if err != nil {
		t.Fatal(err)
	}

	symbol := regexp.MustCompile(`(?m)^D_(\w+) = (\d+)$`)
	found := symbol.FindAllStringSubmatch(string(source), -1)

	if len(found) != len(laid) {
		t.Errorf("PLIRTL_FILEBIF has %d D_ symbols, the module %d members and its size", len(found), len(laid))
	}

	for _, m := range found {
		want, _ := strconv.Atoi(m[2])
		if got, ok := laid[m[1]]; !ok || got != want {
			t.Errorf("%s: the module lays it at %d (found %v), PLIRTL_FILEBIF says %d", m[1], got, ok, want)
		}
	}
}

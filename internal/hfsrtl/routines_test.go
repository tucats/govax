package hfsrtl

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestTables checks the transfer vector: every entry an HFS$ routine,
// once, 8 bytes from the one before, its code in this package's range,
// and registered.
func TestTables(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	table := corevms.NewShimTable()
	Register(table)

	for i, l := range Links() {
		if !strings.HasPrefix(l.Name, "HFS$") || seen[l.Name] {
			t.Errorf("entry %d: %s (seen %v)", i, l.Name, seen[l.Name])
		}

		seen[l.Name] = true

		if l.Library != Library || l.Offset != uint32(i*entrySize) || l.Code != codeBase+l.Offset {
			t.Errorf("%s: %+v", l.Name, l)
		}

		if l.Code < codeBase || l.Code >= 10000 {
			t.Errorf("%s: code %d outside the range", l.Name, l.Code)
		}

		if Code(l.Name) != l.Code {
			t.Errorf("Code(%s) = %d, want %d", l.Name, Code(l.Name), l.Code)
		}
	}

	if len(seen) != len(entries) {
		t.Errorf("%d links for %d entries", len(seen), len(entries))
	}

	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.name
	}

	if !slices.Equal(names, vmsdef.HFSRoutines) {
		t.Errorf("entries are\n%v\nvmsdef.HFSRoutines, which the compilers declare, are\n%v", names, vmsdef.HFSRoutines)
	}
}

// TestVectorOrder holds the transfer vector's order: an entry, once
// published, never moves (D.3), so this list may only grow at its end.
func TestVectorOrder(t *testing.T) {
	t.Parallel()

	published := []string{
		"HFS$IS_HOST_FILE", "HFS$PARSE", "HFS$OPEN", "HFS$CLOSE", "HFS$GET_RECORD", "HFS$PUT_RECORD",
		"HFS$READ", "HFS$WRITE", "HFS$READ_BLOCK", "HFS$WRITE_BLOCK", "HFS$GET_POSITION",
		"HFS$SET_POSITION", "HFS$FLUSH", "HFS$GET_ATTRIBUTES", "HFS$DELETE", "HFS$RENAME",
		"HFS$CREATE_DIRECTORY", "HFS$SEARCH", "HFS$SEARCH_END", "HFS$GET_ERROR",
	}

	for i, name := range published {
		if i >= len(entries) || entries[i].name != name {
			t.Errorf("entry %d is not %s: the vector's published order changed", i, name)
		}
	}
}

// TestModes checks HFS$OPEN's modes are vmsdef's constants.
func TestModes(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"HFS$K_READ", "HFS$K_WRITE", "HFS$K_APPEND", "HFS$K_UPDATE"} {
		if _, ok := modes[vmsdef.HFSDefinitions[name]]; !ok {
			t.Errorf("%s isn't a mode HFS$OPEN takes", name)
		}
	}
}

func TestWithDefaultType(t *testing.T) {
	t.Parallel()

	cases := []struct{ path, def, want string }{
		{"notes", ".LIS", "notes.lis"},
		{"NOTES", "LIS", "NOTES.LIS"},
		{"notes.txt", ".LIS", "notes.txt"},
		{"notes", "", "notes"},
		{"notes", "  ", "notes"},
	}

	for _, tc := range cases {
		if got := withDefaultType(tc.path, tc.def); got != tc.want {
			t.Errorf("withDefaultType(%q, %q) = %q, want %q", tc.path, tc.def, got, tc.want)
		}
	}
}

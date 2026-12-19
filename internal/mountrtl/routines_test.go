package mountrtl

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestTables checks the transfer vectors' entries: each once, a system
// service's name that isn't the P1 vector's, with codes in this package's
// ranges, each registered.
func TestTables(t *testing.T) {
	t.Parallel()

	names, codes := map[string]bool{}, map[uint32]string{}

	for _, l := range Links() {
		if names[l.Name] {
			t.Errorf("%s is listed twice", l.Name)
		}

		names[l.Name] = true

		base := uint32(mountCodeBase)
		if l.Library == DismountLibrary {
			base = dismountCodeBase
		} else if l.Library != MountLibrary {
			t.Errorf("%s: library %s", l.Name, l.Library)
		}

		if l.Code < base || l.Code >= base+500 || l.Code != Code(l.Name) {
			t.Errorf("%s: code %d", l.Name, l.Code)
		}

		if other, dup := codes[l.Code]; dup {
			t.Errorf("%s and %s share code %d", l.Name, other, l.Code)
		}

		codes[l.Code] = l.Name

		for _, e := range vmsdef.P1VectorTable {
			if e.Name == l.Name {
				t.Errorf("%s is in the P1 vector too", l.Name)
			}
		}
	}

	table := corevms.NewShimTable()
	Register(table)

	for code, name := range codes {
		if !table.Has(code) {
			t.Errorf("%s: code %d not registered", name, code)
		}
	}
}

// TestImageServices holds vmsdef's lists of the two images' services,
// which FORTRAN's $SYSSRVNAM and PL/I's modules declare, to the vectors:
// every documented entry (SYS$VMOUNT is VMS's MOUNT command's own, and
// GOVAX$MOUNT_CONTAINER govax's, not a service).
func TestImageServices(t *testing.T) {
	t.Parallel()

	for _, library := range []string{MountLibrary, DismountLibrary} {
		var want []string

		for _, e := range entries {
			if e.library == library && e.name != "SYS$VMOUNT" && strings.HasPrefix(e.name, "SYS$") {
				want = append(want, e.name)
			}
		}

		got := vmsdef.ImageServices[library]
		if len(got) != len(want) {
			t.Errorf("%s: vmsdef lists %v, the vector has %v", library, got, want)

			continue
		}

		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s entry %d: vmsdef has %s, the vector %s", library, i, got[i], want[i])
			}
		}
	}
}

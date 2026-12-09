package vmsdef

import (
	"strings"
	"testing"
)

// TestGovaxDefinitionsApart: govax's own names are none of VMS's, and an
// item code shares its value with no VMS name of the same prefix, so a
// program asking for one of VMS's items never gets one of govax's.
func TestGovaxDefinitionsApart(t *testing.T) {
	for name, value := range GovaxDefinitions {
		if _, ok := Symbols[name]; ok {
			t.Errorf("%s is in Symbols, VMS's: it doesn't belong in GovaxDefinitions too", name)
		}

		if _, ok := LibrarySymbols[name]; ok {
			t.Errorf("%s is in LibrarySymbols, VMS's: it doesn't belong in GovaxDefinitions too", name)
		}

		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			t.Errorf("%s has no prefix", name)

			continue
		}

		// Only item codes (a prefix ending in $, as SYI$_) must be apart in
		// value: masks, offsets, and lengths share values freely.
		if !strings.HasSuffix(prefix, "$") {
			continue
		}

		for _, table := range []map[string]uint32{Symbols, LibrarySymbols} {
			for other, v := range table {
				if v == value && strings.HasPrefix(other, prefix+"_") {
					t.Errorf("%s is %#x, the value of VMS's %s", name, value, other)
				}
			}
		}
	}
}

// TestGovaxItemCodesTyped: a SYI$ item of govax's has type 7, which VMS's
// item codes don't use (GovaxDefinitions).
func TestGovaxItemCodesTyped(t *testing.T) {
	for name, value := range GovaxDefinitions {
		if strings.HasPrefix(name, "SYI$_") && value>>12 != 7 {
			t.Errorf("%s is %#x, not a type 7 item code (0x7nnn)", name, value)
		}
	}
}

// TestGovaxImageSymbolsAppended: each of govax's own entry points is in an
// image SharedImages knows, quadword-aligned as a transfer vector entry
// is, past every one of VMS's entries in that image, so none of VMS's
// moved, and last in the image's symbol order; WithoutGovaxImageSymbols
// takes it out again.
func TestGovaxImageSymbolsAppended(t *testing.T) {
	t.Parallel()

	vms := WithoutGovaxImageSymbols(ImageSymbols)

	for name, sym := range GovaxImageSymbols {
		if _, ok := SharedImages[sym.Image]; !ok {
			t.Errorf("%s: image %q isn't in SharedImages", name, sym.Image)
		}

		if sym.Value%8 != 0 {
			t.Errorf("%s: %#x isn't a quadword boundary", name, sym.Value)
		}

		for other, o := range vms {
			if o.Image != sym.Image {
				continue
			}

			if o.Value >= sym.Value {
				t.Errorf("%s at %#x: VMS's %s is at %#x, not before it", name, sym.Value, other, o.Value)
			}

			if o.Order >= ImageSymbols[name].Order {
				t.Errorf("%s's order %d: VMS's %s has %d", name, ImageSymbols[name].Order, other, o.Order)
			}
		}

		if _, ok := vms[name]; ok {
			t.Errorf("%s: WithoutGovaxImageSymbols kept it", name)
		}
	}
}

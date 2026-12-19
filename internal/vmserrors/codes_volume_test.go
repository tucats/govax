package vmserrors_test

import (
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestVolumeCodesAreVMSs: every condition of VMS's MOUNT (114) and
// DISMOUNT (115) facilities that govax returns is one VMS 7.1's message
// file has, under the same name (vmsdef's mountMessages and
// dismountMessages, from testdata/mnt193b's M01 and M02, and the shared
// messages for numbers 0 to 1,023), so that F$MESSAGE and $GETMSG give
// VMS's text for it.
func TestVolumeCodesAreVMSs(t *testing.T) {
	t.Parallel()

	for code, name := range vmserrors.MessageNames {
		if fac := code >> 16 & 0xFFF; fac != vmsdef.MountFacility && fac != vmsdef.DismountFacility {
			continue
		}

		m, ok := vmsdef.LookupMessage(code)
		if !ok {
			t.Errorf("%%X%08X %s: VMS has no message", code, name)

			continue
		}

		if m.Ident != name {
			t.Errorf("%%X%08X %s: VMS's is %s", code, name, m.Ident)
		}
	}
}

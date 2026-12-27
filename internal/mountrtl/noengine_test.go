package mountrtl

import (
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// TestNoMountEngine: with no mount engine in the System, the services that
// mount return SS$_UNSUPPORTED, as corevms.System's Volumes says.
func TestNoMountEngine(t *testing.T) {
	t.Parallel()

	for name, service := range map[string]func(*corevms.Environment, []uint32) (uint32, error){
		"SYS$MOUNT":             mount,
		"GOVAX$MOUNT_CONTAINER": mountContainer,
	} {
		status, err := service(&corevms.Environment{System: &corevms.System{}}, nil)
		if err != nil || status != ssUnsupported {
			t.Errorf("%s: status %08X, error %v; want %08X", name, status, err, ssUnsupported)
		}
	}
}

package machine

import (
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"

	"github.com/tucats/govax/internal/corevms"
)

// TestNodeName: vax.node.name names the System's node, both its names,
// in upper case; without it the machine's NodeName (cmd/govax's, the
// host's) does, and without either the node is GOVAX. A name that isn't
// a node's is ignored.
func TestNodeName(t *testing.T) {
	withSettings(t, map[string]string{corevms.NodeNameSetting: "Dev1"})

	m, _ := newTestMachine(t)
	if sys := m.ProcessOne().System; sys.NodeName != "DEV1" || sys.HostName != "DEV1" {
		t.Errorf("with vax.node.name Dev1, NodeName = %q, HostName = %q; want DEV1 for both", sys.NodeName, sys.HostName)
	}

	_ = settings.Delete(corevms.NodeNameSetting)

	m, _ = newTestMachine(t)
	if sys := m.ProcessOne().System; sys.NodeName != "GOVAX" {
		t.Errorf("with no name, NodeName = %q, want GOVAX", sys.NodeName)
	}

	m = NewMachine(nil)
	m.NodeName = "MYMAC"

	if err := m.Init(64 * 1024); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if sys := m.ProcessOne().System; sys.NodeName != "MYMAC" || sys.HostName != "MYMAC" {
		t.Errorf("with the machine's MYMAC, NodeName = %q, HostName = %q; want MYMAC for both", sys.NodeName, sys.HostName)
	}

	withSettings(t, map[string]string{corevms.NodeNameSetting: "BAD-NAME"})

	if err := m.Init(64 * 1024); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if sys := m.ProcessOne().System; sys.NodeName != "MYMAC" {
		t.Errorf("with vax.node.name BAD-NAME, NodeName = %q, want the machine's MYMAC", sys.NodeName)
	}
}

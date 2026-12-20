package machine

import "testing"

// TestBuildVersion: the machine gives each System it makes its build
// version (System.GovaxVersion), for the libraries LBRSHR's LBR$OPEN
// creates (docs/planning/PHASE-195 - build versions.md, Decision 9); a
// machine given none gives "".
func TestBuildVersion(t *testing.T) {
	t.Parallel()

	m := NewMachine(nil)
	m.BuildVersion = "1.3-1779"

	if err := m.Init(64 * 1024); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if v := m.ProcessOne().GovaxVersion; v != "1.3-1779" {
		t.Errorf("GovaxVersion = %q, want 1.3-1779", v)
	}

	m = NewMachine(nil)
	if err := m.Init(64 * 1024); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if v := m.ProcessOne().GovaxVersion; v != "" {
		t.Errorf("with no version, GovaxVersion = %q", v)
	}
}

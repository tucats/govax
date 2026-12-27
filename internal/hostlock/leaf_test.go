package hostlock

import (
	"os/exec"
	"strings"
	"testing"
)

// TestLeaf: hostlock imports nothing of govax's, so any package may use it.
func TestLeaf(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, ".").Output()
	if err != nil {
		t.Skip("no go command: ", err)
	}

	if strings.Contains(string(out), "tucats/govax") {
		t.Errorf("imports:\n%s", out)
	}
}

package browsertest

import (
	"os/exec"
	"strings"
	"testing"
)

// TestNotInGovax checks that govax's command doesn't depend on the
// harness: the harness may import net/http (Safari's WebDriver client),
// which only internal/webline may bring into govax (webline's
// TestOnlyImporter allows the harness because of this test).
func TestNotInGovax(t *testing.T) {
	t.Parallel()

	out, err := exec.Command("go", "list", "-deps", "github.com/tucats/govax/cmd/govax").CombinedOutput()
	if err != nil {
		t.Skipf("go list failed (%v): %s", err, out)
	}

	deps := strings.Fields(string(out))
	if len(deps) < 50 {
		t.Fatalf("go list gave only %d packages:\n%s", len(deps), out)
	}

	for _, d := range deps {
		if d == "github.com/tucats/govax/internal/browsertest" {
			t.Error("cmd/govax depends on internal/browsertest")
		}
	}
}

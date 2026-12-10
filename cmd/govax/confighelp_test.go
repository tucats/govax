package main

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/lbr"
)

// printerUnitKey is one printer unit's key, vax.printer.lpa0.command; its
// field is the match. HELP describes each field once for every unit.
var printerUnitKey = regexp.MustCompile(`^vax\.printer\.lpa[0-7]\.([a-z]+)$`)

// TestConfigKeysHaveHelp: every configuration key govax reads (configKeys)
// is described under HELP CONFIGURATION KEYS (docs/planning/PHASE-90 - VMS help.md,
// Decision 10). The debug switches are described together, as
// vax.debug.NAME (SET DEBUG's names).
func TestConfigKeysHaveHelp(t *testing.T) {
	data, err := fs.ReadFile(bootdata.FS, bootdata.HelpLibrary)
	if err != nil {
		t.Fatal(err)
	}

	l, err := lbr.Open(data)
	if err != nil {
		t.Fatal(err)
	}

	displays, err := help.Lookup(help.NewLBRLibrary(l), []string{"CONFIGURATION", "KEYS"}, help.Options{})
	if err != nil {
		t.Fatal(err)
	}

	text := strings.Join(help.Render(displays, 132), "\n")
	if strings.Contains(text, "Sorry, no documentation") {
		t.Fatal("no CONFIGURATION KEYS topic")
	}

	for _, k := range configKeys {
		key := k.Name
		if strings.HasPrefix(key, "vax.debug.") && strings.Contains(text, "vax.debug.NAME") {
			continue
		}

		// A printer unit's keys are described once, as vax.printer.lpaN.FIELD.
		if m := printerUnitKey.FindStringSubmatch(key); m != nil && strings.Contains(text, "vax.printer.lpaN."+m[1]) {
			continue
		}

		if !strings.Contains(text, key) {
			t.Errorf("%s isn't under HELP CONFIGURATION KEYS", key)
		}
	}
}

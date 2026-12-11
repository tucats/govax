package anldisk_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
)

// probeLog is VMS 7.1's log of the Phase 163 probe (testdata/ana163).
const probeLog = "../../testdata/ana163/vax/ana163.raw"

// vmsScan is what VMS's ANALYZE/DISK_STRUCTURE DUA1: wrote in the probe's
// case named caseID, the first scan after the case starts: its messages,
// after the start line and the blank line, up to DCL's next prompt. The
// log's carriage returns and padding NULs are dropped.
func vmsScan(t *testing.T, log, caseID string) string {
	t.Helper()

	at := strings.Index(log, "#### CASE "+caseID+" ")
	if at < 0 {
		t.Fatalf("no case %s in the probe's log", caseID)
	}

	rest := log[at:]

	send := strings.Index(rest, "#### SEND 'ANALYZE/DISK_STRUCTURE DUA1:\\r'\n")
	if send < 0 {
		t.Fatalf("case %s has no scan", caseID)
	}

	lines := strings.Split(rest[send:], "\n")

	var out []string

	started := false

	for _, line := range lines[2:] { // the SEND line, then the command's echo
		switch {
		case strings.HasPrefix(line, "$ ") || strings.HasPrefix(line, "#### "):
			return strings.Join(out, "\n") + "\n"
		case !started:
			// The start line, then a blank line.
			if strings.HasPrefix(line, "Analyze/Disk_Structure for ") {
				started = true
			}
		case line == "" && len(out) == 0:
		default:
			out = append(out, line)
		}
	}

	t.Fatalf("case %s's scan has no end", caseID)

	return ""
}

// TestProbeOracle holds the engine to VMS 7.1's verdict on each of the
// probe's volumes, made again as testdata/ana163/gen made them for the
// simh VAX (damage.ProbeVolumes): the clean volume's scan in case V0B,
// each damaged one's in its first case, message for message.
func TestProbeOracle(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatal(err)
	}

	log := strings.NewReplacer("\r", "", "\x00", "").Replace(string(raw))

	for i := range damage.ProbeVolumes {
		caseID := fmt.Sprintf("V%dA", i)
		if i == 0 {
			caseID = "V0B"
		}

		t.Run(damage.ProbeVolumes[i].Label, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "probe.dsk")
			if err := damage.BuildProbeVolume(i, path, nil); err != nil {
				t.Fatal(err)
			}

			want := vmsScan(t, log, caseID)
			if !strings.HasPrefix(want, "%ANALDISK-I-OPENQUOTA, ") {
				t.Fatalf("case %s's scan, as read from the log, doesn't begin with OPENQUOTA:\n%s", caseID, want)
			}
			if got := messages(analyze(t, path)); got != want {
				t.Errorf("govax:\n%s\nVMS 7.1 (case %s):\n%s", got, caseID, want)
			}
		})
	}
}

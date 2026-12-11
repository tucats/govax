package anldisk_test

import (
	"slices"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/ods2/vmstime"
)

// unrepaired are the findings /REPAIR leaves as they are, as VMS 7.1's
// ANALYZE does: blocks two files share, a header whose fields can't be
// trusted enough to change, an owner, a high-water mark, a bad block file.
// A second scan may report them again.
var unrepaired = []string{
	"OPENQUOTA", "MULTALLOC", "MAPAREA", "INVEXTFID", "WRONGOWNER",
	"BADHIGHWATER", "BBLHEADER",
}

// TestRepairCases repairs each of TestFindings's damaged volumes, then
// scans it again: what is left must be only what nothing repairs. This
// covers stage 1's repairs (the home blocks, the index file's headers, the
// storage control block), which the probe's volumes didn't need.
func TestRepairCases(t *testing.T) {
	t.Parallel()

	now, _ := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")

	for _, test := range damageCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := damaged(t, func(v *damage.Volume) error { return test.harm(t, v) })

			report, failed, err := rms.RepairContainer(path, anldisk.Options{Now: now, RecordAttributes: true})
			if err != nil {
				t.Fatalf("RepairContainer: %v", err)
			}

			for _, f := range failed {
				t.Errorf("repair failed: %s", f.Message())
			}

			again := analyze(t, path)

			var left []anldisk.Finding
			for _, f := range again.Findings {
				if !slices.Contains(unrepaired, f.Ident) {
					left = append(left, f)
				}
			}

			if len(left) > 0 {
				t.Errorf("after repair:\n%s\nfirst scan:\n%s", messages(again), messages(report))
			}
		})
	}
}

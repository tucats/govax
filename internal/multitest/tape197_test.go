package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestTapeDriveCount: STARTUP.COM defines as many tape drives as
// vax.tape.drives says, MUA0: up, none for 0, so that a site may have
// fewer, more, or none (docs/planning/PHASE-197 - tapes plan and
// containers.md, Decision 4). Each count is a system of its own, in a
// child process, since a setting is the whole process's.
func TestTapeDriveCount(t *testing.T) {
	testproc.Parallel(t)

	for _, c := range []struct {
		name, drives string
		exist        []string
		missing      []string
	}{
		{"two", "2", []string{"MUA0:", "MUA1:"}, []string{"MUA2:"}},
		{"none", "0", nil, []string{"MUA0:"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{System: true, Settings: map[string]string{"vax.tape.drives": c.drives}})

			exists := func(device string) string {
				return strings.TrimSpace(s.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + device + `","EXISTS")`))
			}

			for _, d := range c.exist {
				if got := exists(d); got != "TRUE" {
					t.Errorf("vax.tape.drives %s: F$GETDVI(%s, EXISTS) = %q, want TRUE", c.drives, d, got)
				}
			}

			for _, d := range c.missing {
				if got := exists(d); got != "FALSE" {
					t.Errorf("vax.tape.drives %s: F$GETDVI(%s, EXISTS) = %q, want FALSE", c.drives, d, got)
				}
			}
		})
	}
}

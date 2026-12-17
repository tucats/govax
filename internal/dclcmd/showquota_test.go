package dclcmd_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
)

// TestShowQuota: SHOW QUOTA's two lines as VMS 7.1 showed them
// (testdata/dq164, A.7's item 7): available, at the quota, OVERDRAWN, an
// owner by name and by number, and the statuses of quotas off and of an
// owner without an entry.
func TestShowQuota(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)

	// The system volume has no quota file, and a host default directory
	// no quotas.
	qfnotact := "%SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume\n"
	for _, line := range []string{"SHOW QUOTA/DISK=SYS$SYSDEVICE:", "SHOW QUOTA"} {
		if got := s.Run(line); got != qfnotact {
			t.Errorf("%s with quotas off:\n%s", line, got)
		}
	}

	s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, path))

	system := security.SystemCredentials()
	if err := s.Console.Mounts.CreateQuotaFile(system, "DUA1"); err != nil {
		t.Fatal(err)
	}

	add := func(owner uint32, perm, over uint32) {
		t.Helper()

		limits := rms.QuotaLimits{PermQuota: perm, Overdraft: over, SetPermQuota: true, SetOverdraft: true}
		if _, err := s.Console.Mounts.AddQuota(system, "DUA1", owner, limits); err != nil {
			t.Fatal(err)
		}
	}

	add(uint32(security.SystemUIC), 2, 100)
	add(uint32(security.NewUIC(0o300, 3)), 33, 3)

	cases := []struct{ line, want string }{
		{"SHOW QUOTA/DISK=DUA1:",
			"  User [SYSTEM] has 0 blocks used, 2 available,\n" +
				"  of 2 authorized and permitted overdraft of 100 blocks on DUA1\n"},
		{"SHOW QUOTA/DISK=DUA1/USER=[300,3]",
			"  User [300,3] has 0 blocks used, 33 available,\n" +
				"  of 33 authorized and permitted overdraft of 3 blocks on DUA1\n"},
		{"SHOW QUOTA/DISK=DUA1:/USER=[0,0]",
			"  User [0,0] has 0 blocks used, 1000 available,\n" +
				"  of 1000 authorized and permitted overdraft of 100 blocks on DUA1\n"},
		{"SHOW QUOTA/DISK=DUA1:/USER=[300,2]",
			"%SYSTEM-F-NODISKQUOTA, no disk quota entry for this UIC\n"},
	}

	for _, c := range cases {
		if got := s.Run(c.line); got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.line, got, c.want)
		}
	}

	if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `"%X000003E4"`) {
		t.Errorf("$STATUS after NODISKQUOTA: %s", got)
	}

	// A file of SYSTEM's takes it past its quota of 2: EXQUOTA lets it
	// through, and the blocks are charged all the same.
	s.Quietly("SET DEFAULT DUA1:[000000]",
		`X = F$FAO("!250*X")`,
		`OPEN/WRITE F OVER.TXT`,
		"WRITE F X", "WRITE F X", "WRITE F X", "WRITE F X", "WRITE F X", "WRITE F X",
		"CLOSE F")

	got := s.Run("SHOW QUOTA/USER=SYSTEM")
	if !strings.Contains(got, "  User [SYSTEM] has ") ||
		!strings.Contains(got, "OVERDRAWN,\n  of 2 authorized and permitted overdraft of 100 blocks on DUA1\n") {
		t.Errorf("SHOW QUOTA of an owner over its quota:\n%s", got)
	}

	if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `"%X00030001"`) {
		t.Errorf("$STATUS after SHOW QUOTA: %s", got)
	}
}

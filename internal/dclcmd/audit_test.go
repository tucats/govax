package dclcmd_test

import (
	"strings"
	"testing"
)

// TestSetShowAudit: SET AUDIT changes the events SHOW AUDIT shows, in
// VMS 7.1's layout (testdata/dev192's S00, H01, H02, H05); /ENABLE
// without /ALARM or /AUDIT is INSFPRM; /AUDIT's settings are kept but no
// journal written; a keyword it doesn't know is IVKEYW.
func TestSetShowAudit(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	got := s.Run("SHOW AUDIT")
	want := "System security alarms currently enabled for:\n" +
		"  ACL\n" +
		"  Authorization\n" +
		"  Audit:         illformed\n" +
		"  Breakin:       dialup,local,remote,network,detached\n" +
		"  Logfailure:    batch,dialup,local,remote,network,subprocess,detached\n" +
		"\n" +
		"System security audits currently enabled for:\n"

	if !strings.HasPrefix(got, want) {
		t.Errorf("SHOW AUDIT:\n%s\nwant to start\n%s", got, want)
	}

	if got := s.Run("SET AUDIT/ENABLE=MOUNT"); !strings.Contains(got, "INSFPRM") {
		t.Errorf("/ENABLE alone: %q", got)
	}

	if got := s.Run("SET AUDIT/AUDIT/ENABLE=MOUNT"); !strings.Contains(got, "%GOVAX-I-NOJOURNAL, audit settings kept, but no audit journal is written") {
		t.Errorf("SET AUDIT/AUDIT: %q", got)
	}

	if got := s.Run("SET AUDIT/ALARM/ENABLE=(MOUNT,BOGUS)"); !strings.Contains(got, "%DCL-W-IVKEYW") || !strings.Contains(got, `\BOGUS\`) {
		t.Errorf("a bad keyword: %q", got)
	}

	// Each raises SET AUDIT's own alarm, to the console, an operator.
	for _, line := range []string{
		"SET AUDIT/ALARM/ENABLE=(ACCESS=(SUCCESS:READ,WRITE),MOUNT)/CLASS=DEVICE",
		"SET AUDIT/ALARM/ENABLE=(ACCESS:FAILURE,DELETE)/CLASS=DEVICE",
	} {
		if got := s.Run(line); !strings.Contains(got, "Auditable event:          Security alarm state set\n") {
			t.Errorf("%s:\n%s", line, got)
		}
	}

	got = s.Run("SHOW AUDIT/ALARM")
	want = "System security alarms currently enabled for:\n" +
		"  ACL\n" +
		"  Mount\n" +
		"  Authorization\n" +
		"  Audit:         illformed\n" +
		"  Breakin:       dialup,local,remote,network,detached\n" +
		"  Logfailure:    batch,dialup,local,remote,network,subprocess,detached\n" +
		"  DEVICE access:\n" +
		"    Failure:     read,write,physical,logical,control\n" +
		"    Success:     read,write\n" +
		"    Other:       delete\n"

	if got != want {
		t.Errorf("SHOW AUDIT/ALARM:\n%s\nwant\n%s", got, want)
	}

	// The audits had MOUNT alone.
	if got := s.Run("SHOW AUDIT/AUDIT"); !strings.Contains(got, "System security audits currently enabled for:\n  ACL\n  Mount\n") || strings.Contains(got, "DEVICE") {
		t.Errorf("SHOW AUDIT/AUDIT:\n%s", got)
	}
}

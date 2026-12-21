package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestSetUIC: SET UIC changes the process's UIC, which F$USER and SHOW
// PROCESS show by number when no identifier names it (the process's
// username doesn't), and back by an identifier's name; a bad UIC, an
// unknown identifier, and the command without CMKRNL change nothing.
func TestSetUIC(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	user := func() string {
		t.Helper()

		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$USER()`))
	}

	if got := s.Run("SET UIC [300,300]"); got != "" {
		t.Errorf("SET UIC [300,300] said %q", got)
	}

	if got := user(); got != "[300,300]" {
		t.Errorf("F$USER after SET UIC [300,300] = %q", got)
	}

	if got := s.Run("SHOW PROCESS"); !strings.Contains(got, "User Identifier:    [300,300]") {
		t.Errorf("SHOW PROCESS:\n%s", got)
	}

	s.Quietly("SET UIC [SYSTEM]")

	if got := user(); got != "[SYSTEM]" {
		t.Errorf("F$USER after SET UIC [SYSTEM] = %q", got)
	}

	for _, c := range []struct{ command, want string }{
		{"SET UIC [NOBODY]", "NOSUCHID"},
		{"SET UIC [1,2,3]", "DIRECT"},
	} {
		if got := s.Run(c.command); !strings.Contains(got, c.want) {
			t.Errorf("%s said %q, want %s", c.command, got, c.want)
		}
	}

	s.Quietly("SET PROCESS/PRIVILEGES=NOCMKRNL")

	if got := s.Run("SET UIC [300,300]"); !strings.Contains(got, "%SYSTEM-F-NOPRIV") {
		t.Errorf("SET UIC without CMKRNL said %q", got)
	}

	if got := user(); got != "[SYSTEM]" {
		t.Errorf("F$USER after a refused SET UIC = %q", got)
	}
}

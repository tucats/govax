package dclcmd

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// TestBroadcastKeyword: SET BROADCAST's keywords, shortened to any unique
// part, with NO before a class; NO before ALL or NONE is NOTNEG, as VMS
// 7.1 refused it; an unknown or ambiguous keyword is IVKEYW.
func TestBroadcastKeyword(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		word, name string
		negated    bool
		status     uint32
	}{
		{"MAIL", "MAIL", false, 0},
		{"nomail", "MAIL", true, 0},
		{"GEN", "GENERAL", false, 0},
		{"USER1", "USER1", false, 0},
		{"NOUSER16", "USER16", true, 0},
		{"ALL", "ALL", false, 0},
		{"NONE", "NONE", false, 0},
		{"NOALL", "", false, vmserrors.CLI_NOTNEG},
		{"NONONE", "", false, vmserrors.CLI_NOTNEG},
		{"USER", "", false, vmserrors.CLI_IVKEYW},
		{"FOO", "", false, vmserrors.CLI_IVKEYW},
	} {
		name, negated, err := broadcastKeyword(tc.word)

		var ve vmserrors.VMSError

		switch {
		case tc.status != 0:
			if !errors.As(err, &ve) || ve.Status != tc.status {
				t.Errorf("%s: error %v, want status %#x", tc.word, err, tc.status)
			}
		case err != nil || name != tc.name || negated != tc.negated:
			t.Errorf("%s: %q, %v, %v; want %q, %v", tc.word, name, negated, err, tc.name, tc.negated)
		}
	}
}

// TestBroadcastNotTerminal: without a terminal (a batch job), SET and
// SHOW BROADCAST give the probe's two lines (B12).
func TestBroadcastNotTerminal(t *testing.T) {
	t.Parallel()

	want := "SHOW-W-READERR, error reading broadcast classes\n-SHOW-W-NOTTERM, input device is not a terminal"
	if got := notTerminal("SHOW", showFacility).Error(); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

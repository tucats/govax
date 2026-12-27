package console

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// TestConsoleSetShowDefault_roundTrip confirms the plain SET DEFAULT/SHOW
// DEFAULT round trip works end to end through the Console-level wrappers
// (not just internal/rms.Session directly, which session_test.go already
// covers): SetDefault stores the parsed spec, and ShowDefault prints it
// back out.
func TestConsoleSetShowDefault_roundTrip(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	if err := c.cmd().SetDefault("DUA0:[MYDIR]"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := c.cmd().ShowDefault(); err != nil {
		t.Fatalf("ShowDefault: %v", err)
	}

	if !strings.Contains(buf.String(), "DUA0:[MYDIR]") {
		t.Errorf("ShowDefault output = %q, want it to contain DUA0:[MYDIR]", buf.String())
	}
}

// TestConsoleSetDefault_badFileSpec confirms a malformed file specification
// is reported as the real CLI_BADFILESPEC status (not a bare, unrecognizable
// Go error), matching every other console command that reports a bad
// argument via a real VMS-style status code.
func TestConsoleSetDefault_badFileSpec(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	err := c.cmd().SetDefault("DUA0:[UNTERMINATED")
	if err == nil {
		t.Fatal("SetDefault with an unterminated directory bracket = nil error, want RMS-F-SYN")
	}

	if !strings.Contains(err.Error(), "RMS-F-SYN") {
		t.Errorf("SetDefault error = %v, want RMS-F-SYN", err)
	}
}

// TestConsoleShowDefault_initialState confirms SHOW DEFAULT on a freshly
// constructed Console (no volume, no SET DEFAULT run yet) says where a
// bare name goes, the host's current directory, rather than showing a
// directory with no device.
func TestConsoleShowDefault_initialState(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	if err := c.cmd().ShowDefault(); err != nil {
		t.Fatalf("ShowDefault: %v", err)
	}

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if !strings.Contains(out, "No default volume") || !strings.Contains(out, dir) {
		t.Errorf("ShowDefault output on a fresh Console = %q, want the no-default-volume line naming %s", out, dir)
	}
}

// TestConsoleSetDefault_hostPath confirms SET DEFAULT refuses a host path
// with GOVAX-E-HOSTDEF, and leaves the default as it was.
func TestConsoleSetDefault_hostPath(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	if err := c.cmd().SetDefault("DUA0:[MYDIR]"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	for _, path := range []string{"/tmp", "./src", `src\x`, "C:x"} {
		err := c.cmd().SetDefault(path)
		if err == nil || !strings.Contains(err.Error(), "GOVAX-E-HOSTDEF") {
			t.Errorf("SetDefault(%q) = %v, want GOVAX-E-HOSTDEF", path, err)
		}
	}

	if got, want := c.ContainerSession.DefaultString(), "DUA0:[MYDIR]"; got != want {
		t.Errorf("DefaultString() after refused SET DEFAULTs = %q, want %q", got, want)
	}
}

// TestDispatch_setDefault exercises SET DEFAULT through the real
// Dispatcher and the DCL grammar's set_default syntax, confirming the
// command line actually reaches Console.SetDefault with its argument
// threaded through correctly.
func TestDispatch_setDefault(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)

	if err := d.Dispatch("SET DEFAULT DUA0:[MYDIR]"); err != nil {
		t.Fatalf("Dispatch SET DEFAULT: %v", err)
	}

	if got, want := c.ContainerSession.DefaultString(), "DUA0:[MYDIR]"; got != want {
		t.Errorf("DefaultString() after SET DEFAULT = %q, want %q", got, want)
	}
}

// TestDispatch_setDefaultNeedsArgument confirms a bare "SET DEFAULT" with
// no file specification at all is reported as DCL's CLI_INSFPRM for the
// grammar's missing parameter (since 2026-10-13; the grammar's
// CLI_MISSINGPARAMETER since docs/planning/PHASE-37 - DCL grammar.md,
// CLI_NEEDSETARG before), rather than silently doing nothing or panicking on an
// empty string.
func TestDispatch_setDefaultNeedsArgument(t *testing.T) {
	t.Parallel()
	d, _ := newTestDispatcher(t)

	err := d.Dispatch("SET DEFAULT")
	if err == nil {
		t.Fatal("Dispatch \"SET DEFAULT\" with no argument = nil error, want CLI_INSFPRM")
	}

	if !errors.Is(err, vmserrors.New(vmserrors.CLI_INSFPRM)) {
		t.Errorf("Dispatch SET DEFAULT error = %v, want CLI_INSFPRM", err)
	}
}

// TestDispatch_showDefaultViaDCL exercises SHOW DEFAULT through the real
// DCL grammar (internal/bootdata/files/evax.dcl's "type show_types"
// DEFAULT keyword redirecting to "syntax show_default"), confirming the
// g.Bind("SHOW_DEFAULT", ...) closure in dispatch.go actually reaches
// Console.ShowDefault. Built manually (rather than via newTestDispatcher,
// which discards its Console's output buffer) so this test can inspect
// what actually got printed.
func TestDispatch_showDefaultViaDCL(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	g := loadEvaxGrammar(t)
	d := NewDispatcher(c, g)

	if err := c.cmd().SetDefault("DUB0:[OTHERDIR]"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	if err := d.Dispatch("SHOW DEFAULT"); err != nil {
		t.Fatalf("Dispatch SHOW DEFAULT: %v", err)
	}

	if !strings.Contains(buf.String(), "DUB0:[OTHERDIR]") {
		t.Errorf("Dispatch SHOW DEFAULT output = %q, want it to contain DUB0:[OTHERDIR]", buf.String())
	}
}

// TestDispatch_showDefaultAbbreviated confirms "SHOW DEF" (an unambiguous
// abbreviation of DEFAULT among show_types' own keyword list) resolves to
// the same show_default syntax as the fully spelled-out form, matching how
// every other SHOW sub-form's keyword already abbreviates.
func TestDispatch_showDefaultAbbreviated(t *testing.T) {
	t.Parallel()
	d, _ := newTestDispatcher(t)

	if err := d.Dispatch("SHOW DEF"); err != nil {
		t.Fatalf("Dispatch SHOW DEF: %v", err)
	}
}

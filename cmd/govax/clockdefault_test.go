package main

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
)

// forgetClockSetting leaves the hardware clock key unset now, and puts
// back what it was when the test ends. (settings.Delete only removes a
// key the configuration holds, so the key is set first.)
func forgetClockSetting(t *testing.T) {
	t.Helper()

	old, had := settings.Get(hardwareClockKey), settings.Exists(hardwareClockKey)

	forget := func() {
		settings.Set(hardwareClockKey, "false")

		if err := settings.Delete(hardwareClockKey); err != nil {
			t.Fatal(err)
		}
	}

	forget()

	t.Cleanup(func() {
		forget()

		if had {
			settings.Set(hardwareClockKey, old)
		}
	})
}

// TestDefaultHardwareClock: an interactive console's clock is the
// host's when the configuration doesn't say; a configuration that says,
// either way, is kept; and a console that isn't interactive keeps the
// instruction-count clock (docs/planning/PHASE-140 - process
// accounting.md, decision 10).
func TestDefaultHardwareClock(t *testing.T) {
	forgetClockSetting(t)

	defaultHardwareClock(false)

	if settings.Exists(hardwareClockKey) || settings.GetBool(hardwareClockKey) {
		t.Fatalf("a console that isn't interactive got %q", settings.Get(hardwareClockKey))
	}

	defaultHardwareClock(true)

	if !settings.GetBool(hardwareClockKey) {
		t.Fatalf("an interactive console got %q, want true", settings.Get(hardwareClockKey))
	}

	for _, configured := range []string{"false", "true"} {
		settings.Set(hardwareClockKey, configured)
		defaultHardwareClock(true)

		if got := settings.Get(hardwareClockKey); got != configured {
			t.Errorf("configured %s, an interactive console got %q", configured, got)
		}
	}
}

// TestRun_scriptKeepsInstructionClock: a console reading a script, as
// every test's is, is not interactive: with the key unset its clock
// counts instructions, so its time stands still between commands.
func TestRun_scriptKeepsInstructionClock(t *testing.T) {
	forgetClockSetting(t)

	out := runWithStats(t, "SHOW TIME\n")

	if settings.Exists(hardwareClockKey) {
		t.Errorf("a script's run set %s to %q\n%s", hardwareClockKey, settings.Get(hardwareClockKey), out)
	}
}

// accountingTimes runs a session of script and returns LOGOUT/FULL's
// charged CPU time and elapsed time, in hundredths of a second.
func accountingTimes(t *testing.T, script string) (cpu, elapsed int) {
	t.Helper()

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, io.NopCloser(strings.NewReader(script)), nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	m := regexp.MustCompile(`Charged CPU time: +0 00:(\d\d):(\d\d)\.(\d\d) +Elapsed time: +0 00:(\d\d):(\d\d)\.(\d\d)`).
		FindStringSubmatch(buf.String())
	if m == nil {
		t.Fatalf("no accounting line in:\n%s", buf.String())
	}

	n := make([]int, len(m))
	for i := 1; i < len(m); i++ {
		n[i], _ = strconv.Atoi(m[i])
	}

	return (n[1]*60+n[2])*100 + n[3], (n[4]*60+n[5])*100 + n[6]
}

// TestRun_accountingHardwareClock: on the host's clock, a session that
// only waits and runs DCL's own commands is charged next to no CPU time,
// though time passes
// (docs/planning/PHASE-140 - process accounting.md, subtask 7).
func TestRun_accountingHardwareClock(t *testing.T) {
	setConfig(t, hardwareClockKey, "true")

	cpu, elapsed := accountingTimes(t, "SHOW TIME\nWAIT 00:00:00.40\nSHOW SYSTEM\nLOGOUT/FULL\n")

	if elapsed < 40 {
		t.Errorf("elapsed time %d hundredths, want the WAIT's 40 at least", elapsed)
	}

	if cpu > 5 {
		t.Errorf("charged %d hundredths of CPU time in %d of waiting, want next to none", cpu, elapsed)
	}
}

// TestRun_accountingInstructionClock: on the instruction-count clock the
// same session's figures are exact: no CPU time, and the WAIT's second
// of elapsed time, the only time that passes.
func TestRun_accountingInstructionClock(t *testing.T) {
	setConfig(t, hardwareClockKey, "false")

	cpu, elapsed := accountingTimes(t, "SHOW TIME\nWAIT 00:00:01\nSHOW SYSTEM\nLOGOUT/FULL\n")

	if cpu != 0 || elapsed != 100 {
		t.Errorf("CPU time %d and elapsed time %d hundredths, want 0 and 100", cpu, elapsed)
	}
}

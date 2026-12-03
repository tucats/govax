package main

import (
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

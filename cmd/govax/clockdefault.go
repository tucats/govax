package main

import "github.com/tucats/gopackages/app-cli/settings"

// hardwareClockKey is the setting that chooses the machine's clock: the
// host's (true), or a count of instructions (false), which is the same
// on every run.
const hardwareClockKey = "vax.hardware.clock"

// defaultHardwareClock makes the host's clock the default of an
// interactive console: someone at a terminal, typing commands
// (docs/planning/PHASE-140 - process accounting.md, decision 10). There
// the time of day should be the real one, a WAIT should take its time,
// and a process's CPU time should be the time it really ran. A
// configuration that sets the key, either way, is left as it is.
//
// Everything else keeps the instruction-count clock unless the
// configuration says otherwise: a console reading a script or a pipe,
// a one-shot command (govax "RUN X"), and the subcommands built on one,
// so that their runs are repeatable.
//
// The default is set for this run only (settings.SetDefault): it isn't
// written to the configuration file. It must be set before the machine
// is made, since the engine reads the key once, when it is created.
func defaultHardwareClock(interactive bool) {
	if interactive && !settings.Exists(hardwareClockKey) {
		settings.SetDefault(hardwareClockKey, "true")
	}
}

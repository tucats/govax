package corevms

import (
	"fmt"
	"strings"
)

// LOGOUT's report (docs/planning/PHASE-48 - LIB_SPAWN.md): what DCL writes on
// SYS$OUTPUT when a job logs out. A job that isn't interactive (a $CREPRC of
// LOGINOUT reading a command file) gets the full report, laid out as VMS 7.3
// wrote it in testdata/mp/probe4/vax/probe4.log:
//
//	  SYSTEM       job terminated at  8-OCT-2026 12:17:12.53
//
//	  Accounting information:
//	  Buffered I/O count:              11         Peak working set size:     287
//	  Direct I/O count:                 7         Peak page file size:      2984
//	  Page faults:                    284         Mounted volumes:             0
//	  Charged CPU time:           0 00:00:00.01   Elapsed time:     0 00:00:00.01
//
// An interactive one logging out gets the same report with "logged out"
// for "job terminated" when it asks for it (LOGOUT/FULL, VMS 7.3), and
// otherwise the first line alone, which is also all LOGOUT/BRIEF writes.
// The I/O counts are the process's (iocount.go), and so are its page
// faults, its working set's peak (accounting.go), and its page file's
// peak; volumes are mounted for the whole system, so the mounted volumes
// count is 0, as in the termination message (termmsg.go); the CPU time
// is the process's, and the elapsed time runs from its login.

// SubprocessLogoutLine is what a spawned subprocess's LOGOUT command
// writes, as VMS 7.3's DCL wrote it (testdata/mp/probe5/vax, step 9):
//
//	  Process SYSTEM_1 logged out at  8-OCT-2026 16:31:17.34
func (env *Environment) SubprocessLogoutLine() string {
	date, _ := formatVMSTime(env.Clock(), false)

	return fmt.Sprintf("  Process %s logged out at %s", env.Process.Name, date)
}

// SubprocessLogout is a spawned subprocess's LOGOUT report: its one line,
// and with full (LOGOUT/FULL) the accounting information after it.
func (env *Environment) SubprocessLogout(full bool) []string {
	lines := []string{env.SubprocessLogoutLine()}
	if full {
		lines = append(lines, env.logoutAccounting()...)
	}

	return lines
}

// LogoutReport is the report for env's job logging out now: its first
// line ("logged out" for an interactive job, "job terminated" for one that
// isn't), and with full the accounting information after it.
func (env *Environment) LogoutReport(interactive, full bool) []string {
	date, _ := formatVMSTime(env.Clock(), false)

	verb := "job terminated at"
	if interactive {
		verb = "logged out at"
	}

	lines := []string{fmt.Sprintf("  %-12s %s %s", env.Process.Username, verb, date)}
	if full {
		lines = append(lines, env.logoutAccounting()...)
	}

	return lines
}

// logoutAccounting is the full report's accounting information, from the
// blank line after its first line on.
func (env *Environment) logoutAccounting() []string {
	now := env.Clock()
	p := env.Process

	// counts is one line of two counts: the first ends in column 37, the
	// second in column 76.
	counts := func(left string, l int, right string, r int) string {
		return fmt.Sprintf("  %s%*d%9s%s%*d", left, 35-len(left), l, "", right, 30-len(right), r)
	}

	elapsed := uint64(0)
	if now > p.LoginTime {
		elapsed = now - p.LoginTime
	}

	return []string{
		"",
		"  Accounting information:",
		counts("Buffered I/O count:", int(p.BufferedIO), "Peak working set size:", int(env.WorkingSetPeak(env))),
		counts("Direct I/O count:", int(p.DirectIO), "Peak page file size:", int(p.PageFilePeak)),
		counts("Page faults:", int(p.PageFaults), "Mounted volumes:", int(p.VolumesMounted)),
		fmt.Sprintf("  Charged CPU time:%24s   Elapsed time:%18s", accountingDelta(env.CPUTime(env)), accountingDelta(elapsed)),
	}
}

// accountingDelta is a time, in 100-nanosecond units, in VMS's delta
// format without its padding, as the accounting report shows it.
//
// A time of zero is "0 00:00:00.00". VMS itself formats a zero CPU time
// as an absolute time, "17-NOV-1858 00:00:00.00" (the base date), since
// $ASCTIM takes a quadword of 0 for a date rather than a delta: a batch
// job too quick for its clock to measure shows it. govax doesn't copy
// that slip.
func accountingDelta(t uint64) string {
	if t == 0 {
		return "0 00:00:00.00"
	}

	s, ok := formatVMSTime(uint64(-int64(t)), false)
	if !ok {
		return "****************"
	}

	return strings.TrimSpace(s)
}

package corevms

import (
	"fmt"
	"strings"
)

// Ctrl/T's status line (docs/planning/PHASE-150 - operators and
// users.md, Decision 11).
//
// After SET CONTROL=T, Ctrl/T typed at a terminal shows one line about
// the process the terminal is attached to, the subprocess a SPAWN gave
// it to included:
//
//	GOVAX::ALICE 22:27:54   (DCL)   CPU=00:00:00.03 PF=13300 IO=1098 MEM=202
//
// The node and the process name, the time of day, the image running in
// nine columns (its file name, left-justified and cut to nine, or
// "  (DCL)  " when none is), the CPU time the process has used, its page
// faults, its I/O (the direct and buffered counts added), and the pages
// of its working set (its own and global, SHOW SYSTEM's Pages; which of
// VMS's counts MEM is, unconfirmed). The layout is VMS 7.1's (the opr150
// probe's C01 to C04).
//
// The line is a broadcast of class DCL to the terminal, so a terminal set
// NOBROADCAST, or with SET BROADCAST=NODCL, doesn't show it (the probe's
// C05 and C06). It is on a row of its own: a line being typed is ended
// first and written again after it, and output a program left unfinished
// is ended too (the probe's C01; C02 and C03, at the start of a row,
// begin with a carriage return alone). The driver notes the key
// (driven.go), and offerInterrupts calls showStatus on the machine's
// goroutine, where the process's counts may be read.

// statusImageColumns is how many columns the image's name has in the
// status line.
const statusImageColumns = 9

// statusAtDCL is the image column when no image runs.
const statusAtDCL = "  (DCL)  "

// statusImage is the status line's image column for the image whose
// file is spec ("DUA1:[000000]S.EXE;1", or a host file's path): its file
// name, without the directory, type, or version, left-justified in nine
// columns and cut to nine; "  (DCL)  " for no image.
func statusImage(spec string) string {
	if spec == "" {
		return statusAtDCL
	}

	name := spec
	if i := strings.LastIndexAny(name, "]>:/\\"); i >= 0 {
		name = name[i+1:]
	}

	if i := strings.IndexAny(name, ".;"); i >= 0 {
		name = name[:i]
	}

	name = strings.ToUpper(name)
	if len(name) > statusImageColumns {
		name = name[:statusImageColumns]
	}

	return fmt.Sprintf("%-*s", statusImageColumns, name)
}

// statusCPU is a CPU time in VMS time units (100 ns) as the status line
// shows it, "hh:mm:ss.cc".
func statusCPU(units uint64) string {
	cs := units / 100_000
	secs := cs / 100

	return fmt.Sprintf("%02d:%02d:%02d.%02d", secs/3600, secs/60%60, secs%60, cs%100)
}

// StatusLine is Ctrl/T's line for env's process, as it is now (this
// file's opening comment).
func (env *Environment) StatusLine() string {
	sys := env.System
	p := env.Process

	clock, _ := formatVMSTime(env.Clock(), true)
	clock, _, _ = strings.Cut(clock, ".")

	process, global := sys.residentPages(env)

	return fmt.Sprintf("%s::%s %s %s CPU=%s PF=%d IO=%d MEM=%d",
		env.NodeName, strings.TrimSpace(p.Name), clock, statusImage(p.ImageName),
		statusCPU(sys.CPUTime(env)), p.PageFaults, p.DirectIO+p.BufferedIO, process+global)
}

// showStatus writes Ctrl/T's line to t, a driven terminal, about the
// process t is attached to, unless t refuses DCL's broadcasts, or nothing
// is attached to it. The machine's.
//
// On VMS the line is written by the process's own DCL, from the
// out-of-band AST the key delivers, as a write to its terminal: one
// buffered I/O for the process, which the next Ctrl/T's IO= shows (VMS
// 7.3 counted one for each Ctrl/T typed at the prompt). The count shown
// is the one before this write. A line the terminal refuses counts
// nothing here; whether VMS's DCL charged a write for it is unconfirmed.
func (sys *System) showStatus(t *Terminal) {
	env := t.Attached(sys)
	if env == nil || env.Deleted || t.drv == nil {
		return
	}

	if sys.notice(t, env.StatusLine()+"\r\n", BroadcastDCL) {
		env.countIO(false)
	}
}

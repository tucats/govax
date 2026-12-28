package corevms

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/sched"
)

// SHOW SYSTEM and SHOW PROCESS (docs/planning/PHASE-44 - scheduler.md, subtask
// 10): the console's reports of the process table, built here, where the data
// is.
//
// SHOW SYSTEM's layout is real VMS's, column for column, from the author's
// VMS 7.1 SIMH system's output:
//
//	OpenVMS V7.1  on node SIMVAX   7-OCT-2026 11:37:42.07  Uptime  0 00:00:31
//	  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
//	00000101 SWAPPER         HIB     16        0   0 00:00:00.01         0      0
//
// govax's own title differs from VMS's in its words, by the author's
// choice: the system is "GOVAX <govax's version>" rather than "OpenVMS
// V7.3" (the console supplies it). The node is $GETSYI's node name,
// vax.node.name's or the host's short name (docs/planning/PHASE-188 -
// node name.md). Unconfirmed: how a node name shorter than six
// characters is padded (to six, here), and how the uptime's day count
// grows past 9.

// CPU time accounting (docs/planning/PHASE-140 - process accounting.md).
//
// A process is charged the time the machine spent running it. That time
// is read from the engine's busy-time meter (System.BusyTime,
// cpu.Engine.BusyTime), which only moves while instructions run: the
// instructions themselves on the quantum clock, the host's time inside a
// run on the hardware clock. At each scheduling call, before a switch,
// and whenever the figure is read, the busy time since the last charge
// goes to the process the CPU holds (accountTime).
//
// Everything else is the null process's. On VMS the null process is the
// one the scheduler runs when no other can run: always computable, at
// priority 0, with process index 0 and no address space of its own, so
// that "all CPU time not used by any other process in the system will
// be used by the null process" (VAX/VMS Internals and Data Structures,
// 1.3.3.4). govax's is a record (nullProcess), not a process the
// scheduler chooses: its time is the uptime less everything charged to
// processes, so the two always add up to the uptime. That includes the
// time the scheduler idles, the time the prompt waits for a line, the
// time commands written in Go take, and the boot's.
//
// SHOW SYSTEM doesn't list the null process, as VMS's doesn't; no
// service can name it.

// NullProcess is the null process's record (see above).
type NullProcess struct {
	// Name, PID, and Priority are what VMS's null process has: the
	// name NULL, process index 0 (the process table's slot 0, which no
	// other process is given), and the lowest priority.
	Name     string
	PID      uint32
	Priority int

	// CPUTime is the time charged to no process since the system
	// booted, in VMS time units.
	CPUTime uint64
}

// busyNow reads the busy-time meter. A System with no meter (one made
// by a test, with no engine) takes the system time for it: every moment
// is then the current process's.
func (sys *System) busyNow() uint64 {
	if sys.BusyTime != nil {
		return sys.BusyTime()
	}

	return sys.Clock()
}

// SetBusyTime makes meter the busy-time meter CPU time is charged from
// (the console gives the engine's, cpu.Engine.BusyTime), starting from
// its reading now, and pause what stops it over a host wait
// (cpu.Engine.PauseBusy), or nil for a meter that needs none.
func (sys *System) SetBusyTime(meter func() uint64, pause func() func()) {
	sys.BusyTime, sys.busyPause = meter, pause
	sys.lastCharge = sys.busyNow()
}

// PauseBusy stops the busy-time meter while the host waits for, or works
// on, something that isn't a process's instructions, so no process is
// charged for it, and returns the function that starts the meter again:
//
//	defer sys.PauseBusy()()
//
// It is cpu.Engine.PauseBusy, for those with a System and no engine.
func (sys *System) PauseBusy() func() {
	if sys.busyPause == nil {
		return func() {}
	}

	return sys.busyPause()
}

// unchargedReader is the terminal's input as the processes' shared
// buffer reads it: a read of the host's input may wait for someone to
// type, and that wait is no process's CPU time.
type unchargedReader struct {
	sys *System
	src io.Reader
}

// Read reads from the input with the busy-time meter paused.
func (r unchargedReader) Read(p []byte) (int, error) {
	defer r.sys.PauseBusy()()

	return r.src.Read(p)
}

// accountTime charges the busy time since the last charge to the process
// the CPU holds. With no process yet (the system is booting), the time
// is charged to none, which makes it the null process's.
func (sys *System) accountTime() {
	now := sys.busyNow()

	if cur := sys.Current(); cur != nil && now > sys.lastCharge {
		cur.cpuTime += now - sys.lastCharge
		sys.chargedTime += now - sys.lastCharge
	}

	sys.lastCharge = now
}

// restartAccounting begins env's CPU time again at zero, as its login
// does: the time charged to it so far becomes the null process's.
func (sys *System) restartAccounting(env *Environment) {
	sys.accountTime()

	sys.chargedTime -= env.cpuTime
	env.cpuTime = 0
}

// CPUTime returns the CPU time env's process has used, in VMS time units
// (100ns): $GETJPI's JPI$_CPUTIM (in 10ms units) and SHOW SYSTEM's CPU
// column.
func (sys *System) CPUTime(env *Environment) uint64 {
	sys.accountTime()

	return env.cpuTime
}

// ChargedTime returns the CPU time charged to every process there has
// been since the system booted, deleted ones included, in VMS time
// units.
func (sys *System) ChargedTime() uint64 {
	sys.accountTime()

	return sys.chargedTime
}

// NullProcess returns the null process's record as it is now.
func (sys *System) NullProcess() NullProcess {
	return NullProcess{Name: "NULL", PID: 0, Priority: 0, CPUTime: sys.NullTime()}
}

// NullTime returns the null process's CPU time, in VMS time units: the
// time since the system booted that was charged to no process.
func (sys *System) NullTime() uint64 {
	charged := sys.ChargedTime()

	if up := sys.Clock() - sys.BootTime; up > charged {
		return up - charged
	}

	return 0
}

// ProcessState is SHOW SYSTEM's state for env (processState): the
// debugger's SHOW PROCESS shows it too.
func (sys *System) ProcessState(env *Environment) string {
	state, _ := sys.processState(env)

	return state
}

// processState is SHOW SYSTEM's state for env: the scheduler's, or, with
// no scheduler installed, CUR for the process the CPU holds and COM for
// the rest.
func (sys *System) processState(env *Environment) (string, int) {
	if info, ok := sys.sched.Info(handle(env)); ok && sys.engine != nil {
		state, resource := env.shownState(info)

		return sched.StateName(state, resource), info.Priority
	}

	pri := int(env.currentPriority())

	if env == sys.Current() {
		return sched.StateCUR.String(), pri
	}

	return sched.StateCOM.String(), pri
}

// systemTitle is SHOW SYSTEM's first line: the system ("OpenVMS V7.1"
// on VMS), the node, the time now, and how long since the system booted
// (now and boot are VMS times).
func systemTitle(system, node string, now, boot uint64) string {
	date, _ := formatVMSTime(now, false)
	up := (now - boot) / 10_000_000 // seconds

	return fmt.Sprintf("%s  on node %-6s  %s  Uptime %2d %02d:%02d:%02d",
		system, node, date, up/86400, up/3600%24, up/60%60, up%60)
}

// systemHeadings is SHOW SYSTEM's second line.
const systemHeadings = "  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages"

// systemLine is one process's line of SHOW SYSTEM: cpu is its CPU time
// in VMS time units, shown as a delta time ("   0 00:00:00.01").
func systemLine(pid uint32, name, state string, pri int, io uint32, cpu uint64, faults, pages int) string {
	cpuText, ok := formatVMSTime(uint64(-int64(cpu)), false)

	switch {
	case cpu == 0:
		// A delta time is a negative value, and 0 has no negative: it
		// would be shown as a date, the first day of VMS's calendar.
		cpuText = "   0 00:00:00.00"
	case !ok:
		cpuText = "****************"
	}

	return fmt.Sprintf("%08X %-15s %-6s%4d%9d%s%10d%7d", pid, name, state, pri, io, cpuText, faults, pages)
}

// SystemReport is SHOW SYSTEM's display, a line per process, in PID
// order, a subprocess's marked S (its I/O column the process's buffered and direct I/O counts
// together, iocount.go; its page faults, JPI$_PAGEFLTS; its pages, those
// in its working set, PPGCNT and GPGCNT together, accounting.go), after
// the title (naming system and node) and the column headings.
func (sys *System) SystemReport(system, node string) []string {
	return sys.SelectedSystemReport(system, node, nil, true)
}

// SelectedSystemReport is SystemReport for the processes keep chooses
// (every process with keep nil), its title and headings left out with
// heading false (SHOW SYSTEM's qualifiers). A batch job's process is
// marked B, as VMS 7.1 showed one (testdata/mnt193's G03).
func (sys *System) SelectedSystemReport(system, node string, keep func(*Environment) bool, heading bool) []string {
	var lines []string

	if heading {
		lines = []string{systemTitle(system, node, sys.Clock(), sys.BootTime), systemHeadings}
	}

	for _, env := range sys.Processes() {
		if keep != nil && !keep(env) {
			continue
		}

		state, pri := sys.processState(env)
		io := env.Process.BufferedIO + env.Process.DirectIO
		process, global := sys.residentPages(env)
		line := systemLine(env.Process.PID, env.Process.Name, state, pri, io, sys.CPUTime(env),
			int(env.Process.PageFaults), process+global)

		// A subprocess has an S in a last column, as VMS 7.1 showed one
		// (testdata/usr144's log, testdata/run174's R09).
		switch {
		case env.Process.Owner != 0:
			line += "  S"
		case env.jobMode() == jpiBatch:
			line += "  B"
		}

		lines = append(lines, line)
	}

	return lines
}

// ProcessReport is SHOW PROCESS's display for env, as VMS 7.1 showed
// another process's (testdata/priv94's SEE sections):
//
//
//	15-NOV-2026 09:21:24.18   User: SYSTEM           Process ID:   00000130
//	                          Node: SIMVAX           Process name: "PRIV94_G"
//
//	Terminal:           TTA0:
//	User Identifier:    [200,1]
//	Base priority:      4
//	Default file spec:  Not available
//
// The UIC is shown by its identifier's name, as an ACE writes it
// ([SYSTEM] for [1,4], security.IdentifierText), in octal when it has
// none ([200,1]), as VMS 7.1 showed a detached process's
// (testdata/run174's R09) and testdata/priv94's holders; viewer, the
// process asking, looks the name up (its view of the rights database,
// not env's, which names env's UIC by env's username). A process with no terminal (one $CREPRC
// made) shows none. Another process's default directory is "Not
// available" (other true); the process's own is its default (unconfirmed:
// the probe showed only other processes). node is the node to name, as for
// SystemReport.
func (env *Environment) ProcessReport(viewer *Environment, node string, other bool) []string {
	date, _ := formatVMSTime(env.Clock(), false)
	p := env.Process

	defaultSpec := "Not available"
	if !other {
		defaultSpec = ""
		if env.Session != nil {
			defaultSpec = env.Session.DefaultString()
		}
	}

	return []string{
		"",
		fmt.Sprintf("%s   User: %-16s Process ID:   %08X", date, p.Username, p.PID),
		fmt.Sprintf("%26sNode: %-16s Process name: %q", "", node, p.Name),
		"",
		fmt.Sprintf("Terminal:           %s", p.Terminal),
		fmt.Sprintf("User Identifier:    %s", viewer.OwnerText(p.UIC)),
		fmt.Sprintf("Base priority:      %d", p.BasePriority),
		fmt.Sprintf("Default file spec:  %s", defaultSpec),
	}
}

// SubprocessReport is what SHOW PROCESS/SUBPROCESSES shows after the
// report's heading: how many processes env's job has, and the job's
// process tree, its master first, each subprocess under its creator,
// indented two more columns a level, in the order they were made, with
// env marked "(*)". VMS 7.1 showed (testdata/run174's H05):
//
//	There are 4 processes in this job:
//
//	  SYSTEM (*)
//	    SUBH
//	    S05A
//	    S05C
//
// (each count line ends with a blank). How a subprocess's own
// subprocesses are indented, and which process the mark goes with when
// SHOW PROCESS names another, are unconfirmed: the probe's jobs had one
// level, and the mark was the process's own.
func (env *Environment) SubprocessReport() []string {
	master := env.JobMaster()
	children := map[uint32][]*Environment{}

	var root *Environment

	count := 0

	for _, p := range env.System.Processes() {
		if p.Deleted || p.JobMaster() != master {
			continue
		}

		count++

		if p.Process.PID == master {
			root = p

			continue
		}

		// Each creator's subprocesses are sorted by PID below, the order
		// they were made in.
		children[p.Process.Owner] = append(children[p.Process.Owner], p)
	}

	lines := []string{fmt.Sprintf("There are %d processes in this job: ", count), ""}
	if count == 1 {
		lines[0] = "There is 1 process in this job: "
	}

	var walk func(p *Environment, depth int)

	walk = func(p *Environment, depth int) {
		line := strings.Repeat(" ", 2+2*depth) + p.Process.Name
		if p == env {
			line += " (*)"
		}

		lines = append(lines, line)

		kids := children[p.Process.PID]
		sort.Slice(kids, func(i, j int) bool { return kids[i].Process.PID < kids[j].Process.PID })

		for _, k := range kids {
			walk(k, depth+1)
		}
	}

	if root != nil {
		walk(root, 0)
	}

	return lines
}

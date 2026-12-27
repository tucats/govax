package dclcmd

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW SYSTEM and SHOW PROCESS (docs/planning/PHASE-44 - scheduler.md, subtask
// 10). The reports are built by internal/corevms (showsys.go), which has the
// process table and the scheduler; these commands find the process and
// print.

// SystemOptions are SHOW SYSTEM's qualifiers. Each Has field says its
// qualifier was given, and the field beside it whether it was given in
// its positive form (/BATCH) or its negative one (/NOBATCH).
type SystemOptions struct {
	HasBatch, Batch             bool
	HasInteractive, Interactive bool
	HasNetwork, Network         bool
	HasSubprocess, Subprocess   bool

	// Process is /PROCESS's name, which may have the wildcards * and %;
	// "" for every process.
	Process string

	// Identification is /IDENTIFICATION's PID, in hexadecimal.
	Identification string

	// OwnerUIC is /OWNER_UIC's UIC, in any of its forms.
	OwnerUIC string

	// State is /STATE's scheduling state (LEF, HIB, CUR, ...), which may
	// have wildcards.
	State string

	// NoHeading is /NOHEADING: the title and the column headings left out.
	NoHeading bool
}

// The kinds of process SHOW SYSTEM's class qualifiers choose among. A
// process that is none of them (a detached process, one $CREPRC made) is
// chosen unless a class is asked for by its positive form.
const (
	systemInteractive = iota
	systemSubprocess
	systemBatch
	systemNetwork
	systemKinds
)

// ShowSystem is SHOW SYSTEM: a line for each process, with its state,
// priority, and CPU time. Its title names the system as govax and its
// version, and the node by its name (corevms.System.NodeName: the
// configuration's vax.node.name, else the host's short name).
//
// The qualifiers choose the processes, as the DCL Dictionary describes
// them: /BATCH, /INTERACTIVE, /NETWORK, and /SUBPROCESS show only the
// kinds given (with none of them, every process), their negative forms
// leave theirs out, and /PROCESS, /IDENTIFICATION, /OWNER_UIC, and
// /STATE narrow the list further. A network process is a DECnet one,
// which govax hasn't; an SSH or web login is interactive.
func (c *Context) ShowSystem(opts SystemOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	keep, err := c.systemSelection(opts)
	if err != nil {
		return err
	}

	for _, line := range c.RTL.SelectedSystemReport(systemName(), c.RTL.NodeName, keep, !opts.NoHeading) {
		c.Printf("%s\n", line)
	}

	return nil
}

// systemSelection turns SHOW SYSTEM's qualifiers into the test of which
// processes to show. A bad /IDENTIFICATION or /OWNER_UIC is an error, as
// it is for SHOW PROCESS.
func (c *Context) systemSelection(opts SystemOptions) (func(*corevms.Environment) bool, error) {
	given := [systemKinds]bool{opts.HasInteractive, opts.HasSubprocess, opts.HasBatch, opts.HasNetwork}
	sense := [systemKinds]bool{opts.Interactive, opts.Subprocess, opts.Batch, opts.Network}

	positive := false
	for k := range systemKinds {
		positive = positive || given[k] && sense[k]
	}

	var pid uint64

	if text := strings.TrimSpace(opts.Identification); text != "" {
		v, err := strconv.ParseUint(text, 16, 32)
		if err != nil {
			return nil, vmserrors.New(vmserrors.SS_IVIDENT)
		}

		pid = v
	}

	var owner *security.UIC

	if text := strings.TrimSpace(opts.OwnerUIC); text != "" {
		uic, err := security.ParseUIC(text, c.identifierLookup())
		if err != nil {
			return nil, vmserrors.New(vmserrors.SS_IVIDENT)
		}

		owner = &uic
	}

	name := strings.ToUpper(strings.TrimSpace(opts.Process))
	state := strings.ToUpper(strings.TrimSpace(opts.State))

	return func(env *corevms.Environment) bool {
		kind := -1

		switch {
		case env.Process.Owner != 0:
			kind = systemSubprocess
		case env.JobModeName() == "BATCH":
			kind = systemBatch
		case env.JobModeName() == "INTERACTIVE":
			kind = systemInteractive
		}

		switch {
		case positive && (kind < 0 || !(given[kind] && sense[kind])):
			return false
		case kind >= 0 && given[kind] && !sense[kind]:
			return false
		case pid != 0 && uint64(env.Process.PID) != pid:
			return false
		case owner != nil && env.Process.UIC != uint32(*owner):
			return false
		case name != "" && !rms.WildMatch(name, strings.ToUpper(env.Process.Name)):
			return false
		case state != "" && !rms.WildMatch(state, c.RTL.System.ProcessState(env)):
			return false
		}

		return true
	}, nil
}

// ShowProcess is SHOW PROCESS: one process's details. With neither a name
// nor /IDENTIFICATION it is the console's own process, process 1, as
// DCL's SHOW PROCESS is the process typing it. The process is found by
// findProcess. Another process is shown only to a process that may see
// it, as $GETJPI's rule says (corevms's MaySee: its own UIC, GROUP for
// its group, WORLD for any; docs/planning/PHASE-94 - privileges.md,
// subtask 8), else %SYSTEM-F-NOPRIV.
//
// The qualifiers choose what follows the report's heading in place of
// the process's details (ProcessSections).
func (c *Context) ShowProcess(name, pid string, show ProcessSections) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	env, err := c.findProcess(name, pid)
	if err != nil {
		return err
	}

	if st := c.RTL.MaySee(env); st != 0 {
		return vmserrors.New(vmserrors.SS_NOPRIV)
	}

	lines := env.ProcessReport(c.RTL, c.RTL.NodeName, env != c.RTL)
	if !show.Privileges && !show.Rights && !show.Quotas && !show.Subprocesses {
		lines = append(lines, c.allocatedDevices(env)...)
	}

	if show.Privileges || show.Rights || show.Quotas || show.Subprocesses {
		lines = lines[:processHeadingLines:processHeadingLines]

		if show.Quotas {
			lines = append(lines, processQuotasReport(env)...)
		}

		switch {
		case show.Privileges:
			lines = append(lines, processPrivilegesReport(env)...)
		case show.Rights:
			lines = append(lines, processRightsReport(env)...)
		}

		if show.Subprocesses {
			lines = append(append(lines, ""), env.SubprocessReport()...)
		}
	}

	for _, line := range lines {
		c.Printf("%s\n", line)
	}

	return nil
}

// allocatedDevices are SHOW PROCESS's "Devices allocated" lines for env,
// after a blank line, or none: each device env owns, allocated to it or a
// terminal whose owner it is (a session's unit, the console), by its full
// name, as VMS 7.1 listed its console and a mounted disk
// (testdata/usr144):
//
//	Devices allocated:  SIMVAX$DUA1:
//	                    SIMVAX$OPA0:
//
// VMS went on to list the process's mounted volumes ("Devices mounted:");
// govax doesn't (unconfirmed which mounts VMS counts).
func (c *Context) allocatedDevices(env *corevms.Environment) []string {
	if c.Devices == nil {
		return nil
	}

	node := strings.ToUpper(c.RTL.NodeName)

	var lines []string

	for _, d := range c.Devices.Sorted() {
		if d.PID != env.Process.PID || (!d.Allocated() && d.DevClass != iodev.DeviceClassTT) {
			continue
		}

		label := "Devices allocated:  "
		if len(lines) > 0 {
			label = strings.Repeat(" ", len(label))
		}

		lines = append(lines, label+node+"$"+d.Name+":")
	}

	if lines == nil {
		return nil
	}

	return append([]string{""}, lines...)
}

// ProcessSections are SHOW PROCESS's qualifiers that choose its report's
// sections: /PRIVILEGES (the privileges, then the rights), /RIGHTS (the
// rights alone), and /QUOTAS (what is left of each quota). With none of
// them the report is the process's details. With more than one, each
// section is shown once, the quotas first, as VMS's /ALL orders them
// (unconfirmed: the probe ran each qualifier alone). /SUBPROCESSES (the
// job's process tree, corevms's SubprocessReport) comes last.
type ProcessSections struct {
	Privileges, Rights, Quotas, Subprocesses bool
}

// findProcess is the process SHOW PROCESS and SET PROCESS name: the one
// whose PID is pid, hexadecimal, as SHOW SYSTEM shows it; else the one
// called name in the process's own UIC group, as VMS looks up process
// names; else the process itself. pid wins if both are given. A process
// that isn't there is %SYSTEM-W-NONEXPR.
func (c *Context) findProcess(name, pid string) (*corevms.Environment, error) {
	switch {
	case pid != "":
		v, err := strconv.ParseUint(strings.TrimSpace(pid), 16, 32)
		if err != nil {
			return nil, vmserrors.New(vmserrors.SS_IVIDENT)
		}

		if env, found := c.RTL.FindProcess(uint32(v)); found {
			return env, nil
		}

		return nil, vmserrors.New(vmserrors.SS_NONEXPR)

	case name != "":
		if env, found := c.RTL.FindProcessName(c.RTL.Process.UICGroup(), name); found {
			return env, nil
		}

		return nil, vmserrors.New(vmserrors.SS_NONEXPR)
	}

	return c.RTL, nil
}

// processHeadingLines is how many of ProcessReport's lines are its
// heading: a blank line, then the time, user, and process ID, then the
// node and process name.
const processHeadingLines = 3

// systemName is what SHOW SYSTEM calls the operating system: govax and
// its version ("GOVAX 1.0-280"), where VMS's says "OpenVMS V7.3".
func systemName() string {
	if BuildVersion == "" {
		return "GOVAX"
	}

	return "GOVAX " + BuildVersion
}

package dclcmd

import (
	"fmt"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW USERS (docs/planning/PHASE-144 - interactive processes.md, Decision
// 14): the users with processes, and how many of each kind each has, in
// VMS 7.1's form, byte for byte (testdata/usr144's U cases):
//
//	      OpenVMS User Processes at  5-DEC-2026 22:07:54.85
//	    Total number of users = 1,  number of processes = 3
//
//	 Username     Interactive  Subprocess   Batch
//	 SYSTEM            1         1         1
//
// A count is right-aligned at the end of its column; a count of 0 is a
// blank, and a kind the qualifiers leave out is "-", the blanks and "-"s
// at a line's end dropped. With no kind's qualifier, the kinds are
// interactive, subprocess, and batch. /INTERACTIVE, /SUBPROCESS, /BATCH,
// and /NETWORK choose the kinds instead, /INTERACTIVE counting the
// subprocesses of interactive jobs too, as VMS's counted its console's.
// Kinds turned off alone (/NOINTERACTIVE) leave every other kind,
// network and detached ones among them, and the column line names them
// too ("Network", "Detached"); govax has no network processes, and SHOW
// USERS never counts detached ones. /FULL lists the processes instead,
// sorted by username and process name:
//
//	 Username Process Name    PID     Terminal
//	 SYSTEM   BATCH_1       00000118  (Batch)
//	 SYSTEM   SYSTEM        00000116  OPA0:
//	 SYSTEM   USR144_SUB    00000117  (subprocess of 00000116)
//
// (an interactive master's terminal padded to 9 characters). A username
// parameter selects users: a prefix ("SYS"), or a pattern with "*" and
// "%". With none selected, SHOW-I-NOSUCHUSER; with no process of the
// kinds chosen, the two heading lines alone. /NODE and /CLUSTER change
// nothing on govax's single node.

// UsersOptions are SHOW USERS's parameter and qualifiers.
type UsersOptions struct {
	Username string // the username parameter: a prefix or a pattern

	// Kinds' qualifiers: each given (Has...) and its sense (true for
	// /INTERACTIVE, false for /NOINTERACTIVE).
	HasInteractive, Interactive bool
	HasSubprocess, Subprocess   bool
	HasBatch, Batch             bool
	HasNetwork, Network         bool

	Full      bool   // /FULL
	NoHeading bool   // /NOHEADING
	Output    string // /OUTPUT's file, "" for SYS$OUTPUT
	NoOutput  bool   // /NOOUTPUT
}

// The kinds' columns, in order.
const (
	usersInteractive = iota
	usersSubprocess
	usersBatch
	usersNetwork
	usersDetached
	usersKinds
)

// The column lines.
const (
	usersColumns      = " Username     Interactive  Subprocess   Batch"
	usersColumnsWide  = usersColumns + "    Network    Detached"
	usersFullColumns  = " Username Process Name    PID     Terminal"
	usersTerminalWide = 9
)

// showNoSuchUser is SHOW's NOSUCHUSER, an informational (VMS 7.1's value,
// testdata/usr144's case U14).
const showNoSuchUser = 0x1078802B

// ShowUsers is SHOW USERS (see this file's opening comment).
func (c *Context) ShowUsers(opts UsersOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	include, wide := usersKindsChosen(opts)

	match := usernameMatcher(opts.Username)

	var procs []corevms.UserProcess

	named := false

	for _, p := range c.RTL.System.UserProcesses() {
		p.Username = strings.TrimSpace(p.Username)
		if !match(p.Username) {
			continue
		}

		named = true

		if usersCounts(p, include) {
			procs = append(procs, p)
		}
	}

	if opts.Username != "" && !named {
		name := strings.ToUpper(opts.Username)

		return vmserrors.ConditionError{Status: showNoSuchUser,
			Text: "SHOW-I-NOSUCHUSER, no processes found for user " + name}
	}

	lines := usersReport(procs, include, wide, opts, c.RTL.Clock())

	switch {
	case opts.NoOutput:
		return nil
	case opts.Output != "":
		return c.writeUsersListing(opts.Output, lines)
	}

	for _, line := range lines {
		c.Printf("%s\n", line)
	}

	return nil
}

// usersKindsChosen is which kinds the qualifiers choose, and whether the
// column line names the network and detached ones (kinds only turned
// off).
func usersKindsChosen(opts UsersOptions) (include [usersKinds]bool, wide bool) {
	given := [usersKinds]bool{opts.HasInteractive, opts.HasSubprocess, opts.HasBatch, opts.HasNetwork}
	sense := [usersKinds]bool{opts.Interactive, opts.Subprocess, opts.Batch, opts.Network}

	positive, negative := false, false

	for k := range usersKinds {
		positive = positive || given[k] && sense[k]
		negative = negative || given[k] && !sense[k]
	}

	switch {
	case positive:
		for k := range usersKinds {
			include[k] = given[k] && sense[k]
		}

		// /INTERACTIVE counts the subprocesses of interactive jobs.
		if include[usersInteractive] && !(given[usersSubprocess] && !sense[usersSubprocess]) {
			include[usersSubprocess] = true
		}
	case negative:
		for k := range usersKinds {
			include[k] = !(given[k] && !sense[k])
		}

		wide = true
	default:
		include[usersInteractive], include[usersSubprocess], include[usersBatch] = true, true, true
	}

	return include, wide
}

// usersCounts is whether p is a process of a kind include chooses. A
// subprocess chosen only by /INTERACTIVE is counted if its job is
// interactive.
func usersCounts(p corevms.UserProcess, include [usersKinds]bool) bool {
	switch p.Kind {
	case corevms.UserInteractive:
		return include[usersInteractive]
	case corevms.UserBatch:
		return include[usersBatch]
	case corevms.UserSubprocess:
		return include[usersSubprocess]
	}

	return false
}

// usernameMatcher is SHOW USERS's username parameter as a test of a
// username: everything with none, a pattern with "*" or "%", else a
// prefix.
func usernameMatcher(param string) func(string) bool {
	pattern := strings.ToUpper(strings.TrimSpace(param))

	switch {
	case pattern == "":
		return func(string) bool { return true }
	case strings.ContainsAny(pattern, "*%"):
		return func(name string) bool { return rms.WildMatch(pattern, name) }
	}

	return func(name string) bool { return strings.HasPrefix(name, pattern) }
}

// usersReport is SHOW USERS's lines for procs.
func usersReport(procs []corevms.UserProcess, include [usersKinds]bool, wide bool, opts UsersOptions, now uint64) []string {
	type user struct {
		name   string
		counts [usersKinds]int
	}

	byName := map[string]*user{}

	for _, p := range procs {
		u := byName[p.Username]
		if u == nil {
			u = &user{name: p.Username}
			byName[p.Username] = u
		}

		switch p.Kind {
		case corevms.UserInteractive:
			u.counts[usersInteractive]++
		case corevms.UserSubprocess:
			u.counts[usersSubprocess]++
		case corevms.UserBatch:
			u.counts[usersBatch]++
		}
	}

	var lines []string

	if !opts.NoHeading {
		date, _ := corevms.FormatTime(now, false)
		lines = append(lines,
			"      OpenVMS User Processes at "+date,
			fmt.Sprintf("    Total number of users = %d,  number of processes = %d", len(byName), len(procs)))

		if len(procs) > 0 {
			columns := usersColumns

			switch {
			case opts.Full:
				columns = usersFullColumns
			case wide:
				columns = usersColumnsWide
			}

			lines = append(lines, "", columns)
		}
	}

	if opts.Full {
		sort.SliceStable(procs, func(i, j int) bool {
			if procs[i].Username != procs[j].Username {
				return procs[i].Username < procs[j].Username
			}

			return procs[i].Name < procs[j].Name
		})

		for _, p := range procs {
			lines = append(lines, usersFullLine(p))
		}

		return lines
	}

	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		lines = append(lines, usersLine(name, byName[name].counts, include))
	}

	return lines
}

// usersLine is one user's line of the brief report: the username in 12
// characters after a space, the interactive count ending in column 19,
// and each other kind's 10 columns on, "-" for a kind left out, a blank
// for 0, the blanks and "-"s at the end dropped.
func usersLine(name string, counts [usersKinds]int, include [usersKinds]bool) string {
	fields := make([]string, usersKinds)

	for k := range usersKinds {
		switch {
		case !include[k]:
			fields[k] = "-"
		case counts[k] != 0:
			fields[k] = fmt.Sprint(counts[k])
		}
	}

	last := len(fields)
	for last > 0 && (fields[last-1] == "" || fields[last-1] == "-") {
		last--
	}

	var b strings.Builder

	fmt.Fprintf(&b, " %-12s", name)

	for k, f := range fields[:last] {
		width := 10
		if k == usersInteractive {
			width = 7
		}

		fmt.Fprintf(&b, "%*s", width, f)
	}

	return b.String()
}

// usersFullLine is one process's line of /FULL: the username in 8
// characters after a space, the process name in 14 after another, the
// PID, and two spaces before the terminal column. A longer username or
// name keeps a space after it (unconfirmed: VMS 7.1's run had none).
func usersFullLine(p corevms.UserProcess) string {
	terminal := fmt.Sprintf("%-*s", usersTerminalWide, p.Terminal)

	switch p.Kind {
	case corevms.UserBatch:
		terminal = "(Batch)"
	case corevms.UserSubprocess:
		terminal = fmt.Sprintf("(subprocess of %08X)", p.Owner)
	}

	return fmt.Sprintf(" %-*s %-*s%08X  %s",
		max(8, len(p.Username)), p.Username, max(14, len(p.Name)+1), p.Name, p.PID, terminal)
}

// writeUsersListing writes lines to the file /OUTPUT names, whose
// defaults are SHOW.LIS (the DCL Dictionary): a device or directory
// alone is its SHOW.LIS, a name without a type its .LIS.
func (c *Context) writeUsersListing(name string, lines []string) error {
	s := c.ContainerSession

	if strings.HasSuffix(name, "]") || strings.HasSuffix(name, ">") || strings.HasSuffix(name, ":") {
		name += "SHOW"
	}

	out, err := s.LocateOutput(name, false)
	if err != nil {
		return FileFailure(err, name)
	}

	out = out.WithDefaultType("LIS")

	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	if _, err := s.CreateRecordFile(out, rms.TextRecords, records); err != nil {
		return objectFailureAs(vmserrors.CLI_BADFILESPEC, err, out.Name)
	}

	return nil
}

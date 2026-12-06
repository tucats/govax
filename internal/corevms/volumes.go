package corevms

// What MOUNT and DISMOUNT ask of a process, to decide whose a volume is
// (docs/planning/PHASE-148 - volumes among users.md, Decisions 2 to 4).
// The mount table (internal/rms) records plain numbers: a job is named
// by its master's PID, a group by its UIC group number. These are where
// those numbers come from.
//
// # Jobs and process trees, for a reader new to VMS
//
// A job is a detached process, its master (an interactive login's
// process, a batch job's), and the subprocesses it creates, and theirs,
// at any depth: a tree whose root is the master. Each process records
// its creator's PID (Process.Owner, 0 for a detached process), so the
// way up the tree from any process ends at its master.

// JobMaster returns the PID of the master process of env's job, the root
// of its process tree: the PID MOUNT names a shared or private volume's
// job by. A process with no job record (some tests' processes) is its
// own master.
func (env *Environment) JobMaster() uint32 {
	if j := env.Process.Job; j != nil && j.MasterPID != 0 {
		return j.MasterPID
	}

	return env.Process.PID
}

// UICGroup returns the group number of env's UIC, the group a
// MOUNT/GROUP volume is mounted for.
func (env *Environment) UICGroup() uint16 {
	return uint16(env.Process.UICGroup())
}

// InTreeOf reports whether env is the process pid or one of its
// subprocesses, at any depth: following each process's creator up from
// env reaches pid. The Internals book lets such a process use a device
// pid has allocated (section 18.1.1.1).
func (env *Environment) InTreeOf(pid uint32) bool {
	if pid == 0 {
		return false
	}

	// A tree is shallow, but a loop in the Owner fields must not hang
	// the walk: no process table has more than a few thousand slots.
	p := env
	for range len(env.procs.slots) + 1 {
		if p.Process.PID == pid {
			return true
		}

		owner := p.Process.Owner
		if owner == 0 {
			return false
		}

		next, ok := env.FindProcess(owner)
		if !ok {
			return false
		}

		p = next
	}

	return false
}

// Multiuser reports whether env's system is a multiuser one: whether its
// process 1 is the job controller (BecomeJobController). A single-user
// session's MOUNT keeps mounting system volumes (Decision 3).
func (env *Environment) Multiuser() bool {
	jc := env.jobController()

	return jc != nil && jc.IsJobController()
}

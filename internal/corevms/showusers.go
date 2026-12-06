package corevms

// SHOW USERS's view of the process table (docs/planning/PHASE-144 -
// interactive processes.md, Decision 14). SHOW USERS counts each user's
// processes by kind: the masters of interactive jobs (a login at a
// terminal, the console's among them), their subprocesses, and the
// masters of batch jobs. Detached processes, the system's and those
// $CREPRC made, are never listed, as VMS 7.1 listed none of its own
// (testdata/usr144's U cases). internal/dclcmd's showusers.go chooses and
// formats; this file only says what each process is.

// UserKind is the kind SHOW USERS counts a process as.
type UserKind int

// The kinds of user process. A network process, a column of SHOW USERS,
// is one DECnet's server would make; govax has none.
const (
	UserInteractive UserKind = iota // an interactive job's master
	UserSubprocess                  // any job's subprocess
	UserBatch                       // a batch job's master
)

// UserProcess is one process SHOW USERS may list.
type UserProcess struct {
	Username string // its username, without the padding JPI$_USERNAME has
	Name     string // its process name
	PID      uint32
	Owner    uint32 // its owner's PID, for a subprocess
	Terminal string // its terminal ("TTA0:"), for an interactive master
	Kind     UserKind

	// Interactive is whether the process's job is an interactive one: a
	// subprocess's SHOW USERS/INTERACTIVE counts.
	Interactive bool
}

// UserProcesses are the processes SHOW USERS may list, in PID order:
// every process of a local, remote, or batch job.
func (sys *System) UserProcesses() []UserProcess {
	var list []UserProcess

	for _, env := range sys.Processes() {
		class := env.jobClass()
		if class == JobDetached {
			continue
		}

		p := env.Process
		u := UserProcess{
			Username: p.Username, Name: p.Name, PID: p.PID, Owner: p.Owner,
			Interactive: class == JobLocal || class == JobRemote,
		}

		switch {
		case p.Owner != 0:
			u.Kind = UserSubprocess
		case class == JobBatch:
			u.Kind = UserBatch
		default:
			u.Kind = UserInteractive
			u.Terminal = p.Terminal
		}

		list = append(list, u)
	}

	return list
}

package corevms

import "math/bits"

// What a command interpreter holds of its process's quotas
// (docs/planning/PHASE-212 - process quotas.md, Decision 4).
//
// VMS's DCL is a program in its process, and it uses the services as any
// program does: an AST enabled on its terminal for each control key, a
// buffer or two. What it holds comes out of the process's quotas for as
// long as the process lives, so a process that has done nothing yet
// shows counts a little under its limits. govax's DCL is Go and holds
// none of those objects. The numbers here stand for them, so that a
// process's counts are VMS's: SHOW PROCESS/QUOTAS in a quiet process,
// and the number of requests a program can make before it is refused.
//
// Each number is from VMS 7.1's captures (testdata/quo212, uaf95, bat98,
// run174). The causes are guesses, and unconfirmed:
//
//   - At a terminal, one AST for each control key that SET CONTROL has
//     enabled. SYSTEM's sessions, with Ctrl/T and Ctrl/Y enabled, showed
//     48 of ASTLM 50, in DCL and in an image; a new account's, which
//     LOGINOUT starts with Ctrl/Y alone, 39 of 40. DCL enables an AST on
//     the terminal for Ctrl/Y, and an out-of-band AST for Ctrl/T, and an
//     enabled AST is charged until it is delivered (quotause.go).
//   - In a batch job and in a detached process that LOGINOUT started,
//     which have no control keys, one AST and one timer queue entry: 49
//     of 50 and 29 of 30, 23 of 24 and 7 of 8. A timer request with an
//     AST would hold exactly those; whose it is isn't known. A process
//     that was made with no terminal holds the same in a terminal's
//     job: LOGINOUT in a RUN subprocess of a session showed 23 of 24,
//     and the job one timer queue entry fewer (testdata/run174's L05).
//   - 128 bytes of the job's byte limit, and of its count, while the
//     process runs no image of the user's: F$GETJPI and SHOW
//     PROCESS/QUOTAS showed 128 bytes fewer than the job's open files
//     account for, in every process, and a program run from the same
//     procedure did not.

// standingCharge is what a command interpreter holds of its process's
// AST limit and its job's timer queue entry limit.
type standingCharge struct {
	asts, timers uint32
}

// noTerminalCharge is the standing charge of a command interpreter that
// reads no terminal.
var noTerminalCharge = standingCharge{asts: 1, timers: 1}

// cliStanding is the standing charge of a command interpreter that reads
// no terminal, by its job's class. A terminal's job is charged by its
// control keys instead (cliCharge).
var cliStanding = map[JobClass]standingCharge{
	JobBatch:    noTerminalCharge,
	JobDetached: noTerminalCharge,
}

// cliBytes is what a command interpreter holds of its job's byte limit
// while its process runs no image of the user's.
const cliBytes = 128

// cliCharge is what env's process's command interpreter holds of the
// process's ASTs and its job's timer queue entries. A process with no
// command interpreter ($CREPRC's, running an image alone) holds nothing.
func (env *Environment) cliCharge() standingCharge {
	if env.CLI == nil || env.Process == nil || env.Process.Job == nil {
		return standingCharge{}
	}

	// A process made with no terminal, whatever its job.
	if env.noTerminal {
		return noTerminalCharge
	}

	switch class := env.jobClass(); class {
	case JobLocal, JobRemote:
		keys := env.CLI.ControlKeys(0, 0) & (CLICtrlT | CLICtrlY)

		return standingCharge{asts: uint32(bits.OnesCount32(keys))}
	default:
		return cliStanding[class]
	}
}

// cliByteCharge is what env's process's command interpreter holds of the
// job's byte limit now: cliBytes, unless an image of the user's runs.
func (env *Environment) cliByteCharge() uint32 {
	if env.CLI == nil || env.Process == nil || env.Process.imageFile {
		return 0
	}

	return cliBytes
}

// jobCLIBytes is what the command interpreters of env's job hold of its
// byte limit.
func (env *Environment) jobCLIBytes() uint32 {
	if env.aloneInJob() {
		return env.cliByteCharge()
	}

	n := uint32(0)

	for _, p := range env.jobMembers() {
		n += p.cliByteCharge()
	}

	return n
}

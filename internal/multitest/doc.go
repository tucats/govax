// Package multitest supplies a govax system with several users for tests. Each user
// is logged in at a virtual terminal, and a test types at the terminals and examines
// what they display. The package is for tests only.
//
// # Systems and lines
//
// [New] starts a [System] as cmd/govax starts one, with process 1 on the console
// terminal OPA0 and the scheduler on. The [Options] argument selects its features,
// such as user accounts, home directories, configuration settings, a system volume,
// and a login dialog at the console. With Options.System, process 1 becomes the job
// controller and the system loop runs the machine, as in a multiuser govax.
//
// Login gives a user a [Line], which is a virtual terminal with a process logged in
// on it. The test queues the lines that the user types, and then runs the machine:
//
//	s := multitest.New(t, multitest.Options{System: true, Accounts: accounts})
//	l, err := s.Login("ALICE")
//	...
//	l.Type("SHOW TIME", "LOGOUT")
//	err = s.Run()
//	text := l.Transcript()
//
// # Deterministic timing
//
// Run types the next line at a terminal only when that terminal has a read waiting
// and no process needs the processor. All the output of a command is therefore
// written before the next command is typed, as when a person waits for the prompt.
// A test produces the same transcript every time, whatever else the host is doing.
// Do not add a fixed delay to a test. Wait for a state of the system.
//
// # Terminal scripts and probes
//
// A test can also use the script language of internal/termscript, which
// docs/SCRIPTING.md describes. RunScript runs a script, at the console or at a Line.
// Drive calls a Go function instead, which can read the screen between steps.
// [CompareCapture] compares the capture of a script with an expected file.
//
// [System.RunProbe] runs a whole probe. A probe is a set of scripts and files that
// was first run on a real VMS system. An oracle test runs the same probe on govax and
// compares the two records. The tests with names that end in Oracle work this way,
// and TestExit175Oracle, with testdata/exit175, is a good model for a new one.
//
// # Code organization
//
// The package files, apart from tests, are the following:
//
//   - multitest.go contains System, Options, Line, and the run loop.
//   - script.go and probe.go run terminal scripts and probes.
//   - drivenconsole.go types at the console of a single-user system
//     (Options.DrivenConsole).
//   - consoledialog.go supplies a multiuser console with the VMS login dialog
//     (Options.ConsoleDialog).
//   - web.go puts the system behind a web listener, and runs it in the background
//     while a test drives a browser.
//   - milestone.go contains a session of four users that other packages also run, for
//     example over SSH.
//   - vaxsylogin.go installs a login procedure like that of the VAX on which the
//     probes ran.
//
// # Rules for tests
//
// The following rules apply to a test that uses the package:
//
//   - Call testproc.Isolate first, because New changes settings that the whole
//     process shares.
//   - Do not call t.Fatal in a function given to Drive, which runs on its own
//     goroutine. Return an error.
//   - After [System.RunInBackground], do not call the System until the channel that it
//     returned is closed.
//   - Expect each test to run twice. TestSystemMode runs the suite again with the
//     system loop, by setting the variable that [SystemModeVariable] names.
//
// A System stops after a limit of host time, one minute unless Options.Budget sets
// another. To find the point at which a long script stops, set GOVAX_LIVE_CAPTURE to
// the name of a file, and the capture is written there as the script runs. Set
// GOVAX_SHOW_CAPTURE to log a whole capture that CompareCapture receives. Check a new
// expected capture by hand before you commit it.
//
// # Further reading
//
// See docs/planning/PHASE-144 - interactive processes.md for the design, and
// docs/planning/PHASE-178 - running probes.md for probes.
package multitest

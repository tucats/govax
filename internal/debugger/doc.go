// Package debugger implements the govax debugger, which is modeled on the VMS
// debugger.
//
// A debugger runs a program under the control of its user. The user can stop
// the program at a chosen place, run it one line at a time, and display or
// change its variables. In govax there are two kinds of session, with one
// implementation:
//
//   - DEBUG, and RUN of an image that was linked with /DEBUG, start the VMS
//     debugger. Its prompt is "DBG> ". Its commands, messages, and layouts are
//     those of the VMS debugger.
//   - SYSDEBUG, or DEBUG/SYSTEM, starts the machine debugger. Its prompt is
//     "SYSDBG> ". It has the same commands, and also commands that work on the
//     emulated VAX as a whole, such as SHOW TB, SET PTE, and SHOW SCB.
//
// # Terms
//
//   - An eventpoint is a request to act when something happens. A breakpoint
//     stops the program at a place. A tracepoint reports that the program
//     reached a place, and the program continues. A watchpoint stops the
//     program when the value at a location changes.
//   - A step runs one source line, or one instruction, and stops.
//   - A path name identifies a symbol by its module and routine, as in
//     DBGCMD\START\LOOP.
//   - The scope is the place in which the debugger looks up a bare name, and
//     whose registers it displays.
//   - The radix is the base of the numbers that the user types and sees. It is
//     hexadecimal for a MACRO program.
//
// # Sessions and targets
//
// A session is a [Debugger] value. It holds the state of the commands: the
// eventpoints, the display modes, the current location, and the log. What it
// works on is a [Target] (target.go):
//
//   - The machine target is the CPU and memory in kernel mode, process 1, and
//     the run loop over the whole machine ([MachineTarget]). SYSDEBUG uses it,
//     and so does DEBUG in a single-user govax.
//   - A process target is one process with a command interpreter
//     ([ProcessTarget]). A step hands one instruction of the process to the
//     scheduler, so the other processes continue to run. DEBUG uses it in a
//     multiuser system.
//
// Each command is one piece of code for both targets. Where they differ, the
// command asks the target. Do not add a test for the kind of target to a
// command. Add a method to Target instead.
//
// # The flow of a command
//
// While a session is active, the console passes each command line to the
// [Dispatcher] (dispatch.go). The dispatcher parses the line with the grammar
// debug.dcl (in package bootdata) and calls the function that is bound to the
// command. A command that runs the program, such as GO or STEP, calls
// Debugger.Start, which enters the run loop.
//
// The run loop (runcontrol.go) executes one instruction at a time. Before each
// one it asks whether an eventpoint applies (eventpoint.go). A stop displays
// the location and the source line, and leaves the session open. EXIT and QUIT
// end the session and the image. EXIT also runs the exit handlers of the
// program, and QUIT does not.
//
// # Organization
//
// The files that run the program:
//
//   - debugger.go defines the session, and image.go starts and ends an image.
//   - runcontrol.go is the run loop, and step.go is STEP.
//   - eventpoint.go decides whether an eventpoint applies. breakcmd.go,
//     tracepoint.go, and watch.go are the commands that set them, condition.go
//     evaluates WHEN clauses, and instbreak.go and faultbreak.go add
//     breakpoints on instructions and faults.
//   - traced.go handles a program that uses the trace bit itself.
//   - target.go and process_target.go are the two targets.
//
// The files that display and change data:
//
//   - data.go is EXAMINE, DEPOSIT, EVALUATE, and SYMBOLIZE. examine.go displays
//     instructions, and depositinsn.go assembles one.
//   - types.go defines the data types, and modes.go the display modes.
//   - scope.go, program.go, and source.go cover scopes, modules, symbols, and
//     source lines. builtins.go defines names such as %CURLOC.
//   - stack.go displays the call frames.
//   - fortran.go, fortranref.go, fortranlines.go, pli.go, and plilines.go
//     display the variables and lines of compiled programs.
//
// The other files:
//
//   - classes.go separates the machine commands from the program commands.
//     machine.go and process.go implement the machine commands.
//   - dbginput.go reads command files, dbglog.go writes the log, and help.go
//     displays HELP.
//
// # Compiled programs
//
// The language of a session remains MACRO, because the govax compilers write
// MACRO-32 and the symbols in the image come from the assembler. A program that
// is compiled with /DEBUG also has a table of its variables in the comments of
// its MACRO file (package dbgtable). The debugger reads it, and can then display
// a FORTRAN array element or a member of a PL/I structure by its name in the
// source, in the form of the source language.
//
// # Dependencies
//
// The package works on a machine.Machine, and reads the symbols of images
// through package dbgsym. It reaches the front end only through the small
// interface [Console], which package console implements. Package machine
// reaches the debugger only through its own interface, machine.Debugger, which
// [Debugger] implements. [Install] connects the two. cmd/govax calls it at
// startup.
//
// # Adding a command
//
//  1. Add the syntax to debug.dcl.
//  2. Bind a function to it in one of the bind functions that Dispatcher.bind
//     calls.
//  3. Add the command to programCommands or machineCommands (classes.go).
//     TestCommandsClassed fails if it is in neither.
//  4. Add a topic to the help sources of the debugger (dbghelp in package
//     bootdata) and to docs/USERS-GUIDE.md.
//
// A command that VMS has must match VMS in its syntax, messages, and layout.
// Do not trust a size or a bound that comes from the user or from an image.
// Check it before you allocate memory for it or loop over it (sizes_test.go).
//
// # Testing
//
// TestDebuggerSessionOracle replays whole sessions that were logged on VMS, and
// compares every line of output. The logs are in testdata/dbg, testdata/dbgcmd,
// and later probe directories. TestProcessDebuggerSessionOracle does the same
// for the process target. The other oracle tests check one command each.
//
// # Further reading
//
//   - Section 12 of docs/USERS-GUIDE.md describes the debugger for its users.
//   - docs/planning/PHASE-42 - debugger package.md records the design of the
//     commands, and PHASE-149 - debugger in any process.md the design of the
//     targets.
//   - The VMS 5.5 Debugger Manual is the authority on the commands.
package debugger

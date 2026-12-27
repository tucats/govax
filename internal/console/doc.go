// Package console implements the front end of govax. It reads command lines, sends
// each one to the part of govax that handles it, and connects the emulated machine
// to DCL, the VMS command language.
//
// A [Console] combines two embedded parts. Its Machine (internal/machine) is the
// emulated VAX, and its Interpreter (internal/dclshell) is DCL. The package itself
// contains little logic. Most of its code binds a command to the package that
// implements the command.
//
// # Path of a command
//
// [Dispatcher.Dispatch] receives each line, typed or read from a command procedure,
// and selects its destination:
//
//  1. While the interactive assembler is active, the line is a MACRO statement.
//  2. While a session of the machine debugger is active, the line is a debugger
//     command.
//  3. Otherwise the line is a DCL command. DispatchConsole, in internal/dclshell,
//     substitutes symbols and parses the line.
//
// The grammar in internal/bootdata/files/console.dcl defines every verb, parameter,
// and qualifier, and internal/dcl parses a line with it. A verb then either runs an
// image or calls the Go function that is bound to it. For example, SHOW DEFAULT
// follows this path:
//
//	Dispatch, DispatchConsole     select DCL and parse the line
//	SHOW_DEFAULT                  the syntax that the grammar names
//	bindGrammar                   binds that syntax to a function
//	dclcmd.Context.ShowDefault    displays the default directory
//
// Three packages supply the functions. DCL binds its own commands with BindDCL. This
// package binds the commands of the machine, such as INITIALIZE/MEMORY and ASM, and
// the utility commands of internal/dclcmd, such as DIRECTORY and LINK.
//
// A utility command runs on a dclcmd.Context, which holds the output, the default
// directory, the logical names, and the process of the DCL that runs the command.
// The cmd method builds a new Context for each command. In a system with several
// users, this is what makes a command act for the correct user.
//
// # Reading loops
//
// Command lines arrive in one of the following ways:
//
//   - drivenloop.go reads from a terminal in single-user govax. The govax terminal
//     driver supplies line editing and recall.
//   - lineloop.go reads from a pipe or a file, with no prompt and no echo.
//   - misc.go runs the one command that the govax command line can contain.
//   - multiuser.go changes process 1 into the job controller of a multiuser system.
//     Each user, including the operator, then has an interactive process, and the
//     system loop in internal/dclshell runs them all.
//
// # Code organization
//
// The other files of interest are the following:
//
//   - console.go creates a Console and sets the hooks of the machine.
//   - dispatch.go contains the Dispatcher and binds most commands. The files
//     commands.go, setcommand.go, logicalcmds.go, selection.go, backup.go, search.go,
//     and differences.go convert the qualifiers of individual commands.
//   - cmdcontext.go builds the Context for a command.
//   - startup.go runs STARTUP.COM, and login.go logs in process 1.
//   - volumeservices.go lets the $MOUNT and $DISMOU system services call the mount
//     code of internal/dclcmd.
//
// # Adding a command
//
// A new utility command needs the following changes:
//
//  1. Define the verb in console.dcl.
//  2. Implement the command as a method of Context in internal/dclcmd.
//  3. Bind the verb in bindGrammar, and copy its qualifiers into the arguments of the
//     method.
//  4. Write its help topic in internal/bootdata/files/help, and run go generate for
//     internal/bootdata. TestEveryVerbHasHelp and TestEveryQualifierHasHelp report
//     anything that is missing.
//  5. Describe the command in docs/USERS-GUIDE.md.
//
// Keep the logic of the command out of this package. A command can run for any
// process, so use the Context, not fields of the Console that belong to process 1.
//
// # Testing
//
// Most end-to-end tests of govax are here. Many are oracle tests, which run the
// commands of a probe from testdata and compare the output with that of a real VMS
// system. The README.md file of each probe directory describes the probe.
//
// The suite is slow, so its tests run in parallel, under these rules:
//
//   - Every top-level test starts with t.Parallel, or with testproc.Isolate if it
//     changes something that the whole process shares, such as the working directory,
//     an environment variable, or a configuration setting. Isolate runs the test in
//     a child process.
//   - A test whose subtests isolate themselves calls testproc.Parallel.
//   - A test cannot depend on another test having run first.
//   - Compiler tests belong in the packages of the compiler or in internal/dclcmd.
//
// See internal/testproc for the details. The package consoletest supplies a ready
// console to the tests of other packages, and internal/multitest runs a system with
// several users.
//
// # Further reading
//
// See docs/USERS-GUIDE.md for the commands, docs/planning/PHASE-52 - console package
// split.md for the division between this package, internal/machine, internal/dclshell,
// and internal/dclcmd, and docs/planning/PHASE-145 - the system loop.md for the
// multiuser console.
package console

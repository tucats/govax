// Package dclshell implements DCL, the command language interpreter of VMS. It
// is the program behind the $ prompt.
//
// DCL is to VMS what a shell is to Unix. It reads commands from a terminal or
// from a file, which is called a command procedure. It has variables (called
// symbols), expressions, IF and GOTO, subroutines, file input and output, and
// built-in functions (called lexical functions). It starts programs and other
// processes. For example:
//
//	$ COUNT = 0
//	$ LOOP:
//	$ COUNT = COUNT + 1
//	$ IF COUNT .LT. 3 THEN GOTO LOOP
//	$ WRITE SYS$OUTPUT "Done at ", F$TIME()
//
// This package has the language and the control of processes. The commands
// that work on files and devices, such as COPY and MOUNT, are in
// internal/dclcmd. The parser of command lines is in internal/dcl. The
// console, internal/console, creates the interpreter, binds the handlers of
// all commands into one grammar, and passes each line that is typed to the
// interpreter, the debugger, or the assembler.
//
// # Interpreter and Shell
//
// Each VMS process that runs DCL has its own symbols, procedures, default
// directory, open files, and so on. A [Shell] holds that state for one process
// (shell.go).
//
// There is one [Interpreter] for the whole machine (interpreter.go). It embeds
// a pointer to the Shell of the process whose commands run at this moment, and
// a switch of process changes the pointer. In a method of Interpreter,
// c.levels therefore means the command levels of the current process. State
// that belongs to a process must be a field of Shell. A field of Interpreter
// is shared by every process.
//
// The interpreter works on a machine, internal/machine. In the other direction
// the machine calls DCL through a table of functions, machine.Hooks, which
// [NewInterpreter] fills in (dclhooks.go).
//
// # Life of a command line
//
// [Interpreter.DispatchConsole] runs one line (dcldispatch.go). The order of
// the steps matters, because VMS programs depend on it:
//
//  1. In a branch of an IF block that does not run, the line is only examined
//     for the end of the branch.
//  2. A label at the start of the line is recorded and removed.
//  3. Substitution replaces each 'symbol' in apostrophes by its value
//     (dclsubst.go).
//  4. The line is displayed if verification is on (SET VERIFY).
//  5. "@NAME" starts a command procedure (procedure.go).
//  6. If the first word is a symbol, its value replaces it. This is how users
//     define their own command names. Then "&" substitutions are made.
//  7. The grammar parses the line. The result is a VAX image to run or a Go
//     handler to call.
//  8. The status of the command goes into the symbols $STATUS and $SEVERITY.
//     If it is an error in a procedure, the ON condition of the procedure
//     decides what happens (dclstatus.go).
//
// When a verb names an image, as TYPE does, DCL runs the image. It falls back
// to the Go handler if the image is missing, and in process 1 of a multiuser
// system. While a Go handler runs, the process reports the name of the image
// that VMS would run, which Ctrl/T, SHOW PROCESS, and F$GETJPI display
// (imagname.go).
//
// # Processes and turns
//
// Process 1 is the process of the console. Every other process with a command
// interpreter, such as a login, a batch job, or a SPAWN, runs its commands on
// a goroutine of its own (subcli.go). These goroutines do not run in parallel.
// The one that steps the CPU gives the turn to an interpreter and waits until
// the interpreter gives it back:
//
//	CPU runs VAX code of process A
//	    -> A needs its DCL       -> A's interpreter runs commands
//	    <- it waits or finishes  <-
//	CPU runs the next process that is ready
//
// Because only one of them runs at any moment, the code here uses almost no
// locks. The rules that keep this safe are:
//
//   - Never block the goroutine, for example with a sleep or a read from the
//     host. A wait must hand back the turn (handBack), and state what ends the
//     wait. Follow dclwait.go as a model.
//   - If the process is deleted while its interpreter waits, handBack panics
//     with errCLIAborted, which unwinds the command. Release resources with
//     defer, and do not recover this value.
//   - A long command gives others a turn at its yield points (cmdyield.go).
//     The key vax.command.slice sets how long it can run between them.
//   - Pure computation, such as a compilation, can run on a separate goroutine
//     in parallel (offload.go). It must ask for the turn before it uses RMS or
//     anything else that is shared.
//
// Process 1 differs in one way. In a single-user system its commands run on
// the main goroutine, and it lends the CPU to the other processes while it
// waits (dcllend.go). In a multiuser system it stops after the startup, and
// [Interpreter.RunSystem] runs all the others (runsystem.go). There, an error
// in govax itself must not end the sessions of all users, so a Go panic in a
// command is reported to the operator and only that command ends
// (panicguard.go).
//
// # Map of the files
//
// Core:
//
//   - interpreter.go, shell.go, dclhooks.go
//   - dcldispatch.go: the life of a line, and BindDCL, which binds the
//     commands of DCL itself
//   - procedure.go: command procedures and their levels
//   - sysimage.go: running an image (MCR and foreign commands)
//   - imagname.go: the names of the images that VMS would run
//   - setcommand.go: the verbs that a process adds with SET COMMAND
//   - inspect.go: access to the state for tests and tools
//
// The language:
//
//   - dclsubst.go, dclsym.go, dclfield.go: substitution and symbols
//   - dclexpr.go: expressions
//   - dclif.go, dcllabel.go, dclcall.go: IF, GOTO, GOSUB, CALL
//   - dclstatus.go, dclcontroly.go: $STATUS, ON, and Ctrl/Y
//   - dclverify.go, prompt.go: SET VERIFY and SET PROMPT
//   - dclwait.go, dclsync.go, dclpause.go: WAIT, SYNCHRONIZE, and pausing
//   - dclchain.go: a program that ends by giving DCL a command to run
//
// Input and output:
//
//   - dclinput.go: the lines of a procedure that a program reads (DECK)
//   - dclfile.go, dclppf.go: OPEN, READ, WRITE, and files that stay open
//     between programs
//   - sessionio.go, commandio.go, drivenread.go: reading from terminals
//   - helpinput.go, dbginput.go: input for HELP and the debugger
//   - recall.go: the commands that the arrow keys bring back
//
// Lexical functions:
//
//   - dcllexical.go: the table of functions, and the parts that they share
//   - dcllexstring.go, dcllextime.go, dcllexname.go, dcllexprocess.go,
//     dcllexfile.go, dcllexcontext.go, dcllexqueue.go: the functions, by
//     subject
//   - dcllexconfig.go: F$CONFIG, which only govax has
//
// Processes and logins:
//
//   - subcli.go, cmdyield.go, offload.go, dcllend.go, runsystem.go,
//     panicguard.go: taking turns, as described above
//   - dclsession.go, dcllogin.go, dclloginproc.go: a login and its procedures
//   - loginpassword.go, setpassword.go: passwords
//   - dclbatch.go: batch jobs
//   - spawncmd.go, attachcmd.go, runprocess.go: SPAWN, ATTACH, RUN with the
//     qualifiers that create a process
//   - spawnhost.go: SPAWN/HOST, which runs a program on the host
//   - libcli.go: requests from programs, such as LIB$SPAWN and LIB$SET_SYMBOL
//
// The operator and the system:
//
//   - operator.go: which commands belong to the operator in a multiuser system
//   - dclrequest.go, announce.go, shutdown.go, nodeshutdown.go
//   - authorize.go, sysman.go: these run the Go versions of AUTHORIZE, SYSMAN,
//     and DISKQUOTA in place of the images
//   - dbgprocess.go, sysdebug.go: the debugger for a program and for the
//     machine
//
// # Common changes
//
// To add a lexical function, write it in the dcllex file for its subject and
// add it to the table lexicalFunctions in dcllexical.go. The entry has the
// number of arguments and the function to call. Add its name to lexicalNames
// in the same file. Then add a topic to the help of Lexicals, which
// TestEveryLexicalHasHelp checks.
//
// To add a command, follow the steps in the package comment of
// internal/dclcmd. If the command belongs to DCL itself, bind it in BindDCL
// here and not in the console. Then check these tables:
//
//   - dclOwnCommands (dclinput.go) lists the commands that VMS performs
//     without running an image. After such a command, DCL treats the next line
//     of a procedure as a command and never as data.
//   - processOneCommands (subcli.go) lists the commands that only process 1
//     can use, because they change the machine itself.
//   - operatorCommands (operator.go) lists the commands that change govax for
//     every user. In a multiuser system only the session at the console can
//     use them.
//
// Access to the host, such as SPAWN/HOST, must ask
// corevms.Environment.HostCommandAllowed first.
//
// # Testing
//
// The tests here cover the parts that need no running system. Tests of whole
// procedures and sessions are in internal/console and internal/multitest,
// which has several users at once. The behavior was measured on VMS with probe
// procedures, mainly those in testdata/dcl50. TestWhat159ImageTableOracle
// checks the image names against VMS.
//
// # Further reading
//
// docs/USERS-GUIDE.md describes DCL for users. In docs/planning:
//
//   - PHASE-50 - DCL command procedures.md, for the language
//   - PHASE-57 - LIB CLI access.md
//   - PHASE-144 - interactive processes.md and PHASE-145 - the system loop.md
//   - PHASE-146 - commands in Go.md, for yield points and offloaded work
//   - PHASE-98 - batch queues.md and PHASE-174 - RUN process.md
//   - PHASE-185 - console logins.md
package dclshell

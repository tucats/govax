// Package corevms implements the VMS operating system as a running program
// sees it: the SYS$ system services, processes, and the drivers behind $QIO.
// It also holds the parts of the system that serve every process, such as
// the scheduler's waits, the lock manager, the pager, the queue manager, and
// the operator's messages.
//
// A VAX program running on govax executes its own instructions in
// internal/cpu. When it needs the operating system, it calls a system
// service such as SYS$ASSIGN or SYS$QIO. On a real VAX that call enters the
// VMS kernel. In govax it enters Go code in this package.
//
// The console, DCL, the utility commands, and the machine (internal/console,
// internal/dclshell, internal/dclcmd, and internal/machine) all call
// corevms, and corevms must not import any of them. Where it needs their
// help, they install a function or an interface in the [System]. Examples
// are ActivateImage, Interpreter, Volumes, Reels, and VaultLoader. The rules
// that need no machine are in leaf packages that corevms calls, such as
// internal/sched, internal/lck, internal/paging, internal/lnm,
// internal/security, internal/jobqueue, and internal/ttline. File access
// goes through internal/rms.
//
// # System and Environment
//
// Two types hold all of the state, and choosing the right one is the first
// decision in any change.
//
//   - [System] (system.go) is what all processes share, as system space is
//     on a VAX. It holds the service and shim tables, the process table,
//     mailboxes, common event flags, locks, global sections, the page file,
//     the queue manager, and the security settings. [NewSystem] builds one
//     at each INITIALIZE, VMINIT, and ZERO. The device and mount tables are
//     passed to it, because they outlive it.
//   - [Environment] (environment.go) is one process. It embeds its *System,
//     so env.Mailboxes reads the shared table. Its own fields include the
//     [Process] (identity, quotas, privileges, event flags, and ASTs), the
//     logical names, the RMS session, the address space, the channels, and
//     the terminal.
//
// Process 1 belongs to the console. A process created by $CREPRC, SPAWN, a
// batch job, or a login has an Environment of its own.
//
// # System service calls
//
// A program calls a service at a fixed address in P1 space, the system
// service vector. The steps from there are these:
//
//	CALLS #n, SYS$name        the program
//	  XFC #XFC$P1VECTOR       the vector entry, an escape from VAX code to Go
//	    EngineHooks           the engine's interface (enginehooks.go)
//	      SystemService       the common path (service.go)
//	        ServiceFunc       the service itself
//
// SystemService finds the entry's name from the address (p1vector.go) and
// the function from the name. It reads the argument list, and a list that
// can't be read returns SS$_ACCVIO. It checks the number of arguments
// (argcount.go), and too few return SS$_INSFARG. A service that govax does
// not have signals SS$_UNSUPPORTED and a NOTIMPL message
// (missingservice.go). SET DEBUG SERVICES traces each call.
//
// A [ServiceFunc] returns two results. The first is the VMS status for R0.
// The second is a Go error, which is not a failed status. It reports a
// fault, or it is one of the control signals [ErrWait], [ErrExit], and
// [ErrHalt]. A service that must run VAX code, such as an exit handler,
// returns a [CallRequest] (exit.go), and the engine performs the call.
//
// # Adding a system service
//
//  1. Write the ServiceFunc in the file for its subject, and register it in
//     that file's register function. The function registerServices
//     (service.go) calls each of those.
//  2. Check that the name is in vmsdef.P1VectorTable.
//     TestRegisteredServicesExistInP1Vector enforces this.
//  3. Add the least number of arguments to serviceMinArgs (argcount.go).
//  4. Declare the privileges it needs in serviceRules (privrules.go), or
//     declare that it needs none. TestEveryServiceHasPrivilegeRules fails
//     for a service with no entry.
//  5. Read item lists with walkItemList (itemlist.go), and read an optional
//     argument with optArg.
//  6. If the service can wait, write it to be called again. See "Waits and
//     event flags" below.
//
// $MOUNT, $DISMOU, and the ACL services are in shareable images on VMS, not
// in the vector. They belong to internal/mountrtl and internal/securertl.
//
// # Shims
//
// The run-time libraries (LIBRTL, MTHRTL, and others) are also Go code, and
// a [ShimTable] (shim.go) holds their routines. A small VAX stub stands at
// each routine's address and executes an XFC. A stub in one of the images in
// SYS$SHARE (internal/rtlimage) passes a key, which is the library's number
// and the routine's offset (rtlkey.go). The RTLImages list assigns the
// numbers, so entries are only added at its end. A stub that the console
// laid down passes a numeric code.
//
// Only the C library and EXE$ routines are registered here. Each other
// library is a package with a Register function. Those packages reach a
// process through the methods in export.go. A routine that calls the
// program back runs on a goroutine of its own ([Environment.Callback],
// callback.go), and the machine waits while that goroutine runs.
//
// # Waits and event flags
//
// A process that waits does not block a goroutine. The service calls waitOn
// or waitOnFlag (waits.go) with the wait state, such as HIB or LEF, and a
// test for the end of the wait. It then returns ErrWait. The program counter
// is backed up to the XFC, and the scheduler runs another process. When the
// wait is over, the service is called again from its beginning with the
// same arguments. It must therefore recognize work that it has already
// started, and must not start it twice.
//
// pollEvents (waits.go) runs before each scheduling choice. It expires
// timers, looks for deadlocks, delivers terminal input, runs work posted by
// other goroutines, polls the queues and the vault, and wakes each process
// whose test succeeds. Code that completes a wait directly calls reportEvent
// or postFlag, so that the process becomes computable at once with the
// priority boost for that kind of event. When no process can run, idle.go
// waits for the host's clock or for a call to Wake.
//
// A process sees 128 event flags in four clusters of 32 (eventflags.go).
// Flags 0 to 63 are its own. Flags 64 to 127 are common event flag clusters,
// which processes of one UIC group share by name.
//
// # Scheduling
//
// internal/sched holds the VMS scheduling rules, and schedule.go connects
// them to the engine. System implements cpu.Scheduler. CPU time is charged
// in accounting.go. With the scheduler turned off (vax.process.scheduler), a
// waiting process repeats its service call until the wait ends.
//
// # ASTs
//
// An asynchronous system trap is a procedure that VMS calls in the middle of
// a program when something finishes, such as an I/O request or a timer.
// ast.go keeps one queue per process, ordered by access mode. The engine
// asks for the next AST between instructions. One is delivered only when all
// of these conditions hold:
//
//   - The processor is in the AST's access mode or a less privileged one.
//   - The interrupt priority level is below 2, and the processor is not on
//     the interrupt stack.
//   - ASTs are enabled for the mode ($SETAST).
//   - No AST of that mode is already active.
//
// # Conditions
//
// A condition is the VMS form of an exception, raised by hardware or by
// LIB$SIGNAL. condition.go builds the signal and mechanism arrays and
// searches for a handler. The search starts at the exception vectors, visits
// each call frame from the newest to the oldest, and ends at the catch-all
// handler. A handler is VAX code, so the search returns to the engine for
// each one. signal.go raises conditions from Go routines, unwind.go
// implements $UNWIND, and traceback.go and excmsg.go write the reports.
//
// # I/O and devices
//
// qio.go implements $QIO. The ioDrivers table maps a device class to its
// function codes, and each function code to a Go function. A request that
// can't finish at once is kept as an ioPending, and completeIO later writes
// the I/O status block, sets the event flag, and queues the AST. The
// completion belongs to the process that made the request, which may not be
// the current one.
//
//   - Terminals are in ttdriver.go and ttitemlist.go, over the line editing
//     of internal/ttline. termobj.go, terminal.go, and driven.go hold the
//     terminal itself.
//   - Mailboxes are in mailbox.go and mbxdriver.go.
//   - Disks are in diskdriver.go and the other disk*.go files, which
//     implement the file functions of the VMS disk ACP.
//   - The null device is in nulldriver.go.
//
// Tapes have two layers. tapedriver.go is the magtape driver, which reads,
// writes, and positions a reel by records and tape marks through
// rms.TapeUnit. A labeled (ANSI) volume also has files, which on VMS are the
// work of an ancillary control process, the tape ACP. tapeacp.go implements
// its file functions, tapeattr.go the file attributes, and tapecontrol.go
// the IO$_ACPCONTROL functions. When a file continues on another reel,
// tapevolume.go asks the operator for it and holds the request until the
// reel is mounted.
//
// # Security checks
//
// Each kind of access has one gate, and a test that finds code that
// bypasses it.
//
//   - Privileges are tested by requirePrivilege or holdsPrivilege with a
//     rule from privrules.go. DCL commands use CommandPrivilege and the
//     rules in commandrules.go. TestNoUncheckedPrivileges enforces this.
//   - Devices are checked by deviceAccess (devaccess.go), which also raises
//     security alarms (devalarm.go). qioaccess.go lists the access that each
//     $QIO function needs. Device profiles are in devprofile.go, and
//     templates.go holds the profile that a new device starts with.
//     TestNoUncheckedDeviceAccess enforces this.
//   - Host files are guarded by [Environment.HostAllowed] for programs and
//     [Environment.HostCommandAllowed] for DCL commands (hostaccess.go). The
//     host lock is tested first. With vax.multiuser.host false, a process
//     that came from a remote login is refused with SS$_NOPRIV regardless of its
//     privileges. If the lock allows the access, vax.sysprv.host may still
//     require SYSPRV. TestNoUncheckedHostAccess examines every package under
//     internal.
//
// chkpro.go implements $CHKPRO over the protection rule of
// internal/security.
//
// # Concurrency
//
// One goroutine, the machine's, owns all of the state in System and
// Environment, so most code here needs no locks. Code on any other
// goroutine, such as a network listener, a terminal line, or a print
// command, must not touch that state. It posts its request and then calls
// Wake. PostLogin, PostHostTask, and PostOperatorReport are such entry
// points. The state of a driven terminal is the exception, and has a lock of
// its own. A slow password check runs on a copy of the account
// (remotelogin.go and consolelogin.go).
//
// VMS locks are a different subject. $ENQ and $DEQ are in enq.go, over the
// lock manager in internal/lck. locks.go releases a process's locks when its
// image or the process ends.
//
// # Queues and print jobs
//
// queues.go holds the [QueueManager], over the database of
// internal/jobqueue. Only the govax session that holds the manager's host
// lock starts jobs. batch.go starts a process for each batch job.
// printjobs.go passes a print job to internal/symbiont, which lays out its
// pages, and then runs the host's print command through internal/hostprint
// on another goroutine. The $SNDJBC and $GETQUI services are in the
// sndjbc*.go and getqui*.go files.
//
// # The operator and the vault
//
// A request for a volume is a message to an operator terminal through OPCOM
// (operator.go, opcom.go, and mountrequest.go). The vault (vault.go) is an
// automated operator. It answers a request by loading a reel or disk from
// the user's directory on the host, or by creating one. Each request carries
// a [VaultNeed] (vaultneed.go) that describes the volume, so the vault never
// parses the message text. A volume that the vault loaded is held for its
// requester. A request that the vault can't answer goes to a human operator
// or is aborted, as the vault's configuration directs.
//
// # Reports to the host
//
// When a lock on a host file makes govax refuse something, the user's message
// says no more than VMS would. hostreport.go shows the console, and only the
// console, which file is locked and which process has it. internal/hostdiag
// makes the reports and logs them.
//
// # Other files
//
//   - Process creation and deletion are in creprc.go, startup.go, delete.go,
//     exit.go, spawn.go, and proctable.go. job.go holds what a process and
//     its subprocesses share.
//   - Memory management is in addrspace.go, workingset.go, pagefile.go,
//     mpw.go (the modified page writer), gblsec.go, and filesec.go, over
//     internal/paging. vmzone.go and pageroutines.go serve LIB$GET_VM.
//   - Information services are in getjpi.go, getsyi.go, getdvi.go, and
//     getlki.go. lexical.go provides their items to the DCL lexical
//     functions.
//   - Logins are in login.go, remotelogin.go, consolelogin.go, and
//     postlogin.go. interactive.go starts the process.
//   - Logical name services are in logicals.go. fao.go formats text, and
//     vmstime.go implements the time services.
//   - rms.go connects the RMS services to internal/rms.
//
// # Testing
//
// The unit tests here call services on a small machine with no console. The
// oracle tests compare whole sessions with output recorded on real VMS.
// Most of them are in internal/console and internal/multitest, and examples
// are TestDEV192Oracle, TestDRV198Oracle, and TestANS199Oracle. The probes
// they replay are in testdata, each with a README.md.
//
// # Further reading
//
// docs/VAX-VMS-INTERNALS.md explains these mechanisms for a reader new to
// VMS. Its section 7 covers processes, waits, and ASTs, section 8 covers
// I/O, and section 10 covers calls between VAX code and Go. docs/SECURITY.md
// describes the security model.
package corevms

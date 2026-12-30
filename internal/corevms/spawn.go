package corevms

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Spawning a subprocess (docs/planning/PHASE-48 - LIB_SPAWN.md, subtask 2): the
// process side of LIB$SPAWN, which internal/librtl reads the arguments for.
//
// LIB$SPAWN (the RTL Library manual) creates a subprocess of its caller
// that runs the command language interpreter: here the subprocess CLI
// (cliprocess.go). The subprocess is made as $CREPRC makes one
// (CreateProcess), and it gets more of its parent than $CREPRC gives:
//
//   - a name: the one asked for, or by default the parent's user name
//     followed by "_n", n the smallest number no process in the group has
//     yet (spawnName);
//   - its SYS$INPUT, SYS$OUTPUT, and SYS$ERROR: the files asked for, or by
//     default the parent's own (SYS$ERROR follows an output-file);
//   - the parent's base priority and current privileges;
//   - copies of the parent's DCL symbols, unless CLI$M_NOCLISYM;
//   - copies of the parent's process logical names, unless
//     CLI$M_NOLOGNAM: those in user and supervisor mode that aren't
//     CONFINE (DCL's SPAWN help says names created in executive or
//     kernel mode, and CONFINE ones, aren't copied).
//
// The subprocess runs command-string, if there is one, and logs out;
// otherwise it reads its commands from SYS$INPUT until the end of the
// input or LOGOUT. When it ends (DeleteProcess), its final status is
// written to the parent's completion-status-address, the parent's event
// flag is set, and its AST is queued (completeSpawn), each if LIB$SPAWN
// asked. Unless CLI$M_NOWAIT, LIB$SPAWN doesn't return until then: its
// caller waits (LEF) for the subprocess's deletion (AwaitSpawn).
//
// govax tells the parent of the end directly, in Go, rather than through
// a termination mailbox, as VMS's LIB$SPAWN does: the parent can't tell
// the difference, and nothing is left for it to clean up.
//
// Unconfirmed against VMS: the default name's form when the user name is
// long (it's shortened to fit 15 characters); that the event flag is
// cleared when the subprocess is created; the copied logical names'
// modes (the parent's); and that CLI$M_NOCONTROL, NOKEYPAD, TRUSTED,
// AUTHPRIV, and SUBSYSTEM, the cli argument, and table-name change
// nothing govax does.
//
// # CLI$M_NOTIFY
//
// With CLI$M_NOTIFY and CLI$M_NOWAIT, the subprocess's end is told at the
// spawner's terminal, as a broadcast of class DCL with two bells
// (docs/planning/PHASE-150 - operators and users.md, Decision 12; tt143's
// G01 and G02):
//
//	Subprocess ALICE_1 has completed
//
// A SPAWN that waits has nothing to tell; DCL refuses /NOTIFY with it,
// and LIB$SPAWN ignores the flag then (unconfirmed what VMS's LIB$SPAWN
// does).

// The LIB$SPAWN flags (CLI$M_ in $CLIDEF) govax acts on, and the bits
// LIB$SPAWN accepts at all.
var (
	cliNoWait     = vmsdef.LibrarySymbols["CLI$M_NOWAIT"]
	cliNoCLISym   = vmsdef.LibrarySymbols["CLI$M_NOCLISYM"]
	cliNoLogNam   = vmsdef.LibrarySymbols["CLI$M_NOLOGNAM"]
	cliNotify     = vmsdef.LibrarySymbols["CLI$M_NOTIFY"]
	validSpawnSet = vmsdef.LibrarySymbols["CLI$M_SUBSYSTEM"]<<1 - 1
)

// Status codes LIB$SPAWN returns, besides $CREPRC's.
var (
	libNoCLI  = vmsdef.LibrarySymbols["LIB$_NOCLI"]
	libInvArg = vmsdef.LibrarySymbols["LIB$_INVARG"]
)

// SpawnRequest is a LIB$SPAWN call's arguments, read from the caller's
// memory.
type SpawnRequest struct {
	// Command is command-string; Input and Output are input-file and
	// output-file; Name is process-name; Prompt is prompt-string. Each is
	// empty when omitted.
	Command, Input, Output, Name, Prompt string

	// Flags is the flags longword (CLI$M_ bits).
	Flags uint32

	// StatusAddress is completion-status-address, 0 for none.
	StatusAddress uint32

	// EventFlag is byte-integer-event-flag-num, if HasEventFlag.
	EventFlag    uint32
	HasEventFlag bool

	// AST is AST-address (0 for none), and ASTParameter its argument.
	AST, ASTParameter uint32
}

// spawnCompletion is what a subprocess LIB$SPAWN created tells its
// parent when it ends (completeSpawn).
type spawnCompletion struct {
	parent *Environment

	statusAddress uint32
	eventFlag     uint32
	hasEventFlag  bool
	ast, astParam uint32

	// astMode is the access mode LIB$SPAWN was called from, which the
	// AST is delivered in.
	astMode uint32

	// notify is CLI$M_NOTIFY with CLI$M_NOWAIT: the end is told at the
	// parent's terminal.
	notify bool
}

// Spawn creates the subprocess req asks for (see this file's opening
// comment), as env's process's LIB$SPAWN. It returns the new process and
// SS$_NORMAL, or nil and the status of the first check that failed:
// SS$_UNSUPPORTED with the scheduler off (docs/planning/PHASE-43 - processes.md,
// Part A, rule 2); LIB$_NOCLI if env has no CLI (a process $CREPRC created to
// run an image has none, as on VMS); LIB$_INVARG for a flag LIB$SPAWN doesn't
// define; SS$_IVLOGNAM for a name that's too long; or any of
// CreateProcess's. When it doesn't wait (CLI$M_NOWAIT), the caller goes
// on at once; otherwise AwaitSpawn is the caller's wait.
func (env *Environment) Spawn(req SpawnRequest) (*Environment, uint32) {
	switch {
	case !env.ProcessSettings.Scheduler:
		return nil, ssUnsupported
	case env.CLI == nil:
		return nil, libNoCLI
	case req.Flags&^validSpawnSet != 0:
		return nil, libInvArg
	}

	if req.HasEventFlag {
		if _, _, st := env.flagWord(req.EventFlag); st != 0 {
			return nil, st
		}
	}

	name := req.Name
	if name == "" {
		name = env.spawnName()
	}

	input, output, errorOutput := req.Input, req.Output, req.Output
	if input == "" {
		input = env.spawnDefault("SYS$INPUT")
	}

	if output == "" {
		output, errorOutput = env.spawnDefault("SYS$OUTPUT"), env.spawnDefault("SYS$ERROR")
	}

	p := env.Process

	child, st := env.CreateProcess(CreateRequest{
		Name:          name,
		Input:         input,
		Output:        output,
		Error:         errorOutput,
		BasePriority:  p.BasePriority,
		Privileges:    p.CurrentPrivileges,
		HasPrivileges: true,
	})
	if st != ssNormal {
		return nil, st
	}

	child.Startup.CLI = &CLIStartup{Command: req.Command, Prompt: req.Prompt}

	// A spawned subprocess has its creator's AST limit and I/O limits,
	// where a process that $CREPRC makes with no quota list has the
	// system's defaults: VMS 7.1's had 50, 40, and 40, its creator's,
	// and not PQL_DASTLM's 24 and the 18 of PQL_DBIOLM and PQL_DDIOLM
	// (testdata/quo212, the cases D5 and D6).
	child.Process.ASTLimit = p.ASTLimit
	child.Process.BufferedIOLimit, child.Process.DirectIOLimit = p.BufferedIOLimit, p.DirectIOLimit

	// A spawned subprocess has its creator's message mask: after SET
	// MESSAGE/NOIDENTIFICATION, VMS 7.1's subprocess showed
	// "/FACILITY/SEVERITY/NOIDENTIFICATION/TEXT" and wrote its messages
	// so (testdata/msg214b's Q10).
	child.Process.messageOff = p.messageOff

	// A spawned subprocess's CREPRC_FLAGS are PRC$M_CLISPEC, as VMS 7.1
	// reported (testdata/usr144's case S03).
	child.Process.CreateFlags = prcCLISPEC

	// A spawned subprocess shares its creator's terminal, where a process
	// $CREPRC makes has none (unconfirmed: VMS 7.1's SHOW PROCESS of a
	// spawned one wasn't probed).
	child.Process.Terminal = p.Terminal

	// One that doesn't wait, reading its creator's terminal, shares it
	// with its creator (AbortSharedInput).
	child.sharedInput = req.Flags&cliNoWait != 0 && req.Input == "" && p.Terminal != "" &&
		terminalName(strings.TrimPrefix(strings.TrimPrefix(input, "_"), env.NodeName+"$")) == terminalName(p.Terminal)

	if req.Output == "" {
		child.Startup.SharedOutput = env.procedureOutput()
	}

	if req.Flags&cliNoLogNam == 0 {
		env.copyProcessNames(child)
	}

	if req.Flags&cliNoCLISym == 0 && env.Interpreter != nil {
		env.Interpreter.InheritSymbols(env, child)
	}

	child.spawn = &spawnCompletion{
		parent:        env,
		statusAddress: req.StatusAddress,
		eventFlag:     req.EventFlag,
		hasEventFlag:  req.HasEventFlag,
		ast:           req.AST,
		astParam:      req.ASTParameter,
		astMode:       uint32(env.callerMode()),
		notify:        req.Flags&cliNotify != 0 && req.Flags&cliNoWait != 0,
	}

	if req.HasEventFlag {
		word, bit, _ := env.flagWord(req.EventFlag)
		*word &^= 1 << bit
	}

	// A SPAWN that waits gives the subprocess the terminal, if the
	// spawner has it (attach.go).
	if req.Flags&cliNoWait == 0 {
		env.spawnWait = child

		if env.holdsTerminal() {
			env.Process.Job.holder = child
			env.awaitingTerminal = true
		}
	}

	if env.cpu.DebugEnabled(registers.DebugProcess) {
		fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(PROCESS): %08X spawns %08X (%s), command %q\n",
			p.PID, child.Process.PID, name, req.Command)
	}

	if env.SpawnNotice != nil {
		env.SpawnNotice(child, req.Flags&cliNoWait == 0)
	}

	return child, ssNormal
}

// AbortSharedInput is what an interrupt key typed at the terminal t, and
// taken by a command interpreter there, does to the subprocesses that
// share t as their input: each subprocess LIB$SPAWN made with
// CLI$M_NOWAIT and no input-file, reading the terminal its creator reads,
// is aborted, marked for deletion. The DCL Dictionary (SPAWN, /INPUT and
// /NOWAIT) says that such a subprocess is aborted when Ctrl/Y is pressed
// to abort something in the parent, since the Ctrl/Y interrupts every
// process that shares the terminal; VMS 7.1 deleted one running an image
// that way (testdata/lbr155, case H03). The process t is attached to,
// which reads the key, isn't aborted. The final status is a deleted
// process's (unconfirmed what VMS's is).
func (sys *System) AbortSharedInput(t *Terminal) {
	if t == nil {
		return
	}

	attached := t.Attached(sys)

	for _, env := range sys.Processes() {
		if env.sharedInput && env != attached && terminalName(env.Process.Terminal) == terminalName(t.device) {
			sys.markForDeletion(env)
		}
	}
}

// AwaitSpawn is LIB$SPAWN's wait for the subprocess it created, unless
// CLI$M_NOWAIT: waiting is false when there's nothing to wait for (this
// call isn't LIB$SPAWN called again during a wait). While the subprocess
// lives, err is ErrWait, the caller waiting (LEF) for its deletion; once
// it's gone, err is nil and the wait is over. A spawner that gave the
// subprocess the terminal also stops waiting when the terminal is
// attached back to it (ATTACH, attach.go), the subprocess still there.
func (env *Environment) AwaitSpawn() (waiting bool, err error) {
	child := env.spawnWait
	if child == nil {
		return false, nil
	}

	over := func() bool { return child.Deleted || env.awaitingTerminal && env.holdsTerminal() }

	if over() {
		env.spawnWait, env.awaitingTerminal = nil, false

		return true, nil
	}

	return true, env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, over)
}

// completeSpawn tells the parent of env, a subprocess LIB$SPAWN created,
// that env has ended (DeleteProcess): its final status goes to the
// completion-status-address, through the parent's address space, the
// event flag is set, and the AST is queued, each if LIB$SPAWN asked; and
// the parent's wait, if it's waiting, is over. A parent that has itself
// been deleted is told nothing.
func (sys *System) completeSpawn(env *Environment) {
	s := env.spawn
	if s == nil || s.parent.Deleted {
		return
	}

	env.spawn = nil
	parent := s.parent

	if s.statusAddress != 0 && parent.Space != nil {
		_ = sys.mem.StoreLongwordIn(sys.cpu, parent.Space.AddressSpace, s.statusAddress, env.Process.ExitStatus)
	}

	if s.hasEventFlag {
		parent.postFlag(s.eventFlag, eventFlagBoost)
	}

	if s.ast != 0 {
		parent.queueAST(s.ast, s.astParam, s.astMode)
	}

	if t := parent.Terminal(); s.notify && t != nil {
		sys.notice(t, "\a\aSubprocess "+strings.TrimSpace(env.Process.Name)+" has completed\r\n", BroadcastDCL)
	}

	parent.reportEvent(eventFlagBoost)
}

// spawnName is a spawned subprocess's default name: env's user name and
// "_n", n the smallest positive number no process in env's group has
// with that name. A user name too long for the name to fit 15
// characters is shortened.
func (env *Environment) spawnName() string {
	user := strings.TrimRight(env.Process.Username, " ")
	group := env.Process.UICGroup()

	for n := 1; ; n++ {
		suffix := fmt.Sprintf("_%d", n)
		name := user

		if len(name)+len(suffix) > maxProcessNameLength {
			name = name[:maxProcessNameLength-len(suffix)]
		}

		name += suffix

		if _, taken := env.FindProcessName(group, name); !taken {
			return name
		}
	}
}

// processName returns the equivalence string of name in env's process
// table as a person reads it, or "" when it has none there: a
// process-permanent file string's device (lnm.DisplayValue), which names
// the same thing in another process, where the string's entry isn't.
func (env *Environment) processName(name string) string {
	return lnm.DisplayValue(env.processValue(name))
}

// spawnDefault is the value LIB$SPAWN gives a subprocess for one of the
// SYS$ names it isn't given (processName): DCL's own definition of it, a
// command procedure's input or /OUTPUT file in supervisor mode, is passed
// over for the process's own, the executive-mode name, as if the SPAWN
// came from command level 0; an /OUTPUT file is shared with the
// subprocess instead (procedureOutput). How VMS passes a procedure's
// files on is docs/planning/PHASE-71 - process-permanent files.md's subtask 8.
func (env *Environment) spawnDefault(name string) string {
	e, err := env.Logicals.Translate(lnm.ProcessTableName, name, lnm.User, 0)
	if err == nil && e.Mode == lnm.Supervisor && len(e.Equivalences) > 0 && isPermanentString(e.Equivalences[0].Value) {
		if e, err = env.Logicals.Translate(lnm.ProcessTableName, name, lnm.Executive, 0); err == nil && len(e.Equivalences) > 0 {
			return lnm.DisplayValue(e.Equivalences[0].Value)
		}
	}

	return env.processName(name)
}

// procedureOutput is the process-permanent file DCL's supervisor-mode
// SYS$OUTPUT names, when that is a command procedure's /OUTPUT file: nil
// at command level 0 (the terminal), or when a user-mode SYS$OUTPUT comes
// first. A subprocess LIB$SPAWN creates there writes its output to the
// same file, through the same stream, as VMS 7.3's did into the log of
// testdata/dcl50's round 5 (T5).
func (env *Environment) procedureOutput() *rms.PermanentEntry {
	e, err := env.Logicals.Translate(lnm.ProcessTableName, "SYS$OUTPUT", lnm.User, 0)
	if err != nil || e.Mode != lnm.Supervisor || len(e.Equivalences) == 0 {
		return nil
	}

	pf, ok := lnm.ParsePermanentFile(e.Equivalences[0].Value)
	if !ok {
		return nil
	}

	entry, ok := env.files.Permanent(pf.IFI)
	if !ok || entry.IsTerminal() {
		return nil
	}

	return entry
}

// processValue returns the equivalence string of name in env's process
// table, a process-permanent file string whole, or "" when it has none
// there.
func (env *Environment) processValue(name string) string {
	e, err := env.Logicals.Translate(lnm.ProcessTableName, name, lnm.User, 0)
	if err != nil || len(e.Equivalences) == 0 {
		return ""
	}

	return e.Equivalences[0].Value
}

// copyProcessNames copies env's process logical names into child's
// process table, as LIB$SPAWN does (see this file's opening comment): the
// user- and supervisor-mode names, but not CONFINE ones, and not the
// SYS$ names child's startup defines from its own input and output.
func (env *Environment) copyProcessNames(child *Environment) {
	for _, e := range InheritedNames(env.Logicals) {
		_, _ = child.Logicals.Define(lnm.ProcessTableName, e.Name, e.Mode, e.Attrs, slices.Clone(e.Equivalences))
	}
}

// InheritedNames are the process logical names of db that a spawned
// process is given (copyProcessNames has the rule), sorted by name and,
// for one name, from the outermost access mode inward.
func InheritedNames(db *lnm.Database) []*lnm.Entry {
	tables, err := db.ResolveTables(lnm.ProcessTableName, lnm.User)
	if err != nil || len(tables) == 0 {
		return nil
	}

	var names []*lnm.Entry

	for _, e := range tables[0].Entries() {
		switch {
		case e.IsTable(),
			e.Mode < lnm.Supervisor,
			e.Attrs&lnm.AttrConfine != 0,
			slices.Contains([]string{"SYS$INPUT", "SYS$OUTPUT", "SYS$ERROR", "SYS$COMMAND"}, e.Name):
			continue
		}

		names = append(names, e)
	}

	return names
}

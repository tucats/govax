package console

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/anl"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/security"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshell"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Dispatcher parses one command line with the DCL grammar and runs the
// handler bound to the verb or syntax it ends in.
type Dispatcher struct {
	Console *Console
	Grammar *dcl.Grammar

	// continued is the command so far, while it goes on in the next line typed
	// (Dispatch).
	continued string
}

// NewDispatcher returns a Dispatcher wired to c and g, with every DCL
// verb/syntax this port implements bound to its handler.
func NewDispatcher(c *Console, g *dcl.Grammar) *Dispatcher {
	d := &Dispatcher{Console: c, Grammar: g}
	d.bindGrammar()

	// The first dispatcher is the console's, which XFC$CONSOLE_CMD and
	// the subprocesses' DCL (subcli.go) use.
	if c.Dispatcher == nil {
		c.Dispatcher = d
		c.Grammar = g
		c.SetRoute(d.Dispatch)
	}

	return d
}

// Dispatch parses and executes one command line: assembler mode's
// statements, DCL symbol assignments and symbol-named commands, and
// otherwise the DCL grammar.
func (d *Dispatcher) Dispatch(line string) error {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return nil
	}

	// Check vax.console.assembler_mode before ever reading a verb:
	// while interactive ASM mode (docs/planning/PHASE-19 - ASM REPL.md) is on,
	// every line -- including one that happens to spell a command name --
	// is a statement for the assembler, not a console command.
	if d.Console.InAssemblerMode() {
		return d.Console.AssembleLine(line)
	}

	// With a debugger session in progress, the line is a debugger
	// command. Routing here, rather than in the front end alone, lets a
	// command file (@file, INCLUDE) or a script on stdin mix the two: its
	// lines go to whichever grammar is current as each is read, so a GO
	// that stops at a breakpoint is followed by debugger commands, and
	// the debugger's EXIT by console commands again. (XFC$CONSOLE_CMD
	// calls DispatchConsole instead, since a VAX program asking for a
	// console command means the console's.)
	if d.Console.InDebugger() {
		err := d.Console.DebuggerStatus(func() error { return d.Console.Debugger.Dispatch(line) })

		// A Ctrl/Y during its GO, STEP, or CALL may have left the image's
		// end, or the session, for now (dclshell's FinishInterrupt).
		d.Console.FinishInterrupt()

		// An image the session ran may have chained a command, which
		// DCL runs once the session has ended (dclshell's dclchain.go).
		if err == nil && !d.Console.InDebugger() {
			err = d.Console.RunChained()
		}

		return err
	}

	// At command level 0 the line came from the terminal, and a hyphen at its end
	// says the command goes on in the next (a procedure's own lines come joined).
	typed := d.Console.CommandLevel() == 0
	if typed {
		text, complete := dclshell.JoinContinued(d.continued, line)
		if !complete {
			d.continued = text

			return nil
		}

		// A "$" at its front, as when a command is pasted with its
		// prompt, goes, as a procedure's record's does.
		line, d.continued = dclshell.TypedCommand(text), ""
	}

	err := d.Console.DispatchConsole(line)

	// A command typed goes into the recall buffer, the whole of one
	// continued (dclshell's recall.go).
	if typed {
		d.Console.RecordCommand(line)
	}

	// A command of process 1's command level 0 is done: the other
	// processes run until they're idle (dcllend.go). A procedure's lines
	// give them their turns as the procedure runs them (runLevel).
	if d.Console.CommandLevel() == 0 {
		d.Console.LendWhileIdle()
	}

	return err
}

// Continuing reports that the last line ended in a hyphen, so the next goes on with
// it: the front end's prompt starts with an underscore, as DCL's "_$ " does.
func (d *Dispatcher) Continuing() bool { return d.continued != "" }

// CancelContinuation forgets a command being continued: CTRL/C or CTRL/Z typed at
// the prompt for its next line.
func (d *Dispatcher) CancelContinuation() { d.continued = "" }

// bindGrammar binds every DCL verb/syntax this port implements a handler
// for. TestNoCommandWithoutHandler fails for a command in the grammar that
// has none.
func (d *Dispatcher) bindGrammar() {
	g := d.Grammar

	// docs/planning/PHASE-37 - DCL grammar.md: the former fixed commands
	// (commands.go).
	d.bindConsoleCommands()
	d.Console.BindDCL(g)

	g.Bind("DEBUG", func(r *dcl.Result) error {
		// DEBUG/SYSTEM is SYSDEBUG (DCL makes it so before it gets here).
		if r.Present("SYSTEM") {
			return d.Console.StartSysDebug()
		}

		return d.Console.StartDebugger()
	})
	g.Bind("SYSDEBUG", func(r *dcl.Result) error { return d.Console.StartSysDebug() })

	// RECALL (dclshell's recall.go): /PAGE pages as TYPE/PAGE does.
	g.Bind("RECALL", func(r *dcl.Result) error { return d.Console.RecallCommand(r, d.Console.cmd().Page) })

	// INITIALIZE/MEMORY (VMINIT until 2026-11-08) lays out virtual memory.
	g.Bind("INITIALIZE_MEMORY", func(r *dcl.Result) error {
		sizes := []uint32{
			uint32(r.Int("P0")), uint32(r.Int("P1")), uint32(r.Int("S0")),
			uint32(r.Int("KSP")), uint32(r.Int("ESP")), uint32(r.Int("SSP")), uint32(r.Int("ISP")),
			uint32(r.Int("STRINGPOOL")),
		}

		// Without /[NO]PAGING, VMInit takes the mode from the
		// configuration (vax.sysgen.paging.enable).
		if !r.Present("PAGING") {
			return d.Console.VMInit(sizes[0], sizes[1], sizes[2], sizes[3], sizes[4], sizes[5], sizes[6], sizes[7])
		}

		return d.Console.VMInitPaging(!r.Negated("PAGING"),
			sizes[0], sizes[1], sizes[2], sizes[3], sizes[4], sizes[5], sizes[6], sizes[7])
	})

	g.Bind("SHOW_RADIX", func(r *dcl.Result) error { return d.Console.ShowRadix() })
	// SHOW VERSION names the microkernel. (It and the ABOUT command once
	// called the microkernel's EXE$ABOUT; ABOUT is gone, HELP ABOUT
	// taking its place, and so is the routine.)
	g.Bind("SHOW_VERSION", func(r *dcl.Result) error { return d.Console.ShowVersion() })

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 3):
	// SHOW DEFAULT displays the operator's current default device/directory
	// (internal/console/
	// default.go's Console.ShowDefault, backed by internal/rms.Session).
	// It was a DCL grammar entry before SET DEFAULT was
	// (docs/planning/PHASE-37 - DCL grammar.md), since SHOW already has a large
	// family of "syntax show_*" entries (show_map/show_tb/... above) that
	// DEFAULT slots into the same way.
	g.Bind("SHOW_DEFAULT", func(r *dcl.Result) error { return d.Console.cmd().ShowDefault() })

	// SHOW SYSTEM and SHOW PROCESS (docs/planning/PHASE-44 - scheduler.md,
	// subtask 10).
	g.Bind("SHOW_SYSTEM", func(r *dcl.Result) error {
		return d.Console.cmd().ShowSystem(dclcmd.SystemOptions{
			HasBatch: r.Present("BATCH"), Batch: !r.Negated("BATCH"),
			HasInteractive: r.Present("INTERACTIVE"), Interactive: !r.Negated("INTERACTIVE"),
			HasNetwork: r.Present("NETWORK"), Network: !r.Negated("NETWORK"),
			HasSubprocess: r.Present("SUBPROCESS"), Subprocess: !r.Negated("SUBPROCESS"),
			Process:        r.String("PROCESS"),
			Identification: r.String("IDENTIFICATION"),
			OwnerUIC:       r.String("OWNER_UIC"),
			State:          r.String("STATE"),
			NoHeading:      r.Negated("HEADING"),
		})
	})
	g.Bind("SHOW_USERS", func(r *dcl.Result) error {
		opts := dclcmd.UsersOptions{
			Username:       r.String("USERNAME"),
			HasInteractive: r.Present("INTERACTIVE"), Interactive: !r.Negated("INTERACTIVE"),
			HasSubprocess: r.Present("SUBPROCESS"), Subprocess: !r.Negated("SUBPROCESS"),
			HasBatch: r.Present("BATCH"), Batch: !r.Negated("BATCH"),
			HasNetwork: r.Present("NETWORK"), Network: !r.Negated("NETWORK"),
			Full:      r.Present("FULL") && !r.Negated("FULL"),
			NoHeading: r.Negated("HEADING"),
			NoOutput:  r.Negated("OUTPUT"),
		}

		// /OUTPUT with no file is SHOW.LIS (the DCL Dictionary).
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowUsers(opts)
	})
	g.Bind("SHOW_PROCESS", func(r *dcl.Result) error {
		return d.Console.cmd().ShowProcess(r.String("PROCESS_NAME"), r.String("IDENTIFICATION"), dclcmd.ProcessSections{
			Privileges:   r.Present("PRIVILEGES"),
			Rights:       r.Present("RIGHTS"),
			Quotas:       r.Present("QUOTAS"),
			Subprocesses: r.Present("SUBPROCESSES"),
		})
	})

	// SET COMMAND: the process's command table is DCL's, its files
	// dclcmd's to read (docs/planning/PHASE-142 - DCL API support.md).
	g.Bind("SET_COMMAND", func(r *dcl.Result) error {
		return d.Console.SetCommand(r, d.Console.cmd().ReadCommandDefinitions)
	})

	// SET and SHOW PROTECTION, and SET PROCESS/PRIVILEGES (docs/planning/PHASE-93 -
	// file protection.md, subtask 5): the default file protection and the
	// privileges of the process whose DCL runs the command.
	g.Bind("SHOW_PROTECTION", func(r *dcl.Result) error { return d.Console.cmd().ShowProtection() })

	// SET AUDIT and SHOW AUDIT (docs/planning/PHASE-192 - device
	// security.md, Decision 9).
	g.Bind("SET_AUDIT", func(r *dcl.Result) error {
		return d.Console.cmd().SetAudit(dclcmd.AuditOptions{
			Alarm: r.Present("ALARM"), Audit: r.Present("AUDIT"), Class: r.String("CLASS"),
			Enable: r.KeywordTexts("ENABLE"), Disable: r.KeywordTexts("DISABLE"),
			HasEnable: r.Present("ENABLE"), HasDisable: r.Present("DISABLE"),
		})
	})
	g.Bind("SHOW_AUDIT", func(r *dcl.Result) error {
		opts := dclcmd.AuditOptions{
			Alarm: r.Present("ALARM"), Audit: r.Present("AUDIT"), All: r.Present("ALL"),
			NoOutput: r.Negated("OUTPUT"),
		}

		// /OUTPUT with no file is SHOW.LIS, as SHOW INTRUSION's.
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowAudit(opts)
	})
	// SET UIC (docs/planning/PHASE-199 - ANSI tape volumes.md): the
	// process's UIC, with CMKRNL. Its success leaves $STATUS CLI$_NORMAL,
	// %X00030001, as VMS 7.1's did (testdata/ans199's S02).
	g.Bind("SET_UIC", func(r *dcl.Result) error {
		return d.utilityStatus(d.Console.cmd().SetUIC(r.String("UIC")), dclshell.CLINormal)
	})
	g.Bind("SET_PROTECTION", func(r *dcl.Result) error {
		return d.Console.cmd().SetProtection(r.List("CODE"), r.Present("DEFAULT"), r.Present("DEVICE"), r.String("FILE"))
	})

	// SET SECURITY, SET FILE/PROTECTION and /OWNER_UIC, and SET ACL
	// (docs/planning/PHASE-93 - file protection.md, subtask 11): a file's
	// owner, protection, and ACL.
	g.Bind("SET_SECURITY", func(r *dcl.Result) error {
		opts, err := securityOptions(r, dclcmd.FormSecurity, []string{r.String("FILE")})
		if err != nil {
			return err
		}

		return d.utilityStatus(d.Console.cmd().SetSecurity(opts), ssNormal)
	})
	g.Bind("SET_FILE", func(r *dcl.Result) error {
		opts, err := securityOptions(r, dclcmd.FormFile, r.List("FILES"))
		if err != nil {
			return err
		}

		opts.HasProtection, opts.Protection = given(r, "PROTECTION"), nonEmpty(r.List("PROTECTION"))
		opts.HasOwner, opts.Owner = given(r, "OWNER_UIC"), r.String("OWNER_UIC")
		opts.HasNoBackup, opts.NoBackup = r.Present("BACKUP"), r.Negated("BACKUP")
		opts.Remove = r.Present("REMOVE")
		opts.HasEnter, opts.Enter = r.Present("ENTER"), r.String("ENTER")

		// VMS 7.1's SET FILE left %X10000001 (testdata/sel139's Z09).
		return d.utilityStatus(d.Console.cmd().SetSecurity(opts), ssNormal|stsInhibitMsg)
	})
	// SET DIRECTORY (docs/planning/PHASE-139 - file selection
	// qualifiers.md, subtask 11): a directory's version limit and owner.
	g.Bind("SET_DIRECTORY", func(r *dcl.Result) error {
		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		opts := dclcmd.SetDirectoryOptions{
			Directories:     nonEmpty(r.List("DIRECTORIES")),
			VersionLimit:    r.String("VERSION_LIMIT"),
			HasVersionLimit: given(r, "VERSION_LIMIT"),
			Owner:           r.String("OWNER_UIC"),
			HasOwner:        given(r, "OWNER_UIC"),
			Log:             r.Present("LOG") && !r.Negated("LOG"),
			Selection:       selection,
		}

		// VMS 7.1's SET DIRECTORY left %X10000001 (testdata/sel139's Z18).
		return d.utilityStatus(d.Console.cmd().SetDirectory(opts), ssNormal|stsInhibitMsg)
	})
	// SET VOLUME (docs/planning/PHASE-194 - SET VOLUME.md): a mounted
	// volume's home block and the mount's state.
	g.Bind("SET_VOLUME", func(r *dcl.Result) error {
		switchOf := func(name string) *bool {
			if !r.Present(name) {
				return nil
			}

			on := !r.Negated(name)

			return &on
		}

		// given, not Present: /default="" makes the qualifier present
		// whether typed or not.
		dataCheck := given(r, "DATA_CHECK")

		opts := dclcmd.SetVolumeOptions{
			Devices:           nonEmpty(r.List("DEVICES")),
			Accessed:          r.String("ACCESSED"),
			HasAccessed:       given(r, "ACCESSED"),
			DataCheck:         nonEmpty(r.List("DATA_CHECK")),
			HasDataCheck:      dataCheck && !r.Negated("DATA_CHECK"),
			NoDataCheck:       dataCheck && r.Negated("DATA_CHECK"),
			Extension:         r.String("EXTENSION"),
			HasExtension:      given(r, "EXTENSION"),
			FileProtection:    strings.Join(r.List("FILE_PROTECTION"), ","),
			HasFileProtection: given(r, "FILE_PROTECTION"),
			Label:             r.String("LABEL"),
			HasLabel:          given(r, "LABEL"),
			Owner:             r.String("OWNER_UIC"),
			HasOwner:          given(r, "OWNER_UIC"),
			Protection:        strings.Join(r.List("PROTECTION"), ","),
			HasProtection:     given(r, "PROTECTION"),
			Rebuild:           r.String("REBUILD"),
			HasRebuild:        given(r, "REBUILD"),
			Retention:         nonEmpty(r.List("RETENTION")),
			HasRetention:      given(r, "RETENTION"),
			UserName:          r.String("USER_NAME"),
			HasUserName:       given(r, "USER_NAME"),
			Windows:           r.String("WINDOWS"),
			HasWindows:        given(r, "WINDOWS"),
			EraseOnDelete:     switchOf("ERASE_ON_DELETE"),
			HighwaterMarking:  switchOf("HIGHWATER_MARKING"),
			MountVerification: switchOf("MOUNT_VERIFICATION"),
			Subsystem:         switchOf("SUBSYSTEM"),
			Unload:            switchOf("UNLOAD"),
			Writethrough:      switchOf("WRITETHROUGH"),
			Log:               r.Present("LOG") && !r.Negated("LOG"),
		}

		// VMS 7.1's SET VOLUME with nothing to report left %X10000001
		// (testdata/vol194's B15).
		return d.utilityStatus(d.Console.cmd().SetVolume(opts), ssNormal|stsInhibitMsg)
	})
	g.Bind("SET_ACL", func(r *dcl.Result) error {
		opts, err := securityOptions(r, dclcmd.FormACL, []string{r.String("FILE")})
		if err != nil {
			return err
		}

		return d.Console.cmd().SetSecurity(opts)
	})
	// SHOW SECURITY and SHOW ACL (docs/planning/PHASE-93 - file
	// protection.md, subtask 12): a file's profile shown.
	g.Bind("SHOW_SECURITY", func(r *dcl.Result) error {
		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		return d.utilityStatus(d.Console.cmd().ShowSecurity(r.String("FILE"), r.String("CLASS"), selection), ssNormal)
	})
	g.Bind("SHOW_ACL", func(r *dcl.Result) error { return d.Console.cmd().ShowACL(r.String("FILE")) })
	// SET PROCESS's /PRIORITY, /SUSPEND, and /RESUME (docs/planning/PHASE-94 -
	// privileges.md, subtask 8): the process itself or another.
	g.Bind("SET_PROCESS", func(r *dcl.Result) error {
		opts := dclcmd.ProcessOptions{
			Name:           r.String("PROCESS_NAME"),
			Identification: r.String("IDENTIFICATION"),
			HasPriority:    r.Present("PRIORITY"),
			Priority:       int(r.Int("PRIORITY")),
			Suspend:        r.Present("SUSPEND"),
			Resume:         r.Present("RESUME"),
			HasNewName:     r.Present("NAME"),
			NewName:        r.String("NAME"),
		}
		if r.Present("PRIVILEGES") {
			opts.Privileges = append([]string{}, r.List("PRIVILEGES")...)
		}

		// SET PROCESS is SET.EXE's, which leaves SS$_NORMAL with its
		// message inhibited, %X10000001 (testdata/vol194's E04, after
		// /PRIVILEGES; the other qualifiers end the same way,
		// unconfirmed).
		return d.utilityStatus(d.Console.cmd().SetProcess(opts), ssNormal|stsInhibitMsg)
	})

	// INSTALL (docs/planning/PHASE-94 - privileges.md, Decision 9): the
	// known file list. Each subcommand is a syntax of its own.
	install := func(sub string) func(*dcl.Result) error {
		return func(r *dcl.Result) error {
			opts := dclcmd.InstallOptions{
				Subcommand: sub,
				File:       r.String("FILE"),
				Full:       r.Present("FULL"),
				Attributes: map[string]bool{},
			}
			if r.Present("PRIVILEGED") && !r.Negated("PRIVILEGED") {
				opts.Privileges = append([]string{}, r.List("PRIVILEGED")...)
			}

			for _, a := range dclcmd.InstallAttributes {
				if a.Qualifier != "" && r.Present(a.Qualifier) {
					opts.Attributes[a.Qualifier] = !r.Negated(a.Qualifier)
				}
			}

			return d.Console.cmd().Install(opts)
		}
	}
	// INITIALIZE and START with none of their qualifiers name nothing govax
	// does (a volume is INITIALIZE/CONTAINER's): DCL's INSFPRM, as SET,
	// SHOW, and INSTALL alone give, where NOHANDLER was (Phase 113,
	// subtask 11; unconfirmed against VMS, whose INITIALIZE alone asks for
	// a device). INITIALIZE device label, VMS's form, writes a volume over
	// the container attached to the drive (InitializeDevice).
	g.Bind("INITIALIZE", func(r *dcl.Result) error {
		if !r.Present("DEVICE") {
			return vmserrors.New(vmserrors.CLI_INSFPRM)
		}

		o, err := initializeOptions(r)
		if err != nil {
			return err
		}

		return d.Console.cmd().InitializeDevice(r.String("DEVICE"), r.String("VOLUME_LABEL"), o)
	})
	g.Bind("START", func(*dcl.Result) error { return vmserrors.New(vmserrors.CLI_INSFPRM) })

	// The queue commands (docs/planning/PHASE-98 - batch queues.md,
	// subtask 6): batch queues and their manager.
	g.Bind("START_QUEUE_MANAGER", func(r *dcl.Result) error {
		return d.Console.cmd().StartQueueManager(r.String("DIRECTORY"))
	})
	g.Bind("STOP_QUEUE_MANAGER", func(r *dcl.Result) error { return d.Console.cmd().StopQueueManager() })
	g.Bind("SHOW_QUEUE_MANAGER", func(r *dcl.Result) error {
		return d.Console.cmd().ShowQueueManager(r.Present("FULL"))
	})
	g.Bind("INITIALIZE_QUEUE", func(r *dcl.Result) error {
		opts := queueOptions(r)
		opts.Batch = r.Present("BATCH") && !r.Negated("BATCH")
		opts.Start = r.Present("START") && !r.Negated("START")
		opts.Device = r.Present("DEVICE") && !r.Negated("DEVICE")

		return d.Console.cmd().InitializeQueue(r.String("QUEUE_NAME"), opts)
	})
	g.Bind("START_QUEUE", func(r *dcl.Result) error {
		return d.Console.cmd().StartQueue(r.String("QUEUE_NAME"), queueOptions(r))
	})
	g.Bind("STOP_QUEUE", func(r *dcl.Result) error {
		requeue := r.Present("REQUEUE") && !r.Defaulted("REQUEUE")

		if requeue {
			for _, other := range []string{"NEXT", "RESET"} {
				if r.Present(other) {
					return vmserrors.New(vmserrors.CLI_BADQUALIFIERCOMBO, other, "REQUEUE")
				}
			}
		}

		if requeue || r.Present("HOLD") {
			return d.Console.cmd().RequeueJob(dclcmd.Requeue{
				Entry: int(r.Int("ENTRY")), HasEntry: r.Present("ENTRY"), Queue: r.String("QUEUE_NAME"),
				To: r.String("REQUEUE"), Requeue: requeue, Hold: r.Present("HOLD"),
			})
		}

		// /ABORT without /ENTRY is the job the queue is printing
		// (Phase 161, subtask 8).
		if r.Present("ENTRY") || r.Present("ABORT") {
			return d.Console.cmd().AbortJob(int(r.Int("ENTRY")), r.String("QUEUE_NAME"))
		}

		return d.Console.cmd().StopQueue(r.String("QUEUE_NAME"), r.Present("NEXT"), r.Present("RESET"))
	})
	g.Bind("SET_QUEUE", func(r *dcl.Result) error {
		return d.Console.cmd().SetQueue(r.String("QUEUE_NAME"), queueOptions(r))
	})
	g.Bind("DELETE_QUEUE", func(r *dcl.Result) error {
		return d.Console.cmd().DeleteQueue(r.String("QUEUE_NAME"))
	})
	// The queue characteristics (docs/planning/PHASE-158 - rounding out
	// LIB.md, subtask 4).
	g.Bind("DEFINE_CHARACTERISTIC", func(r *dcl.Result) error {
		return d.Console.cmd().DefineCharacteristic(r.String("NAME"), r.String("NUMBER"))
	})
	g.Bind("DELETE_CHARACTERISTIC", func(r *dcl.Result) error {
		return d.Console.cmd().DeleteCharacteristic(r.String("NAME"), r.Present("LOG") && !r.Negated("LOG"))
	})
	g.Bind("SHOW_QUEUE_CHARACTERISTICS", func(r *dcl.Result) error {
		return d.Console.cmd().ShowCharacteristics(r.String("NAME"))
	})
	// The forms (docs/planning/PHASE-161 - print queues.md, subtask 8).
	g.Bind("DEFINE_FORM", func(r *dcl.Result) error {
		return d.Console.cmd().DefineForm(r.String("NAME"), r.String("NUMBER"), formQualifiers(r))
	})
	g.Bind("DELETE_FORM", func(r *dcl.Result) error {
		return d.Console.cmd().DeleteForm(r.String("NAME"), r.Present("LOG") && !r.Negated("LOG"))
	})
	// The intrusion database (docs/planning/PHASE-184 - web terminal
	// milestone.md, Decision 2).
	g.Bind("SHOW_INTRUSION", func(r *dcl.Result) error {
		opts := dclcmd.IntrusionOptions{Type: r.Keyword("TYPE"), NoOutput: r.Negated("OUTPUT")}

		// /OUTPUT with no file is SHOW.LIS, as SHOW USERS's.
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowIntrusion(opts)
	})
	g.Bind("DELETE_INTRUSION_RECORD", func(r *dcl.Result) error {
		return d.Console.cmd().DeleteIntrusionRecord(r.String("SOURCE"))
	})
	g.Bind("SHOW_QUEUE_FORM", func(r *dcl.Result) error {
		return d.Console.cmd().ShowForms(r.String("NAME"), r.Present("FULL"))
	})
	g.Bind("SHOW_QUEUE", func(r *dcl.Result) error {
		opts := dclcmd.ShowQueueOptions{
			Full:    r.Present("FULL"),
			All:     r.Present("ALL_JOBS"),
			Brief:   r.Present("BRIEF"),
			Summary: r.Present("SUMMARY"),
			Batch:   r.Present("BATCH"),
			Generic: r.Present("GENERIC"),
		}

		// /DEVICE's default, PRINTER, is there when the command line
		// gave no /DEVICE: only a /DEVICE given chooses the printer
		// queues.
		if r.Present("DEVICE") && !r.Defaulted("DEVICE") {
			opts.Device = r.String("DEVICE")
			if opts.Device == "" {
				opts.Device = "PRINTER"
			}
		}

		if r.Present("BY_JOB_STATUS") {
			by, err := dclcmd.JobStatusSelection(nonEmpty(r.List("BY_JOB_STATUS")))
			if err != nil {
				return err
			}

			opts.ByStatus = by
		}

		// /OUTPUT with no file is SHOW.LIS, as SHOW USERS's.
		opts.NoOutput = r.Negated("OUTPUT")
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowQueue(r.String("QUEUE_NAME"), opts)
	})

	// The job commands (docs/planning/PHASE-98 - batch queues.md,
	// subtask 7): SUBMIT, SET ENTRY, DELETE/ENTRY, and SHOW ENTRY.
	g.Bind("SUBMIT", func(r *dcl.Result) error {
		opts, err := submitOptions(r)
		if err != nil {
			return err
		}

		return d.Console.cmd().Submit(opts, d.Console.setEntrySymbol)
	})
	// PRINT (docs/planning/PHASE-161 - print queues.md, subtask 9).
	g.Bind("PRINT", func(r *dcl.Result) error {
		opts, err := printOptions(r)
		if err != nil {
			return err
		}

		return d.Console.cmd().Print(opts, d.Console.setEntrySymbol)
	})
	g.Bind("SET_ENTRY", func(r *dcl.Result) error {
		return d.Console.cmd().SetEntry(nonEmpty(r.List("ENTRY")), entryOptions(r))
	})
	g.Bind("DELETE_ENTRY", func(r *dcl.Result) error {
		return d.Console.cmd().DeleteEntry(nonEmpty(r.List("ENTRY")), r.String("QUEUE_NAME"), r.Present("LOG") && !r.Negated("LOG"))
	})
	g.Bind("SHOW_ENTRY", func(r *dcl.Result) error {
		return d.Console.cmd().ShowEntry(nonEmpty(r.List("ENTRY")), dclcmd.ShowEntryOptions{
			Full: r.Present("FULL") && !r.Negated("FULL"),
			User: r.String("USER_NAME"),
		})
	})

	g.Bind("INSTALL_ADD", install("ADD"))
	g.Bind("INSTALL_REMOVE", install("REMOVE"))
	g.Bind("INSTALL_LIST", install("LIST"))

	// SET TERMINAL (docs/planning/PHASE-94 - privileges.md, subtask 6): the
	// terminal's characteristics, through the terminal driver's rules.
	g.Bind("SET_TERMINAL", func(r *dcl.Result) error {
		opts := dclcmd.TerminalOptions{
			Device:     r.String("DEVICE"),
			DeviceType: r.String("DEVICE_TYPE"),
			Inquire:    r.Present("INQUIRE"),
			InquireOld: strings.EqualFold(r.Keyword("INQUIRE"), "OLD"),
			Permanent:  r.Present("PERMANENT") && !r.Negated("PERMANENT"),
			Switches:   map[string]bool{},
		}

		for name, field := range map[string]**int{"WIDTH": &opts.Width, "PAGE": &opts.Page} {
			if r.Present(name) {
				v := int(r.Int(name))
				*field = &v
			}
		}

		for _, sw := range dclcmd.TerminalSwitches {
			if r.Present(sw.Qualifier) {
				opts.Switches[sw.Qualifier] = !r.Negated(sw.Qualifier)
			}
		}

		return d.Console.cmd().SetTerminal(opts)
	})

	// SET PRINTER and SHOW PRINTER (docs/planning/PHASE-161 - print
	// queues.md, subtask 6): a line printer's characteristics.
	g.Bind("SET_PRINTER", func(r *dcl.Result) error {
		opts := dclcmd.PrinterOptions{Device: r.String("DEVICE"), Switches: map[string]bool{}}

		for name, field := range map[string]**int{"WIDTH": &opts.Width, "PAGE": &opts.Page} {
			if r.Present(name) {
				v := int(r.Int(name))
				*field = &v
			}
		}

		for _, sw := range dclcmd.PrinterSwitches {
			if r.Present(sw.Qualifier) {
				opts.Switches[sw.Qualifier] = !r.Negated(sw.Qualifier)
			}
		}

		for name := range dclcmd.PrinterTypes {
			if r.Present(name) {
				opts.Type = name
			}
		}

		return d.Console.cmd().SetPrinter(opts)
	})

	// SET MAGTAPE (docs/planning/PHASE-202 - image and incremental
	// backup.md, subtask 20): internal/dclcmd's setmagtape.go.
	g.Bind("SET_MAGTAPE", func(r *dcl.Result) error {
		opts := dclcmd.SetMagtapeOptions{
			Device:         r.String("DEVICE"),
			Density:        r.String("DENSITY"),
			HasDensity:     r.Present("DENSITY"),
			HasMediaFormat: r.Present("MEDIA_FORMAT"),
			EndOfFile:      r.Present("END_OF_FILE"),
			Rewind:         r.Present("REWIND"),
			Retension:      r.Present("RETENSION"),
			Unload:         r.Present("UNLOAD"),
			Log:            r.Present("LOG") && !r.Negated("LOG"),
		}

		if r.Present("LOGSOFT") {
			on := !r.Negated("LOGSOFT")
			opts.LogSoft = &on
		}

		if kv := r.KeywordValues("MEDIA_FORMAT"); len(kv) > 0 {
			opts.MediaFormat = kv[0].Name
			if kv[0].Negated {
				opts.MediaFormat = "NO" + kv[0].Name
			}
		}

		if kv := r.KeywordValues("SKIP"); len(kv) > 0 {
			opts.Skip = kv[0].Name
			if len(kv[0].Values) > 0 {
				opts.SkipCount = kv[0].Values[0]
			}
		}

		return d.utilityStatus(d.Console.cmd().SetMagtape(opts), ssNormal|stsInhibitMsg)
	})

	g.Bind("SHOW_PRINTER", func(r *dcl.Result) error {
		opts := dclcmd.PrinterShowOptions{Device: r.String("DEVICE"), NoOutput: r.Negated("OUTPUT")}

		// /OUTPUT with no file is SHOW.LIS (the DCL Dictionary).
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowPrinter(opts)
	})

	// VAULT (docs/planning/PHASE-204 - tape vault.md, Decision 11):
	// govax's own verb for the user's reels and disks in the vault.
	g.Bind("VAULT_SHOW", func(r *dcl.Result) error {
		return d.Console.cmd().VaultShow(dclcmd.VaultShowOptions{
			Label: r.String("LABEL"), User: r.String("USER"), All: r.Present("ALL") && !r.Negated("ALL"),
		})
	})
	g.Bind("VAULT_CREATE", func(r *dcl.Result) error {
		return d.Console.cmd().VaultCreate(r.String("LABEL"), r.Present("LOG") && !r.Negated("LOG"))
	})
	g.Bind("VAULT_DELETE", func(r *dcl.Result) error {
		return d.Console.cmd().VaultDelete(r.String("LABEL"), r.Present("LOG") && !r.Negated("LOG"))
	})

	// SHOW QUOTA (docs/planning/PHASE-164 - disk quotas.md, Decision 8):
	// /DISK with no value is SYS$DISK's device, as no /DISK is.
	g.Bind("SHOW_QUOTA", func(r *dcl.Result) error {
		return d.Console.cmd().ShowQuota(dclcmd.QuotaShowOptions{Disk: r.String("DISK"), User: r.String("USER")})
	})

	// SET BROADCAST and SHOW BROADCAST (docs/planning/PHASE-150 -
	// operators and users.md, Decision 5): the broadcast classes the
	// terminal shows.
	g.Bind("SET_BROADCAST", func(r *dcl.Result) error { return d.Console.cmd().SetBroadcast(r.List("CLASSES")) })
	g.Bind("SHOW_BROADCAST", func(r *dcl.Result) error { return d.Console.cmd().ShowBroadcast() })

	// SHOW TERMINAL (docs/planning/PHASE-150 - operators and users.md,
	// Decision 10).
	g.Bind("SHOW_TERMINAL", func(r *dcl.Result) error {
		opts := dclcmd.TerminalShowOptions{
			Device:    r.String("DEVICE"),
			Brief:     r.Present("BRIEF") && !r.Negated("BRIEF"),
			Permanent: r.Present("PERMANENT") && !r.Negated("PERMANENT"),
			NoOutput:  r.Negated("OUTPUT"),
		}

		// /OUTPUT with no file is SHOW.LIS (the DCL Dictionary).
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			opts.Output = r.String("OUTPUT")
			if opts.Output == "" {
				opts.Output = "SHOW.LIS"
			}
		}

		return d.Console.cmd().ShowTerminal(opts)
	})

	// REPLY (docs/planning/PHASE-150 - operators and users.md, Decision
	// 6): the operator's messages to users' terminals.
	g.Bind("REPLY", func(r *dcl.Result) error {
		on := func(name string) bool { return r.Present(name) && !r.Negated(name) }

		var users []string

		for _, u := range r.List("USERNAME") {
			users = append(users, splitValueList(u)...)
		}

		var terminals []string

		for _, t := range r.List("TERMINAL") {
			terminals = append(terminals, splitValueList(t)...)
		}

		opts := dclcmd.ReplyOptions{
			Text: r.String("TEXT"), All: on("ALL"), Username: on("USERNAME"), Users: users,
			Terminals: terminals, Bell: on("BELL"), Urgent: on("URGENT"), Shutdown: on("SHUTDOWN"),
			Notify: !r.Negated("NOTIFY"), Enable: on("ENABLE"), Disable: on("DISABLE"),
			Status: on("STATUS"), Log: on("LOG"), NoLog: r.Present("LOG") && r.Negated("LOG"),
		}

		for _, name := range []string{"ENABLE", "DISABLE"} {
			for _, v := range r.List(name) {
				opts.Classes = append(opts.Classes, splitValueList(v)...)
			}
		}

		for name, kind := range map[string]corevms.OperatorReplyKind{
			"TO": corevms.OperatorComplete, "PENDING": corevms.OperatorPending, "ABORT": corevms.OperatorAbort,
			"INITIALIZE_TAPE": corevms.OperatorInitialize, "BLANK_TAPE": corevms.OperatorBlank,
		} {
			if r.Present(name) {
				opts.HasAnswer, opts.Answer, opts.Request = true, kind, uint32(r.Int(name))
			}
		}

		return d.Console.cmd().Reply(opts)
	})

	// SET LOGINS (docs/planning/PHASE-150 - operators and users.md,
	// Decision 9): /INTERACTIVE=n sets the interactive limit.
	// The value is text, so that /INTERACTIVE with none (a look) is told
	// from /INTERACTIVE=0: a number, decimal, or CLI$_NUMBER.
	g.Bind("SET_LOGINS", func(r *dcl.Result) error {
		value := strings.TrimSpace(r.String("INTERACTIVE"))
		if value == "" {
			return d.Console.cmd().SetLogins(0, false)
		}

		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return vmserrors.NewSegment(vmserrors.CLI_NUMBER, strings.ToUpper(value))
		}

		return d.Console.cmd().SetLogins(n, true)
	})

	// SET WORKING_SET and SHOW WORKING_SET (docs/planning/PHASE-63, subtask 9):
	// the values of the process whose DCL runs the command.
	g.Bind("SET_WORKING_SET", func(r *dcl.Result) error {
		opts := dclcmd.WorkingSetOptions{Log: r.Present("LOG") && !r.Negated("LOG")}

		for name, field := range map[string]**uint32{
			"LIMIT": &opts.Change.Limit, "QUOTA": &opts.Change.Quota, "EXTENT": &opts.Change.Extent,
		} {
			if r.Present(name) {
				v := uint32(max(r.Int(name), 0))
				*field = &v
			}
		}

		if r.Present("ADJUST") {
			adjust := !r.Negated("ADJUST")
			opts.Change.Adjust = &adjust
		}

		return d.Console.cmd().SetWorkingSet(opts)
	})
	g.Bind("SHOW_WORKING_SET", func(r *dcl.Result) error { return d.Console.cmd().ShowWorkingSet() })

	// SET MESSAGE (docs/planning/PHASE-214 - message utility.md): the
	// process message file, and the fields of a message that the
	// process is shown.
	g.Bind("SET_MESSAGE", func(r *dcl.Result) error {
		opts := dclcmd.SetMessageOptions{File: r.String("FILE"), Delete: r.Present("DELETE")}

		for _, f := range dclcmd.MessageFields {
			switch {
			case !r.Present(f.Qualifier):
			case r.Negated(f.Qualifier):
				opts.Off |= f.Bit
			default:
				opts.On |= f.Bit
			}
		}

		return d.Console.cmd().SetMessage(opts)
	})

	g.Bind("SHOW_DEBUG", func(r *dcl.Result) error { return d.Console.ShowDebug() })

	// EDIT/EDT runs EDT (internal/dclcmd/edt.go), EDIT/HOST an editor on
	// the host on a copy of a file (edit.go), and a bare EDIT the one
	// vax.editor.default names, which SET EDITOR sets and SHOW EDITOR
	// shows.
	g.Bind("EDIT", func(r *dcl.Result) error {
		if dclcmd.DefaultEditor() == dclcmd.EditorEDT {
			return d.Console.cmd().EditEDT(edtRequest(r))
		}

		// The host editor takes /READ_ONLY alone of EDT's qualifiers.
		for _, name := range []string{"COMMAND", "CREATE", "JOURNAL", "OUTPUT", "RECOVER"} {
			if given(r, name) {
				return vmserrors.NewSegment(vmserrors.CLI_IVQUAL, name)
			}
		}

		return d.Console.cmd().Edit(r.String("SPEC"), readOnly(r))
	})
	g.Bind("EDIT_HOST", func(r *dcl.Result) error {
		return d.Console.cmd().Edit(r.String("SPEC"), readOnly(r))
	})
	g.Bind("EDIT_EDT", func(r *dcl.Result) error { return d.Console.cmd().EditEDT(edtRequest(r)) })

	// EDIT/SUM (and govax's EDIT/SLP) is SUMSLP, a batch editor
	// (docs/planning/PHASE-117 - SUMSLP.md; internal/dclcmd/sumslp.go).
	g.Bind("EDIT_SUM", func(r *dcl.Result) error {
		value := func(name string) dclcmd.DifferencesValue {
			return dclcmd.DifferencesValue{
				Given: r.Present(name) && !r.Defaulted(name), Negated: r.Negated(name), Text: r.String(name),
			}
		}

		update := r.ParamPresent("INPUT", "UPDATE") && !r.ParamDefaulted("INPUT", "UPDATE") &&
			!r.ParamNegated("INPUT", "UPDATE")

		return d.Console.cmd().EditSum(dclcmd.EditSumRequest{
			Input:      r.String("INPUT"),
			Update:     update,
			UpdateList: r.ParamList("INPUT", "UPDATE"),
			Listing:    value("LISTING"),
			Output:     value("OUTPUT"),
			Header:     value("HEADER"),
		})
	})
	g.Bind("SET_EDITOR", func(r *dcl.Result) error {
		var opts dclcmd.EditorOptions

		if r.Present("DEFAULT") {
			text := r.String("DEFAULT")
			opts.Default = &text
		}

		if r.Present("COMMAND") {
			text := r.String("COMMAND")
			opts.Command = &text
		}

		if r.Present("SCRATCH") {
			text := r.String("SCRATCH")
			opts.Scratch = &text
		}

		return d.Console.cmd().SetEditor(opts)
	})
	g.Bind("SHOW_EDITOR", func(r *dcl.Result) error { return d.Console.cmd().ShowEditor() })

	// SHOW MEMORY is allowed in both console and debugger
	g.Bind("SHOW_MEMORY", func(r *dcl.Result) error {
		if r.Present("FILES") {
			return d.Console.ShowMemoryFiles(r.Present("FULL"))
		}

		return d.Console.ShowMemory()
	})

	// Phase 09 (internal/io): device abstraction and logical name tables.
	g.Bind("SHOW_DEVICE", func(r *dcl.Result) error {
		if r.Present("FILES") {
			return d.Console.cmd().ShowDeviceFiles(r.String("NAME"))
		}

		return d.Console.cmd().ShowDevices(r.String("NAME"), r.Present("FULL"))
	})

	// DEFINE/DEVICE of an MD device makes a RAM disk (docs/planning/PHASE-96
	// - RAM disk.md); /NOLOG keeps it from saying which unit. /DEVCLASS and
	// /DEVTYPE are keywords named for VMS's DC$_ and DT$_ codes, which
	// give their numbers (an absent one is 0; TestDeviceKeywordsAreVMSCodes
	// holds every keyword to a code).
	g.Bind("DEFINE_DEVICE", func(r *dcl.Result) error {
		class, _ := iodev.DeviceClassCode(r.Keyword("DEVCLASS"))
		devType, _ := iodev.DeviceTypeCode(r.Keyword("DEVTYPE"))

		return d.Console.cmd().DefineDeviceCommand(r.String("NAME"), iodev.DeviceOptions{
			Cluster:     uint32(r.Int("CLUSTER")),
			Cylinders:   uint32(r.Int("CYLINDERS")),
			DevBufSize:  uint32(r.Int("DEVBUFSIZE")),
			DevChar:     uint32(r.Int("DEVCHAR")),
			DevChar2:    uint32(r.Int("DEVCHAR2")),
			DevClass:    class,
			DevDepend:   uint32(r.Int("DEVDEPEND")),
			DevDepend2:  uint32(r.Int("DEVDEPEND2")),
			DevType:     devType,
			FreeBlocks:  uint32(r.Int("FREEBLOCKS")),
			LockID:      uint32(r.Int("LOCKID")),
			MaxBlock:    uint32(r.Int("MAXBLOCK")),
			MaxFiles:    uint32(r.Int("MAXFILES")),
			OwnUIC:      uint32(r.Int("OWNUIC")),
			RecSize:     uint32(r.Int("RECSIZE")),
			Sectors:     uint32(r.Int("SECTORS")),
			Serial:      uint32(r.Int("SERIAL")),
			VolName:     r.String("VOLNAME"),
			MediaName:   r.String("MEDIANAME"),
			MediaType:   r.String("MEDIATYPE"),
			RootDevName: r.String("ROOTDEVNAME"),
		}, !r.Negated("LOG"))
	})

	// Phase 25: DEFINE, ASSIGN, DEASSIGN, CREATE/NAME_TABLE, SHOW LOGICAL
	// and SHOW TRANSLATION (logical.go).
	bindLogicalCommands(g, d.Console)
	bindDifferences(g, d.Console)
	bindSearch(g, d)
	bindAppend(g, d)

	// Phase 22 (internal/rms): MOUNT/DISMOUNT attach/detach a disk-image
	// container file to a device name via internal/rms.MountTable
	// (Console.Mount/Dismount, internal/dclcmd/mount.go). Neither verb has
	// a reference/eVAX or testdata/dcl/console.dcl counterpart -- see this
	// package's own grammar file (internal/bootdata/files/console.dcl)'s
	// "govax-native extension" comment at MOUNT's definition.
	g.Bind("MOUNT", func(r *dcl.Result) error {
		// The WRITE qualifier defaults to present (a bare MOUNT is
		// writable, matching Console.Mount's own doc comment): only an
		// explicit /NOWRITE -- r.Negated, not r.Present, since an
		// unspecified qualifier is "absent", not "negated" (see
		// dcl.Result.Negated's own doc comment) -- turns it off. Real
		// VMS's /NOWRITE reaches WRITE this same way, as the grammar's
		// automatic "NO"-prefix negation of the one declared WRITE
		// qualifier (this file's own DCL grammar comment, and
		// TestParse_mountNowrite in internal/dcl/parse_test.go).
		write := !r.Negated("WRITE")

		// LOG defaults to present the same way: only /NOLOG keeps
		// MOUNT's MOUNTED message from being shown.
		log := !r.Negated("LOG")

		// The kind of volume (Phase 148, Decision 3): Present is true of
		// a negated qualifier too, so each asks that it isn't.
		asserted := func(name string) bool { return r.Present(name) && !r.Negated(name) }

		q := dclcmd.MountQualifiers{
			Write:   write,
			Log:     log,
			System:  asserted("SYSTEM"),
			Group:   asserted("GROUP"),
			Share:   asserted("SHARE"),
			NoShare: r.Negated("SHARE"),
			Quota:   asserted("QUOTA"),
			NoQuota: r.Negated("QUOTA"),

			// /ASSIST and /MESSAGE are VMS's defaults, turned off only by
			// /NOASSIST and /NOMESSAGE.
			Assist:  !r.Negated("ASSIST"),
			Message: !r.Negated("MESSAGE"),
		}

		if asserted("COMMENT") {
			q.Comment = r.String("COMMENT")
		}

		if asserted("OVERRIDE") {
			q.Override = r.List("OVERRIDE")
		}

		if asserted("CONTAINER") {
			q.Container = r.String("CONTAINER")
		}

		// A tape's qualifiers (Phase 198): /FOREIGN, /NOUNLOAD,
		// /BLOCKSIZE=n, and /DENSITY=DEFAULT or bits per inch.
		q.Foreign = asserted("FOREIGN")
		q.NoUnload = r.Negated("UNLOAD")

		// /PROCESSOR (MNT$_PROCESSOR) needs OPER and changes nothing.
		q.Processor = asserted("PROCESSOR")

		if asserted("BLOCKSIZE") {
			n, err := strconv.ParseUint(r.String("BLOCKSIZE"), 10, 32)
			if err != nil || n == 0 {
				return vmserrors.New(vmserrors.MOUNT_BADPARAM)
			}

			q.BlockSize = uint32(n)
		}

		// A labeled tape's (Phase 199): /RECORDSIZE=n and /NOHDR3.
		if asserted("RECORDSIZE") {
			n, err := strconv.ParseUint(r.String("RECORDSIZE"), 10, 32)
			if err != nil || n == 0 {
				return vmserrors.New(vmserrors.MOUNT_BADPARAM)
			}

			q.RecordSize = uint32(n)
		}

		q.NoHDR3 = r.Negated("HDR3")

		// A tape volume set's labels, the first the volume's, and
		// /INITIALIZE=CONTINUATION (Phase 200, subtask 9b).
		labels := r.List("LABEL")
		if len(labels) > 1 {
			q.Labels = labels
		}

		q.InitializeContinuation = asserted("INITIALIZE")

		if asserted("DENSITY") {
			density, ok := dclcmd.ParseTapeDensity(r.String("DENSITY"))
			if !ok {
				return vmserrors.New(vmserrors.MOUNT_BADPARAM)
			}

			q.Density, q.HasDensity = density, true
		}

		// /OWNER_UIC and /PROTECTION (Phase 193, Answer 2): a category
		// /PROTECTION leaves out gets no access, by the DCL Dictionary.
		if asserted("OWNER_UIC") {
			uic, err := security.ParseUIC(r.String("OWNER_UIC"), nil)
			if err != nil {
				return vmserrors.New(vmserrors.MOUNT_BADPARAM)
			}

			q.Owner, q.HasOwner = uic, true
		}

		if asserted("PROTECTION") {
			p, err := security.ParseProtection(strings.Join(r.List("PROTECTION"), ","), security.Protection(0xFFFF))
			if err != nil {
				return vmserrors.New(vmserrors.MOUNT_BADPARAM)
			}

			q.Protection, q.HasProtection = uint16(p), true
		}

		label := r.String("LABEL")
		if len(labels) > 0 {
			label = labels[0]
		}

		return d.Console.cmd().MountCommand(dclcmd.MountRequest{
			Device:      r.String("DEVICE"),
			Label:       label,
			LogicalName: r.String("LOGICAL_NAME"),
			Qualifiers:  q,
		})
	})

	// ALLOCATE and DEALLOCATE (Phase 148, Decision 8). /LOG is the
	// default: only /NOLOG keeps the messages from being shown.
	g.Bind("ALLOCATE", func(r *dcl.Result) error {
		return d.Console.cmd().Allocate(dclcmd.AllocateRequest{
			Devices:     r.List("DEVICE"),
			LogicalName: r.String("LOGICAL_NAME"),
			Generic:     r.Present("GENERIC") && !r.Negated("GENERIC"),
			Log:         !r.Negated("LOG"),
		})
	})

	g.Bind("DEALLOCATE", func(r *dcl.Result) error {
		return d.Console.cmd().Deallocate(dclcmd.DeallocateRequest{Device: r.String("DEVICE"), All: r.Present("ALL")})
	})

	g.Bind("DISMOUNT", func(r *dcl.Result) error {
		return d.Console.cmd().DismountCommand(r.String("DEVICE"), r.Present("ABORT"), r.Negated("UNLOAD"),
			slices.Contains(r.List("OVERRIDE"), "CHECKS"))
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 1):
	// INITIALIZE/VAX carries forward the old fixed-table INIT command's exact
	// behavior (cmdInit, removed) now that INIT/INITIALIZE are unified onto
	// this grammar as one verb, redirected by /VAX vs. /CONTAINER. PAGES has no
	// /prompt= in the grammar (see console.dcl's own comment on
	// initialize_vax), so a missing page count is checked explicitly here
	// rather than triggering a formal-requirement error with different wording
	// -- preserving CLI_NEEDPAGES's exact original message either way.
	g.Bind("INITIALIZE_VAX", func(r *dcl.Result) error {
		if !r.Present("PAGES") {
			return vmserrors.New(vmserrors.CLI_NEEDPAGES)
		}

		v, _, err := (&machine.Evaluator{Symbols: d.Console.Symbols, Radix: d.Console.Radix, Mem: d.Console.Mem, CPU: d.Console.CPU}).Eval(r.String("PAGES"))
		if err != nil {
			return vmserrors.Wrap(vmserrors.CLI_NEEDPAGES, err)
		}

		return d.Console.Init(v * 512)
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 4):
	// INITIALIZE/CONTAINER formats a brand-new, empty ODS-2 volume via
	// internal/rms.InitializeContainer (Console.InitializeContainer,
	// internal/console/initialize.go). PATH and SIZE both carry /prompt= in the
	// grammar (console.dcl's own initialize_container syntax), so -- unlike
	// INITIALIZE_VAX's PAGES --
	// Grammar.Dispatch's own prompting/required-parameter machinery already
	// guarantees they're present by the time this closure runs; LABEL and
	// CLUSTER are genuinely optional (r.String/r.Int's own zero values --
	// "" and 0 -- are exactly what Console.InitializeContainer treats as
	// "use the default" already, so no explicit r.Present check is needed
	// for either).
	g.Bind("INITIALIZE_CONTAINER", func(r *dcl.Result) error {
		return d.Console.cmd().InitializeContainerCommand(
			r.String("PATH"),
			uint32(r.Int("SIZE")),
			r.String("LABEL"),
			uint16(r.Int("CLUSTER")),
			r.String("DEVICE"),
			rms.ContainerSpace{
				Headers: uint32(r.Int("HEADERS")), Directories: uint32(r.Int("DIRECTORIES")),
				MaxFiles: uint32(r.Int("MAXIMUM_FILES")), Extension: uint16(r.Int("EXTENSION")),
			},
		)
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 5):
	// DIRECTORY lists the files on a mounted volume via
	// internal/rms.Session.Directory (Console. Directory,
	// internal/dclcmd/directory.go). SPEC carries no /prompt= in the grammar
	// (console.dcl's own directory verb), so a bare DIRECTORY with nothing
	// typed after it reaches here with r.String("SPEC") == "" -- exactly the
	// "list the whole current default directory" case Console.Directory's own
	// doc comment describes, not a missing argument.
	g.Bind("DIRECTORY", func(r *dcl.Result) error {
		opts := rms.DirectoryOptions{
			Full: r.Present("FULL") && !r.Negated("FULL"),
			File: r.Present("FILE"),
			Size: r.Present("SIZE") && !r.Defaulted("SIZE"),
			Date: r.Present("DATE") && !r.Defaulted("DATE"),

			Owner:      r.Present("OWNER"),
			Protection: r.Present("PROTECTION"),
			Security:   r.Present("SECURITY"),
			ACL:        r.Present("ACL"),

			NoHeading:  r.Negated("HEADING"),
			NoTrailing: r.Negated("TRAILING"),
			Total:      r.Present("TOTAL") && !r.Negated("TOTAL"),
			GrandTotal: r.Present("GRAND_TOTAL") && !r.Negated("GRAND_TOTAL"),
		}

		// /DATE's keywords: the dates shown, each a column (VMS 7.1's,
		// testdata/sel139's round 2, W01 to W11).
		if opts.Date {
			dates, bad, ok := rms.DateColumns(nonEmpty(r.List("DATE")))
			if !ok {
				return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, bad)
			}

			opts.Dates = dates
		}

		if opts.Size {
			mode, err := dclcmd.DirectorySizeMode(r.String("SIZE"))
			if err != nil {
				return err
			}

			opts.SizeMode = mode
		}

		// /COLUMNS=n, the files to a line, at least one. The DCL
		// Dictionary says that it can't go with /FULL, /ACL, or
		// /SECURITY, but VMS 7.1 takes it with /FULL, in either order,
		// and with /SECURITY, and lists the files as it would without
		// it (testdata/dcl211b's K12 to K14). /ACL is taken the same
		// way (unconfirmed).
		if r.Present("COLUMNS") && !opts.Full && !opts.ACL && !opts.Security {
			opts.Columns = int(max(r.Int("COLUMNS"), 1))
		}

		// /VERSIONS=n lists only each file's n newest versions; its value
		// is required (the grammar's $integer type) and must be at least
		// 1, since an absent /VERSIONS is what lists every version.
		if r.Present("VERSIONS") {
			n := r.Int("VERSIONS")
			if n < 1 {
				return vmserrors.New(vmserrors.CLI_BADVERSIONS, n)
			}

			opts.Versions = int(n)
		}

		// VMS's DIRECTORY image ends with SS$_NORMAL (VMS 7.3,
		// testdata/dcl50's round 5).
		// /OUTPUT with no file is SYS$OUTPUT, as the Dictionary says and
		// VMS 7.3's showed (testdata/msg157's B01); a partial file is
		// completed from DIRECTORY.LIS (DirectoryTo).
		output := ""
		if r.Present("OUTPUT") && !r.Defaulted("OUTPUT") {
			output = r.String("OUTPUT")
		}

		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		if err := d.Console.cmd().DirectoryTo(strings.Join(r.List("SPEC"), ","), opts, output, selection); err != nil {
			return err
		}

		d.Console.SetCommandStatus(ssNormal, nil)

		return nil
	})

	// docs/planning/PHASE-69 - backup save sets.md: BACKUP, its qualifiers
	// sorted by where they stand (backup.go, internal/dclcmd/backup.go).
	g.Bind("BACKUP", func(r *dcl.Result) error {
		cmd, err := backupCommand(r, d.Console.Line())
		if err != nil {
			return err
		}

		return d.Console.cmd().Backup(cmd)
	})

	// Phase 51: DUMP shows a volume file in hexadecimal, by block or,
	// with /RECORDS, by record (internal/dclcmd/dump.go).
	g.Bind("DUMP", func(r *dcl.Result) error {
		records := r.Present("RECORDS") && !r.Defaulted("RECORDS")

		which := "BLOCKS"
		if records {
			which = "RECORDS"
		}

		span := dclcmd.DumpRange{Start: 1}

		if r.Present(which) && !r.Defaulted(which) {
			parsed, err := dclcmd.ParseDumpRange(r.String(which))
			if err != nil {
				return err
			}

			span = parsed
		}

		// /OUTPUT, with or without a file, writes the dump to one;
		// /NOOUTPUT and none show it.
		var output *string
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			name := r.String("OUTPUT")
			output = &name
		}

		// /WIDTH, 80 or 132; by default the terminal's (dclcmd).
		width := 0
		if r.Present("WIDTH") {
			width = int(r.Int("WIDTH"))
		}

		return d.Console.cmd().DumpList(nonEmpty(r.List("SPEC")), dclcmd.DumpOptions{
			Records: records, Span: span, Output: output, Width: width,
			Header:      r.Present("HEADER") && !r.Negated("HEADER"),
			NoFormatted: r.Present("FORMATTED") && r.Negated("FORMATTED"),
			FileHeader:  r.Present("FILE_HEADER") && !r.Negated("FILE_HEADER"),
		})
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 6):
	// DELETE reclaims a file's storage via internal/rms.Session.Delete
	// (Console.Delete, internal/
	// console/delete.go). SPEC carries /prompt= in the grammar (console.dcl's
	// own delete verb), so Grammar.Dispatch's own required-parameter
	// machinery already guarantees it's present by the time this closure
	// runs -- unlike DIRECTORY's SPEC, a bare DELETE has no sensible
	// "delete everything" default to fall back to.
	g.Bind("DELETE", func(r *dcl.Result) error {
		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		// VMS 7.1's DELETE left %X10000001 (testdata/sum117's C31).
		// /ERASE: each file's blocks written over as it goes (Phase 194).
		selection.Erase = r.Present("ERASE") && !r.Negated("ERASE")

		return d.utilityStatus(d.Console.cmd().DeleteSelected(r.List("SPEC"), r.Present("LOG") && !r.Negated("LOG"), selection), ssNormal|stsInhibitMsg)
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 7):
	// PURGE trims old versions via internal/rms.Session.Purge (Console.Purge,
	// internal/dclcmd/purge.go). An omitted /KEEP (VMS's name) is the default
	// of 1, resolved here rather than in internal/rms.Session.Purge itself,
	// since r.Int's own zero value can't be told apart from an explicit,
	// invalid /KEEP=0 (which Session.Purge does reject, as
	// *rms.InvalidLimitError). docs/planning/PHASE-22 - ODS2.md subtask 18:
	// RENAME renames or moves files on a mounted volume (Console.Rename,
	// internal/dclcmd/rename.go). A negated /NONEW_VERSION is the only way to
	// turn NEW_VERSION off.
	g.Bind("RENAME", func(r *dcl.Result) error {
		newVersion := !(r.Present("NEW_VERSION") && r.Negated("NEW_VERSION"))

		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		return d.utilityStatus(d.Console.cmd().RenameSelected(r.List("INPUTS"), r.String("OUTPUT"), r.Present("LOG"), newVersion, selection), ssNormal)
	})

	g.Bind("PURGE", func(r *dcl.Result) error {
		limit := uint16(1)
		if r.Present("KEEP") {
			limit = uint16(r.Int("KEEP"))
		}

		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		// /ERASE: each version's blocks written over as it goes.
		selection.Erase = r.Present("ERASE") && !r.Negated("ERASE")

		// VMS 7.1's PURGE left %X10000001 (testdata/sel139's Z07).
		return d.utilityStatus(d.Console.cmd().PurgeSelected(r.String("SPEC"), limit, r.Present("LOG") && !r.Negated("LOG"), selection), ssNormal|stsInhibitMsg)
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 8):
	// TYPE writes one file's content to the console via
	// internal/rms.Session.Type (Console.Type, internal/dclcmd/type.go). SPEC
	// carries /prompt= in the grammar (console.dcl's own type verb), so
	// Grammar.Dispatch's own required-
	// parameter machinery already guarantees it's present by the time this
	// closure runs. /PAGE shows it a screenful at a time; /HOST makes SPEC
	// a host file name.
	// VMS's TYPE image ends with SS$_NORMAL, its message marked as shown
	// (%X10000001: VMS 7.3, testdata/dcl50's round 5).
	g.Bind("TYPE", func(r *dcl.Result) error {
		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		// /OUTPUT=file writes the text there, /NOOUTPUT nowhere.
		output := dclcmd.TypeOutput{None: r.Negated("OUTPUT")}
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
			output.File = r.String("OUTPUT")
		}

		if err := d.Console.cmd().TypeList(nonEmpty(r.List("SPEC")), r.Present("HOST"), r.Present("PAGE"), selection, output); err != nil {
			return err
		}

		d.Console.SetCommandStatus(ssNormal|stsInhibitMsg, nil)

		return nil
	})

	// Phase 23 (docs/planning/PHASE-23 - Files-11 console cmds.md, subtasks
	// 9-10): COPY moves one or more files' content between a mounted volume and
	// the host filesystem, or between two mounted volumes, via
	// internal/rms.Session.Copy (Console.Copy, internal/dclcmd/copy.go). SOURCE
	// and DESTINATION each carry their own private HOST qualifier
	// (console.dcl's own copy verb, using the parameter-scoped-qualifier
	// grammar feature from subtask 2), read here via r.ParamPresent(paramName,
	// "HOST") rather than the ordinary entry-level r.Present -- see
	// internal/console/
	// dcl's parse.go/grammar.go for how that resolution works. Every
	// other qualifier is entry-level and folds into one rms.CopyOptions,
	// threaded straight through Console.Copy into Session.Copy unchanged
	// -- see CopyOptions' own doc comment for which direction(s) each one
	// actually affects. VFC (r.Present("VFC")) is read here only to
	// document that it's intentionally discarded: this project's default
	// text-mode copy already always expands VFC carriage control the way
	// TYPE does, so there is no "un-interpreted" mode /VFC could opt out
	// of -- see CopyOptions' own doc comment for the fuller reasoning.
	// /CRLF and /LF's mutual exclusivity is enforced by console.dcl's own
	// "disallow crlf and lf" grammar statement, so this closure never
	// needs to check for both at once itself.
	g.Bind("COPY", func(r *dcl.Result) error {
		_ = r.Present("VFC") // accepted for compatibility, never consulted -- see comment above

		opts := rms.CopyOptions{
			Binary:  r.Present("BINARY"),
			Log:     r.Present("LOG") && !r.Negated("LOG"),
			Quiet:   r.Present("QUIET"),
			Verbose: r.Present("VERBOSE"),
			Test:    r.Present("TEST"),
			Time:    r.Present("TIME"),
			Ignore:  r.Present("IGNORE"),
			Dirs:    r.Present("DIRS"),
			Stream:  r.Present("STREAM"),
			CRLF:    r.Present("CRLF"),

			Contiguous: r.Present("CONTIGUOUS") && !r.Negated("CONTIGUOUS"),
			Allocation: uint32(max(r.Int("ALLOCATION"), 0)),

			NoConcatenate: r.Negated("CONCATENATE"),
			Protection:    strings.Join(r.List("PROTECTION"), ","),
			Records: rms.HostRecords{
				Format:          r.String("RECORD_FORMAT"),
				Size:            r.Int("RECORD_SIZE"),
				CarriageControl: r.String("CARRIAGE_CONTROL"),
				ControlSize:     r.Int("CONTROL_FIELD_SIZE"),
			},
		}

		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		return d.utilityStatus(d.Console.cmd().CopySelected(
			r.String("SOURCE"), r.ParamPresent("SOURCE", "HOST"),
			r.String("DESTINATION"), r.ParamPresent("DESTINATION", "HOST"),
			opts, selection,
		), ssNormal)
	})

	// docs/planning/PHASE-27 - MACRO32 objects.md subtask 10: MACRO assembles a
	// MACRO-32 source into an object module (Console.Macro,
	// internal/dclcmd/macro.go). The command as typed goes into the object's
	// SRC header, as real MACRO records its command line.
	// docs/planning/PHASE-30 - LINK.md: LINK links object modules into an
	// executable image (Console.Link, internal/dclcmd/link.go).
	g.Bind("LINK", func(r *dcl.Result) error {
		files := r.List("OBJECTS")
		items := r.Items("OBJECTS")
		inputs := make([]link.InputFile, len(files))

		for i, name := range files {
			inputs[i] = link.InputFile{
				Name:      name,
				Library:   items[i].Present("LIBRARY"),
				Include:   items[i].List("INCLUDE"),
				Selective: items[i].Present("SELECTIVE_SEARCH"),
				Options:   items[i].Present("OPTIONS"),
			}
		}

		return d.Console.cmd().Link(dclcmd.LinkOptions{
			Files:         inputs,
			Host:          r.ParamPresent("OBJECTS", "HOST"),
			Executable:    r.String("EXECUTABLE"),
			NoExecutable:  r.Present("EXECUTABLE") && r.Negated("EXECUTABLE"),
			Shareable:     r.Present("SHAREABLE") && !r.Negated("SHAREABLE") && !r.Defaulted("SHAREABLE"),
			ShareableFile: r.String("SHAREABLE"),
			SymbolTable:   r.Present("SYMBOL_TABLE") && !r.Negated("SYMBOL_TABLE") && !r.Defaulted("SYMBOL_TABLE"),
			SymbolFile:    r.String("SYMBOL_TABLE"),
			NoTraceback:   r.Present("TRACEBACK") && r.Negated("TRACEBACK"),
			Debug:         r.Present("DEBUG") && !r.Negated("DEBUG") && !r.Defaulted("DEBUG"),
			DebugModule:   r.String("DEBUG"),
			NoSysLib:      r.Present("SYSLIB") && r.Negated("SYSLIB"),
			UserLibrary:   nonEmpty(r.List("USERLIBRARY")),
			NoUserLibrary: r.Present("USERLIBRARY") && r.Negated("USERLIBRARY"),
			Map:           r.Present("MAP") && !r.Negated("MAP") && !r.Defaulted("MAP"),
			MapFile:       r.String("MAP"),
			Brief:         r.Present("BRIEF") && !r.Negated("BRIEF"),
			Full:          r.Present("FULL") && !r.Negated("FULL"),
		})
	})

	// docs/planning/PHASE-38 - ANALYZE OBJ.md: ANALYZE/OBJECT describes object
	// files (Console.AnalyzeObject, internal/dclcmd/analyze.go). Each kind of
	// analysis is a qualifier with its own syntax; a bare ANALYZE names
	// none.
	g.Bind("ANALYZE", func(r *dcl.Result) error {
		return vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, "/OBJECT, /IMAGE, /RMS_FILE, or /DISK_STRUCTURE")
	})

	// Phase 163: ANALYZE/DISK_STRUCTURE checks a mounted volume
	// (internal/dclcmd/analyzedisk.go).
	g.Bind("ANALYZE_DISK_STRUCTURE", func(r *dcl.Result) error {
		return d.Console.cmd().AnalyzeDiskStructure(dclcmd.AnalyzeDiskOptions{
			Device:           r.String("DEVICE"),
			NoOutput:         r.Negated("OUTPUT"),
			HasOutput:        r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") && r.String("OUTPUT") != "",
			OutputFile:       r.String("OUTPUT"),
			List:             r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:         r.String("LIST"),
			Repair:           r.Present("REPAIR") && !r.Negated("REPAIR"),
			Confirm:          r.Present("CONFIRM") && !r.Negated("CONFIRM"),
			Usage:            r.Present("USAGE") && !r.Negated("USAGE") && !r.Defaulted("USAGE"),
			UsageFile:        r.String("USAGE"),
			HomeBlocks:       r.Present("HOMEBLOCKS") && !r.Negated("HOMEBLOCKS"),
			ReadCheck:        r.Present("READ_CHECK") && !r.Negated("READ_CHECK"),
			RecordAttributes: r.Present("RECORD_ATTRIBUTES") && !r.Negated("RECORD_ATTRIBUTES"),
		})
	})

	// Phase 88: ANALYZE/RMS_FILE describes RMS files (Console.AnalyzeRMSFile).
	g.Bind("ANALYZE_RMS_FILE", func(r *dcl.Result) error {
		mode := anl.RMSCheck

		switch {
		case r.Present("FDL") && !r.Negated("FDL"):
			mode = anl.RMSFDL
		case r.Present("STATISTICS") && !r.Negated("STATISTICS"):
			mode = anl.RMSStatistics
		case r.Present("SUMMARY") && !r.Negated("SUMMARY"):
			mode = anl.RMSSummary
		}

		return d.Console.cmd().AnalyzeRMSFile(dclcmd.AnalyzeRMSOptions{
			Files:       r.List("FILES"),
			Host:        r.ParamPresent("FILES", "HOST"),
			Mode:        mode,
			NoOutput:    r.Negated("OUTPUT"),
			OutputFile:  r.String("OUTPUT"),
			HasOutput:   r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT"),
			CommandLine: d.Console.Line(),
		})
	})

	// docs/planning/PHASE-40 - ANALYZE IMAGE.md: ANALYZE/IMAGE describes image
	// files (Console.AnalyzeImage).
	g.Bind("ANALYZE_IMAGE", func(r *dcl.Result) error {
		return d.Console.cmd().AnalyzeImage(dclcmd.AnalyzeOptions{
			Files:       r.List("FILES"),
			Host:        r.ParamPresent("FILES", "HOST"),
			Output:      r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT"),
			OutputFile:  r.String("OUTPUT"),
			Header:      r.Present("HEADER") && !r.Negated("HEADER"),
			Fixups:      r.Present("FIXUP_SECTION") && !r.Negated("FIXUP_SECTION"),
			CommandLine: d.Console.Line(),
		})
	})

	g.Bind("ANALYZE_OBJECT", func(r *dcl.Result) error {
		selected := dclcmd.AnalyzeRecordTypes(func(name string) bool { return r.Present(name) && !r.Negated(name) })

		return d.Console.cmd().AnalyzeObject(dclcmd.AnalyzeOptions{
			Files:       r.List("FILES"),
			Host:        r.ParamPresent("FILES", "HOST"),
			Output:      r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT"),
			OutputFile:  r.String("OUTPUT"),
			Include:     r.Present("INCLUDE") && !r.Negated("INCLUDE") && !r.Defaulted("INCLUDE"),
			Modules:     nonEmpty(r.List("INCLUDE")),
			Select:      selected,
			CommandLine: d.Console.Line(),
		})
	})

	// docs/planning/PHASE-28 - MACRO32 macros.md subtask 7: LIBRARY creates,
	// changes, extracts from, and lists libraries (Console.Library,
	// internal/console/
	// library.go).
	g.Bind("LIBRARY", func(r *dcl.Result) error {
		modules := make([]string, len(r.Items("INPUTS")))
		for i, item := range r.Items("INPUTS") {
			modules[i] = item.String("MODULE")
		}

		// VMS 7.1 takes /MACRO with /OBJECT and /INSERT with /REPLACE
		// (testdata/dcl211's C12 and C13). With /INSERT and /REPLACE,
		// in either order, it replaces a module that the library has
		// (testdata/dcl211b's Q01). Which of /MACRO and /OBJECT it
		// follows no probe shows: here, the last one typed.
		kind := r.Last("MACRO", "OBJECT")

		operation := ""
		if r.Present("REPLACE") {
			operation = "REPLACE"
		}

		return d.Console.cmd().Library(dclcmd.LibraryOptions{
			Library:     r.String("LIBRARY"),
			LibraryHost: r.ParamPresent("LIBRARY", "HOST"),
			Inputs:      r.List("INPUTS"),
			InputHost:   r.ParamPresent("INPUTS", "HOST"),
			Modules:     modules,
			Create:      r.Present("CREATE") && !r.Defaulted("CREATE") && !r.Negated("CREATE"),
			CreateSizes: nonEmpty(r.List("CREATE")),
			Insert:      r.Present("INSERT") && operation != "REPLACE",
			Replace:     r.Present("REPLACE") && operation != "INSERT",
			Delete:      r.List("DELETE"),
			Extract:     r.List("EXTRACT"),
			Output:      r.String("OUTPUT"),
			List:        r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:    r.String("LIST"),
			Full:        r.Present("FULL"),
			Names:       r.Present("NAMES"),
			History:     r.Present("HISTORY"),
			Data:        r.String("DATA"),
			Width:       int(r.Int("WIDTH")),
			Only:        r.List("ONLY"),
			Macro:       r.Present("MACRO") && kind != "OBJECT",
			Object:      r.Present("OBJECT") && kind != "MACRO",
			Share:       r.Present("SHARE"),
			Text:        r.Present("TEXT"),
			Help:        r.Present("HELP"),
			NoSqueeze:   r.Present("SQUEEZE") && r.Negated("SQUEEZE"),
			Selective:   r.Present("SELECTIVE_SEARCH"),
			Log:         r.Present("LOG"),
		})
	})

	g.Bind("MACRO", func(r *dcl.Result) error {
		// /SHOW=(...) and /NOSHOW=(...) are one qualifier, negated or
		// not.
		var show, noshow []string
		if r.Negated("SHOW") {
			noshow = r.List("SHOW")
		} else {
			show = r.List("SHOW")
		}

		// /LIBRARY is positional (VMS's PROG+LIB/LIBRARY: the element is a
		// library), or with a value govax's own list of libraries, after an
		// element or after the verb (Phase 113, subtask 5).
		names := r.List("SOURCE")
		items := r.Items("SOURCE")
		sources := make([]dclcmd.MacroSource, len(names))
		libraries := withoutEmpty(r.List("LIBRARY"))

		// /UPDATE is the file's alone: after the verb it is VMS 7.1's
		// IVQLOC (testdata/sum117's M11). /LIST and /OBJECT after an
		// element are its assembly's (M04).
		if r.Present("UPDATE") {
			return vmserrors.NewSegment(vmserrors.CLI_IVQLOC, "UPDATE")
		}

		value := func(item *dcl.Result, name string) dclcmd.DifferencesValue {
			return dclcmd.DifferencesValue{
				Given: item.Present(name), Negated: item.Negated(name), Text: item.String(name),
			}
		}

		for i, name := range names {
			named := withoutEmpty(items[i].List("LIBRARY"))
			library := items[i].Present("LIBRARY") && len(named) == 0
			libraries = append(libraries, named...)
			sources[i] = dclcmd.MacroSource{
				Name: name, Joined: items[i].Joined(), Library: library,
				Update:      items[i].Present("UPDATE") && !items[i].Negated("UPDATE"),
				UpdateFiles: items[i].List("UPDATE"),
				List:        value(items[i], "LIST"),
				Object:      value(items[i], "OBJECT"),
			}
		}

		return d.Console.cmd().MacroList(sources, dclcmd.MacroOptions{
			SourceHost:  r.ParamPresent("SOURCE", "HOST"),
			Object:      r.String("OBJECT"),
			NoObject:    r.Present("OBJECT") && r.Negated("OBJECT"),
			List:        r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:    r.String("LIST"),
			Show:        show,
			NoShow:      noshow,
			Xref:        r.Present("CROSS_REFERENCE") && !r.Negated("CROSS_REFERENCE") && !r.Defaulted("CROSS_REFERENCE"),
			XrefKinds:   r.List("CROSS_REFERENCE"),
			Enable:      r.List("ENABLE"),
			Disable:     r.List("DISABLE"),
			Debug:       r.Present("DEBUG") && !r.Negated("DEBUG") && !r.Defaulted("DEBUG"),
			DebugKinds:  r.List("DEBUG"),
			NoDebug:     r.Present("DEBUG") && r.Negated("DEBUG"),
			Libraries:   libraries,
			CommandLine: d.Console.Line(),
		})
	})

	// docs/planning/PHASE-214 - message utility.md: MESSAGE compiles
	// message source files into an object module (dclcmd's message.go).
	g.Bind("MESSAGE", func(r *dcl.Result) error {
		return d.Console.cmd().Message(dclcmd.MessageOptions{
			Sources:     r.List("SOURCE"),
			SourceHost:  r.ParamPresent("SOURCE", "HOST"),
			Object:      r.String("OBJECT"),
			NoObject:    r.Present("OBJECT") && r.Negated("OBJECT"),
			List:        r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:    r.String("LIST"),
			NoSymbols:   r.Negated("SYMBOLS"),
			NoText:      r.Negated("TEXT"),
			FileName:    r.String("FILE_NAME"),
			CommandLine: d.Console.Line(),
		})
	})

	// docs/planning/PHASE-74 - FORTRAN plan.md: FORTRAN compiles FORTRAN sources
	// into object modules, through MACRO-32 assembled in memory, and MACRO-32
	// sources on request (dclcmd.Context.Fortran, internal/fortran; Phase 138).
	g.Bind("FORTRAN", func(r *dcl.Result) error {
		names := r.List("SOURCES")
		items := r.Items("SOURCES")
		sources := make([]dclcmd.FortranSource, len(names))

		for i, name := range names {
			sources[i] = dclcmd.FortranSource{Name: name, Library: items[i].Present("LIBRARY"), Joined: items[i].Joined()}
		}

		return d.Console.cmd().Fortran(dclcmd.FortranOptions{
			Sources:        sources,
			SourceHost:     r.ParamPresent("SOURCES", "HOST"),
			Macro:          r.String("MACRO"),
			MacroGiven:     r.Present("MACRO") && !r.Negated("MACRO") && !r.Defaulted("MACRO"),
			Object:         r.String("OBJECT"),
			NoObject:       r.Present("OBJECT") && r.Negated("OBJECT"),
			ExtendSource:   r.Present("EXTEND_SOURCE") && !r.Negated("EXTEND_SOURCE"),
			DLines:         r.Present("D_LINES") && !r.Negated("D_LINES"),
			NoI4:           r.Present("I4") && r.Negated("I4"),
			NoF77:          r.Present("F77") && r.Negated("F77"),
			F90:            r.Present("F90") && !r.Negated("F90"),
			F90Given:       r.Present("F90"),
			SourceForm:     r.Keyword("SOURCE_FORM"),
			Recursive:      r.Present("RECURSIVE") && !r.Negated("RECURSIVE"),
			GFloating:      r.Present("G_FLOATING") && !r.Negated("G_FLOATING"),
			Align:          nonEmpty(r.List("ALIGN")),
			AlignGiven:     r.Present("ALIGN") && !r.Negated("ALIGN") && !r.Defaulted("ALIGN"),
			NoAlign:        r.Present("ALIGN") && r.Negated("ALIGN"),
			Optimize:       !r.Negated("OPTIMIZE"),
			List:           r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:       r.String("LIST"),
			Show:           nonEmpty(r.List("SHOW")),
			ShowGiven:      r.Present("SHOW") && !r.Negated("SHOW") && !r.Defaulted("SHOW"),
			NoShow:         r.Negated("SHOW"),
			CrossReference: r.Present("CROSS_REFERENCE") && !r.Negated("CROSS_REFERENCE"),
			Check:          nonEmpty(r.List("CHECK")),
			CheckGiven:     r.Present("CHECK") && !r.Negated("CHECK") && !r.Defaulted("CHECK"),
			Warnings:       nonEmpty(r.List("WARNINGS")),
			WarningsGiven:  r.Present("WARNINGS") && !r.Negated("WARNINGS") && !r.Defaulted("WARNINGS"),
			NoWarnings:     r.Negated("WARNINGS"),
			Standard:       nonEmpty(r.List("STANDARD")),
			StandardGiven:  r.Present("STANDARD") && !r.Negated("STANDARD") && !r.Defaulted("STANDARD"),
			Debug:          nonEmpty(r.List("DEBUG")),
			DebugGiven:     r.Present("DEBUG") && !r.Negated("DEBUG") && !r.Defaulted("DEBUG"),
			Continuations: dclcmd.FortranContinuations{
				Given: r.Present("CONTINUATIONS"),
				Lines: r.Int("CONTINUATIONS"),
			},
			ModuleDir:   r.String("MODULE"),
			ModulePath:  nonEmpty(r.List("MODULE_PATH")),
			CommandLine: d.Console.Line(),
		})
	})

	// docs/planning/PHASE-119 - PLI support.md: PLI compiles PL/I sources
	// into MACRO-32 sources (dclcmd.Context.PLI, internal/pli).
	g.Bind("PLI", func(r *dcl.Result) error {
		names := r.List("SOURCES")
		items := r.Items("SOURCES")
		sources := make([]dclcmd.FortranSource, len(names))

		for i, name := range names {
			sources[i] = dclcmd.FortranSource{Name: name, Library: items[i].Present("LIBRARY"), Joined: items[i].Joined()}
		}

		return d.Console.cmd().PLI(dclcmd.PLIOptions{
			Sources:     sources,
			SourceHost:  r.ParamPresent("SOURCES", "HOST"),
			Macro:       r.String("MACRO"),
			MacroGiven:  r.Present("MACRO") && !r.Negated("MACRO") && !r.Defaulted("MACRO"),
			Object:      r.String("OBJECT"),
			NoObject:    r.Present("OBJECT") && r.Negated("OBJECT"),
			CommandLine: d.Console.Line(),
			Variant:     r.String("VARIANT"),
			GFloat:      r.Present("G_FLOAT") && !r.Negated("G_FLOAT"),
			Optimize:    !r.Negated("OPTIMIZE"),
			List:        r.Present("LIST") && !r.Negated("LIST") && !r.Defaulted("LIST"),
			ListFile:    r.String("LIST"),
			NoList:      r.Present("LIST") && r.Negated("LIST"),
			Show:        nonEmpty(r.List("SHOW")),
			ShowGiven:   r.Present("SHOW") && !r.Negated("SHOW") && !r.Defaulted("SHOW"),
			NoShow:      r.Negated("SHOW"),
			CrossReference: r.Present("CROSS_REFERENCE") && !r.Negated("CROSS_REFERENCE") &&
				!r.Defaulted("CROSS_REFERENCE"),
			Check:            nonEmpty(r.List("CHECK")),
			CheckGiven:       r.Present("CHECK") && !r.Negated("CHECK") && !r.Defaulted("CHECK"),
			NoWarnings:       r.Negated("WARNINGS"),
			ErrorLimit:       r.String("ERROR_LIMIT"),
			NoErrorLimit:     r.Negated("ERROR_LIMIT"),
			MachineCode:      r.String("MACHINE_CODE"),
			MachineCodeGiven: r.Present("MACHINE_CODE") && !r.Negated("MACHINE_CODE") && !r.Defaulted("MACHINE_CODE"),
			Debug:            nonEmpty(r.List("DEBUG")),
			DebugGiven:       r.Present("DEBUG") && !r.Negated("DEBUG") && !r.Defaulted("DEBUG"),
		})
	})
}

// nonEmpty drops empty strings from a list: a list qualifier given
// without a value (/INCLUDE) has its empty default.
func nonEmpty(list []string) []string {
	var out []string

	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}

	return out
}

// DispatchConsole parses and executes one console command line -- DCL
// symbols and the console grammar -- whatever mode the front end is in
// (Interpreter.DispatchConsole).
func (d *Dispatcher) DispatchConsole(line string) error {
	return d.Console.Interpreter.DispatchConsole(line)
}

// securityOptions reads SET SECURITY's qualifiers (and those of SET ACL,
// a subset) from r, for the files named, with the file selection
// qualifiers it takes.
func securityOptions(r *dcl.Result, form dclcmd.SecurityForm, files []string) (dclcmd.SecurityOptions, error) {
	scope := verbScope(r)
	scope.noBackupDate = form == dclcmd.FormFile

	selection, err := selectionQualifiers(scope, rms.DateCreated)
	if err != nil {
		return dclcmd.SecurityOptions{}, err
	}

	opts := dclcmd.SecurityOptions{
		Form:            form,
		Files:           files,
		Protection:      nonEmpty(r.List("PROTECTION")),
		HasProtection:   r.Present("PROTECTION"),
		Owner:           r.String("OWNER"),
		HasOwner:        r.Present("OWNER"),
		Default:         r.Present("DEFAULT"),
		ACL:             r.String("ACL"),
		HasACL:          given(r, "ACL"),
		After:           r.String("AFTER"),
		Replace:         r.String("REPLACE"),
		Delete:          r.String("DELETE"),
		HasDelete:       given(r, "DELETE"),
		Log:             r.Present("LOG") && !r.Negated("LOG"),
		Selection:       selection,
		Expiration:      r.String("EXPIRATION_DATE"),
		HasExpiration:   r.Present("EXPIRATION_DATE") && !r.Negated("EXPIRATION_DATE"),
		NoExpiration:    r.Negated("EXPIRATION_DATE"),
		VersionLimit:    r.String("VERSION_LIMIT"),
		HasVersionLimit: r.Present("VERSION_LIMIT") && !r.Defaulted("VERSION_LIMIT"),
		Class:           r.String("CLASS"),
	}

	// SET FILE/[NO]ERASE_ON_DELETE (Phase 194).
	opts.HasEraseOnDelete = r.Present("ERASE_ON_DELETE")
	opts.EraseOnDelete = !r.Negated("ERASE_ON_DELETE")

	// SET FILE/ATTRIBUTES' keywords and their values (Phase 196).
	opts.Attributes = r.KeywordValues("ATTRIBUTES")

	for _, item := range r.List("LIKE") {
		if key, file, ok := strings.Cut(item, "="); ok && strings.HasPrefix("NAME", strings.ToUpper(key)) {
			opts.Like = file
		}
	}

	opts.CopyAttributes = r.List("COPY_ATTRIBUTE")

	// /PROFILE=TEMPLATE[=name]: a security class's template (Phase 192).
	for _, item := range r.List("PROFILE") {
		key, name, _ := strings.Cut(item, "=")
		if key != "" && strings.HasPrefix("TEMPLATE", strings.ToUpper(key)) {
			opts.Template, opts.HasProfile = name, true
		}
	}

	return opts, nil
}

// given reports whether the qualifier name was on the command line: one
// whose value is optional has a grammar default, so is present (but
// defaulted) when it wasn't.
// queueOptions reads a queue's attribute qualifiers, those the command
// line gave, for INITIALIZE/QUEUE, START/QUEUE, and SET QUEUE.
func queueOptions(r *dcl.Result) dclcmd.QueueOptions {
	var opts dclcmd.QueueOptions

	for _, name := range dclcmd.QueueAttributeQualifiers {
		if !r.Present(name) {
			continue
		}

		q := dclcmd.QueueQualifier{Name: name, Negated: r.Negated(name), Value: r.String(name), List: nonEmpty(r.List(name))}

		switch name {
		case "JOB_LIMIT", "BASE_PRIORITY", "WSDEFAULT", "WSQUOTA", "WSEXTENT":
			if !q.Negated {
				q.Value = strconv.FormatInt(r.Int(name), 10)
			}
		}

		opts.Attributes = append(opts.Attributes, q)
	}

	return opts
}

// formQualifiers reads DEFINE/FORM's qualifiers the command line gave.
func formQualifiers(r *dcl.Result) []dclcmd.QueueQualifier {
	var quals []dclcmd.QueueQualifier

	for _, name := range dclcmd.FormQualifiers {
		if !r.Present(name) {
			continue
		}

		q := dclcmd.QueueQualifier{Name: name, Negated: r.Negated(name), Value: r.String(name), List: nonEmpty(r.List(name))}

		switch name {
		case "LENGTH", "WIDTH":
			q.Value = strconv.FormatInt(r.Int(name), 10)
		}

		quals = append(quals, q)
	}

	return quals
}

// submitOptions reads SUBMIT's parameters and qualifiers, with the file
// selection qualifiers; two date kinds are its error.
func submitOptions(r *dcl.Result) (dclcmd.SubmitOptions, error) {
	// /LOG_FILE and /PRINTER may be given without a value (VMS's default
	// log, and SYS$PRINT): the grammar's default value, which isn't the
	// qualifier given when the command line leaves it out.
	present := func(name string) bool { return r.Present(name) && !r.Negated(name) && !r.Defaulted(name) }
	negated := func(name string) bool { return r.Present(name) && r.Negated(name) }

	o := dclcmd.SubmitOptions{
		Files:      nonEmpty(r.List("FILES")),
		Queue:      r.String("QUEUE"),
		After:      r.String("AFTER"),
		User:       r.String("USER"),
		Parameters: r.List("PARAMETERS"),
		Hold:       present("HOLD"),
		LogFile:    r.String("LOG_FILE"),
		LogGiven:   present("LOG_FILE"),
		NoLog:      negated("LOG_FILE"),
		Name:       r.String("NAME"),
		Keep:       present("KEEP"),
		NoKeep:     negated("KEEP"),
		Printer:    r.String("PRINTER"),
		PrinterSet: present("PRINTER"),
		NoPrinter:  negated("PRINTER"),
		Notify:     present("NOTIFY"),
		CPUTime:    r.String("CPUTIME"),
		CPUGiven:   present("CPUTIME"),
		Restart:    present("RESTART"),
		Retain:     r.String("RETAIN"),
		NoRetain:   negated("RETAIN"),
		Note:       r.String("NOTE"),
		NoIdent:    negated("IDENTIFY"),
		Delete:     present("DELETE"),
	}

	if present("RETAIN") && o.Retain == "" {
		o.Retain = "ALWAYS"
	}

	if present("PRIORITY") {
		o.Priority, o.PriorityGiven = int(r.Int("PRIORITY")), true
	}

	for name, field := range map[string]*int{"WSDEFAULT": &o.WSDefault, "WSQUOTA": &o.WSQuota, "WSEXTENT": &o.WSExtent} {
		if present(name) {
			*field = int(r.Int(name))
		}
	}

	var err error

	o.Selection, err = selectionQualifiers(verbScope(r), rms.DateCreated)

	return o, err
}

// printQualifier reads one of PRINT's or SET ENTRY's print qualifiers from
// r, the whole command's or one file's; ok is false when present says it
// wasn't given.
func printQualifier(name string, present func(string) bool, r *dcl.Result) (dclcmd.QueueQualifier, bool) {
	if !present(name) {
		return dclcmd.QueueQualifier{}, false
	}

	// A keyword's value (/BURST=ONE) is its keyword, not a string.
	value := r.String(name)
	if value == "" {
		value = r.Keyword(name)
	}

	q := dclcmd.QueueQualifier{Name: name, Negated: r.Negated(name), Value: value, List: nonEmpty(r.List(name))}

	switch name {
	case "COPIES", "JOB_COUNT":
		if !q.Negated {
			q.Value = strconv.FormatInt(r.Int(name), 10)
		}
	case "PAGES":
		// /PAGES=(3,"") keeps its empty last page: "to the end".
		q.List = r.List(name)
	case "RETAIN":
		if !q.Negated && q.Value == "" {
			q.Value = "ALWAYS"
		}
	}

	return q, true
}

// printOptions reads PRINT's parameters and qualifiers: each file with
// its own file options, the options given for the whole command, and the
// file selection qualifiers.
func printOptions(r *dcl.Result) (dclcmd.PrintOptions, error) {
	present := func(name string) bool { return r.Present(name) && !r.Negated(name) && !r.Defaulted(name) }
	negated := func(name string) bool { return r.Present(name) && r.Negated(name) }

	o := dclcmd.PrintOptions{
		Files:      nonEmpty(r.List("FILES")),
		Queue:      r.String("QUEUE"),
		After:      r.String("AFTER"),
		User:       r.String("USER"),
		Parameters: r.List("PARAMETERS"),
		Hold:       present("HOLD"),
		Name:       r.String("NAME"),
		Notify:     present("NOTIFY"),
		Note:       r.String("NOTE"),
		NoIdent:    negated("IDENTIFY"),
	}

	if o.Queue == "" {
		o.Queue = r.String("DEVICE")
	}

	if present("PRIORITY") {
		o.Priority, o.PriorityGiven = int(r.Int("PRIORITY")), true
	}

	given := func(name string) bool { return r.Present(name) && !r.Defaulted(name) }

	for _, name := range append(slices.Clone(dclcmd.PrintFileQualifiers), dclcmd.PrintJobQualifiers...) {
		if q, ok := printQualifier(name, given, r); ok {
			o.Options = append(o.Options, q)
		}
	}

	for _, item := range r.Items("FILES") {
		var quals []dclcmd.QueueQualifier

		for _, name := range dclcmd.PrintFileQualifiers {
			if q, ok := printQualifier(name, item.Present, item); ok {
				quals = append(quals, q)
			}
		}

		o.FileQuals = append(o.FileQuals, quals)
	}

	var err error

	o.Selection, err = selectionQualifiers(verbScope(r), rms.DateCreated)

	return o, err
}

// entryOptions reads SET ENTRY's qualifiers.
func entryOptions(r *dcl.Result) dclcmd.EntryOptions {
	present := func(name string) bool { return r.Present(name) && !r.Negated(name) }

	// /HOLD and /RELEASE together: VMS 7.1 takes the two, and the job
	// is held, whichever was typed last and whether it was held before
	// or not (testdata/dcl211b's Q02).
	o := dclcmd.EntryOptions{
		Hold:            present("HOLD"),
		Release:         present("RELEASE") && !present("HOLD"),
		After:           r.String("AFTER"),
		NoAfter:         r.Present("AFTER") && r.Negated("AFTER"),
		Parameters:      r.List("PARAMETERS"),
		ParametersGiven: present("PARAMETERS"),
		Name:            r.String("NAME"),
		Note:            r.String("NOTE"),
		NoteGiven:       r.Present("NOTE"),
		LogFile:         r.String("LOG_FILE"),
		LogGiven:        present("LOG_FILE"),
		CPUTime:         r.String("CPUTIME"),
		CPUGiven:        present("CPUTIME"),
		Requeue:         r.String("REQUEUE"),
	}

	if present("PRIORITY") {
		o.Priority, o.PriorityGiven = int(r.Int("PRIORITY")), true
	}

	for _, name := range append(slices.Clone(dclcmd.PrintFileQualifiers), dclcmd.PrintJobQualifiers...) {
		if q, ok := printQualifier(name, r.Present, r); ok {
			o.Print = append(o.Print, q)
		}
	}

	return o
}

func given(r *dcl.Result, name string) bool { return r.Present(name) && !r.Defaulted(name) }

// withoutEmpty is list without its empty values: a list qualifier given with no
// value has one.
func withoutEmpty(list []string) []string {
	var out []string

	for _, v := range list {
		if v != "" {
			out = append(out, v)
		}
	}

	return out
}

// utilityStatus is err, a VMS utility's result: one that succeeded
// leaves $STATUS normal, the utility's SS$_NORMAL, as VMS 7.1's DELETE,
// PURGE, COPY, RENAME, SET FILE, SET SECURITY, and SHOW SECURITY did
// (testdata/sel139: their F$MESSAGE was %SYSTEM-S-NORMAL), not DCL's own
// CLI$_NORMAL: each command's own, the message bit set for TYPE,
// DELETE, PURGE, SET FILE, SET DIRECTORY, and SUBMIT, as VMS 7.1 left them
// (testdata/sel139's round 2, docs/planning/PHASE-139 - file selection
// qualifiers.md's C.5).
//
// A command that succeeded with a status of its own (SET FILE/PROTECTION/
// LOG's SET-I-PROTECTED, RENAME's NOFILES) returns it as a condition of
// success severity, its message shown: that is $STATUS, and no failure.
func (d *Dispatcher) utilityStatus(err error, normal uint32) error {
	var cond vmserrors.ConditionError

	switch {
	case err == nil:
		d.Console.SetCommandStatus(normal, nil)
	case errors.As(err, &cond) && cond.Status&1 == 1:
		d.Console.SetCommandStatus(cond.Status, nil)

		return nil
	}

	return err
}

// splitValueList is a qualifier's value, "(A,B)" or "A", as its items:
// a list given in parentheses reaches a handler as one item.
func splitValueList(value string) []string {
	var items []string

	for _, item := range strings.Split(strings.Trim(value, "()"), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}

// initializeOptions are INITIALIZE device label's qualifiers, a tape's
// (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 2) and a
// disk's (docs/planning/PHASE-202 - image and incremental backup.md,
// subtask 16).
func initializeOptions(r *dcl.Result) (dclcmd.InitializeOptions, error) {
	asserted := func(name string) bool { return r.Present(name) && !r.Negated(name) }

	o := dclcmd.InitializeOptions{
		Erase:       asserted("ERASE"),
		Interchange: asserted("INTERCHANGE"),
	}

	if asserted("DENSITY") {
		text := r.String("DENSITY")

		switch density, ok := dclcmd.ParseTapeDensity(text); {
		case ok && !strings.EqualFold(strings.TrimSpace(text), "DEFAULT"):
			o.Density, o.HasDensity = density, true
		case dclcmd.IsDiskDensity(text):
			o.Disk.Density = strings.ToUpper(strings.TrimSpace(text))
		default:
			return o, vmserrors.New(vmserrors.SS_BADPARAM)
		}
	}

	if err := diskInitializeOptions(r, &o.Disk); err != nil {
		return o, err
	}

	if asserted("LABEL") {
		o.Label = r.List("LABEL")
	}

	if asserted("OVERRIDE") {
		o.Override = r.List("OVERRIDE")
	}

	if asserted("OWNER_UIC") {
		uic, err := security.ParseUIC(r.String("OWNER_UIC"), nil)
		if err != nil {
			return o, vmserrors.New(vmserrors.SS_BADPARAM)
		}

		o.Owner, o.HasOwner = uint32(uic), true
	}

	if asserted("PROTECTION") {
		o.Protection, o.HasProtection = strings.Join(r.List("PROTECTION"), ","), true
	}

	return o, nil
}

// diskInitializeOptions reads INITIALIZE's disk qualifiers into d
// (dclcmd/initdisk.go). A negative count is %SYSTEM-F-BADPARAM.
func diskInitializeOptions(r *dcl.Result, d *dclcmd.DiskInitializeOptions) error {
	asserted := func(name string) bool { return r.Present(name) && !r.Negated(name) }

	counts := []struct {
		name  string
		value *uint32
		has   *bool
	}{
		{"CLUSTER_SIZE", &d.ClusterSize, nil},
		{"DIRECTORIES", &d.Directories, nil},
		{"EXTENSION", &d.Extension, &d.HasExtension},
		{"HEADERS", &d.Headers, nil},
		{"MAXIMUM_FILES", &d.MaxFiles, &d.HasMaxFiles},
		{"WINDOWS", &d.Windows, nil},
		{"STRUCTURE", &d.Structure, &d.HasStructure},
	}

	for _, q := range counts {
		if !asserted(q.name) {
			continue
		}

		n := r.Int(q.name)
		if n < 0 || n > 1<<32-1 {
			return vmserrors.New(vmserrors.SS_BADPARAM)
		}

		*q.value = uint32(n)
		if q.has != nil {
			*q.has = true
		}
	}

	if asserted("FILE_PROTECTION") {
		d.FileProtection, d.HasFileProtection = strings.Join(r.List("FILE_PROTECTION"), ","), true
	}

	d.Group = asserted("GROUP")
	d.System = asserted("SYSTEM")
	d.NoShare = r.Present("SHARE") && r.Negated("SHARE")
	d.NoHighWater = r.Present("HIGHWATER") && r.Negated("HIGHWATER")
	d.BadBlocks = asserted("BADBLOCKS")

	if asserted("DATA_CHECK") {
		d.DataCheck, d.HasDataCheck = r.List("DATA_CHECK"), true
	}

	if asserted("INDEX") {
		d.Index = r.String("INDEX")
	}

	if asserted("USER_NAME") {
		d.UserName, d.HasUserName = r.String("USER_NAME"), true
	}

	return nil
}

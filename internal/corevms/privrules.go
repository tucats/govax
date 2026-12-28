package corevms

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// The privilege gate and its rules (docs/planning/PHASE-94 -
// privileges.md, Decisions 1 and 2).
//
// # One gate
//
// Every operation VMS guards with a privilege is described here by a
// PrivilegeRule: what the operation is, which privileges it needs (all
// of them, or any one), which caller modes need none, and the status a
// refusal returns. A service that guards an operation names its rule and
// asks the gate:
//
//	if st := env.requirePrivilege(ruleDelmbx); st != 0 {
//		return st, nil
//	}
//
// requirePrivilege answers 0 or the rule's status; holdsPrivilege answers
// true or false, for the services whose answer to a missing privilege
// isn't a failure (a priority quietly lowered, a privilege mask cut to
// the caller's). Both read the process's current privileges (CURPRIV),
// at the moment of the call, so a privilege turned off counts at once,
// and both trace the check under SET DEBUG PRIVILEGES.
//
// Nothing else in govax reads CURPRIV to decide whether an operation is
// allowed: TestNoUncheckedPrivileges fails on a file that does, but for
// a named list of the places that manage the masks (and $SETPRV, image
// rundown, $CREPRC's copying, SHOW PROCESS/PRIVILEGES, a protection
// check's credentials) rather than check them.
//
// # The table
//
// The rules are package variables, each made by newRule, which also adds
// it to privilegeRules. serviceRules says, for every system service
// govax registers, which rules it can ask the gate about, or that it
// asks about none; TestEveryServiceHasPrivilegeRules fails on a service
// that isn't there, so a new service must decide, and
// TestEveryPrivilegeRuleUsed fails on a rule no check names. The phase
// doc's table of rules (A.5) is PrivilegeRuleTable's output.

// exemption says which caller modes a rule lets through without the
// privilege: VMS's rule for a few services, that a caller already in an
// inner mode needs no privilege for what it could do anyway.
type exemption int

const (
	// The zero value: every mode needs the privilege.
	_ exemption = iota

	// exemptKernel: a kernel-mode caller needs none.
	exemptKernel

	// exemptInner: a kernel- or executive-mode caller needs none.
	exemptInner
)

// exempts reports whether a caller in mode needs no privilege.
func (e exemption) exempts(mode registers.AccessMode) bool {
	switch e {
	case exemptKernel:
		return mode == registers.Kernel
	case exemptInner:
		return mode <= registers.Executive
	}

	return false
}

// String names the exemption for PrivilegeRuleTable.
func (e exemption) String() string {
	switch e {
	case exemptKernel:
		return "kernel"
	case exemptInner:
		return "kernel, executive"
	}

	return "none"
}

// PrivilegeRule is one guarded operation.
type PrivilegeRule struct {
	// Name says what the operation is: a service and what it does
	// ("$CREMBX permanent"), or an operation several services share
	// ("logical name: write the system table").
	Name string

	// Privileges are the privileges' names, as $PRVDEF has them
	// (PRV$V_name). Mask is their bits.
	Privileges []string
	Mask       uint64

	// Any is true when one of the privileges is enough; otherwise
	// every one is needed.
	Any bool

	// Exempt is the caller modes that need none.
	Exempt exemption

	// Status is what requirePrivilege returns for a refusal:
	// SS$_NOPRIV unless VMS says otherwise.
	Status uint32

	// Source is where the rule comes from: the manual, the probe's
	// cases (testdata/priv94), or both.
	Source string
}

// privilegeRules is every rule, in the order they're made.
var privilegeRules []*PrivilegeRule

// ruleOption sets one of a rule's optional fields.
type ruleOption func(*PrivilegeRule)

// anyOf makes a rule satisfied by any one of its privileges.
func anyOf(r *PrivilegeRule) { r.Any = true }

// exempt sets the caller modes that need no privilege.
func exempt(e exemption) ruleOption { return func(r *PrivilegeRule) { r.Exempt = e } }

// refusedWith sets the status of a refusal, by its SS$_ name.
func refusedWith(name string) ruleOption {
	return func(r *PrivilegeRule) { r.Status = vmsdef.Symbols[name] }
}

// newRule makes the rule called name, needing privileges (a list of
// $PRVDEF names, separated by blanks), and adds it to privilegeRules.
// A name $PRVDEF doesn't have panics, so a misspelling fails at once.
func newRule(name, privileges, source string, options ...ruleOption) *PrivilegeRule {
	r := &PrivilegeRule{Name: name, Privileges: strings.Fields(privileges), Status: ssNoPriv, Source: source}

	for _, p := range r.Privileges {
		r.Mask |= privilegeBit(p)
	}

	for _, o := range options {
		o(r)
	}

	privilegeRules = append(privilegeRules, r)

	return r
}

// The rules. Sources: "SSRM" is the VMS 5.0 System Services Reference
// Manual's entry for the service; "probe n" is testdata/priv94's case n
// (round 1's priv94.mar, or "round 2" priv94b.mar), whose answers the
// phase doc's A.4 gives. The rules follow the probe since subtasks 4 and
// 5 (TestPriv94Oracle holds them to it). Where an object's protection
// can grant an operation too (a logical name table, a mailbox), the
// protection is asked first, and the rule is only the privilege that
// overrides it: SYSPRV's part is the protection's (lnmTableAccess).
var (
	// Logical names ($CRELNM, $DELLNM, $CRELNT, $CRELOG, $DELLOG,
	// LIB$SET_LOGICAL, LIB$DELETE_LOGICAL).
	ruleLnmSystemTable = newRule("logical name: write the system table past its protection", "SYSNAM",
		"SSRM $CRELNM; probe 4 to 7")
	ruleLnmGroupTable = newRule("logical name: write the group table past its protection", "GRPNAM",
		"SSRM $CRELNM; probe 8 to 11")
	ruleLnmInnerMode = newRule("logical name: a mode inner to the caller's", "SYSNAM",
		"SSRM $CRELNM (the mode is maximized); probe 22 to 24")

	// Mailboxes.
	ruleCrembxTemporary = newRule("$CREMBX temporary", "TMPMBX", "SSRM $CREMBX; probe 80, 81")
	ruleCrembxPermanent = newRule("$CREMBX permanent", "PRMMBX", "SSRM $CREMBX; probe 83, 84")
	ruleDelmbx          = newRule("$DELMBX", "PRMMBX", "SSRM $DELMBX; probe 88 to 91", exempt(exemptKernel))
	ruleMailboxSetProt  = newRule("mailbox IO$_SETPROTECTION, not the owner", "BYPASS SYSPRV",
		"probe 92 to 97", anyOf)

	// Common event flag clusters.
	ruleAscefcPermanent = newRule("$ASCEFC permanent", "PRMCEB", "SSRM $ASCEFC; probe 99, 100")
	ruleDlcefcOthers    = newRule("$DLCEFC another creator's cluster", "PRMCEB", "SSRM $DLCEFC; probe 103 to 105")

	// Global sections.
	ruleCrmpscSystem    = newRule("$CRMPSC system section", "SYSGBL", "SSRM $CRMPSC; probe 106 to 113")
	ruleCrmpscPermanent = newRule("$CRMPSC permanent section", "PRMGBL", "SSRM $CRMPSC; probe 106 to 113")
	ruleDgblscSystem    = newRule("$DGBLSC system section", "SYSGBL", "SSRM $DGBLSC; probe 117 to 122")
	ruleDgblscPermanent = newRule("$DGBLSC permanent section", "PRMGBL", "SSRM $DGBLSC; probe 117 to 122")

	// Locks.
	ruleEnqSystem = newRule("$ENQ system-wide resource", "SYSLCK", "SSRM $ENQ; probe 124 to 127",
		exempt(exemptInner), refusedWith("SS$_NOSYSLCK"))
	ruleGetlkiSystem = newRule("$GETLKI system-wide lock", "SYSLCK", "SSRM $GETLKI",
		exempt(exemptInner), refusedWith("SS$_NOSYSLCK"))
	ruleGetlkiOtherGroup = newRule("$GETLKI another group's lock", "WORLD", "SSRM $GETLKI",
		refusedWith("SS$_NOWORLD"))

	// Other processes ($WAKE, $SCHDWK, $CANWAK, $SUSPND, $RESUME,
	// $SETPRI, $SETPRN... any service that reaches another process).
	ruleProcessInGroup = newRule("another process in the group", "GROUP WORLD",
		"SSRM $DELPRC and the rest; probe 128 to 202", anyOf)
	ruleProcessOtherGroup = newRule("a process in another group", "WORLD",
		"SSRM $DELPRC and the rest; probe 128 to 202")
	ruleSetpriAbove = newRule("$SETPRI above the authorized priority", "ALTPRI",
		"SSRM $SETPRI; probe 149, 150, 179, 186, 187")

	// Creating processes.
	ruleCreprcOtherUIC = newRule("$CREPRC detached with another UIC", "DETACH CMKRNL",
		"SSRM $CREPRC; probe 212 to 219, 226, 227", anyOf)
	ruleCreprcBatchNetwork = newRule("$CREPRC batch or network process", "DETACH CMKRNL",
		"SSRM $CREPRC", anyOf)
	ruleCreprcNetwork     = newRule("$CREPRC network process", "NETMBX", "SSRM $CREPRC")
	ruleCreprcPSWAPM      = newRule("$CREPRC PRC$M_PSWAPM", "PSWAPM", "SSRM $CREPRC; probe 220, 221")
	ruleCreprcNOACNT      = newRule("$CREPRC PRC$M_NOACNT", "ACNT", "SSRM $CREPRC; probe 222, 223")
	ruleCreprcIndependent = newRule("$CREPRC detached quotas of its own", "DETACH CMKRNL",
		"SSRM $CREPRC; DCL Dictionary RUN (Process); run174 Q01, Q02", anyOf)
	ruleCreprcMaxDetach = newRule("$CREPRC detached past the user's MAXDETACH", "DETACH CMKRNL",
		"DCL Dictionary RUN (Process); run174 T06", anyOf)
	ruleCreprcTrusted = newRule("$CREPRC PRC$M_TCB", "DETACH",
		"VSI $CREPRC; run174 T04")
	ruleCreprcPrivileges = newRule("$CREPRC privileges beyond the creator's", "SETPRV",
		"SSRM $CREPRC; probe 207 to 211")
	ruleCreprcHigherPriority = newRule("$CREPRC base priority above the creator's", "ALTPRI",
		"SSRM $CREPRC; probe 224, 225")

	// Privileges.
	ruleSetprvUnauthorized = newRule("$SETPRV a privilege not authorized", "SETPRV",
		"SSRM $SETPRV; probe 229 to 241", exempt(exemptInner), refusedWith("SS$_NOTALLPRIV"))

	// Change mode.
	ruleCmkrnl = newRule("$CMKRNL", "CMKRNL", "SSRM $CMKRNL; probe 284 to 289", exempt(exemptInner))
	ruleCmexec = newRule("$CMEXEC", "CMEXEC CMKRNL", "SSRM $CMEXEC; probe 284 to 289", anyOf, exempt(exemptInner))

	// Pages.
	ruleLckpag = newRule("$LCKPAG", "PSWAPM", "SSRM $LCKPAG; probe 262 to 264")
	ruleSetswm = newRule("$SETSWM", "PSWAPM", "SSRM $SETSWM; probe 268 to 270")

	// Operators and terminals.
	ruleSndoprOperator = newRule("$SNDOPR an operator's function", "OPER", "SSRM $SNDOPR; probe 247 to 252")
	ruleBrkthruUser    = newRule("$BRKTHRU to another user", "OPER", "probe 257 to 260",
		refusedWith("SS$_NOOPER"))
	ruleBrkthruAll = newRule("$BRKTHRU to every terminal or user", "OPER", "SSRM $BRKTHRU; probe 253 to 256, 261",
		refusedWith("SS$_NOOPER"))
	// REPLY's broadcast: OPER, for every target, the sender's own user
	// and terminal too (docs/planning/PHASE-150 - operators and users.md,
	// the probe's B06).
	ruleReplyBroadcast = newRule("REPLY's broadcast", "OPER", "testdata/opr150's B06",
		refusedWith("SS$_NOOPER"))
	ruleReplyOperator = newRule("REPLY's operator functions", "OPER", "DCL Dictionary REPLY; testdata/opr150's B06",
		refusedWith("SS$_NOOPER"))
	ruleSetLogins = newRule("SET LOGINS/INTERACTIVE=n", "OPER", "DCL Dictionary SET LOGINS; testdata/opr150's B06",
		refusedWith("SS$_NOOPER"))
	ruleReplySecurity   = newRule("REPLY/ENABLE=SECURITY", "SECURITY", "DCL Dictionary REPLY; testdata/opr150's O04")
	ruleReplyBlankTape  = newRule("REPLY/BLANK_TAPE", "VOLPRO", "DCL Dictionary REPLY; testdata/rms200b's X03")
	ruleTerminalSetChar = newRule("terminal IO$_SETCHAR", "LOG_IO PHY_IO", "I/O User's Reference; probe 278 to 283",
		anyOf)

	// The intrusion database (docs/planning/PHASE-184 - web terminal
	// milestone.md, Decision 2): SHOW INTRUSION needs SECURITY, and
	// DELETE/INTRUSION_RECORD CMKRNL and SECURITY (the DCL Dictionary).
	// Without SECURITY, VMS 7.1 refused both as SS$_NOSECURITY
	// (testdata/fit184's I02); without CMKRNL alone is unconfirmed,
	// refused as SS$_NOPRIV.
	ruleShowIntrusion = newRule("SHOW INTRUSION", "SECURITY", "DCL Dictionary SHOW INTRUSION; testdata/fit184's I02",
		refusedWith("SS$_NOSECURITY"))
	ruleDeleteIntrusion = newRule("DELETE/INTRUSION_RECORD", "SECURITY",
		"DCL Dictionary DELETE/INTRUSION_RECORD; testdata/fit184's I02", refusedWith("SS$_NOSECURITY"))
	ruleDeleteIntrusionKernel = newRule("DELETE/INTRUSION_RECORD's CMKRNL", "CMKRNL",
		"DCL Dictionary DELETE/INTRUSION_RECORD")

	// SET UIC: CMKRNL (the DCL Dictionary of VMS 7.3-1 lists the
	// command as obsolete; VMS 7.1 has it, testdata/ans199's S02).
	ruleSetUIC = newRule("SET UIC", "CMKRNL", "DCL Dictionary, obsolete commands; testdata/ans199")

	// SET PRINTER: OPER (the DCL Dictionary; refused as SS$_NOPRIV,
	// unconfirmed: docs/planning/PHASE-161 - print queues.md, subtask 6).
	ruleSetPrinter = newRule("SET PRINTER", "OPER", "DCL Dictionary SET PRINTER")

	// Disk I/O.
	ruleDiskLogical  = newRule("disk logical block I/O", "LOG_IO PHY_IO", "I/O User's Reference; probe 271 to 273, 277", anyOf)
	ruleDiskPhysical = newRule("disk physical block I/O", "PHY_IO", "I/O User's Reference; probe 274 to 276")

	// Tape I/O (docs/planning/PHASE-198 - magtape driver.md): a tape's
	// logical functions need LOG_IO or PHY_IO unless it is mounted
	// foreign, and its physical ones PHY_IO (the I/O User's Reference
	// Manual, 3.3 and 3.3.9), or LOG_IO on a tape mounted foreign, as
	// VMS 7.1 allowed them (testdata/drv198's X01).
	ruleTapeLogical         = newRule("tape logical I/O", "LOG_IO PHY_IO", "I/O User's Reference, 3.3", anyOf)
	ruleTapePhysical        = newRule("tape physical I/O", "PHY_IO", "I/O User's Reference, 3.3")
	ruleTapePhysicalForeign = newRule("tape physical I/O, mounted foreign", "PHY_IO LOG_IO",
		"testdata/drv198's X01", anyOf)

	// SET AUDIT and SHOW AUDIT: SECURITY, refused SS$_NOSECURITY
	// (testdata/dev192's H07).
	ruleAudit = newRule("SET AUDIT and SHOW AUDIT", "SECURITY", "DCL Dictionary SET AUDIT; testdata/dev192's H07",
		refusedWith("SS$_NOSECURITY"))

	// A terminal's physical reads and writes: VMS 7.1 refused them to a
	// process without PHY_IO whatever the terminal's profile
	// (docs/planning/PHASE-192 - device security.md, Decision 6).
	ruleTerminalPhysical = newRule("terminal physical I/O", "PHY_IO", "testdata/dev192's C01")

	// govax's own volume commands (Decision 10, the review's question 4):
	// MOUNT/SYSTEM makes a volume known to every process, and
	// MOUNT/GROUP to a UIC group's, as on VMS; a shared or private mount
	// (MOUNT/SHARE, plain MOUNT in a multiuser system) needs no privilege
	// (docs/planning/PHASE-148 - volumes among users.md, Decision 3).
	// DISMOUNT of a system or group volume makes it unknown to every
	// process, or the group's, and needs what mounting it did; leaving a
	// shared or private volume needs nothing.
	// INITIALIZE/CONTAINER of a container that exists writes over
	// another's volume, as INITIALIZE does without VOLPRO on VMS. Making a
	// new container needs nothing.
	ruleMountSystem = newRule("MOUNT/SYSTEM a volume for every process", "SYSNAM", "DCL Dictionary MOUNT/SYSTEM; the review, 4")
	ruleMountGroup  = newRule("MOUNT/GROUP a volume for a UIC group", "GRPNAM", "DCL Dictionary MOUNT/GROUP; Phase 148, Decision 3")

	// MOUNT/OVERRIDE's ACCESSIBILITY, EXPIRATION, LOCK, SECURITY, and
	// SHADOW_MEMBERSHIP, and /QUOTA of a volume others share, need VOLPRO
	// unless the process owns the volume, which MOUNT checks first
	// (docs/planning/PHASE-191 - containers and devices.md, Decisions 4
	// and 7).
	ruleMountOverride = newRule("MOUNT/OVERRIDE or /QUOTA of a volume not owned", "VOLPRO", "DCL Dictionary MOUNT; Phase 191, Decisions 4 and 7")

	// $MOUNT's MNT$_PROCESSOR, and its WINDOW, EXTENT, FILEID, and QUOTA
	// items, need OPER (the System Services manual's $MOUNT); VMS 7.1
	// refused the first with NOOPER and the others with NOPRIV
	// (testdata/mnt193's D cases). Each changes nothing on govax's disks.
	ruleMountProcessor = newRule("$MOUNT with MNT$_PROCESSOR", "OPER", "SSRM $MOUNT; testdata/mnt193's D cases",
		refusedWith("SS$_NOOPER"))
	ruleMountOperItems = newRule("$MOUNT with MNT$_WINDOW, EXTENT, FILEID, or QUOTA", "OPER",
		"SSRM $MOUNT; testdata/mnt193's D08")
	// An operator-assisted mount needs TMPMBX or PRMMBX, for the mailbox
	// the operator's reply comes to (the DCL Dictionary's MOUNT); VMS
	// 7.1 refused TESTER's without either with MOUNT's NOPRIV, before
	// any request was made (testdata/mnt193b's G08).
	ruleMountAssist = newRule("MOUNT with an operator's assistance", "TMPMBX PRMMBX",
		"DCL Dictionary MOUNT; testdata/mnt193b's G08", anyOf)
	ruleDismountSystem = newRule("DISMOUNT a volume every process knows", "SYSNAM",
		"DCL Dictionary DISMOUNT; testdata/vol148's K08", refusedWith("SS$_NOSYSNAM"))
	// $DISMOU's DMT$M_ABORT of a shared volume the caller's job hasn't
	// mounted takes every job's mount away: VOLPRO, unless the caller owns
	// the volume, which DISMOUNT checks first (DCL Dictionary DISMOUNT
	// /ABORT); VMS 7.1 refused TESTER's with NOVOLPRO (testdata/mnt193's
	// H cases).
	ruleDismountAbort = newRule("DISMOUNT/ABORT a shared volume others mounted", "VOLPRO",
		"DCL Dictionary DISMOUNT/ABORT; testdata/mnt193's H cases", refusedWith("SS$_NOVOLPRO"))
	ruleDismountGroup = newRule("DISMOUNT a UIC group's volume", "GRPNAM",
		"DCL Dictionary DISMOUNT; Phase 148, Decision 6 (status unconfirmed)", refusedWith("SS$_NOGRPNAM"))

	// SHARE lets a process use a device another process has allocated:
	// assign a channel to it, reach the private volume mounted on it.
	// VMS 7.1's SYSTEM batch job, which has SHARE, read another job's
	// private volume (testdata/vol148's J01).
	ruleShareDevice = newRule("use a device another process has allocated", "SHARE",
		"SSRM $ASSIGN; testdata/vol148's J01", refusedWith("SS$_DEVALLOC"))
	ruleInitContainer = newRule("INITIALIZE/CONTAINER an existing container", "VOLPRO",
		"DCL Dictionary INITIALIZE; the review, 4")

	// INITIALIZE device label of a volume someone else owns (the DCL
	// Dictionary: a blank disk, or one the caller's UIC or [0,0] owns,
	// needs nothing). VMS 7.1 refused TESTER's with %INIT-F-NOVOLPRO
	// (testdata/mnt191's O01); dclcmd gives that message.
	ruleInitVolume = newRule("INITIALIZE a volume another owns", "VOLPRO",
		"DCL Dictionary INITIALIZE; testdata/mnt191's O01")

	// INITIALIZE/SYSTEM: a system UIC or SYSPRV, by the DCL Dictionary
	// (the UIC is asked first, by dclcmd; docs/planning/PHASE-202 -
	// image and incremental backup.md, subtask 16).
	ruleInitSystemVolume = newRule("INITIALIZE/SYSTEM without a system UIC", "SYSPRV",
		"DCL Dictionary INITIALIZE /SYSTEM")

	// INSTALL's ADD and REMOVE change the known file list every process's
	// image activator reads (Decision 9); LIST needs nothing. VMS 7.1
	// refused ADD with SS$_NOCMKRNL (PRIV94U, the INSTALLED sections).
	ruleInstall = newRule("INSTALL ADD or REMOVE a known file", "CMKRNL", "probe's INSTALLED sections; Decision 9",
		refusedWith("SS$_NOCMKRNL"))

	// DEFINE/DEVICE of an MD device makes a RAM disk, whose blocks are the
	// host's memory, a resource the whole system shares; VMS's SYSGEN
	// CONNECT, which made a DECram device, needed CMKRNL
	// (docs/planning/PHASE-96 - RAM disk.md, Decision 5; unconfirmed).
	ruleDefineRAMDisk = newRule("DEFINE/DEVICE a RAM disk (MD device)", "CMKRNL", "Phase 96, Decision 5; the review, 3")

	// Host files, when the configuration key vax.sysprv.host is on
	// (hostaccess.go; docs/planning/PHASE-97 - host file access.md,
	// Decision 3): govax's own rule, VMS having no host. No mode is
	// exempt.
	ruleHostFile = newRule("host file: open, create, or run", "SYSPRV", "Phase 97, Decision 3; the review, 1 and 2")

	// F$CONFIG, govax's own lexical function, when the configuration key
	// vax.sysprv.fconfig is on (hostaccess.go): the configuration names
	// host paths and whatever else the host user's profile holds, which
	// a site may keep from its users (Phase 147, the author's answer to
	// the security review's question).
	ruleFConfig = newRule("F$CONFIG: read govax's configuration", "SYSPRV", "Phase 147, the security review")

	// The operator's commands (SET DEBUG, SET RADIX, SET EDITOR,
	// SYSDEBUG) at a console anyone may log in at: they change govax
	// itself or its configuration, so the console session needs SYSPRV
	// too, as host files may (docs/planning/PHASE-185 - console
	// logins.md, D.11). govax's own rule.
	ruleOperator = newRule("operator's command at the console", "SYSPRV", "Phase 185, D.11")

	// SYSDEBUG, govax's own verb, opens the machine debugger, which reads
	// and writes any address in kernel mode, as XDELTA would: CMKRNL
	// (docs/planning/PHASE-149 - debugger in any process.md, Decision 8).
	ruleSysDebug = newRule("SYSDEBUG: the machine debugger", "CMKRNL", "Phase 149, Decision 8")

	// SET PROMPT/PERMANENT, govax's own qualifier, which writes the
	// prompt into govax's configuration, the host user's profile: SYSPRV,
	// in a single-user session too (the author's request, Phase 148).
	rulePermanentPrompt = newRule("SET PROMPT/PERMANENT: change govax's configuration", "SYSPRV", "Phase 148, the author's request")

	// LOGOUT at a multiuser system's console, with or without /SHUTDOWN,
	// shuts the system down: SYSPRV, so that an operator who logs in
	// without it can't end every user's session by accident, and must
	// SET PROCESS/PRIVILEGES=SYSPRV first (the author's request,
	// 2026-12-06; govax refuses --multiuser for a console account
	// authorized neither SYSPRV nor SETPRV, cmd/govax's
	// checkConsoleAccount).
	ruleShutdown = newRule("LOGOUT at a multiuser system's console: shut the system down", "SYSPRV", "the author's request, 2026-12-06")

	// Queues (docs/planning/PHASE-98 - batch queues.md, Decision 8): an
	// operator has every access to every queue and every job, over its
	// protection (the Guide to System Security, 4.6.3; the probe's
	// protection matrix, where OPER alone did everything but SUBMIT/USER,
	// testdata/bat98). It is also the only way to create a queue: VMS
	// 7.1 refused INITIALIZE/QUEUE of a new queue with JBC$_NOOPER to
	// every other privilege.
	ruleQueueOperator = newRule("queue: any access to any queue or job, and creating one", "OPER",
		"Guide to System Security 4.6.3; probe's protection matrix", refusedWith("JBC$_NOOPER"))

	// START and STOP/QUEUE/MANAGER (the DCL Dictionary's "Requires"
	// lines): OPER and SYSNAM, JBC$_NOPRIV without them (unconfirmed:
	// the probe's accounts never tried).
	ruleQueueManager = newRule("queue manager: start or stop it", "OPER SYSNAM",
		"DCL Dictionary, START/QUEUE/MANAGER", refusedWith("JBC$_NOPRIV"))

	// SUBMIT/USER (and $SNDJBC's USERNAME): a job that runs as another
	// account. VMS 7.1 refused it with JBC$_NOCMKRNL to every privilege
	// but CMKRNL, OPER included (the protection matrix's case 12).
	ruleSubmitUser = newRule("queue: a job for another user (SUBMIT/USER)", "CMKRNL",
		"probe's protection matrix, case 12", refusedWith("JBC$_NOCMKRNL"))

	// A job's /PRIORITY above MAXQUEPRI: lowered to it, with
	// JBC$_PRIOSMALL, unless the process holds OPER or ALTPRI (the
	// matrix's case 10).
	ruleQueuePriority = newRule("queue: a job's /PRIORITY above MAXQUEPRI", "OPER ALTPRI",
		"probe's protection matrix, case 10", anyOf)
)

// serviceRules is, for every system service govax registers, the rules
// it can ask the gate about; nil for none. $QIO's are its drivers'.
var serviceRules = func() map[string][]*PrivilegeRule {
	lnmWrite := []*PrivilegeRule{ruleLnmSystemTable, ruleLnmGroupTable, ruleLnmInnerMode}
	affects := []*PrivilegeRule{ruleProcessInGroup, ruleProcessOtherGroup}
	qio := []*PrivilegeRule{ruleDiskLogical, ruleDiskPhysical, ruleTerminalPhysical, ruleMailboxSetProt, ruleTerminalSetChar,
		ruleTapeLogical, ruleTapePhysical, ruleTapePhysicalForeign}

	m := map[string][]*PrivilegeRule{
		"SYS$CRELNM": lnmWrite,
		"SYS$DELLNM": lnmWrite,
		"SYS$CRELNT": {ruleLnmInnerMode},
		"SYS$CRELOG": lnmWrite,
		"SYS$DELLOG": lnmWrite,

		"SYS$GET_SECURITY": {ruleQueueOperator},
		"SYS$SET_SECURITY": {ruleQueueOperator},
		"SYS$SNDJBC":       {ruleQueueOperator, ruleQueueManager, ruleSubmitUser, ruleQueuePriority},
		"SYS$SNDJBCW":      {ruleQueueOperator, ruleQueueManager, ruleSubmitUser, ruleQueuePriority},
		"SYS$GETQUI":       {ruleQueueOperator},
		"SYS$GETQUIW":      {ruleQueueOperator},

		"SYS$CREMBX": {ruleCrembxTemporary, ruleCrembxPermanent, ruleLnmSystemTable},
		"SYS$DELMBX": {ruleDelmbx},

		"SYS$ASCEFC": {ruleAscefcPermanent},
		"SYS$DLCEFC": {ruleDlcefcOthers},

		"SYS$CRMPSC": {ruleCrmpscSystem, ruleCrmpscPermanent},
		"SYS$DGBLSC": {ruleDgblscSystem, ruleDgblscPermanent},

		"SYS$ENQ":     {ruleEnqSystem},
		"SYS$ENQW":    {ruleEnqSystem},
		"SYS$GETLKI":  {ruleGetlkiSystem, ruleGetlkiOtherGroup},
		"SYS$GETLKIW": {ruleGetlkiSystem, ruleGetlkiOtherGroup},

		"SYS$SETPRI": append([]*PrivilegeRule{ruleSetpriAbove}, affects...),
		"SYS$CREPRC": {
			ruleCreprcOtherUIC, ruleCreprcBatchNetwork, ruleCreprcNetwork, ruleCreprcPSWAPM,
			ruleCreprcNOACNT, ruleCreprcIndependent, ruleCreprcPrivileges, ruleCreprcHigherPriority,
			ruleCreprcMaxDetach, ruleCreprcTrusted,
		},

		"SYS$SETPRV": {ruleSetprvUnauthorized},

		"SYS$CMKRNL": {ruleCmkrnl},
		"SYS$CMEXEC": {ruleCmexec},
		"SYS$LCKPAG": {ruleLckpag},
		"SYS$SETSWM": {ruleSetswm},

		"SYS$SNDOPR":   {ruleSndoprOperator},
		"SYS$BRKTHRU":  {ruleBrkthruUser, ruleBrkthruAll},
		"SYS$BRKTHRUW": {ruleBrkthruUser, ruleBrkthruAll},

		"SYS$QIO":  qio,
		"SYS$QIOW": qio,

		"SYS$ASSIGN": {ruleShareDevice},
	}

	for _, name := range affectingServices {
		m[name] = affects
	}

	for _, name := range unprivilegedServices {
		m[name] = nil
	}

	return m
}()

// affectingServices are the services whose only privileges are those to
// reach another process (mayAffect).
var affectingServices = []string{
	"SYS$WAKE", "SYS$SCHDWK", "SYS$CANWAK", "SYS$SUSPND", "SYS$RESUME", "SYS$FORCEX",
	"SYS$DELPRC", "SYS$GETJPI", "SYS$GETJPIW",
}

// unprivilegedServices are the services that ask the gate about no rule.
// For most the manual names no privilege. For the others the
// privileges count through the protection rule, whose credentials carry
// the ones that override protection (BYPASS, SYSPRV, GRPPRV, READALL):
// RMS's services, $ASSIGN of a mailbox, $MGBLSC, $CHKPRO, and the
// security services. $ALLOC has no spooled devices to need ALLSPOOL. RMS
// reaches another's private volume by ruleShareDevice, through
// VolumeReach.
var unprivilegedServices = []string{
	"SYS$ADJSTK", "SYS$ADJWSL", "SYS$ALLOC", "SYS$ASCTIM", "SYS$ASCTOID",
	"SYS$BINTIM", "SYS$CANCEL", "SYS$CANEXH", "SYS$CANTIM", "SYS$CHKPRO", "SYS$CLI",
	"SYS$CLOSE", "SYS$CLRAST", "SYS$CLREF", "SYS$CNTREG", "SYS$CONNECT", "SYS$CREATE",
	"SYS$CREATE_UID", "SYS$CRETVA", "SYS$DACEFC", "SYS$DALLOC", "SYS$DASSGN", "SYS$DCLAST", "SYS$DCLCMH",
	"SYS$DCLEXH", "SYS$DELETE", "SYS$DELTVA", "SYS$DEQ", "SYS$DISCONNECT", "SYS$DISPLAY",
	"SYS$ERASE", "SYS$EXIT", "SYS$EXPREG", "SYS$EXTEND", "SYS$FAO", "SYS$FAOL",
	"SYS$FILESCAN", "SYS$FIND", "SYS$FINISH_RDB", "SYS$FLUSH", "SYS$FREE", "SYS$GET",
	"SYS$ASCUTC", "SYS$BINUTC", "SYS$GETCHN", "SYS$GETDEV", "SYS$GETUTC", "SYS$NUMUTC", "SYS$TIMCON",
	"SYS$GETDVI", "SYS$GETDVIW", "SYS$GETMSG", "SYS$GETSYI", "SYS$GETSYIW", "SYS$GETTIM",
	"SYS$HIBER", "SYS$IDTOASC", "SYS$LKWSET", "SYS$MGBLSC", "SYS$NUMTIM", "SYS$NXTVOL",
	"SYS$OPEN", "SYS$PARSE", "SYS$PURGWS", "SYS$PUT", "SYS$PUTMSG", "SYS$READ",
	"SYS$READEF", "SYS$RELEASE", "SYS$RENAME", "SYS$REWIND", "SYS$SEARCH", "SYS$SETAST",
	"SYS$SETDDIR", "SYS$SETDFPROT", "SYS$SETEF", "SYS$SETEXV", "SYS$SETIMR", "SYS$SETPRN", "SYS$SETPRT",
	"SYS$SETRWM", "SYS$SETSFM", "SYS$SPACE", "SYS$SRCHANDLER", "SYS$SYNCH",
	"SYS$TRNLNM", "SYS$TRNLOG", "SYS$TRUNCATE", "SYS$ULKPAG", "SYS$ULWSET", "SYS$UNWIND",
	"SYS$UPDATE", "SYS$UPDSEC", "SYS$UPDSECW", "SYS$WAIT", "SYS$WAITFR", "SYS$WFLAND",
	"SYS$WFLOR", "SYS$WRITE",
}

// requirePrivilege is the gate (Decision 1): 0 if the process may do
// what rule r guards, from the caller's current access mode, or r's
// status if not.
func (env *Environment) requirePrivilege(r *PrivilegeRule) uint32 {
	return env.requirePrivilegeAt(r, env.callerMode())
}

// requirePrivilegeAt is requirePrivilege for a caller in mode, for the
// services that take the mode to judge by from an argument.
func (env *Environment) requirePrivilegeAt(r *PrivilegeRule, mode registers.AccessMode) uint32 {
	if env.privilegeGranted(r, mode) {
		return 0
	}

	return r.Status
}

// holdsPrivilege is the gate for the operations a missing privilege
// changes rather than refuses: whether the process may do what r
// guards, from the caller's current access mode.
func (env *Environment) holdsPrivilege(r *PrivilegeRule) bool {
	return env.privilegeGranted(r, env.callerMode())
}

// callerMode is the access mode a service's caller is in: the CPU's
// current mode, or user mode for a process built in Go with no CPU.
//
// Every read of the mode in this package's services comes through here,
// so that the census can find the reads that DCL's own Go reaches
// (modecensus.go).
func (env *Environment) callerMode() registers.AccessMode {
	if env.cpu == nil {
		return registers.User
	}

	if modeCensus != nil {
		modeCensus(env)
	}

	return env.cpu.PSL().CurMod()
}

// privilegeGranted decides rule r for a caller in mode, by the process's
// current privileges, and traces the decision under SET DEBUG
// PRIVILEGES.
func (env *Environment) privilegeGranted(r *PrivilegeRule, mode registers.AccessMode) bool {
	held := env.Process.CurrentPrivileges & r.Mask

	var granted bool

	var why string

	switch {
	case r.Exempt.exempts(mode):
		granted, why = true, "exempt in its mode"
	case r.Any && held != 0, !r.Any && held == r.Mask:
		granted, why = true, "holds "+privilegeNames(held)
	default:
		why = "refused, " + statusIdent(r.Status)
	}

	env.tracePrivileges(mode, "%s (needs %s): %s", r.Name, r.needs(), why)

	return granted
}

// tracePrivileges writes a line of SET DEBUG PRIVILEGES's trace, for a
// caller in mode: "DEBUG(PRIVILEGES): pid mode mode: " and the text. The
// gate writes one for each decision; an operation an object's protection
// may grant before any privilege is asked (a logical name table) writes
// one for the protection's answer too, so the trace tells the whole story.
func (env *Environment) tracePrivileges(mode registers.AccessMode, format string, args ...any) {
	if env.System == nil || env.cpu == nil || !env.cpu.DebugEnabled(registers.DebugPrivileges) {
		return
	}

	fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(PRIVILEGES): %08X %s mode: %s\n",
		env.Process.PID, modeNames[mode&3], fmt.Sprintf(format, args...))
}

// needs is r's privileges as the trace and the table show them:
// "SYSNAM or SYSPRV", "SYSGBL and PRMGBL".
func (r *PrivilegeRule) needs() string {
	join := " and "
	if r.Any {
		join = " or "
	}

	return strings.Join(r.Privileges, join)
}

// privilegeNames is the names of the privileges in mask, joined by
// commas, in $PRVDEF's order.
func privilegeNames(mask uint64) string {
	var names []string

	for bit := range 64 {
		if mask&(1<<bit) == 0 {
			continue
		}

		if name, ok := privilegeName(bit); ok {
			names = append(names, name)
		} else {
			names = append(names, fmt.Sprintf("bit %d", bit))
		}
	}

	return strings.Join(names, ",")
}

// privilegeName is the name of privilege bit, as SHOW PROCESS/PRIVILEGES
// and AUTHORIZE name it (the part after PRV$V_). Three bits have a
// second name in $PRVDEF, IMPERSONATE, NOACNT, and SETPRI, which aren't
// used.
func privilegeName(bit int) (string, bool) {
	name, ok := privilegeNamesByBit[bit]

	return name, ok
}

// privilegeNamesByBit is privilegeName's table, from $PRVDEF.
var privilegeNamesByBit = func() map[int]string {
	aliases := map[string]bool{"IMPERSONATE": true, "NOACNT": true, "SETPRI": true}
	names := map[int]string{}

	for symbol, v := range vmsdef.Symbols {
		if name, ok := strings.CutPrefix(symbol, "PRV$V_"); ok && !aliases[name] {
			names[int(v)] = name
		}
	}

	return names
}()

// statusIdent is a status's SS$_ name, or its value in hex.
func statusIdent(status uint32) string {
	if msg, ok := vmsdef.LookupMessage(status); ok {
		return "SS$_" + msg.Ident
	}

	return fmt.Sprintf("%08X", status)
}

// modeNames are the access modes' names, by number.
var modeNames = [4]string{"KERNEL", "EXECUTIVE", "SUPERVISOR", "USER"}

// PrivilegeRuleTable is the rules as a Markdown table, a row per rule:
// the phase doc's A.5 (go test -run TestPrivilegeRuleTable -v prints it).
func PrivilegeRuleTable() string {
	var b strings.Builder

	b.WriteString("| Operation | Needs | Exempt modes | Refusal | Source |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")

	for _, r := range privilegeRules {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", r.Name, r.needs(), r.Exempt, statusIdent(r.Status), r.Source)
	}

	return b.String()
}

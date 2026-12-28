package vmserrors

// VAX facility message IDs -- govax's own internal messages (there is no
// real VMS facility for "the emulator itself"). Private: only the
// composite VAX_* codes below are part of this package's public API.
//
// Grouped by originating subsystem for ease of locating a particular
// message: internal/cpu's engine-control signals first, then
// internal/asm's assembler diagnostics.
const (
	vaxHalted uint32 = iota + 1
	vaxInstLimit
	vaxTimeLimit
	vaxAttention
	vaxNoHandler
	vaxUnhandled
	vaxImmOperand
	vaxCallReturned
	vaxHaltedSilent

	// internal/asm diagnostics, in roughly the order the assembler's own
	// files (register/opcode/functions/disasm/assembler/pseudo/operand/
	// symbol/value) encounter them.
	vaxBadReg
	vaxBadOpcode
	vaxBadOperands
	vaxOperandErr
	vaxDefArg
	vaxDefQuote
	vaxBadOpcodeAt
	vaxInternal
	vaxIndexNest
	vaxIncludeDepth
	vaxNotLive
	vaxDataRange
	vaxUndefSym
	vaxNeedMicro
	vaxSCBCode
	vaxSCBAlign
	vaxSCBStack
	vaxAlignZero
	vaxRegionSpec
	vaxBadScale
	vaxNeedHash
	vaxBadShortLit
	vaxShortRange
	vaxBadShortFloat
	vaxBadMode
	vaxBadImmLit
	vaxFloatRange
	vaxDupSym
	vaxFwdWord
	vaxFwdByte
	vaxBadFloat
	vaxFwdOperator
	vaxDivZero
	vaxIncompleteNum
	vaxFloatHere
	vaxBadDecimal
	vaxBadHex
	vaxBadCharLit
	vaxUntermChar
	vaxCharTooLong
	vaxBadMask
	vaxBadMaskEntry

	// main.go's top-level startup diagnostics.
	vaxGrammar
	vaxAllocVAX
	_ // READLINE, retired with the command-line editor: the slot keeps the later codes' numbers

	// Clean exit from emulation.
	vaxQuit

	// More internal/asm diagnostics, added after the codes above so
	// their values stay put.
	vaxNoClose
	vaxBadString
	vaxExtraText
	vaxBadDigit
	vaxBadCond
	vaxNoCond
	vaxNoEndc
	vaxCondDepth
	vaxNotMACRO
	vaxRelExpr
	vaxMACROOnly
	vaxPsectAttr
	vaxPsectConflict
	vaxAbsData
	vaxAlignPsect
	vaxPsectStack
	vaxTooManyPsects
	vaxBadKeyword
	vaxEntryMask
	vaxNotEntry
	vaxIgnored
	vaxNotGlobal

	// MACRO-32 macros (docs/planning/PHASE-28 - MACRO32 macros.md).
	vaxNoEndm
	vaxEndmName
	vaxNotInDef
	vaxNotInMacro
	vaxMacroName
	vaxMacroDepth
	vaxTooManyArgs
	vaxBadFormal
	vaxBadOperator
	vaxNoEndr
	vaxNotInRepeat
	vaxGenErr
	vaxGenWrn
	vaxUndefMacro
	vaxLibRead
	vaxNoLibResolver
	vaxLibrary
	vaxModeAccess
	vaxIllExpr
	vaxBadPacked
	vaxDirSynx

	// Errors real MACRO reports and assembles past
	// (docs/planning/PHASE-29 - MACRO 32 listings.md, subtask 8).
	vaxIndexBase
	vaxPCRegister
	vaxOutOfPhase
	vaxBranchRange

	// internal/console: a command a subprocess's DCL doesn't have.
	vaxNotSubproc
	vaxHostCmd
	vaxIllSymLen
	vaxSymDclExtr
	vaxSymDefInMo

	// main.go: a system volume's file govax didn't use.
	vaxSysGrammar

	// internal/dclcmd: SET DEFAULT given a host directory.
	vaxHostDef

	// internal/dclcmd: RAM disks (docs/planning/PHASE-96 - RAM disk.md,
	// Decision 8).
	vaxRAMDisk
	vaxRAMLimit
	vaxRAMKey
	vaxRAMSize
	vaxRAMNoWrite

	// cmd/govax: batch jobs executing as govax ends (docs/planning/
	// PHASE-98 - batch queues.md, Decision 11).
	vaxJobsExecuting
	vaxJobsEnded

	// MACRO-32: a register name in a data directive's list (Phase 113,
	// subtask 13c).
	vaxDataListSyntax
	vaxAddressListSyntax

	// The console: a command a multiuser system refuses (docs/planning/
	// PHASE-145 - the system loop.md, Decision 6).
	vaxNotMulti

	// The console: a command only the operator may give, and one a remote
	// terminal can't run (docs/planning/PHASE-146 - commands in Go.md,
	// Decisions 6 and 7).
	vaxNotOper
	vaxNotRemote

	// internal/dclcmd: a user's RAM disks over the user's quota (docs/
	// planning/PHASE-148 - volumes among users.md, Decision 10).
	vaxRAMQuota

	// internal/dclcmd: a RAM disk's first mount given a label that can't
	// be one (docs/planning/PHASE-148 - volumes among users.md, the
	// author's hands-on check).
	vaxRAMLabel

	// The console: a multiuser system's LOGOUT at the console by an
	// operator without SYSPRV (the author's request, 2026-12-06).
	vaxShutPriv

	// MACRO-32: a source with no .END (docs/planning/PHASE-157 -
	// normalized messages.md, testdata/msg157's K06).
	vaxMissingEnd

	// govax's --script (docs/planning/PHASE-165 - terminal scripts.md,
	// A.5).
	vaxScriptSyntax
	vaxScriptFail
	vaxScriptOpt
	vaxScriptEnd

	// A profile's root directory (docs/planning/PHASE-173 - profile
	// roots.md).
	vaxRoot
	vaxRootFail
	vaxRootMoved
	vaxRootNotMoved
	vaxRootBusy
	vaxRootDeleted
	vaxRootKept
	vaxRootNotDel
	vaxNotCopied

	// govax script --check, and the cases of a script (docs/planning/
	// PHASE-176 - script language.md, subtask 6).
	vaxScriptWarn
	vaxScriptChecked
	vaxScriptCases
	vaxScriptSel

	// A script's passwords and requirements (docs/planning/PHASE-177 -
	// connections.md, Decisions 5 and 8).
	vaxScriptPwd
	vaxScriptReq

	// govax probe (docs/planning/PHASE-178 - running probes.md,
	// Decision 9).
	vaxProbeSyntax
	vaxProbeChecked
	vaxProbeEnd
	vaxProbeFetched
	vaxProbeFetch
	vaxProbeSel
	vaxProbesRun
	vaxProbePwd

	// SYSMAN's SHUTDOWN NODE in single-user govax (docs/planning/PHASE-184
	// - web terminal milestone.md, subtask 5).
	vaxOnlyMulti

	// LOGOUT at a multiuser system's console, with
	// vax.console.logout.shutdown not true (docs/planning/PHASE-184 -
	// web terminal milestone.md, subtask 12).
	vaxUseSysman
	vaxDisuser

	// An operator's command at a console anyone may log in at, given
	// without SYSPRV (docs/planning/PHASE-185 - console logins.md, D.11).
	vaxOperPriv

	// A command ended by a panic in a multiuser system (docs/SECURITY.md,
	// finding S1-7).
	vaxCmdPanic

	// A retired configuration key in the profile (docs/planning/PHASE-187
	// - starting a multiuser system.md).
	vaxKeyRetired
	vaxKeySet

	// VMS$OBJECTS.DAT not read or not written (docs/planning/PHASE-192 -
	// device security.md, Decision 7).
	vaxObjects

	// SET AUDIT/AUDIT: govax keeps no audit journal (Decision 9).
	vaxNoJournal

	// A probe's reel not brought back (docs/planning/PHASE-197 - tapes
	// plan and containers.md, subtask 6).
	vaxProbeReel

	// A qualifier or value govax plans but hasn't yet
	// (docs/planning/PHASE-202 - image and incremental backup.md,
	// subtask 16).
	vaxNotYet

	// The vault and the VAULT command (docs/planning/PHASE-204 - tape
	// vault.md, Decision 11).
	vaxNoVault
	vaxVaultNone
	vaxVaultExists
	vaxVaultNotFound
	vaxVaultLoaded
	vaxVaultLimit
	vaxVaultName
	vaxVaultCreated
	vaxVaultDeleted

	// The host's locks, told to the console and the host log (docs/
	// planning/PHASE-207 - container locking.md, Decision 12).
	vaxHostLock
	vaxHolder
	vaxHostFree
	vaxHostWait
	vaxNoLock
	vaxVaultBusy

	// A process's failure, told to the console and the host log (docs/
	// planning/PHASE-209 - a process's failure.md, Decision 4).
	vaxProcFail
)

// VAX facility status codes -- VAX_ prefix.
const (
	// GOVAX_HALTED reports a normal CPU halt (cpu.ErrHalted) -- not a
	// failure, hence StatusSuccess.
	GOVAX_HALTED        = GOVAXFacility<<FacilityPosition | vaxHalted<<MessagePosition | StatusSuccess
	GOVAX_HALTED_SILENT = GOVAXFacility<<FacilityPosition | vaxHaltedSilent<<MessagePosition | StatusSuccess
	// GOVAX_INSTLIM/GOVAX_TIMELIM report Engine.Step stopping because a
	// configured instruction-count/wall-clock budget ran out
	// (cpu.ErrInstructionLimitExceeded/ErrTimeLimitExceeded) -- the
	// machine itself is fine, so these are warnings, not errors.
	GOVAX_INSTLIM = GOVAXFacility<<FacilityPosition | vaxInstLimit<<MessagePosition | StatusWarning
	GOVAX_TIMELIM = GOVAXFacility<<FacilityPosition | vaxTimeLimit<<MessagePosition | StatusWarning
	// GOVAX_ATTENTION reports Engine.Step stopping because the user pressed
	// Ctrl-C (cpu.ErrInterrupted) -- matching console.c's own attention()/
	// vax.halted = GOVAX_ATTENTION (SEV_INFO in the C source, hence
	// StatusInfo here, not StatusWarning like the two budget-exceeded
	// codes above): the machine is fine, execution was just asked to
	// pause.
	GOVAX_ATTENTION = GOVAXFacility<<FacilityPosition | vaxAttention<<MessagePosition | StatusInfo
	// GOVAX_NOHANDLER/GOVAX_UNHANDLED report Engine.HandleFault finding no
	// usable SCB vector for a fault (cpu.ErrNoExceptionHandler/
	// ErrUnhandledVector) -- genuine failures, hence StatusSevere.
	GOVAX_NOHANDLER = GOVAXFacility<<FacilityPosition | vaxNoHandler<<MessagePosition | StatusSevere
	GOVAX_UNHANDLED = GOVAXFacility<<FacilityPosition | vaxUnhandled<<MessagePosition | StatusSevere
	// GOVAX_IMMOPND reports Operand.Store refusing to write to an
	// immediate operand (cpu.ErrImmutableOperand) -- a defensive
	// backstop that should never trigger from real VAX code.
	GOVAX_IMMOPND = GOVAXFacility<<FacilityPosition | vaxImmOperand<<MessagePosition | StatusError
	// GOVAX_CALLRET reports a console-initiated CallEntry's RET returning
	// cleanly (cpu.ErrConsoleCallReturned) -- normal completion, not a
	// failure.
	GOVAX_CALLRET = GOVAXFacility<<FacilityPosition | vaxCallReturned<<MessagePosition | StatusSuccess

	// internal/asm diagnostics -- all StatusError (assembly-time
	// diagnostics against user-supplied source), except GOVAX_INTERNAL
	// (an assertion failure the assembler should never actually reach).
	GOVAX_BADREG        = GOVAXFacility<<FacilityPosition | vaxBadReg<<MessagePosition | StatusError
	GOVAX_BADOPCODE     = GOVAXFacility<<FacilityPosition | vaxBadOpcode<<MessagePosition | StatusError
	GOVAX_BADOPERANDS   = GOVAXFacility<<FacilityPosition | vaxBadOperands<<MessagePosition | StatusError
	GOVAX_OPERANDERR    = GOVAXFacility<<FacilityPosition | vaxOperandErr<<MessagePosition | StatusError
	GOVAX_DEFARG        = GOVAXFacility<<FacilityPosition | vaxDefArg<<MessagePosition | StatusError
	GOVAX_DEFQUOTE      = GOVAXFacility<<FacilityPosition | vaxDefQuote<<MessagePosition | StatusError
	GOVAX_BADOPCODEAT   = GOVAXFacility<<FacilityPosition | vaxBadOpcodeAt<<MessagePosition | StatusError
	GOVAX_INTERNAL      = GOVAXFacility<<FacilityPosition | vaxInternal<<MessagePosition | StatusSevere
	GOVAX_INDEXNEST     = GOVAXFacility<<FacilityPosition | vaxIndexNest<<MessagePosition | StatusError
	GOVAX_INCLUDEDEPTH  = GOVAXFacility<<FacilityPosition | vaxIncludeDepth<<MessagePosition | StatusError
	GOVAX_NOTLIVE       = GOVAXFacility<<FacilityPosition | vaxNotLive<<MessagePosition | StatusError
	GOVAX_DATARANGE     = GOVAXFacility<<FacilityPosition | vaxDataRange<<MessagePosition | StatusError
	GOVAX_UNDEFSYM      = GOVAXFacility<<FacilityPosition | vaxUndefSym<<MessagePosition | StatusError
	GOVAX_NEEDMICRO     = GOVAXFacility<<FacilityPosition | vaxNeedMicro<<MessagePosition | StatusError
	GOVAX_SCBCODE       = GOVAXFacility<<FacilityPosition | vaxSCBCode<<MessagePosition | StatusError
	GOVAX_SCBALIGN      = GOVAXFacility<<FacilityPosition | vaxSCBAlign<<MessagePosition | StatusError
	GOVAX_SCBSTACK      = GOVAXFacility<<FacilityPosition | vaxSCBStack<<MessagePosition | StatusError
	GOVAX_ALIGNZERO     = GOVAXFacility<<FacilityPosition | vaxAlignZero<<MessagePosition | StatusError
	GOVAX_REGIONSPEC    = GOVAXFacility<<FacilityPosition | vaxRegionSpec<<MessagePosition | StatusError
	GOVAX_BADSCALE      = GOVAXFacility<<FacilityPosition | vaxBadScale<<MessagePosition | StatusError
	GOVAX_NEEDHASH      = GOVAXFacility<<FacilityPosition | vaxNeedHash<<MessagePosition | StatusError
	GOVAX_BADSHORTLIT   = GOVAXFacility<<FacilityPosition | vaxBadShortLit<<MessagePosition | StatusError
	GOVAX_SHORTRANGE    = GOVAXFacility<<FacilityPosition | vaxShortRange<<MessagePosition | StatusError
	GOVAX_BADSHORTFLOAT = GOVAXFacility<<FacilityPosition | vaxBadShortFloat<<MessagePosition | StatusError
	GOVAX_BADMODE       = GOVAXFacility<<FacilityPosition | vaxBadMode<<MessagePosition | StatusError
	GOVAX_BADIMMLIT     = GOVAXFacility<<FacilityPosition | vaxBadImmLit<<MessagePosition | StatusError
	GOVAX_FLOATRANGE    = GOVAXFacility<<FacilityPosition | vaxFloatRange<<MessagePosition | StatusError
	GOVAX_DUPSYM        = GOVAXFacility<<FacilityPosition | vaxDupSym<<MessagePosition | StatusError
	GOVAX_SYMDCLEXTR    = GOVAXFacility<<FacilityPosition | vaxSymDclExtr<<MessagePosition | StatusError
	GOVAX_SYMDEFINMO    = GOVAXFacility<<FacilityPosition | vaxSymDefInMo<<MessagePosition | StatusError
	GOVAX_FWDWORD       = GOVAXFacility<<FacilityPosition | vaxFwdWord<<MessagePosition | StatusError
	GOVAX_FWDBYTE       = GOVAXFacility<<FacilityPosition | vaxFwdByte<<MessagePosition | StatusError
	GOVAX_BADFLOAT      = GOVAXFacility<<FacilityPosition | vaxBadFloat<<MessagePosition | StatusError
	GOVAX_FWDOPERATOR   = GOVAXFacility<<FacilityPosition | vaxFwdOperator<<MessagePosition | StatusError
	GOVAX_DIVZERO       = GOVAXFacility<<FacilityPosition | vaxDivZero<<MessagePosition | StatusError
	GOVAX_INCOMPLETENUM = GOVAXFacility<<FacilityPosition | vaxIncompleteNum<<MessagePosition | StatusError
	GOVAX_FLOATHERE     = GOVAXFacility<<FacilityPosition | vaxFloatHere<<MessagePosition | StatusError
	GOVAX_BADDECIMAL    = GOVAXFacility<<FacilityPosition | vaxBadDecimal<<MessagePosition | StatusError
	GOVAX_BADHEX        = GOVAXFacility<<FacilityPosition | vaxBadHex<<MessagePosition | StatusError
	GOVAX_BADCHARLIT    = GOVAXFacility<<FacilityPosition | vaxBadCharLit<<MessagePosition | StatusError
	GOVAX_UNTERMCHAR    = GOVAXFacility<<FacilityPosition | vaxUntermChar<<MessagePosition | StatusError
	GOVAX_CHARTOOLONG   = GOVAXFacility<<FacilityPosition | vaxCharTooLong<<MessagePosition | StatusError
	GOVAX_BADMASK       = GOVAXFacility<<FacilityPosition | vaxBadMask<<MessagePosition | StatusError
	GOVAX_BADMASKENTRY  = GOVAXFacility<<FacilityPosition | vaxBadMaskEntry<<MessagePosition | StatusError

	// main.go's top-level startup diagnostics -- StatusSevere, since
	// each one aborts startup entirely.
	GOVAX_GRAMMAR  = GOVAXFacility<<FacilityPosition | vaxGrammar<<MessagePosition | StatusSevere
	GOVAX_ALLOCVAX = GOVAXFacility<<FacilityPosition | vaxAllocVAX<<MessagePosition | StatusSevere

	// Return code to exit the emulation engine entirely.
	GOVAX_QUIT = GOVAXFacility<<FacilityPosition | vaxQuit<<MessagePosition | StatusSuccess

	GOVAX_NOCLOSE   = GOVAXFacility<<FacilityPosition | vaxNoClose<<MessagePosition | StatusError
	GOVAX_BADSTRING = GOVAXFacility<<FacilityPosition | vaxBadString<<MessagePosition | StatusError
	GOVAX_EXTRATEXT = GOVAXFacility<<FacilityPosition | vaxExtraText<<MessagePosition | StatusError
	GOVAX_BADDIGIT  = GOVAXFacility<<FacilityPosition | vaxBadDigit<<MessagePosition | StatusError
	GOVAX_BADCOND   = GOVAXFacility<<FacilityPosition | vaxBadCond<<MessagePosition | StatusError
	GOVAX_NOCOND    = GOVAXFacility<<FacilityPosition | vaxNoCond<<MessagePosition | StatusError
	GOVAX_NOENDC    = GOVAXFacility<<FacilityPosition | vaxNoEndc<<MessagePosition | StatusError
	GOVAX_CONDDEPTH = GOVAXFacility<<FacilityPosition | vaxCondDepth<<MessagePosition | StatusError
	GOVAX_NOTMACRO  = GOVAXFacility<<FacilityPosition | vaxNotMACRO<<MessagePosition | StatusError
	GOVAX_RELEXPR   = GOVAXFacility<<FacilityPosition | vaxRelExpr<<MessagePosition | StatusError
	GOVAX_MACROONLY = GOVAXFacility<<FacilityPosition | vaxMACROOnly<<MessagePosition | StatusError

	// MACRO-32 program sections and directives (docs/planning/PHASE-27 - MACRO32
	// objects.md, subtask 6).
	GOVAX_PSECTATTR     = GOVAXFacility<<FacilityPosition | vaxPsectAttr<<MessagePosition | StatusError
	GOVAX_PSECTCONFLICT = GOVAXFacility<<FacilityPosition | vaxPsectConflict<<MessagePosition | StatusError
	GOVAX_ABSDATA       = GOVAXFacility<<FacilityPosition | vaxAbsData<<MessagePosition | StatusError
	GOVAX_ALIGNPSECT    = GOVAXFacility<<FacilityPosition | vaxAlignPsect<<MessagePosition | StatusError
	GOVAX_PSECTSTACK    = GOVAXFacility<<FacilityPosition | vaxPsectStack<<MessagePosition | StatusError
	GOVAX_TOOMANYPSECTS = GOVAXFacility<<FacilityPosition | vaxTooManyPsects<<MessagePosition | StatusError
	GOVAX_BADKEYWORD    = GOVAXFacility<<FacilityPosition | vaxBadKeyword<<MessagePosition | StatusError
	GOVAX_ENTRYMASK     = GOVAXFacility<<FacilityPosition | vaxEntryMask<<MessagePosition | StatusError
	GOVAX_NOTENTRY      = GOVAXFacility<<FacilityPosition | vaxNotEntry<<MessagePosition | StatusError
	GOVAX_NOTGLOBAL     = GOVAXFacility<<FacilityPosition | vaxNotGlobal<<MessagePosition | StatusError
	// GOVAX_IGNORED is a warning: assembly goes on without the feature.
	GOVAX_IGNORED = GOVAXFacility<<FacilityPosition | vaxIgnored<<MessagePosition | StatusWarning

	// MACRO-32 macros (docs/planning/PHASE-28 - MACRO32 macros.md).
	GOVAX_NOENDM      = GOVAXFacility<<FacilityPosition | vaxNoEndm<<MessagePosition | StatusError
	GOVAX_ENDMNAME    = GOVAXFacility<<FacilityPosition | vaxEndmName<<MessagePosition | StatusError
	GOVAX_NOTINDEF    = GOVAXFacility<<FacilityPosition | vaxNotInDef<<MessagePosition | StatusError
	GOVAX_NOTINMACRO  = GOVAXFacility<<FacilityPosition | vaxNotInMacro<<MessagePosition | StatusError
	GOVAX_MACRONAME   = GOVAXFacility<<FacilityPosition | vaxMacroName<<MessagePosition | StatusError
	GOVAX_MACRODEPTH  = GOVAXFacility<<FacilityPosition | vaxMacroDepth<<MessagePosition | StatusError
	GOVAX_TOOMNYARGS  = GOVAXFacility<<FacilityPosition | vaxTooManyArgs<<MessagePosition | StatusError
	GOVAX_BADFORMAL   = GOVAXFacility<<FacilityPosition | vaxBadFormal<<MessagePosition | StatusError
	GOVAX_BADOPERATOR = GOVAXFacility<<FacilityPosition | vaxBadOperator<<MessagePosition | StatusError
	GOVAX_NOENDR      = GOVAXFacility<<FacilityPosition | vaxNoEndr<<MessagePosition | StatusError
	GOVAX_NOTINREPEAT = GOVAXFacility<<FacilityPosition | vaxNotInRepeat<<MessagePosition | StatusError

	// The message directives .ERROR and .WARN (MACRO's GENERR and
	// GENWRN).
	GOVAX_GENERR = GOVAXFacility<<FacilityPosition | vaxGenErr<<MessagePosition | StatusError
	GOVAX_GENWRN = GOVAXFacility<<FacilityPosition | vaxGenWrn<<MessagePosition | StatusWarning
	// GOVAX_ILLSYMLEN is MACRO's warning for a name past 31 characters, of which it keeps 31.
	GOVAX_ILLSYMLEN = GOVAXFacility<<FacilityPosition | vaxIllSymLen<<MessagePosition | StatusWarning

	// Macro libraries: .MCALL of a macro no library has, a library that
	// can't be read, and .LIBRARY with no way to open, or failing to
	// open, its file.
	GOVAX_UNDEFMACRO    = GOVAXFacility<<FacilityPosition | vaxUndefMacro<<MessagePosition | StatusError
	GOVAX_LIBREAD       = GOVAXFacility<<FacilityPosition | vaxLibRead<<MessagePosition | StatusError
	GOVAX_NOLIBRESOLVER = GOVAXFacility<<FacilityPosition | vaxNoLibResolver<<MessagePosition | StatusError
	GOVAX_LIBRARY       = GOVAXFacility<<FacilityPosition | vaxLibrary<<MessagePosition | StatusError

	// An addressing mode that faults (or is UNPREDICTABLE) for the
	// operand's access type, or as an indexed operand's base (the
	// architecture manual's tables 8-5 and 8-6).
	GOVAX_MODEACCESS = GOVAXFacility<<FacilityPosition | vaxModeAccess<<MessagePosition | StatusError
	// GOVAX_ILLEXPR is MACRO-32's "Illegal expression": for example, a
	// parenthesis in an expression, which MACRO doesn't group with.
	GOVAX_ILLEXPR = GOVAXFacility<<FacilityPosition | vaxIllExpr<<MessagePosition | StatusError
	// GOVAX_BADPACKED is a .PACKED operand that isn't a decimal string of 0
	// to 31 digits.
	GOVAX_BADPACKED = GOVAXFacility<<FacilityPosition | vaxBadPacked<<MessagePosition | StatusError
	// GOVAX_DIRSYNX is MACRO-32's "Directive syntax error": for example, a
	// negative number in .QUAD or .OCTA, which VAX MACRO refuses.
	GOVAX_DIRSYNX = GOVAXFacility<<FacilityPosition | vaxDirSynx<<MessagePosition | StatusError

	// GOVAX_MISSINGEND is a MACRO-32 source that ends without .END: a
	// warning, the object written all the same (MACRO's MISSINGEND).
	GOVAX_MISSINGEND = GOVAXFacility<<FacilityPosition | vaxMissingEnd<<MessagePosition | StatusWarning
	// GOVAX_INDEXBASE is an indexed operand whose index register is also
	// its base register's, autoincremented or autodecremented ((R0)+[R0]),
	// which the architecture makes UNPREDICTABLE.
	GOVAX_INDEXBASE = GOVAXFacility<<FacilityPosition | vaxIndexBase<<MessagePosition | StatusError
	// GOVAX_PCREGISTER is PC used as a register operand (CLRL PC), or as an
	// index register, which the architecture makes UNPREDICTABLE.
	GOVAX_PCREGISTER = GOVAXFacility<<FacilityPosition | vaxPCRegister<<MessagePosition | StatusError
	// GOVAX_OUTOFPHASE is reported on a label's definition when a later
	// line defines the label again: the label no longer has the value
	// of its location there (real MACRO's "Symbol out of phase").
	GOVAX_OUTOFPHASE = GOVAXFacility<<FacilityPosition | vaxOutOfPhase<<MessagePosition | StatusError
	// GOVAX_BRANCHRANGE is a branch whose destination is too far away for
	// its displacement.
	GOVAX_BRANCHRANGE = GOVAXFacility<<FacilityPosition | vaxBranchRange<<MessagePosition | StatusError
	// GOVAX_DIVZEROWARN is GOVAX_DIVZERO as a warning: MACRO-32 leaves a
	// division by zero to the linker and only warns of it.
	GOVAX_DIVZEROWARN = GOVAXFacility<<FacilityPosition | vaxDivZero<<MessagePosition | StatusWarning

	// GOVAX_NOTSUBPROC is a command that works the machine itself, or
	// process 1's session, typed in a subprocess's DCL.
	GOVAX_NOTSUBPROC = GOVAXFacility<<FacilityPosition | vaxNotSubproc<<MessagePosition | StatusError

	// GOVAX_HOSTCMD is a SPAWN/HOST command that couldn't be run, or that
	// ended with a failure on the host.
	GOVAX_HOSTCMD = GOVAXFacility<<FacilityPosition | vaxHostCmd<<MessagePosition | StatusError

	// GOVAX_SYSGRAMMAR reports a grammar or help file on the system volume
	// that govax didn't use (docs/planning/PHASE-87 - system volume.md, Decision
	// 4): one that couldn't be read, or a grammar that doesn't parse or
	// lacks a command govax has. Its cause says why; govax uses its own
	// built-in copy instead, so this is a warning.
	GOVAX_SYSGRAMMAR = GOVAXFacility<<FacilityPosition | vaxSysGrammar<<MessagePosition | StatusWarning

	// GOVAX_HOSTDEF is SET DEFAULT given a host path ("./src", "/tmp"). The
	// default directory is RMS's, on a mounted volume; a host directory
	// can't be one, so a host file is named by a path or /HOST instead.
	GOVAX_HOSTDEF = GOVAXFacility<<FacilityPosition | vaxHostDef<<MessagePosition | StatusError

	// RAM disks (docs/planning/PHASE-96 - RAM disk.md, Decision 8), all
	// govax's own: GOVAX_RAMDISK says which MD unit DEFINE/DEVICE made, its
	// size, and whether a volume it held was thrown away; GOVAX_RAMLIMIT,
	// followed by GOVAX_RAMKEY, a definition that would take the RAM disks
	// past vax.ramdisk.limit; GOVAX_RAMSIZE a disk too small to hold a
	// volume; GOVAX_RAMNOWRITE MOUNT/NOWRITE of a disk with no volume yet.
	GOVAX_RAMDISK    = GOVAXFacility<<FacilityPosition | vaxRAMDisk<<MessagePosition | StatusInfo
	GOVAX_RAMLIMIT   = GOVAXFacility<<FacilityPosition | vaxRAMLimit<<MessagePosition | StatusError
	GOVAX_RAMKEY     = GOVAXFacility<<FacilityPosition | vaxRAMKey<<MessagePosition | StatusInfo
	GOVAX_RAMSIZE    = GOVAXFacility<<FacilityPosition | vaxRAMSize<<MessagePosition | StatusError
	GOVAX_RAMNOWRITE = GOVAXFacility<<FacilityPosition | vaxRAMNoWrite<<MessagePosition | StatusWarning

	// Batch jobs as govax ends (docs/planning/PHASE-98 - batch queues.md,
	// Decision 11), govax's own: GOVAX_JOBSEXECUTING says how many jobs the
	// session runs, which ending it ends; GOVAX_JOBSENDED what became of
	// them, requeued as restarts (/RESTART) or ended with JBC$_QUERESET,
	// as a VMS system's stop leaves them.
	GOVAX_JOBSEXECUTING = GOVAXFacility<<FacilityPosition | vaxJobsExecuting<<MessagePosition | StatusWarning
	GOVAX_JOBSENDED     = GOVAXFacility<<FacilityPosition | vaxJobsEnded<<MessagePosition | StatusInfo

	// GOVAX_DATALSTSYN and GOVAX_ADRLSTSYNX are MACRO-32's "Data list syntax
	// error" and "Address list syntax error": a register name as an item
	// after the first of .BYTE, .WORD, or .LONG, and as an item of
	// .ADDRESS (testdata/err113's MAC113A, VMS 7.1).
	GOVAX_DATALSTSYN = GOVAXFacility<<FacilityPosition | vaxDataListSyntax<<MessagePosition | StatusError
	GOVAX_ADRLSTSYNX = GOVAXFacility<<FacilityPosition | vaxAddressListSyntax<<MessagePosition | StatusError

	// GOVAX_NOTMULTI is a command that works the machine itself, or makes
	// the system again, typed in any session of a multiuser system: it
	// would stop every other user, or delete them.
	GOVAX_NOTMULTI = GOVAXFacility<<FacilityPosition | vaxNotMulti<<MessagePosition | StatusError

	// GOVAX_ONLYMULTI is a command only a multiuser system has: SYSMAN's
	// SHUTDOWN NODE, whose countdown runs while the users work, in a
	// single-user govax, which ends with the console's EXIT.
	GOVAX_ONLYMULTI = GOVAXFacility<<FacilityPosition | vaxOnlyMulti<<MessagePosition | StatusError

	// GOVAX_USESYSMAN is LOGOUT, with or without /SHUTDOWN, at a
	// multiuser system's console when the configuration doesn't allow
	// it to shut the system down (vax.console.logout.shutdown isn't
	// true): it would end every session with no warning, so the
	// operator is sent to SYSMAN's SHUTDOWN NODE, which gives the users
	// their warnings. The session stays logged in.
	GOVAX_USESYSMAN = GOVAXFacility<<FacilityPosition | vaxUseSysman<<MessagePosition | StatusError

	// GOVAX_DISUSER is the warning after the SYSTEM account logs in at
	// the console though DISUSER is set (LGI_BRK_DISUSER may set it after
	// a guesser's tries): the console lets SYSTEM in, as VMS's does, and
	// the system manager is told to clear the flag
	// (docs/planning/PHASE-185 - console logins.md, D.6).
	GOVAX_DISUSER = GOVAXFacility<<FacilityPosition | vaxDisuser<<MessagePosition | StatusWarning

	// GOVAX_NOTOPER is a command only the operator, at the console, may give
	// in a multiuser system, typed in another session: it changes govax
	// itself, or shows what is every user's.
	GOVAX_NOTOPER = GOVAXFacility<<FacilityPosition | vaxNotOper<<MessagePosition | StatusError

	// GOVAX_OPERPRIV is an operator's command given at the console by a
	// session without SYSPRV, where anyone may log in: the commands
	// change govax itself, so they need the privilege as well as the
	// console.
	GOVAX_OPERPRIV = GOVAXFacility<<FacilityPosition | vaxOperPriv<<MessagePosition | StatusError

	// GOVAX_CMDPANIC is a command that a multiuser system ended when
	// govax's own code failed in it (a Go panic), rather than end every
	// user's session; the operator is told the failure (docs/SECURITY.md,
	// finding S1-7).
	GOVAX_CMDPANIC = GOVAXFacility<<FacilityPosition | vaxCmdPanic<<MessagePosition | StatusSevere

	// GOVAX_NOTREMOTE is a command that runs a host program at the host's
	// terminal, typed at a terminal that isn't the console.
	GOVAX_NOTREMOTE = GOVAXFacility<<FacilityPosition | vaxNotRemote<<MessagePosition | StatusError

	// GOVAX_RAMQUOTA, followed by GOVAX_RAMKEY, is an ordinary user's
	// DEFINE/DEVICE that would take the user's RAM disks past
	// vax.ramdisk.user.
	GOVAX_RAMQUOTA = GOVAXFacility<<FacilityPosition | vaxRAMQuota<<MessagePosition | StatusError

	// GOVAX_RAMLABEL is a RAM disk's first MOUNT, which makes its volume,
	// given a label that isn't 1 to 12 letters, digits, dollar signs,
	// underscores, or hyphens: "PROJECT:", with a colon typed after it,
	// say, which would make the volume PROJECT: and its logical name
	// DISK$PROJECT:.
	GOVAX_RAMLABEL = GOVAXFacility<<FacilityPosition | vaxRAMLabel<<MessagePosition | StatusError

	// GOVAX_SHUTPRIV is LOGOUT, with or without /SHUTDOWN, at a multiuser
	// system's console, which would shut the system down, by a process
	// whose current privileges don't include SYSPRV. The session stays
	// logged in.
	GOVAX_SHUTPRIV = GOVAXFacility<<FacilityPosition | vaxShutPriv<<MessagePosition | StatusError

	// govax's --script (docs/planning/PHASE-165 - terminal scripts.md,
	// A.5): GOVAX_SCRIPTSYNTAX is a script that can't be read, which stops
	// govax before it boots; GOVAX_SCRIPTFAIL a WAIT or EXPECT that wasn't
	// met, each with a -GOVAX-I-REASON line; GOVAX_SCRIPTOPT --script
	// with an option or command it can't be used with; GOVAX_SCRIPTEND
	// the script's end, with its count of failures.
	GOVAX_SCRIPTSYNTAX = GOVAXFacility<<FacilityPosition | vaxScriptSyntax<<MessagePosition | StatusSevere
	GOVAX_SCRIPTFAIL   = GOVAXFacility<<FacilityPosition | vaxScriptFail<<MessagePosition | StatusError
	GOVAX_SCRIPTOPT    = GOVAXFacility<<FacilityPosition | vaxScriptOpt<<MessagePosition | StatusSevere
	GOVAX_SCRIPTEND    = GOVAXFacility<<FacilityPosition | vaxScriptEnd<<MessagePosition | StatusInfo

	// The script language (docs/planning/PHASE-176 - script language.md,
	// subtask 6): GOVAX_SCRIPTWARN is the lint's warning about a line of a
	// script, its reason on a -GOVAX-I-REASON line; GOVAX_SCRIPTCHECKED
	// the end of `govax script --check`; GOVAX_SCRIPTCASES the counts of a
	// script's cases, on the line after SCRIPTEND; GOVAX_SCRIPTSEL a
	// choice of cases (--case, --from) the script can't meet, its reason
	// after it.
	GOVAX_SCRIPTWARN    = GOVAXFacility<<FacilityPosition | vaxScriptWarn<<MessagePosition | StatusWarning
	GOVAX_SCRIPTCHECKED = GOVAXFacility<<FacilityPosition | vaxScriptChecked<<MessagePosition | StatusInfo
	GOVAX_SCRIPTCASES   = GOVAXFacility<<FacilityPosition | vaxScriptCases<<MessagePosition | StatusInfo
	GOVAX_SCRIPTSEL     = GOVAXFacility<<FacilityPosition | vaxScriptSel<<MessagePosition | StatusSevere

	// GOVAX_SCRIPTPWD is a run whose login dialogs type passwords that
	// can't be asked for: no one at a terminal, or the asking ended
	// (docs/planning/PHASE-177 - connections.md, Decision 5); its reason
	// is on a -GOVAX-I-REASON line.
	GOVAX_SCRIPTPWD = GOVAXFacility<<FacilityPosition | vaxScriptPwd<<MessagePosition | StatusSevere

	// GOVAX_SCRIPTREQ is a run refused for what a script's REQUIRES asks
	// and the run doesn't have (Decision 8); its reason is on a
	// -GOVAX-I-REASON line.
	GOVAX_SCRIPTREQ = GOVAXFacility<<FacilityPosition | vaxScriptReq<<MessagePosition | StatusSevere

	// govax probe (docs/planning/PHASE-178 - running probes.md, Decision
	// 9): GOVAX_PROBESYNTAX is a mistake in a NAME.probe file, which
	// stops the run before anything starts, its reason on a
	// -GOVAX-I-REASON line (one in a probe's script is SCRIPTSYNTAX);
	// GOVAX_PROBECHECKED the end of `govax probe --check`. A run's:
	// GOVAX_PROBEEND a probe's end, as SCRIPTEND is a script's (its cases'
	// counts on a SCRIPTCASES line after it); GOVAX_PROBEFETCHED the files
	// it brought back; GOVAX_PROBEFETCH a container's files that couldn't
	// be, the volume kept, its reason on a REASON line; GOVAX_PROBESEL
	// --case or --from refused; GOVAX_PROBESRUN the counts of a run of
	// several probes; GOVAX_PROBEPWD a run refused without its
	// passwords, as SCRIPTPWD is a script's.
	GOVAX_PROBESYNTAX  = GOVAXFacility<<FacilityPosition | vaxProbeSyntax<<MessagePosition | StatusSevere
	GOVAX_PROBECHECKED = GOVAXFacility<<FacilityPosition | vaxProbeChecked<<MessagePosition | StatusInfo
	GOVAX_PROBEEND     = GOVAXFacility<<FacilityPosition | vaxProbeEnd<<MessagePosition | StatusInfo
	GOVAX_PROBEFETCHED = GOVAXFacility<<FacilityPosition | vaxProbeFetched<<MessagePosition | StatusInfo
	GOVAX_PROBEFETCH   = GOVAXFacility<<FacilityPosition | vaxProbeFetch<<MessagePosition | StatusError
	GOVAX_PROBESEL     = GOVAXFacility<<FacilityPosition | vaxProbeSel<<MessagePosition | StatusSevere
	GOVAX_PROBESRUN    = GOVAXFacility<<FacilityPosition | vaxProbesRun<<MessagePosition | StatusInfo
	GOVAX_PROBEPWD     = GOVAXFacility<<FacilityPosition | vaxProbePwd<<MessagePosition | StatusSevere

	// GOVAX_PROBEREEL is a probe's reels and disks (its TAPE and DISK
	// lines) that couldn't all be copied to their AS paths, each kept in
	// the exchange directory, its reason on a REASON line.
	GOVAX_PROBEREEL = GOVAXFacility<<FacilityPosition | vaxProbeReel<<MessagePosition | StatusError

	// GOVAX_NOTYET is a qualifier or value govax plans but doesn't yet
	// carry out (INITIALIZE/STRUCTURE=1, /BADBLOCKS), which ends the
	// command.
	GOVAX_NOTYET = GOVAXFacility<<FacilityPosition | vaxNotYet<<MessagePosition | StatusError

	// The VAULT command's (docs/planning/PHASE-204 - tape vault.md,
	// Decision 11): GOVAX_NOVAULT is a system with no vault;
	// GOVAX_VAULTNONE a user with nothing in it; GOVAX_VAULTEXISTS a
	// reel VAULT CREATE would make that is there already, and
	// GOVAX_VAULTNOTFOUND one VAULT SHOW or DELETE names that isn't;
	// GOVAX_VAULTLOADED one in a drive, which VAULT DELETE leaves;
	// GOVAX_VAULTLIMIT a user at vax.vault.limit; GOVAX_VAULTNAME a
	// label or username the vault can't hold; GOVAX_VAULTCREATED and
	// GOVAX_VAULTDELETED are /LOG's.
	GOVAX_NOVAULT       = GOVAXFacility<<FacilityPosition | vaxNoVault<<MessagePosition | StatusError
	GOVAX_VAULTNONE     = GOVAXFacility<<FacilityPosition | vaxVaultNone<<MessagePosition | StatusInfo
	GOVAX_VAULTEXISTS   = GOVAXFacility<<FacilityPosition | vaxVaultExists<<MessagePosition | StatusError
	GOVAX_VAULTNOTFOUND = GOVAXFacility<<FacilityPosition | vaxVaultNotFound<<MessagePosition | StatusError
	GOVAX_VAULTLOADED   = GOVAXFacility<<FacilityPosition | vaxVaultLoaded<<MessagePosition | StatusError
	GOVAX_VAULTLIMIT    = GOVAXFacility<<FacilityPosition | vaxVaultLimit<<MessagePosition | StatusError
	GOVAX_VAULTNAME     = GOVAXFacility<<FacilityPosition | vaxVaultName<<MessagePosition | StatusError
	GOVAX_VAULTCREATED  = GOVAXFacility<<FacilityPosition | vaxVaultCreated<<MessagePosition | StatusSuccess
	GOVAX_VAULTDELETED  = GOVAXFacility<<FacilityPosition | vaxVaultDeleted<<MessagePosition | StatusSuccess

	// A profile's root directory (docs/planning/PHASE-173 - profile
	// roots.md): GOVAX_ROOT is a root govax has just made; GOVAX_ROOTFAIL
	// one it couldn't make, which stops it; GOVAX_ROOTMOVED a file moved
	// into the default profile's new root from the profile directory, and
	// GOVAX_ROOTNOTMOVED one that couldn't be; GOVAX_ROOTBUSY those files
	// in use by an older govax, which stops it before anything moves.
	GOVAX_ROOT         = GOVAXFacility<<FacilityPosition | vaxRoot<<MessagePosition | StatusInfo
	GOVAX_ROOTFAIL     = GOVAXFacility<<FacilityPosition | vaxRootFail<<MessagePosition | StatusSevere
	GOVAX_ROOTMOVED    = GOVAXFacility<<FacilityPosition | vaxRootMoved<<MessagePosition | StatusInfo
	GOVAX_ROOTNOTMOVED = GOVAXFacility<<FacilityPosition | vaxRootNotMoved<<MessagePosition | StatusWarning
	GOVAX_ROOTBUSY     = GOVAXFacility<<FacilityPosition | vaxRootBusy<<MessagePosition | StatusSevere

	// A profile's root when "govax config remove" deletes the profile:
	// GOVAX_ROOTDELETED is the root deleted with it, GOVAX_ROOTKEPT one
	// vax.root names, which is kept, and GOVAX_ROOTNOTDEL one that
	// couldn't be deleted, which stops the profile's delete.
	GOVAX_ROOTDELETED = GOVAXFacility<<FacilityPosition | vaxRootDeleted<<MessagePosition | StatusInfo
	GOVAX_ROOTKEPT    = GOVAXFacility<<FacilityPosition | vaxRootKept<<MessagePosition | StatusInfo
	GOVAX_ROOTNOTDEL  = GOVAXFacility<<FacilityPosition | vaxRootNotDel<<MessagePosition | StatusError

	// A key "govax config copy" leaves out, so that the two profiles
	// don't share a root or a file of the system's.
	GOVAX_NOTCOPIED = GOVAXFacility<<FacilityPosition | vaxNotCopied<<MessagePosition | StatusInfo

	// A configuration key govax no longer reads, told at a start
	// (docs/planning/PHASE-187 - starting a multiuser system.md):
	// GOVAX_KEYRETIRED is the key, what replaces it on a -GOVAX-I-REASON
	// line; GOVAX_KEYSET a key and value that keep the profile's system
	// as the retired keys made it.
	GOVAX_KEYRETIRED = GOVAXFacility<<FacilityPosition | vaxKeyRetired<<MessagePosition | StatusWarning
	GOVAX_KEYSET     = GOVAXFacility<<FacilityPosition | vaxKeySet<<MessagePosition | StatusInfo

	// GOVAX_OBJECTS is a file of the security settings kept across a
	// boot (VMS$OBJECTS.DAT, VMS$AUDIT_SERVER.DAT) not read as the system
	// started (the settings as shipped then) or not written after a
	// change; a -GOVAX-I-REASON line says why.
	GOVAX_OBJECTS = GOVAXFacility<<FacilityPosition | vaxObjects<<MessagePosition | StatusWarning

	// GOVAX_NOJOURNAL is SET AUDIT/AUDIT's word that govax records no
	// audits: the settings are kept and shown, and no journal written.
	GOVAX_NOJOURNAL = GOVAXFacility<<FacilityPosition | vaxNoJournal<<MessagePosition | StatusInfo

	// The host's locks (internal/hostdiag), for the console and the host
	// log only: GOVAX_HOSTLOCK is a file found locked, with GOVAX_HOLDER
	// for each process that holds it; GOVAX_HOSTFREE one obtained after
	// that; GOVAX_HOSTWAIT one govax still waits for; GOVAX_NOLOCK one
	// used without a lock, its file system having none.
	GOVAX_HOSTLOCK = GOVAXFacility<<FacilityPosition | vaxHostLock<<MessagePosition | StatusInfo
	GOVAX_HOLDER   = GOVAXFacility<<FacilityPosition | vaxHolder<<MessagePosition | StatusInfo
	GOVAX_HOSTFREE = GOVAXFacility<<FacilityPosition | vaxHostFree<<MessagePosition | StatusInfo
	GOVAX_HOSTWAIT = GOVAXFacility<<FacilityPosition | vaxHostWait<<MessagePosition | StatusWarning
	GOVAX_NOLOCK   = GOVAXFacility<<FacilityPosition | vaxNoLock<<MessagePosition | StatusWarning

	// GOVAX_PROCFAIL is a process ended because govax itself failed while
	// carrying out something for it (a service's Go error): for the
	// console and the host log only, as the host's locks are. The process
	// sees SS$_BUGCHECK.
	GOVAX_PROCFAIL = GOVAXFacility<<FacilityPosition | vaxProcFail<<MessagePosition | StatusError

	// GOVAX_VAULTBUSY is a container VAULT DELETE leaves, since another
	// govax process has it.
	GOVAX_VAULTBUSY = GOVAXFacility<<FacilityPosition | vaxVaultBusy<<MessagePosition | StatusError
)

func init() {
	DefineMessage(GOVAX_HALTED, GOVAXFacility, "HALTED", "CPU halted")
	DefineMessage(GOVAX_HALTED_SILENT, GOVAXFacility, "HALTED", "CPU halted")
	DefineMessage(GOVAX_INSTLIM, GOVAXFacility, "INSTLIM", "instruction limit exceeded")
	DefineMessage(GOVAX_TIMELIM, GOVAXFacility, "TIMELIM", "time limit exceeded")
	DefineMessage(GOVAX_ATTENTION, GOVAXFacility, "ATTENTION", "user requested attention (Ctrl/C)")
	DefineMessage(GOVAX_NOHANDLER, GOVAXFacility, "NOHANDLER", "no exception handler installed for this SCB vector")
	DefineMessage(GOVAX_UNHANDLED, GOVAXFacility, "UNHANDLED", "exception vector is zero")
	DefineMessage(GOVAX_IMMOPND, GOVAXFacility, "IMMOPND", "cannot store to an immediate operand")
	DefineMessage(GOVAX_CALLRET, GOVAXFacility, "CALLRET", "console call returned")

	DefineMessage(GOVAX_BADREG, GOVAXFacility, "BADREG", "Invalid register specification")
	DefineMessage(GOVAX_BADOPCODE, GOVAXFacility, "BADOPCODE", "Invalid opcode !Q")
	DefineMessage(GOVAX_BADOPERANDS, GOVAXFacility, "BADOPERANDS", "Instruction !S: insufficient operands")
	DefineMessage(GOVAX_OPERANDERR, GOVAXFacility, "OPERANDERR", "Instruction !S operand !D")
	DefineMessage(GOVAX_DEFARG, GOVAXFacility, "DEFARG", "DEFINED() requires an argument")
	DefineMessage(GOVAX_DEFQUOTE, GOVAXFacility, "DEFQUOTE", "DEFINED() requires a quoted symbol name")
	DefineMessage(GOVAX_BADOPCODEAT, GOVAXFacility, "BADOPCODEAT", "Invalid opcode at !XL")
	DefineMessage(GOVAX_INTERNAL, GOVAXFacility, "INTERNAL", "Internal error: !S")
	DefineMessage(GOVAX_INDEXNEST, GOVAXFacility, "INDEXNEST", "Indexed addressing mode may not nest")
	DefineMessage(GOVAX_INCLUDEDEPTH, GOVAXFacility, "INCLUDEDEPTH", "Include nesting too deep (possible cycle)")
	DefineMessage(GOVAX_NOTLIVE, GOVAXFacility, "NOTLIVE", "!S is not supported outside a live console/VM")
	DefineMessage(GOVAX_DATARANGE, GOVAXFacility, "DATARANGE", "!S value !D out of range")
	DefineMessage(GOVAX_UNDEFSYM, GOVAXFacility, "UNDEFSYM", "Undefined symbol !Q")
	DefineMessage(GOVAX_NEEDMICRO, GOVAXFacility, "NEEDMICRO", "!S requires .MICROKERNEL")
	DefineMessage(GOVAX_SCBCODE, GOVAXFacility, "SCBCODE", ".SCB vector code !XL out of range")
	DefineMessage(GOVAX_SCBALIGN, GOVAXFacility, "SCBALIGN", ".SCB target address !XL is not quadword aligned")
	DefineMessage(GOVAX_SCBSTACK, GOVAXFacility, "SCBSTACK", ".SCB: invalid stack specifier")
	DefineMessage(GOVAX_ALIGNZERO, GOVAXFacility, "ALIGNZERO", ".ALIGN size must be nonzero")
	DefineMessage(GOVAX_REGIONSPEC, GOVAXFacility, "REGIONSPEC", ".REGION: invalid region specifier")
	DefineMessage(GOVAX_BADSCALE, GOVAXFacility, "BADSCALE", "Unsupported operand scale !D")
	DefineMessage(GOVAX_NEEDHASH, GOVAXFacility, "NEEDHASH", "Implicit immediate operand requires '#'")
	DefineMessage(GOVAX_BADSHORTLIT, GOVAXFacility, "BADSHORTLIT", "Invalid short literal syntax")
	DefineMessage(GOVAX_SHORTRANGE, GOVAXFacility, "SHORTRANGE", "Short literal out of range")
	DefineMessage(GOVAX_BADSHORTFLOAT, GOVAXFacility, "BADSHORTFLOAT", "Value is not a valid short float literal")
	DefineMessage(GOVAX_BADMODE, GOVAXFacility, "BADMODE", "Invalid addressing mode")
	DefineMessage(GOVAX_BADIMMLIT, GOVAXFacility, "BADIMMLIT", "Invalid immediate literal syntax")
	DefineMessage(GOVAX_FLOATRANGE, GOVAXFacility, "FLOATRANGE", "Floating literal out of range")
	DefineMessage(GOVAX_DUPSYM, GOVAXFacility, "DUPSYM", "Duplicate symbol definition !Q")
	DefineMessage(GOVAX_SYMDCLEXTR, GOVAXFacility, "SYMDCLEXTR", "Symbol !Q declared external")
	DefineMessage(GOVAX_SYMDEFINMO, GOVAXFacility, "SYMDEFINMO", "Symbol !Q is defined in module")
	DefineMessage(GOVAX_FWDWORD, GOVAXFacility, "FWDWORD", "Forward reference displacement !D out of word range")
	DefineMessage(GOVAX_FWDBYTE, GOVAXFacility, "FWDBYTE", "Forward reference displacement !D out of byte range")
	DefineMessage(GOVAX_BADFLOAT, GOVAXFacility, "BADFLOAT", "Invalid floating point value !Q")
	DefineMessage(GOVAX_FWDOPERATOR, GOVAXFacility, "FWDOPERATOR", "A forward-referenced symbol cannot be combined with an operator")
	DefineMessage(GOVAX_DIVZERO, GOVAXFacility, "DIVZERO", "Division by zero")
	DefineMessage(GOVAX_INCOMPLETENUM, GOVAXFacility, "INCOMPLETENUM", "Incomplete numeric value")
	DefineMessage(GOVAX_FLOATHERE, GOVAXFacility, "FLOATHERE", "Floating point value not valid here")
	DefineMessage(GOVAX_BADDECIMAL, GOVAXFacility, "BADDECIMAL", "Invalid decimal constant")
	DefineMessage(GOVAX_BADHEX, GOVAXFacility, "BADHEX", "Invalid hexadecimal constant")
	DefineMessage(GOVAX_BADCHARLIT, GOVAXFacility, "BADCHARLIT", "Invalid character literal")
	DefineMessage(GOVAX_UNTERMCHAR, GOVAXFacility, "UNTERMCHAR", "Unterminated character literal")
	DefineMessage(GOVAX_CHARTOOLONG, GOVAXFacility, "CHARTOOLONG", "Character literal too long")
	DefineMessage(GOVAX_BADMASK, GOVAXFacility, "BADMASK", "Invalid register mask")
	DefineMessage(GOVAX_BADMASKENTRY, GOVAXFacility, "BADMASKENTRY", "Invalid register mask entry !Q")
	DefineMessage(GOVAX_NOCLOSE, GOVAXFacility, "NOCLOSE", "Missing closing delimiter !Q")
	DefineMessage(GOVAX_BADSTRING, GOVAXFacility, "BADSTRING", "Invalid string delimiter !Q")
	DefineMessage(GOVAX_BADDIGIT, GOVAXFacility, "BADDIGIT", "Invalid digit for radix !D")
	DefineMessage(GOVAX_BADCOND, GOVAXFacility, "BADCOND", "Invalid conditional assembly: !S")
	DefineMessage(GOVAX_NOCOND, GOVAXFacility, "NOCOND", "!S is not inside a conditional assembly block")
	DefineMessage(GOVAX_NOENDC, GOVAXFacility, "NOENDC", "Missing .ENDC: !D conditional assembly block(s) still open")
	DefineMessage(GOVAX_CONDDEPTH, GOVAXFacility, "CONDDEPTH", "Conditional assembly blocks nested more than !D deep")
	DefineMessage(GOVAX_NOTMACRO, GOVAXFacility, "NOTMACRO", "!S is not a MACRO-32 directive")
	DefineMessage(GOVAX_RELEXPR, GOVAXFacility, "RELEXPR", "Relocatable or external value not allowed here")
	DefineMessage(GOVAX_MACROONLY, GOVAXFacility, "MACROONLY", "!S is only valid in MACRO-32 source")
	DefineMessage(GOVAX_PSECTATTR, GOVAXFacility, "PSECTATTR", "Invalid program section attribute !Q")
	DefineMessage(GOVAX_PSECTCONFLICT, GOVAXFacility, "PSECTCONFLICT", "Attribute !S conflicts with the definition of program section !S")
	DefineMessage(GOVAX_ABSDATA, GOVAXFacility, "ABSDATA", "Code or data can't be stored in absolute program section !S")
	DefineMessage(GOVAX_ALIGNPSECT, GOVAXFacility, "ALIGNPSECT", "Alignment 2^!D exceeds the alignment of program section !S")
	DefineMessage(GOVAX_PSECTSTACK, GOVAXFacility, "PSECTSTACK", "Program section context stack is !S")
	DefineMessage(GOVAX_TOOMANYPSECTS, GOVAXFacility, "TOOMANYPSECTS", "More than !D program sections")
	DefineMessage(GOVAX_BADKEYWORD, GOVAXFacility, "BADKEYWORD", "!S: unknown keyword !Q")
	DefineMessage(GOVAX_ENTRYMASK, GOVAXFacility, "ENTRYMASK", "Entry mask !XW uses a reserved register (R0, R1, AP, or FP)")
	DefineMessage(GOVAX_NOTENTRY, GOVAXFacility, "NOTENTRY", "!S is not an entry point")
	DefineMessage(GOVAX_NOTGLOBAL, GOVAXFacility, "NOTGLOBAL", "A local label can't be global: !S")
	DefineMessage(GOVAX_IGNORED, GOVAXFacility, "IGNORED", "!S is not supported and was ignored")
	DefineMessage(GOVAX_EXTRATEXT, GOVAXFacility, "EXTRATEXT", "Unexpected text !Q at end of statement")
	DefineMessage(GOVAX_NOENDM, GOVAXFacility, "NOENDM", "Missing .ENDM for macro !S")
	DefineMessage(GOVAX_ENDMNAME, GOVAXFacility, "ENDMNAME", ".ENDM !S does not match macro !S")
	DefineMessage(GOVAX_NOTINDEF, GOVAXFacility, "NOTINDEF", "!S is not inside a macro definition")
	DefineMessage(GOVAX_NOTINMACRO, GOVAXFacility, "NOTINMACRO", "!S is not inside a macro expansion or repeat block")
	DefineMessage(GOVAX_MACRONAME, GOVAXFacility, "MACRONAME", "Missing or invalid macro name !Q")
	DefineMessage(GOVAX_MACRODEPTH, GOVAXFacility, "MACRODEPTH", "Macro expansions nested more than !D deep")
	DefineMessage(GOVAX_TOOMNYARGS, GOVAXFacility, "TOOMNYARGS", "Too many arguments in call of macro !S")
	DefineMessage(GOVAX_BADFORMAL, GOVAXFacility, "BADFORMAL", "Invalid formal argument !Q")
	DefineMessage(GOVAX_BADOPERATOR, GOVAXFacility, "BADOPERATOR", "Wrong number of arguments to string operator !S")
	DefineMessage(GOVAX_NOENDR, GOVAXFacility, "NOENDR", "Missing .ENDR for !S repeat block")
	DefineMessage(GOVAX_NOTINREPEAT, GOVAXFacility, "NOTINREPEAT", "!S is not inside a repeat block")
	DefineMessage(GOVAX_GENERR, GOVAXFacility, "GENERR", "Generated ERROR: !S")
	DefineMessage(GOVAX_GENWRN, GOVAXFacility, "GENWRN", "Generated WARNING: !S")
	DefineMessage(GOVAX_ILLSYMLEN, GOVAXFacility, "ILLSYMLEN", "Symbol exceeds 31 characters")
	DefineMessage(GOVAX_UNDEFMACRO, GOVAXFacility, "UNDEFMACRO", "Macro !S is not in any macro library")
	DefineMessage(GOVAX_LIBREAD, GOVAXFacility, "LIBREAD", "Reading macro !S from its library")
	DefineMessage(GOVAX_NOLIBRESOLVER, GOVAXFacility, "NOLIBRESOLVER", ".LIBRARY !Q: no library resolver configured")
	DefineMessage(GOVAX_LIBRARY, GOVAXFacility, "LIBRARY", ".LIBRARY !Q")
	DefineMessage(GOVAX_MODEACCESS, GOVAXFacility, "MODEACCESS", "!S mode isn't allowed for !S operand")
	DefineMessage(GOVAX_ILLEXPR, GOVAXFacility, "ILLEXPR", "Illegal expression")
	DefineMessage(GOVAX_BADPACKED, GOVAXFacility, "BADPACKED", "Invalid packed decimal string")
	DefineMessage(GOVAX_DIRSYNX, GOVAXFacility, "DIRSYNX", "Directive syntax error")
	DefineMessage(GOVAX_INDEXBASE, GOVAXFacility, "INDEXBASE", "Index register !S is also the base register of the operand")
	DefineMessage(GOVAX_PCREGISTER, GOVAXFacility, "PCREGISTER", "PC can't be used as a register operand here")
	DefineMessage(GOVAX_OUTOFPHASE, GOVAXFacility, "OUTOFPHASE", "Label !S is defined again later")
	DefineMessage(GOVAX_BRANCHRANGE, GOVAXFacility, "BRANCHRANGE", "Branch displacement !D out of range")
	DefineMessage(GOVAX_DIVZEROWARN, GOVAXFacility, "DIVZERO", "Division by zero")

	DefineMessage(GOVAX_NOTSUBPROC, GOVAXFacility, "NOTSUBPROC", "!S is not available in a subprocess")
	DefineMessage(GOVAX_HOSTCMD, GOVAXFacility, "HOSTCMD", "host command !S failed")

	DefineMessage(GOVAX_GRAMMAR, GOVAXFacility, "GRAMMAR", "loading command grammar")
	DefineMessage(GOVAX_SYSGRAMMAR, GOVAXFacility, "SYSGRAMMAR", "!S on the system volume not used - using the built-in one")
	DefineMessage(GOVAX_HOSTDEF, GOVAXFacility, "HOSTDEF", "!S is a host directory - set the default to a mounted volume, and name a host file with a path (\"./name\") or /HOST")
	DefineMessage(GOVAX_RAMDISK, GOVAXFacility, "RAMDISK", "!S defined, !UL blocks!S")
	DefineMessage(GOVAX_RAMLIMIT, GOVAXFacility, "RAMLIMIT", "RAM disks would total !UL blocks, over the limit of !UL")
	DefineMessage(GOVAX_RAMKEY, GOVAXFacility, "RAMKEY", "the limit is configuration key !S")
	DefineMessage(GOVAX_RAMQUOTA, GOVAXFacility, "RAMQUOTA", "your RAM disks would total !UL blocks (quota !UL)")
	DefineMessage(GOVAX_RAMSIZE, GOVAXFacility, "RAMSIZE", "a RAM disk must have at least !UL blocks, not !UL")
	DefineMessage(GOVAX_RAMNOWRITE, GOVAXFacility, "RAMNOWRITE", "!S has no volume - its first mount must be writable")
	DefineMessage(GOVAX_JOBSEXECUTING, GOVAXFacility, "JOBSEXECUTING", "!S executing - ending govax ends !S")
	DefineMessage(GOVAX_JOBSENDED, GOVAXFacility, "JOBSENDED", "batch jobs requeued to restart: !UL, ended (queue reset): !UL")
	DefineMessage(GOVAX_DATALSTSYN, GOVAXFacility, "DATALSTSYN", "Data list syntax error")
	DefineMessage(GOVAX_ADRLSTSYNX, GOVAXFacility, "ADRLSTSYNX", "Address list syntax error")
	DefineMessage(GOVAX_NOTMULTI, GOVAXFacility, "NOTMULTI", "!S is not available in multiuser mode")
	DefineMessage(GOVAX_ONLYMULTI, GOVAXFacility, "ONLYMULTI", "!S is available only in multiuser mode")
	DefineMessage(GOVAX_USESYSMAN, GOVAXFacility, "USESYSMAN", "LOGOUT can't shut down the system - use SYSMAN SHUTDOWN NODE")
	DefineMessage(GOVAX_DISUSER, GOVAXFacility, "DISUSER", "SYSTEM is disabled and may log in only at the console")
	DefineMessage(GOVAX_NOTOPER, GOVAXFacility, "NOTOPER", "!S is an operator command - use the console")
	DefineMessage(GOVAX_OPERPRIV, GOVAXFacility, "OPERPRIV", "!S is an operator command and needs SYSPRV")
	DefineMessage(GOVAX_CMDPANIC, GOVAXFacility, "CMDPANIC", "internal error in the command !S, which was ended - tell the system manager")
	DefineMessage(GOVAX_NOTREMOTE, GOVAXFacility, "NOTREMOTE", "!S is not available on a remote terminal")
	DefineMessage(GOVAX_SHUTPRIV, GOVAXFacility, "SHUTPRIV", "a shutdown needs SYSPRV: SET PROCESS/PRIVILEGES=SYSPRV first")
	DefineMessage(GOVAX_RAMLABEL, GOVAXFacility, "RAMLABEL", "!S is not a volume label: give 1 to 12 letters, digits, $, _, or -")
	DefineMessage(GOVAX_ALLOCVAX, GOVAXFacility, "ALLOCVAX", "allocating initial VAX")
	DefineMessage(GOVAX_MISSINGEND, GOVAXFacility, "MISSINGEND", "Missing .END statement")
	DefineMessage(GOVAX_SCRIPTSYNTAX, GOVAXFacility, "SCRIPTSYNTAX", "syntax error in script !S at line !UL")
	DefineMessage(GOVAX_SCRIPTFAIL, GOVAXFacility, "SCRIPTFAIL", "script !S failed at line !UL")
	DefineMessage(GOVAX_SCRIPTOPT, GOVAXFacility, "SCRIPTOPT", "--script cannot be used with !S")
	DefineMessage(GOVAX_SCRIPTEND, GOVAXFacility, "SCRIPTEND", "script !S ended, !S")
	DefineMessage(GOVAX_SCRIPTWARN, GOVAXFacility, "SCRIPTWARN", "possible error in script !S at line !S")
	DefineMessage(GOVAX_SCRIPTCHECKED, GOVAXFacility, "SCRIPTCHECKED", "script !S checked, !S, !S")
	DefineMessage(GOVAX_SCRIPTCASES, GOVAXFacility, "SCRIPTCASES", "!S")
	DefineMessage(GOVAX_SCRIPTSEL, GOVAXFacility, "SCRIPTSEL", "cases can't be chosen from script !S")
	DefineMessage(GOVAX_SCRIPTPWD, GOVAXFacility, "SCRIPTPWD", "script !S can't be run without its passwords")
	DefineMessage(GOVAX_SCRIPTREQ, GOVAXFacility, "SCRIPTREQ", "script !S's requirement at line !UL can't be met")
	DefineMessage(GOVAX_PROBESYNTAX, GOVAXFacility, "PROBESYNTAX", "syntax error in probe !S at line !UL")
	DefineMessage(GOVAX_PROBECHECKED, GOVAXFacility, "PROBECHECKED", "probe !S checked, !S, !S, !S")
	DefineMessage(GOVAX_PROBEEND, GOVAXFacility, "PROBEEND", "probe !S ended, !S")
	DefineMessage(GOVAX_PROBEFETCHED, GOVAXFacility, "PROBEFETCHED", "probe !S fetched !S")
	DefineMessage(GOVAX_PROBEFETCH, GOVAXFacility, "PROBEFETCH", "probe !S's files can't all be fetched; the exchange volume !S is kept")
	DefineMessage(GOVAX_PROBESEL, GOVAXFacility, "PROBESEL", "cases can't be chosen from probe !S")
	DefineMessage(GOVAX_PROBESRUN, GOVAXFacility, "PROBESRUN", "!S run: !S passed, !S failed")
	DefineMessage(GOVAX_PROBEPWD, GOVAXFacility, "PROBEPWD", "probe !S can't be run without its passwords")
	DefineMessage(GOVAX_NOTYET, GOVAXFacility, "NOTYET", "!S is not yet supported")
	DefineMessage(GOVAX_PROBEREEL, GOVAXFacility, "PROBEREEL", "probe !S's reels and disks can't all be brought back; each is kept in !S")
	DefineMessage(GOVAX_ROOT, GOVAXFacility, "ROOT", "host root directory is !S")
	DefineMessage(GOVAX_ROOTFAIL, GOVAXFacility, "ROOTFAIL", "host root directory !S can't be made")
	DefineMessage(GOVAX_ROOTMOVED, GOVAXFacility, "ROOTMOVED", "moved !S from !S")
	DefineMessage(GOVAX_ROOTNOTMOVED, GOVAXFacility, "ROOTNOTMOVED", "!S was not moved from !S")
	DefineMessage(GOVAX_ROOTBUSY, GOVAXFacility, "ROOTBUSY", "another govax session is using !S - end it first")
	DefineMessage(GOVAX_ROOTDELETED, GOVAXFacility, "ROOTDELETED", "host root directory !S deleted")
	DefineMessage(GOVAX_ROOTKEPT, GOVAXFacility, "ROOTKEPT", "host root directory !S kept, since vax.root names it")
	DefineMessage(GOVAX_ROOTNOTDEL, GOVAXFacility, "ROOTNOTDEL", "host root directory !S was not deleted")
	DefineMessage(GOVAX_NOTCOPIED, GOVAXFacility, "NOTCOPIED", "!S not copied, so that the profiles don't share !S")
	DefineMessage(GOVAX_KEYRETIRED, GOVAXFacility, "KEYRETIRED", "configuration key !S is retired")
	DefineMessage(GOVAX_KEYSET, GOVAXFacility, "KEYSET", "the same system needs !S")
	DefineMessage(GOVAX_OBJECTS, GOVAXFacility, "OBJECTS", "!S not !S")
	DefineMessage(GOVAX_VAULTBUSY, GOVAXFacility, "VAULTBUSY", "!S of user !S is in use by another govax session")
	DefineMessage(GOVAX_HOSTLOCK, GOVAXFacility, "HOSTLOCK", "!S is locked")
	DefineMessage(GOVAX_HOLDER, GOVAXFacility, "HOLDER", "held by !S")
	DefineMessage(GOVAX_HOSTFREE, GOVAXFacility, "HOSTFREE", "!S is no longer locked by another session")
	DefineMessage(GOVAX_HOSTWAIT, GOVAXFacility, "HOSTWAIT", "waiting for the lock on !S")
	DefineMessage(GOVAX_NOLOCK, GOVAXFacility, "NOLOCK", "!S is used without a lock")
	DefineMessage(GOVAX_PROCFAIL, GOVAXFacility, "PROCFAIL", "process !S of user !S failed at PC !S")
	DefineMessage(GOVAX_NOJOURNAL, GOVAXFacility, "NOJOURNAL", "audit settings kept, but no audit journal is written")
	DefineMessage(GOVAX_NOVAULT, GOVAXFacility, "NOVAULT", "this system has no vault")
	DefineMessage(GOVAX_VAULTNONE, GOVAXFacility, "VAULTNONE", "user !S has nothing in the vault")
	DefineMessage(GOVAX_VAULTEXISTS, GOVAXFacility, "VAULTEXISTS", "reel !S of user !S is already in the vault")
	DefineMessage(GOVAX_VAULTNOTFOUND, GOVAXFacility, "VAULTNOTFOUND", "user !S has no reel or disk !S in the vault")
	DefineMessage(GOVAX_VAULTLOADED, GOVAXFacility, "VAULTLOADED", "!S of user !S is in drive !S")
	DefineMessage(GOVAX_VAULTLIMIT, GOVAXFacility, "VAULTLIMIT", "user !S has !UL reels and disks in the vault, its limit")
	DefineMessage(GOVAX_VAULTNAME, GOVAXFacility, "VAULTNAME", "the vault cannot hold the !S !S")
	DefineMessage(GOVAX_VAULTCREATED, GOVAXFacility, "VAULTCREATED", "reel !S created in the vault for user !S")
	DefineMessage(GOVAX_VAULTDELETED, GOVAXFacility, "VAULTDELETED", "!S deleted from the vault for user !S")
}

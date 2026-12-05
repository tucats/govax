package vmserrors

// CLI facility message IDs -- internal/console's command-line/monitor
// diagnostics, plus internal/dcl's grammar-parsing diagnostics.
// Private: only the composite CLI_* codes below are part of this package's
// public API.
const (
	cliUnkverb uint32 = iota + 1

	// internal/console (the interactive monitor), roughly in the order
	// its files (exam/disasm/run/misc/show/dispatch/vminit/asm/machine/
	// expr/set) encounter them.
	cliBadReg
	cliDisasm
	cliActivate
	cliFixup
	cliNoScratch
	cliUntermStr
	cliNotImpl
	cliNoStringPool
	cliNoPoolSize
	cliNoPool
	cliBadCount
	cliNoFrames
	cliUndefSym
	cliNoProfile
	cliNoModes
	cliBadOpcode
	cliNeedRTL
	cliBadHexVal
	cliNeedDep
	cliNeedPages
	cliNoFile
	cliNeedEntry
	cliIncompleteArgs
	cliNeedComma
	cliBadRange
	cliNeedDeposit
	cliNeedSetArg
	cliNeedRadix
	cliBadRadixVal
	cliNeedBreakAddr
	cliBadSetSyntax
	cliBadDebugFlag
	cliNeedRomNvram
	cliNeedFilename
	cliVMTooLarge
	cliS0TooSmall
	cliAssembling
	cliDepositing
	cliNoVAX
	cliNotKernel
	cliDivZero
	cliNeedExpr
	cliNeedParen
	cliDefArg
	cliDefQuote
	cliBadRadixPrefix
	cliBadNumber
	cliBadRadix
	cliSpoolOvf
	cliNeedStepMode
	cliNeedBreakOpcode
	cliInvSetPSL
	cliNeedMode
	cliBadMode
	cliBadPTEField
	cliBadQualPrefix

	// internal/dcl (the DCL command-grammar interpreter).
	cliUnrecognized
	cliAmbiguous
	cliLineErr
	cliOutside
	cliBadSwitch
	cliRedefined
	cliBadDirective
	cliNoGrammar
	cliEmptyStatement
	cliDisallowExpr
	cliUntermQuote
	cliBadDisallow
	cliNoHandler
	cliAliasNotFound
	cliQualAliasNotFound
	cliTypeNotFound
	cliSyntaxNotFound
	cliDisallowNotFound
	cliKeywordSyntaxNotFound
	cliEmptyCommand
	cliExtraParameter
	cliBadParameter
	cliNeedQualifierName
	cliNoNegate
	cliNoQualifierValue
	cliNeedQualifierValue
	cliBadQualifier
	cliUnknownType
	cliMissingParameter
	cliBadQualifierCombo
	cliBadInteger
	cliParamNotFound
	cliBadFileSpec

	// docs/planning/PHASE-23.md subtask 6: DELETE's own "no version specified"
	// argument-validation failure -- see internal/rms.VersionRequiredError.
	cliNeedVersion

	// docs/planning/PHASE-23.md subtask 7: PURGE's own invalid /LIMIT value -- see
	// internal/rms.InvalidLimitError.
	cliBadLimit

	// docs/planning/PHASE-25.md subtask 5: internal/dcl's list values.
	cliEmptyElement

	// docs/planning/PHASE-25.md subtask 6: INITIALIZE/CONTAINER's failure, which
	// used to borrow SS_BADPARAM's message text.
	cliInitFail

	// docs/planning/PHASE-27.md subtask 10: the MACRO command.
	cliAsmErrors
	cliAsmWarning
	cliObjWrite

	// docs/planning/PHASE-30.md: the LINK command.
	cliLinking

	// docs/planning/PHASE-28.md subtask 7: the LIBRARY command.
	cliLibrary
	cliLibWarning
	cliLibInserted
	cliLibReplaced
	cliLibDeleted

	// docs/planning/PHASE-29.md subtask 5: MACRO's listing.
	cliLisWrite

	// docs/planning/PHASE-34.md (2026-10-04): DCL symbols and foreign commands.
	cliExpSyn
	cliSymDepth

	// docs/planning/PHASE-38.md: the ANALYZE command.
	cliAnalyze
	cliAnalyzeErrors

	// DIRECTORY's /VERSIONS value.
	cliBadVersions

	// docs/planning/PHASE-50 - DCL command procedures.md: @ and command levels.
	cliMaxParm
	cliMaxDepth
	cliSkpDat

	// docs/planning/PHASE-50 - DCL command procedures.md: symbol substitution and
	// expressions.
	cliUndSym
	cliIvOper
	cliIvFnam
	cliArgReq
	cliNoParen
	cliIvChar
	cliAbFnam
	cliSymDel
	cliNoComd
	cliDefOvf
	cliIvVerb
	cliAbVerb
	cliLexNotImpl
	cliNoThen
	cliInsfPrm
	cliNoLbls
	cliUsGoto
	cliMsngEnds
	cliInvIfNest
	cliInvGosub
	cliGosubMax
	cliUsGosub
	cliBadRet
	cliUsCall
	cliInvCall

	// docs/planning/PHASE-50 - DCL command procedures.md: lexical functions.
	cliIvKeyw
	cliIvSymb
	cliInvRange
	cliIvATime
	cliIvDTime
	cliIvValu

	// docs/planning/PHASE-50 - DCL command procedures.md: verification.
	cliConflict
	cliInvPrefix
	cliUndFil
	cliTknOvf
	cliOnErr
	cliStrTooLng

	// docs/planning/PHASE-51 - DCL follow-ups.md: F$CONTEXT.
	cliFrznCtx
	cliNotCtx
	cliInvCtxTyp

	// docs/planning/PHASE-57 - LIB CLI access.md: the probe's answers.
	cliBufOvf

	// docs/planning/PHASE-67 - address space under paging.md: VMINIT's /P1 with
	// paging on.
	cliP1TooSmall

	// docs/planning/PHASE-74 - FORTRAN plan.md: the FORTRAN command.
	cliForErrors
	cliForWarnings
	cliForSameFile
	cliForContRange
	cliForAlign
	cliForShow
	cliForCheck
	cliForWarnKey
	cliForStandard
	cliForDebug
	_ // FOROBJECT's, retired: /OBJECT no longer needs /MACRO's file (Phase 138)

	// docs/planning/PHASE-83 - FORTRAN and VMS.md: FORTRAN's +-lists.
	cliForNoSource

	// docs/planning/PHASE-88 - keyed index files.md: DCL's own messages for a
	// qualifier's value.
	cliValReq
	cliIVQUAL
	cliNOVALU
	cliAbKeyw

	// docs/planning/PHASE-90 - VMS help.md: HELP's qualifiers that wait for a later
	// phase.
	cliHelpNotImpl

	// docs/planning/PHASE-93 - file protection.md: protection codes.
	cliIvProt
	_ // SET PROTECTION of a file's NOTIMPL until Phase 93's subtask 11
	cliDirect
	cliNoList

	// docs/planning/PHASE-99 - Fortran 90.md: FORTRAN's /SOURCE_FORM.
	cliForSourceForm

	// docs/planning/PHASE-106 - Fortran 90 modules.md: FORTRAN's /MODULE and
	// /MODULE_PATH.
	cliForModuleDir

	// The grammar's SYNONYM statement: two qualifiers that are one
	// setting, the last given winning (LOGOUT's /BRIEF and /FULL).
	cliBadSynonym
	cliSynonymNotFound

	// docs/planning/PHASE-116 - DIFFERENCES.md: a qualifier only a parameter
	// takes, given after the verb, and a number that isn't one.
	cliIvqLoc
	cliNumber

	// docs/planning/PHASE-119 - PLI support.md: the PLI command.
	cliPliErrors
	cliPliWarnings
	cliPliSameFile
	cliPliNoSource

	// docs/planning/PHASE-132 - PLI compiler usability.md: the PLI
	// command's keyword qualifiers.
	cliPliKeyword

	// docs/planning/PHASE-142 - DCL API support.md: DISALLOW expressions
	// and keyword values.
	cliDisallowAmbiguous
	cliOneVal

	// docs/planning/PHASE-142 - DCL API support.md, Part B: what VMS 7.1's
	// DCL said of a command parsed by a CLD's table.
	cliNotNeg
	cliParmDel
	cliIgnQual
	cliNoQual
	cliCmdTableFile

	// docs/planning/PHASE-143 - terminal line editing.md: RECALL.
	cliCmdNotFnd
)

// CLI facility status codes -- CLI_ prefix, matching real VMS's CLI$_
// status codes.
const (
	// CLI_UNKVERB reports an unrecognized command verb, matching real
	// VMS's CLI$_UNKVERB.
	CLI_UNKVERB = CLIFacility<<FacilityPosition | cliUnkverb<<MessagePosition | StatusError

	CLI_BADREG          = CLIFacility<<FacilityPosition | cliBadReg<<MessagePosition | StatusError
	CLI_DISASM          = CLIFacility<<FacilityPosition | cliDisasm<<MessagePosition | StatusError
	CLI_ACTIVATE        = CLIFacility<<FacilityPosition | cliActivate<<MessagePosition | StatusError
	CLI_FIXUP           = CLIFacility<<FacilityPosition | cliFixup<<MessagePosition | StatusError
	CLI_NOSCRATCH       = CLIFacility<<FacilityPosition | cliNoScratch<<MessagePosition | StatusError
	CLI_UNTERMSTR       = CLIFacility<<FacilityPosition | cliUntermStr<<MessagePosition | StatusError
	CLI_NOTIMPL         = CLIFacility<<FacilityPosition | cliNotImpl<<MessagePosition | StatusError
	CLI_NOSTRINGPOOL    = CLIFacility<<FacilityPosition | cliNoStringPool<<MessagePosition | StatusError
	CLI_NOPOOLSIZE      = CLIFacility<<FacilityPosition | cliNoPoolSize<<MessagePosition | StatusError
	CLI_NOPOOL          = CLIFacility<<FacilityPosition | cliNoPool<<MessagePosition | StatusError
	CLI_BADCOUNT        = CLIFacility<<FacilityPosition | cliBadCount<<MessagePosition | StatusError
	CLI_NOFRAMES        = CLIFacility<<FacilityPosition | cliNoFrames<<MessagePosition | StatusError
	CLI_UNDEFSYM        = CLIFacility<<FacilityPosition | cliUndefSym<<MessagePosition | StatusError
	CLI_NOPROFILE       = CLIFacility<<FacilityPosition | cliNoProfile<<MessagePosition | StatusError
	CLI_NOMODES         = CLIFacility<<FacilityPosition | cliNoModes<<MessagePosition | StatusError
	CLI_BADOPCODE       = CLIFacility<<FacilityPosition | cliBadOpcode<<MessagePosition | StatusError
	CLI_NEEDRTL         = CLIFacility<<FacilityPosition | cliNeedRTL<<MessagePosition | StatusError
	CLI_BADHEXVAL       = CLIFacility<<FacilityPosition | cliBadHexVal<<MessagePosition | StatusError
	CLI_NEEDDEP         = CLIFacility<<FacilityPosition | cliNeedDep<<MessagePosition | StatusError
	CLI_NEEDPAGES       = CLIFacility<<FacilityPosition | cliNeedPages<<MessagePosition | StatusError
	CLI_NOFILE          = CLIFacility<<FacilityPosition | cliNoFile<<MessagePosition | StatusError
	CLI_NEEDENTRY       = CLIFacility<<FacilityPosition | cliNeedEntry<<MessagePosition | StatusError
	CLI_INCOMPLETEARGS  = CLIFacility<<FacilityPosition | cliIncompleteArgs<<MessagePosition | StatusError
	CLI_NEEDCOMMA       = CLIFacility<<FacilityPosition | cliNeedComma<<MessagePosition | StatusError
	CLI_BADRANGE        = CLIFacility<<FacilityPosition | cliBadRange<<MessagePosition | StatusError
	CLI_NEEDDEPOSIT     = CLIFacility<<FacilityPosition | cliNeedDeposit<<MessagePosition | StatusError
	CLI_NEEDSETARG      = CLIFacility<<FacilityPosition | cliNeedSetArg<<MessagePosition | StatusError
	CLI_NEEDRADIX       = CLIFacility<<FacilityPosition | cliNeedRadix<<MessagePosition | StatusError
	CLI_BADRADIXVAL     = CLIFacility<<FacilityPosition | cliBadRadixVal<<MessagePosition | StatusError
	CLI_NEEDBREAKADDR   = CLIFacility<<FacilityPosition | cliNeedBreakAddr<<MessagePosition | StatusError
	CLI_BADSETSYNTAX    = CLIFacility<<FacilityPosition | cliBadSetSyntax<<MessagePosition | StatusError
	CLI_BADDEBUGFLAG    = CLIFacility<<FacilityPosition | cliBadDebugFlag<<MessagePosition | StatusError
	CLI_NEEDROMNVRAM    = CLIFacility<<FacilityPosition | cliNeedRomNvram<<MessagePosition | StatusError
	CLI_NEEDFILENAME    = CLIFacility<<FacilityPosition | cliNeedFilename<<MessagePosition | StatusError
	CLI_VMTOOLARGE      = CLIFacility<<FacilityPosition | cliVMTooLarge<<MessagePosition | StatusError
	CLI_S0TOOSMALL      = CLIFacility<<FacilityPosition | cliS0TooSmall<<MessagePosition | StatusError
	CLI_ASSEMBLING      = CLIFacility<<FacilityPosition | cliAssembling<<MessagePosition | StatusError
	CLI_DEPOSITING      = CLIFacility<<FacilityPosition | cliDepositing<<MessagePosition | StatusError
	CLI_NOVAX           = CLIFacility<<FacilityPosition | cliNoVAX<<MessagePosition | StatusError
	CLI_NOTKERNEL       = CLIFacility<<FacilityPosition | cliNotKernel<<MessagePosition | StatusError
	CLI_DIVZERO         = CLIFacility<<FacilityPosition | cliDivZero<<MessagePosition | StatusError
	CLI_NEEDEXPR        = CLIFacility<<FacilityPosition | cliNeedExpr<<MessagePosition | StatusError
	CLI_NEEDPAREN       = CLIFacility<<FacilityPosition | cliNeedParen<<MessagePosition | StatusError
	CLI_DEFARG          = CLIFacility<<FacilityPosition | cliDefArg<<MessagePosition | StatusError
	CLI_DEFQUOTE        = CLIFacility<<FacilityPosition | cliDefQuote<<MessagePosition | StatusError
	CLI_BADRADIXPREFIX  = CLIFacility<<FacilityPosition | cliBadRadixPrefix<<MessagePosition | StatusError
	CLI_BADNUMBER       = CLIFacility<<FacilityPosition | cliBadNumber<<MessagePosition | StatusError
	CLI_BADRADIX        = CLIFacility<<FacilityPosition | cliBadRadix<<MessagePosition | StatusError
	CLI_SPOOLOVF        = CLIFacility<<FacilityPosition | cliSpoolOvf<<MessagePosition | StatusError
	CLI_NEEDSTEPMODE    = CLIFacility<<FacilityPosition | cliNeedStepMode<<MessagePosition | StatusError
	CLI_NEEDBREAKOPCODE = CLIFacility<<FacilityPosition | cliNeedBreakOpcode<<MessagePosition | StatusError
	CLI_INVSETPSL       = CLIFacility<<FacilityPosition | cliInvSetPSL<<MessagePosition | StatusError
	CLI_NEEDMODE        = CLIFacility<<FacilityPosition | cliNeedMode<<MessagePosition | StatusError
	CLI_BADMODE         = CLIFacility<<FacilityPosition | cliBadMode<<MessagePosition | StatusError
	CLI_BADPTEFIELD     = CLIFacility<<FacilityPosition | cliBadPTEField<<MessagePosition | StatusError
	CLI_BADQUALPREFIX   = CLIFacility<<FacilityPosition | cliBadQualPrefix<<MessagePosition | StatusError

	// internal/dcl.
	CLI_UNRECOGNIZED      = CLIFacility<<FacilityPosition | cliUnrecognized<<MessagePosition | StatusError
	CLI_AMBIGUOUS         = CLIFacility<<FacilityPosition | cliAmbiguous<<MessagePosition | StatusError
	CLI_LINEERR           = CLIFacility<<FacilityPosition | cliLineErr<<MessagePosition | StatusError
	CLI_OUTSIDE           = CLIFacility<<FacilityPosition | cliOutside<<MessagePosition | StatusError
	CLI_BADSWITCH         = CLIFacility<<FacilityPosition | cliBadSwitch<<MessagePosition | StatusError
	CLI_REDEFINED         = CLIFacility<<FacilityPosition | cliRedefined<<MessagePosition | StatusError
	CLI_BADDIRECTIVE      = CLIFacility<<FacilityPosition | cliBadDirective<<MessagePosition | StatusError
	CLI_NOGRAMMAR         = CLIFacility<<FacilityPosition | cliNoGrammar<<MessagePosition | StatusError
	CLI_EMPTYSTATEMENT    = CLIFacility<<FacilityPosition | cliEmptyStatement<<MessagePosition | StatusError
	CLI_DISALLOWEXPR      = CLIFacility<<FacilityPosition | cliDisallowExpr<<MessagePosition | StatusError
	CLI_UNTERMQUOTE       = CLIFacility<<FacilityPosition | cliUntermQuote<<MessagePosition | StatusError
	CLI_BADDISALLOW       = CLIFacility<<FacilityPosition | cliBadDisallow<<MessagePosition | StatusError
	CLI_NOHANDLER         = CLIFacility<<FacilityPosition | cliNoHandler<<MessagePosition | StatusError
	CLI_ALIASNOTFOUND     = CLIFacility<<FacilityPosition | cliAliasNotFound<<MessagePosition | StatusError
	CLI_QUALALIASNOTFOUND = CLIFacility<<FacilityPosition | cliQualAliasNotFound<<MessagePosition | StatusError
	CLI_TYPENOTFOUND      = CLIFacility<<FacilityPosition | cliTypeNotFound<<MessagePosition | StatusError
	CLI_SYNTAXNOTFOUND    = CLIFacility<<FacilityPosition | cliSyntaxNotFound<<MessagePosition | StatusError
	CLI_DISALLOWNOTFOUND  = CLIFacility<<FacilityPosition | cliDisallowNotFound<<MessagePosition | StatusError

	// CLI_BADSYNONYM is a grammar's SYNONYM statement not of the form
	// "Q1 NOQ2"; CLI_SYNONYMNOTFOUND one naming a qualifier its entry
	// lacks, or one that takes a value.
	CLI_BADSYNONYM            = CLIFacility<<FacilityPosition | cliBadSynonym<<MessagePosition | StatusError
	CLI_SYNONYMNOTFOUND       = CLIFacility<<FacilityPosition | cliSynonymNotFound<<MessagePosition | StatusError
	CLI_KEYWORDSYNTAXNOTFOUND = CLIFacility<<FacilityPosition | cliKeywordSyntaxNotFound<<MessagePosition | StatusError
	CLI_EMPTYCOMMAND          = CLIFacility<<FacilityPosition | cliEmptyCommand<<MessagePosition | StatusError
	CLI_EXTRAPARAMETER        = CLIFacility<<FacilityPosition | cliExtraParameter<<MessagePosition | StatusError
	CLI_BADPARAMETER          = CLIFacility<<FacilityPosition | cliBadParameter<<MessagePosition | StatusError
	CLI_NEEDQUALIFIERNAME     = CLIFacility<<FacilityPosition | cliNeedQualifierName<<MessagePosition | StatusError
	CLI_NONEGATE              = CLIFacility<<FacilityPosition | cliNoNegate<<MessagePosition | StatusError
	CLI_NOQUALIFIERVALUE      = CLIFacility<<FacilityPosition | cliNoQualifierValue<<MessagePosition | StatusError
	CLI_NEEDQUALIFIERVALUE    = CLIFacility<<FacilityPosition | cliNeedQualifierValue<<MessagePosition | StatusError
	CLI_BADQUALIFIER          = CLIFacility<<FacilityPosition | cliBadQualifier<<MessagePosition | StatusError
	CLI_UNKNOWNTYPE           = CLIFacility<<FacilityPosition | cliUnknownType<<MessagePosition | StatusError
	CLI_MISSINGPARAMETER      = CLIFacility<<FacilityPosition | cliMissingParameter<<MessagePosition | StatusError
	CLI_BADQUALIFIERCOMBO     = CLIFacility<<FacilityPosition | cliBadQualifierCombo<<MessagePosition | StatusError
	CLI_BADINTEGER            = CLIFacility<<FacilityPosition | cliBadInteger<<MessagePosition | StatusError
	CLI_PARAMNOTFOUND         = CLIFacility<<FacilityPosition | cliParamNotFound<<MessagePosition | StatusError
	CLI_BADFILESPEC           = CLIFacility<<FacilityPosition | cliBadFileSpec<<MessagePosition | StatusError

	// CLI_NEEDVERSION is no longer used: since Phase 113, subtask 11, DELETE
	// with no version says VMS's DELETE-E-DELVER. It reported a DELETE with
	// no specific version in its file specification (docs/planning/PHASE-23.md
	// subtask 6) -- real VMS has no exact
	// equivalent status this project could reuse (the eVAX C source never
	// implemented ODS-2 volume access at all), so this is a fresh CLI-
	// facility argument-validation code, matching CLI_BADFILESPEC's own
	// "console-command-argument validation" framing rather than an actual
	// file-operation failure state.
	CLI_NEEDVERSION = CLIFacility<<FacilityPosition | cliNeedVersion<<MessagePosition | StatusError

	// CLI_BADLIMIT is no longer used: since Phase 113, subtask 11, PURGE/KEEP=0
	// is DCL's IVVALU. It reported a PURGE with a /LIMIT value it can't use --
	// currently just zero (docs/planning/PHASE-23.md subtask 7) -- matching
	// CLI_NEEDVERSION's own "fresh CLI-facility argument-validation code"
	// framing, since real VMS has no exact equivalent this project could
	// reuse.
	CLI_BADLIMIT = CLIFacility<<FacilityPosition | cliBadLimit<<MessagePosition | StatusError

	// CLI_EMPTYELEMENT reports a comma-separated list value with an empty
	// element ("A,,B", a trailing comma, or "()") -- docs/planning/PHASE-25.md
	// subtask 5's list-valued parameters and qualifiers.
	CLI_EMPTYELEMENT = CLIFacility<<FacilityPosition | cliEmptyElement<<MessagePosition | StatusError

	// CLI_INITFAIL reports an INITIALIZE/CONTAINER that couldn't build its
	// container or volume: a size of zero blocks, a path that can't be
	// created, a label too long for its on-disk field, or a size too
	// small for the reserved files (docs/planning/PHASE-23.md). Real VMS reports
	// these through an INIT facility govax doesn't model.
	CLI_INITFAIL = CLIFacility<<FacilityPosition | cliInitFail<<MessagePosition | StatusError

	// CLI_ASMERRORS ends a MACRO whose assembly found errors, after each
	// has been reported (as CLI_ASSEMBLING): no object file is written.
	CLI_ASMERRORS = CLIFacility<<FacilityPosition | cliAsmErrors<<MessagePosition | StatusError

	// CLI_ASMWARNING reports one warning from a MACRO assembly; the
	// object is still written.
	CLI_ASMWARNING = CLIFacility<<FacilityPosition | cliAsmWarning<<MessagePosition | StatusWarning

	// CLI_OBJWRITE reports a MACRO whose object file couldn't be built or
	// written.
	CLI_OBJWRITE = CLIFacility<<FacilityPosition | cliObjWrite<<MessagePosition | StatusError

	// CLI_LISWRITE reports a MACRO whose listing file couldn't be
	// written.
	CLI_LISWRITE = CLIFacility<<FacilityPosition | cliLisWrite<<MessagePosition | StatusError

	// CLI_LINKING reports a LINK that couldn't read an object module,
	// link the image, or write it.
	CLI_LINKING = CLIFacility<<FacilityPosition | cliLinking<<MessagePosition | StatusError

	// CLI_LIBRARY reports a LIBRARY command that couldn't read or write
	// its library, or an input or output file; the library is left as it
	// was.
	CLI_LIBRARY = CLIFacility<<FacilityPosition | cliLibrary<<MessagePosition | StatusError

	// CLI_LIBWARNING reports a LIBRARY problem that doesn't stop the
	// command, as LIBRARIAN's warnings don't: a module already in the
	// library with /INSERT, a module name that matches nothing, or a
	// macro whose .ENDM names another.
	CLI_LIBWARNING = CLIFacility<<FacilityPosition | cliLibWarning<<MessagePosition | StatusWarning

	// CLI_LIBINSERTED, CLI_LIBREPLACED, and CLI_LIBDELETED are LIBRARY
	// /LOG's messages, in the words of LIBRARIAN's LIBRAR$_INSERTED,
	// _REPLACED, and _DELETED.
	CLI_LIBINSERTED = CLIFacility<<FacilityPosition | cliLibInserted<<MessagePosition | StatusSuccess
	CLI_LIBREPLACED = CLIFacility<<FacilityPosition | cliLibReplaced<<MessagePosition | StatusSuccess
	CLI_LIBDELETED  = CLIFacility<<FacilityPosition | cliLibDeleted<<MessagePosition | StatusSuccess

	// CLI_EXPSYN reports a DCL expression that doesn't parse (an operand
	// or operator missing or out of place), and other malformed symbol
	// commands; DCL's CLI$_EXPSYN, a warning.
	CLI_EXPSYN = CLIFacility<<FacilityPosition | cliExpSyn<<MessagePosition | StatusWarning

	// CLI_ANALYZE reports an ANALYZE command that couldn't read its input
	// or write its output.
	CLI_ANALYZE = CLIFacility<<FacilityPosition | cliAnalyze<<MessagePosition | StatusError

	// CLI_ANALYZEERRORS reports that ANALYZE/OBJECT found errors in a
	// file; the report says what they are.
	CLI_ANALYZEERRORS = CLIFacility<<FacilityPosition | cliAnalyzeErrors<<MessagePosition | StatusWarning

	// CLI_BADVERSIONS reports a DIRECTORY/VERSIONS value below 1, which
	// would list no versions at all.
	CLI_BADVERSIONS = CLIFacility<<FacilityPosition | cliBadVersions<<MessagePosition | StatusError

	// CLI_MAXPARM reports a command with more parameters than it takes,
	// in DCL's words for CLI$_MAXPARM. (An @ command's ninth parameter is
	// CLI_DEFOVF.)
	CLI_MAXPARM = CLIFacility<<FacilityPosition | cliMaxParm<<MessagePosition | StatusWarning

	// CLI_STKOVF reports an @ command that would nest command
	// procedures deeper than DCL's 32 command levels, the terminal's
	// among them, in DCL's words for CLI$_STKOVF (VMS 7.3's run of
	// testdata/dcl50: a warning).
	CLI_STKOVF = CLIFacility<<FacilityPosition | cliMaxDepth<<MessagePosition | StatusWarning

	// CLI_SKPDAT reports data lines (records not starting with "$") in a
	// command procedure that nothing read, in DCL's words for
	// DCL-W-SKPDAT (the User's Manual, 13.8).
	CLI_SKPDAT = CLIFacility<<FacilityPosition | cliSkpDat<<MessagePosition | StatusWarning

	// DCL's messages for expressions and command lines, in the words and
	// severities of DCL's CLI$_ messages of the same names (all
	// warnings), as VMS 7.3 shows them (testdata/dcl50's probe). Some
	// are followed by the part of the command in question, on a line of
	// its own between backslashes: those made with vmserrors.NewSegment.
	//
	// CLI_UNDSYM is an undefined symbol; CLI_IVOPER an operator DCL
	// doesn't have (".FOO."); CLI_IVFNAM a lexical function DCL doesn't
	// have, and CLI_ABFNAM an abbreviation of more than one; CLI_ARGREQ
	// a lexical function's required argument left out; CLI_NOPAREN a
	// value not closed by its parenthesis; CLI_IVCHAR a number with a
	// digit its radix doesn't have; CLI_SYMDEL a delimiter out of place
	// (a ")" too many, a lexical function's argument too many);
	// CLI_NOCOMD a command line that doesn't start with a letter;
	// CLI_DEFOVF an @ command with more than eight parameters;
	// CLI_IVVERB a command whose verb DCL doesn't know, and CLI_ABVERB
	// one that abbreviates more than one verb.
	CLI_UNDSYM  = CLIFacility<<FacilityPosition | cliUndSym<<MessagePosition | StatusWarning
	CLI_IVOPER  = CLIFacility<<FacilityPosition | cliIvOper<<MessagePosition | StatusWarning
	CLI_IVFNAM  = CLIFacility<<FacilityPosition | cliIvFnam<<MessagePosition | StatusWarning
	CLI_ARGREQ  = CLIFacility<<FacilityPosition | cliArgReq<<MessagePosition | StatusWarning
	CLI_NOPAREN = CLIFacility<<FacilityPosition | cliNoParen<<MessagePosition | StatusWarning
	CLI_IVCHAR  = CLIFacility<<FacilityPosition | cliIvChar<<MessagePosition | StatusWarning
	CLI_ABFNAM  = CLIFacility<<FacilityPosition | cliAbFnam<<MessagePosition | StatusWarning
	CLI_SYMDEL  = CLIFacility<<FacilityPosition | cliSymDel<<MessagePosition | StatusWarning
	CLI_NOCOMD  = CLIFacility<<FacilityPosition | cliNoComd<<MessagePosition | StatusWarning
	CLI_DEFOVF  = CLIFacility<<FacilityPosition | cliDefOvf<<MessagePosition | StatusWarning
	CLI_IVVERB  = CLIFacility<<FacilityPosition | cliIvVerb<<MessagePosition | StatusWarning
	CLI_ABVERB  = CLIFacility<<FacilityPosition | cliAbVerb<<MessagePosition | StatusWarning

	// CLI_LEXNOTIMPL reports a call of one of VMS's lexical functions
	// govax doesn't have yet (govax's words).
	CLI_LEXNOTIMPL = CLIFacility<<FacilityPosition | cliLexNotImpl<<MessagePosition | StatusWarning

	// ON's messages (docs/planning/PHASE-50, subtask 10), in DCL's words for its
	// CLI$_ messages of the same names: CLI_NOTHEN an ON without THEN,
	// CLI_INSFPRM nothing after THEN.
	CLI_NOTHEN  = CLIFacility<<FacilityPosition | cliNoThen<<MessagePosition | StatusWarning
	CLI_INSFPRM = CLIFacility<<FacilityPosition | cliInsfPrm<<MessagePosition | StatusWarning

	// The messages of labels, GOTO, IF blocks, GOSUB, and CALL
	// (docs/planning/PHASE-50, subtasks 11 to 13), DCL's CLI$_ messages of the
	// same names, warnings but for CLI_INVIFNEST and CLI_INVCALL, which
	// VMS 7.3 showed as errors (testdata/dcl50's round 5): CLI_NOLBLS a
	// label at the terminal;
	// CLI_USGOTO, CLI_USGOSUB, and CLI_USCALL a target not found;
	// CLI_MSNGENDS a SUBROUTINE with no ENDSUBROUTINE; CLI_INVIFNEST a
	// THEN, ELSE, or ENDIF out of place; CLI_INVGOSUB a GOSUB at the
	// terminal, CLI_GOSUBMAX one nested too deeply, and CLI_BADRET a
	// RETURN without one; CLI_INVCALL a SUBROUTINE or ENDSUBROUTINE out
	// of place, or a CALL at the terminal.
	CLI_NOLBLS    = CLIFacility<<FacilityPosition | cliNoLbls<<MessagePosition | StatusWarning
	CLI_USGOTO    = CLIFacility<<FacilityPosition | cliUsGoto<<MessagePosition | StatusWarning
	CLI_MSNGENDS  = CLIFacility<<FacilityPosition | cliMsngEnds<<MessagePosition | StatusWarning
	CLI_INVIFNEST = CLIFacility<<FacilityPosition | cliInvIfNest<<MessagePosition | StatusError
	CLI_INVGOSUB  = CLIFacility<<FacilityPosition | cliInvGosub<<MessagePosition | StatusWarning
	CLI_GOSUBMAX  = CLIFacility<<FacilityPosition | cliGosubMax<<MessagePosition | StatusWarning
	CLI_USGOSUB   = CLIFacility<<FacilityPosition | cliUsGosub<<MessagePosition | StatusWarning
	CLI_BADRET    = CLIFacility<<FacilityPosition | cliBadRet<<MessagePosition | StatusWarning
	CLI_USCALL    = CLIFacility<<FacilityPosition | cliUsCall<<MessagePosition | StatusWarning
	CLI_INVCALL   = CLIFacility<<FacilityPosition | cliInvCall<<MessagePosition | StatusError

	// The lexical functions' messages (docs/planning/PHASE-50, subtask 14), DCL's
	// CLI$_ messages of the same names, all warnings: CLI_IVKEYW a
	// keyword argument the function doesn't have (F$GETJPI's item, ...);
	// CLI_IVSYMB an argument that should name a symbol and doesn't;
	// CLI_INVRANGE an offset, length, or bit field out of range;
	// CLI_IVATIME and CLI_IVDTIME an absolute or delta time that can't be
	// read; CLI_IVVALU a value of the wrong form (F$ELEMENT's delimiter
	// of more than one character).
	CLI_IVKEYW = CLIFacility<<FacilityPosition | cliIvKeyw<<MessagePosition | StatusWarning

	// F$CONTEXT's messages (docs/planning/PHASE-51), DCL's CLI$_ messages of the
	// same names, warnings: CLI_FRZNCTX a selection added to a context
	// F$PID has begun to use; CLI_NOTCTX a context symbol that names no
	// context; CLI_INVCTXTYP a context symbol of another type.
	CLI_FRZNCTX   = CLIFacility<<FacilityPosition | cliFrznCtx<<MessagePosition | StatusWarning
	CLI_NOTCTX    = CLIFacility<<FacilityPosition | cliNotCtx<<MessagePosition | StatusWarning
	CLI_INVCTXTYP = CLIFacility<<FacilityPosition | cliInvCtxTyp<<MessagePosition | StatusWarning
	CLI_IVSYMB    = CLIFacility<<FacilityPosition | cliIvSymb<<MessagePosition | StatusWarning
	CLI_INVRANGE  = CLIFacility<<FacilityPosition | cliInvRange<<MessagePosition | StatusWarning
	CLI_IVATIME   = CLIFacility<<FacilityPosition | cliIvATime<<MessagePosition | StatusWarning
	CLI_IVDTIME   = CLIFacility<<FacilityPosition | cliIvDTime<<MessagePosition | StatusWarning
	CLI_IVVALU    = CLIFacility<<FacilityPosition | cliIvValu<<MessagePosition | StatusWarning

	// A qualifier's value, as VMS 7.1's DCL reports it (testdata/idx88's
	// round 4), warnings with the qualifier or keyword as the segment:
	// CLI_VALREQ a qualifier given no value it needs (READ/MATCH), CLI_ABKEYW
	// a keyword abbreviated so far that it could be more than one
	// (READ/MATCH=G).
	CLI_VALREQ = CLIFacility<<FacilityPosition | cliValReq<<MessagePosition | StatusWarning

	// CLI_IVQUAL is a qualifier the command doesn't have, and CLI_NOVALU a
	// value given to one that takes none, each with its segment, as VMS 7.1
	// showed them (testdata/idx88's round 3, C10).
	CLI_IVQUAL = CLIFacility<<FacilityPosition | cliIVQUAL<<MessagePosition | StatusWarning
	CLI_NOVALU = CLIFacility<<FacilityPosition | cliNOVALU<<MessagePosition | StatusWarning
	CLI_ABKEYW = CLIFacility<<FacilityPosition | cliAbKeyw<<MessagePosition | StatusWarning

	// CLI_IVQLOC is a qualifier only a parameter takes, given after the verb,
	// and CLI_NUMBER a qualifier's number that isn't one, each with its
	// segment, as VMS 7.1 showed them (testdata/dif116's N49 and N32).
	CLI_IVQLOC = CLIFacility<<FacilityPosition | cliIvqLoc<<MessagePosition | StatusWarning
	CLI_NUMBER = CLIFacility<<FacilityPosition | cliNumber<<MessagePosition | StatusWarning

	// Verification's messages (docs/planning/PHASE-50, subtask 15), as VMS 7.3
	// showed them (testdata/dcl50's round 2): CLI_CONFLICT, a warning,
	// for SET NOVERIFY with keywords; CLI_INVPREFIX, an error, for a SET
	// PREFIX control string it can't use.
	CLI_CONFLICT = CLIFacility<<FacilityPosition | cliConflict<<MessagePosition | StatusWarning

	// CLI_DISALLOWAMBIGUOUS, a grammar's error, is a DISALLOW entity a
	// name or keyword path names more than one of; CLI_ONEVAL, DCL's
	// warning, a list of values given an entity that takes one
	// (docs/planning/PHASE-142 - DCL API support.md).
	CLI_DISALLOWAMBIGUOUS = CLIFacility<<FacilityPosition | cliDisallowAmbiguous<<MessagePosition | StatusError
	CLI_ONEVAL            = CLIFacility<<FacilityPosition | cliOneVal<<MessagePosition | StatusWarning

	// What VMS 7.1's DCL said of a command a CLD's table parses
	// (docs/planning/PHASE-142 - DCL API support.md, Part B), each with
	// its segment: CLI_NOTNEG, a warning, a qualifier or keyword that
	// can't be negated given with NO; CLI_PARMDEL, a warning, a $NUMBER
	// with something after its digits ("1+2"); CLI_IGNQUAL, informational,
	// qualifiers a syntax change dropped, the command going on; CLI_NOQUAL,
	// a warning, a qualifier where a syntax's NOQUALIFIERS allows none.
	CLI_NOTNEG  = CLIFacility<<FacilityPosition | cliNotNeg<<MessagePosition | StatusWarning
	CLI_PARMDEL = CLIFacility<<FacilityPosition | cliParmDel<<MessagePosition | StatusWarning
	CLI_IGNQUAL = CLIFacility<<FacilityPosition | cliIgnQual<<MessagePosition | StatusInfo
	CLI_NOQUAL  = CLIFacility<<FacilityPosition | cliNoQual<<MessagePosition | StatusWarning

	// CLI_CMDTABLEFILE, govax's, refuses SET COMMAND's /TABLE= or /OUTPUT=
	// naming a file: govax's command tables are each process's, not image
	// files (docs/planning/PHASE-142 - DCL API support.md, Decision 9).
	CLI_CMDTABLEFILE = CLIFacility<<FacilityPosition | cliCmdTableFile<<MessagePosition | StatusError

	// CLI_FORNOSOURCE reports a FORTRAN compilation of libraries alone.
	CLI_FORNOSOURCE = CLIFacility<<FacilityPosition | cliForNoSource<<MessagePosition | StatusError
	CLI_INVPREFIX   = CLIFacility<<FacilityPosition | cliInvPrefix<<MessagePosition | StatusError

	// DCL's file I/O's message (docs/planning/PHASE-50, subtask 17): CLI_UNDFIL, a
	// warning, for a READ, WRITE, or CLOSE of a logical name OPEN didn't
	// define.
	CLI_UNDFIL = CLIFacility<<FacilityPosition | cliUndFil<<MessagePosition | StatusWarning

	// CLI_TKNOVF, a warning, is a WRITE item longer than 255 characters
	// without /SYMBOL (VMS 7.3, testdata/dcl50's F10).
	CLI_TKNOVF = CLIFacility<<FacilityPosition | cliTknOvf<<MessagePosition | StatusWarning

	// CLI_ONERR, a warning, is ON with a condition it doesn't have, its
	// segment the condition as typed; CLI_STRTOOLNG, an error,
	// F$ELEMENT's delimiter of more than one character (VMS 7.3,
	// testdata/dcl50's round 5).
	CLI_ONERR     = CLIFacility<<FacilityPosition | cliOnErr<<MessagePosition | StatusWarning
	CLI_STRTOOLNG = CLIFacility<<FacilityPosition | cliStrTooLng<<MessagePosition | StatusError

	// CLI_BUFOVF, a warning, is an expression whose symbol's value fills
	// DCL's 1024-byte command buffer (VMS V7.1, testdata/lib57).
	CLI_BUFOVF = CLIFacility<<FacilityPosition | cliBufOvf<<MessagePosition | StatusWarning

	// CLI_HELPNOTIMPL, a warning, is a HELP qualifier govax takes but
	// doesn't do yet (/SEARCH, /EXACT, /HIGHLIGHT, /WRAP, /MESSAGE,
	// /PAGE=SAVE: docs/planning/PHASE-90 - VMS help.md, Decision 4).
	CLI_HELPNOTIMPL = CLIFacility<<FacilityPosition | cliHelpNotImpl<<MessagePosition | StatusWarning

	// CLI_IVPROT is DCL's CLI$_IVPROT, "invalid protection code" (a
	// warning), for SET PROTECTION/DEFAULT's code, as VMS 7.1 gave it
	// (Phase 93's probe).
	CLI_IVPROT = CLIFacility<<FacilityPosition | cliIvProt<<MessagePosition | StatusWarning

	// CLI_DIRECT and CLI_NOLIST are DCL's CLI$_DIRECT and CLI$_NOLIST,
	// warnings, for a $UIC value whose brackets or list are wrong
	// ("[1,4,5]", "[200,1", "1,4"), as VMS 7.1 gave them (Phase 93's
	// probe).
	CLI_DIRECT = CLIFacility<<FacilityPosition | cliDirect<<MessagePosition | StatusWarning
	CLI_NOLIST = CLIFacility<<FacilityPosition | cliNoList<<MessagePosition | StatusWarning

	// CLI_FORSOURCEFORM refuses a FORTRAN whose /SOURCE_FORM is neither FREE nor FIXED.
	CLI_FORSOURCEFORM = CLIFacility<<FacilityPosition | cliForSourceForm<<MessagePosition | StatusError

	// CLI_FORMODULEDIR refuses a FORTRAN whose /MODULE, /MODULE_PATH, or
	// FORT$MODULES names something that isn't a directory.
	CLI_FORMODULEDIR = CLIFacility<<FacilityPosition | cliForModuleDir<<MessagePosition | StatusError

	// CLI_P1TOOSMALL, an error, is VMINIT with paging on given a /P1 that
	// can't hold P1's permanent part and the user stack.
	CLI_P1TOOSMALL = CLIFacility<<FacilityPosition | cliP1TooSmall<<MessagePosition | StatusError

	// CLI_FORERRORS ends a FORTRAN whose compilation found errors, after
	// the compiler has reported each: no object or MACRO file is written,
	// as MACRO writes no object after errors.
	CLI_FORERRORS = CLIFacility<<FacilityPosition | cliForErrors<<MessagePosition | StatusError

	// CLI_FORWARNINGS is the status of a FORTRAN whose compilation found
	// warnings but no errors: its files are written, and the command
	// sets $STATUS to this warning without showing it again (the
	// compiler's own messages have said what went wrong).
	CLI_FORWARNINGS = CLIFacility<<FacilityPosition | cliForWarnings<<MessagePosition | StatusWarning

	// CLI_FORSAMEFILE refuses a FORTRAN whose MACRO file or listing would
	// be the source file itself (a host source whose type is already MAR
	// or LIS), which
	// would destroy the source.
	CLI_FORSAMEFILE = CLIFacility<<FacilityPosition | cliForSameFile<<MessagePosition | StatusError

	// CLI_FORCONTRANGE refuses a FORTRAN whose /CONTINUATIONS=n is out
	// of the range VAX FORTRAN allows, 0 to 99.
	CLI_FORCONTRANGE = CLIFacility<<FacilityPosition | cliForContRange<<MessagePosition | StatusError

	// CLI_FORALIGN refuses a FORTRAN whose /ALIGN has a value that isn't one.
	CLI_FORALIGN = CLIFacility<<FacilityPosition | cliForAlign<<MessagePosition | StatusError

	// CLI_FORSHOW refuses a FORTRAN whose /SHOW has a keyword that isn't one.
	CLI_FORSHOW = CLIFacility<<FacilityPosition | cliForShow<<MessagePosition | StatusError

	// CLI_FORCHECK refuses a FORTRAN whose /CHECK has a keyword that isn't one.
	CLI_FORCHECK = CLIFacility<<FacilityPosition | cliForCheck<<MessagePosition | StatusError

	// CLI_FORWARNKEY refuses a FORTRAN whose /WARNINGS has a keyword that isn't one.
	CLI_FORWARNKEY = CLIFacility<<FacilityPosition | cliForWarnKey<<MessagePosition | StatusError

	// CLI_FORSTANDARD refuses a FORTRAN whose /STANDARD has a keyword that isn't one.
	CLI_FORSTANDARD = CLIFacility<<FacilityPosition | cliForStandard<<MessagePosition | StatusError

	// CLI_FORDEBUG refuses a FORTRAN whose /DEBUG has a keyword that isn't one.
	CLI_FORDEBUG = CLIFacility<<FacilityPosition | cliForDebug<<MessagePosition | StatusError

	// CLI_PLIERRORS ends a PLI whose compilation found errors, after the
	// compiler has reported each: no MACRO file is written, as MACRO writes
	// no object after errors (docs/planning/PHASE-119 - PLI support.md,
	// Decision 17).
	CLI_PLIERRORS = CLIFacility<<FacilityPosition | cliPliErrors<<MessagePosition | StatusError

	// CLI_PLIWARNINGS is the status of a PLI whose compilation found
	// warnings but no errors: the MACRO file is written, and $STATUS is
	// this warning, not shown again.
	CLI_PLIWARNINGS = CLIFacility<<FacilityPosition | cliPliWarnings<<MessagePosition | StatusWarning

	// CLI_PLISAMEFILE refuses a PLI whose MACRO file or listing would be
	// the source file itself (a host source whose type is already MAR or
	// LIS).
	CLI_PLISAMEFILE = CLIFacility<<FacilityPosition | cliPliSameFile<<MessagePosition | StatusError

	// CLI_PLINOSOURCE reports a PLI compilation of libraries alone.
	CLI_PLINOSOURCE = CLIFacility<<FacilityPosition | cliPliNoSource<<MessagePosition | StatusError

	// CLI_PLIKEYWORD refuses a PLI whose /SHOW (or another qualifier
	// taking keywords) has a keyword that isn't one, the text saying which.
	CLI_PLIKEYWORD = CLIFacility<<FacilityPosition | cliPliKeyword<<MessagePosition | StatusError

	// CLI_CMDNOTFND is RECALL's warning for a command the recall buffer
	// doesn't hold: a number past its end, or text no command starts with.
	// VMS's message table has it as a warning, CLI$_CMDNOTFND.
	CLI_CMDNOTFND = CLIFacility<<FacilityPosition | cliCmdNotFnd<<MessagePosition | StatusWarning
)

func init() {
	DefineMessage(CLI_UNKVERB, CLIFacility, "UNKVERB", "Unknown verb: !S")

	DefineMessage(CLI_BADREG, CLIFacility, "BADREG", "Unknown register !Q")
	DefineMessage(CLI_DISASM, CLIFacility, "DISASM", "Disassemble at !XL")
	DefineMessage(CLI_ACTIVATE, CLIFacility, "ACTIVATE", "Unable to activate !S")
	DefineMessage(CLI_FIXUP, CLIFacility, "FIXUP", "Relocation/fixup error for image !S")
	DefineMessage(CLI_NOSCRATCH, CLIFacility, "NOSCRATCH", "No CONSOLE$SCRATCH area (VMINIT required)")
	DefineMessage(CLI_UNTERMSTR, CLIFacility, "UNTERMSTR", "Unterminated quoted string")
	DefineMessage(CLI_NOTIMPL, CLIFacility, "NOTIMPL", "SHOW !S is not implemented")
	DefineMessage(CLI_NOSTRINGPOOL, CLIFacility, "NOSTRINGPOOL", "CONSOLE$STRINGPOOL_BASE is undefined (boot the microkernel first)")
	DefineMessage(CLI_NOPOOLSIZE, CLIFacility, "NOPOOLSIZE", "CONSOLE$STRINGPOOL_SIZE is undefined")
	DefineMessage(CLI_NOPOOL, CLIFacility, "NOPOOL", "CONSOLE$STRINGPOOL is undefined")
	DefineMessage(CLI_BADCOUNT, CLIFacility, "BADCOUNT", "Invalid count !Q")
	DefineMessage(CLI_NOFRAMES, CLIFacility, "NOFRAMES", "No call frames (FP/AP not established)")
	DefineMessage(CLI_UNDEFSYM, CLIFacility, "UNDEFSYM", "Undefined symbol !Q")
	DefineMessage(CLI_EXPSYN, CLIFacility, "EXPSYN", "invalid expression syntax - check operators and operands")
	DefineMessage(CLI_ANALYZE, CLIFacility, "ANALYZE", "Analyzing !S")
	DefineMessage(CLI_ANALYZEERRORS, CLIFacility, "ANALYZEERRORS", "The analysis of !S uncovered errors")
	DefineMessage(CLI_NOPROFILE, CLIFacility, "NOPROFILE", "SHOW INSTRUCTIONS/PROFILE is not implemented (no per-opcode execution counters in this port)")
	DefineMessage(CLI_NOMODES, CLIFacility, "NOMODES", "SHOW INSTRUCTIONS/MODES is not implemented (no addressing-mode legality table exposed by this port)")
	DefineMessage(CLI_BADOPCODE, CLIFacility, "BADOPCODE", "Invalid opcode !Q")
	DefineMessage(CLI_NEEDRTL, CLIFacility, "NEEDRTL", "!S requires the RTL microkernel (not yet implemented, see docs/planning/PHASE-08.md)")
	DefineMessage(CLI_BADHEXVAL, CLIFacility, "BADHEXVAL", "Invalid hex value !Q")
	DefineMessage(CLI_NEEDDEP, CLIFacility, "NEEDDEP", "!S requires !S (not yet implemented, see docs/planning/PHASE-08.md)")
	DefineMessage(CLI_NEEDPAGES, CLIFacility, "NEEDPAGES", "INIT requires a page count")
	DefineMessage(CLI_NOFILE, CLIFacility, "NOFILE", "Missing file name to run")
	DefineMessage(CLI_NEEDENTRY, CLIFacility, "NEEDENTRY", "CALL requires an entry-point address or symbol")
	DefineMessage(CLI_INCOMPLETEARGS, CLIFacility, "INCOMPLETEARGS", "CALL: incomplete argument list")
	DefineMessage(CLI_NEEDCOMMA, CLIFacility, "NEEDCOMMA", "CALL: expected ',' in argument list")
	DefineMessage(CLI_BADRANGE, CLIFacility, "BADRANGE", "End address before start address")
	DefineMessage(CLI_NEEDDEPOSIT, CLIFacility, "NEEDDEPOSIT", "DEPOSIT requires an address/register and a value")
	DefineMessage(CLI_NEEDSETARG, CLIFacility, "NEEDSETARG", "SET requires an argument")
	DefineMessage(CLI_NEEDRADIX, CLIFacility, "NEEDRADIX", "SET RADIX requires a value")
	DefineMessage(CLI_BADRADIXVAL, CLIFacility, "BADRADIXVAL", "Invalid radix !Q")
	DefineMessage(CLI_NEEDBREAKADDR, CLIFacility, "NEEDBREAKADDR", "SET BREAKPOINT requires an address")
	DefineMessage(CLI_BADSETSYNTAX, CLIFacility, "BADSETSYNTAX", "Unrecognized SET syntax !Q")
	DefineMessage(CLI_BADDEBUGFLAG, CLIFacility, "BADDEBUGFLAG", "Invalid SET DEBUG flag !Q")
	DefineMessage(CLI_NEEDFILENAME, CLIFacility, "NEEDFILENAME", "!S requires a file name")
	DefineMessage(CLI_VMTOOLARGE, CLIFacility, "VMTOOLARGE", "Requested VM size exceeds physical memory")
	DefineMessage(CLI_S0TOOSMALL, CLIFacility, "S0TOOSMALL", "S0 region too small to hold its own page tables")
	DefineMessage(CLI_ASSEMBLING, CLIFacility, "ASSEMBLING", "Assembling !S")
	DefineMessage(CLI_DEPOSITING, CLIFacility, "DEPOSITING", "Depositing !S")
	DefineMessage(CLI_NOVAX, CLIFacility, "NOVAX", "No VAX processor allocated (use INIT first)")
	DefineMessage(CLI_NOTKERNEL, CLIFacility, "NOTKERNEL", "Not permitted outside kernel mode")
	DefineMessage(CLI_DIVZERO, CLIFacility, "DIVZERO", "Division by zero")
	DefineMessage(CLI_NEEDEXPR, CLIFacility, "NEEDEXPR", "Expected an expression")
	DefineMessage(CLI_NEEDPAREN, CLIFacility, "NEEDPAREN", "Expected ')'")
	DefineMessage(CLI_DEFARG, CLIFacility, "DEFARG", "DEFINED() requires an argument")
	DefineMessage(CLI_DEFQUOTE, CLIFacility, "DEFQUOTE", "DEFINED() requires a quoted symbol name")
	DefineMessage(CLI_BADRADIXPREFIX, CLIFacility, "BADRADIXPREFIX", `Unsupported radix prefix "^!C"`)
	DefineMessage(CLI_BADNUMBER, CLIFacility, "BADNUMBER", "Invalid number !Q")
	DefineMessage(CLI_BADRADIX, CLIFacility, "BADRADIX", "Invalid radix !D (must be 8, 10, or 16)")
	DefineMessage(CLI_SPOOLOVF, CLIFacility, "SPOVF", "String pool overflow; use CLEAR STRING to reset")
	DefineMessage(CLI_NEEDSTEPMODE, CLIFacility, "NEEDSTEPMODE", "SET STEP requires OVER, INTO, or RETURN")
	DefineMessage(CLI_NEEDBREAKOPCODE, CLIFacility, "NEEDBREAKOPCODE", "SET BREAK/INSTRUCTION requires an opcode mnemonic")
	DefineMessage(CLI_INVSETPSL, CLIFacility, "INVSETPSL", "Invalid SET PSL field or value !Q")
	DefineMessage(CLI_NEEDMODE, CLIFacility, "NEEDMODE", "SET MODE requires KERNEL, EXEC, SUPER, USER, or INTERRUPT")
	DefineMessage(CLI_BADMODE, CLIFacility, "BADMODE", "Unknown mode !Q")
	DefineMessage(CLI_BADPTEFIELD, CLIFacility, "BADPTEFIELD", "Unknown SET PTE field !Q")
	DefineMessage(CLI_BADQUALPREFIX, CLIFacility, "BADQUALPREFIX", "Unknown qualifier /!S")

	DefineMessage(CLI_UNRECOGNIZED, CLIFacility, "UNRECOGNIZED", "Unrecognized !S !Q")
	DefineMessage(CLI_AMBIGUOUS, CLIFacility, "AMBIGUOUS", "Ambiguous !S !Q")
	DefineMessage(CLI_LINEERR, CLIFacility, "LINEERR", "Line !D")
	DefineMessage(CLI_OUTSIDE, CLIFacility, "OUTSIDE", "Line !D: !S outside of !S")
	DefineMessage(CLI_BADSWITCH, CLIFacility, "BADSWITCH", "Unsupported !S switch /!S")
	DefineMessage(CLI_REDEFINED, CLIFacility, "REDEFINED", "Line !D: !S !Q redefined")
	DefineMessage(CLI_BADDIRECTIVE, CLIFacility, "BADDIRECTIVE", "Line !D: unknown directive !Q")
	DefineMessage(CLI_NOGRAMMAR, CLIFacility, "NOGRAMMAR", "No GRAMMAR statement found")
	DefineMessage(CLI_EMPTYSTATEMENT, CLIFacility, "EMPTYSTATEMENT", "Empty statement")
	DefineMessage(CLI_DISALLOWEXPR, CLIFacility, "DISALLOWEXPR", "DISALLOW requires an expression")
	DefineMessage(CLI_UNTERMQUOTE, CLIFacility, "UNTERMQUOTE", "Unterminated quoted string in !Q")
	DefineMessage(CLI_BADDISALLOW, CLIFacility, "BADDISALLOW", "Malformed DISALLOW expression !Q")
	DefineMessage(CLI_NOHANDLER, CLIFacility, "NOHANDLER", "No handler bound for !S")
	DefineMessage(CLI_ALIASNOTFOUND, CLIFacility, "ALIASNOTFOUND", "Verb !Q: alias target !Q not found")
	DefineMessage(CLI_QUALALIASNOTFOUND, CLIFacility, "QUALALIASNOTFOUND", "Qualifier !Q: alias target !Q not found")
	DefineMessage(CLI_TYPENOTFOUND, CLIFacility, "TYPENOTFOUND", "!S !Q: type !Q not found")
	DefineMessage(CLI_SYNTAXNOTFOUND, CLIFacility, "SYNTAXNOTFOUND", "Qualifier !Q: syntax !Q not found")
	DefineMessage(CLI_BADSYNONYM, CLIFacility, "BADSYNONYM", `Malformed SYNONYM !Q (want "Q1 NOQ2")`)
	DefineMessage(CLI_SYNONYMNOTFOUND, CLIFacility, "SYNONYMNOTFOUND", "Entry !Q: synonym qualifier !Q not found, or it takes a value")
	DefineMessage(CLI_DISALLOWNOTFOUND, CLIFacility, "DISALLOWNOTFOUND", "Entry !Q: disallow entity !Q not found")
	DefineMessage(CLI_KEYWORDSYNTAXNOTFOUND, CLIFacility, "KEYWORDSYNTAXNOTFOUND", "Type !Q: keyword !Q: syntax !Q not found")
	DefineMessage(CLI_EMPTYCOMMAND, CLIFacility, "EMPTYCOMMAND", "Empty command")
	DefineMessage(CLI_EXTRAPARAMETER, CLIFacility, "EXTRAPARAMETER", "Unexpected extra parameter near !Q")
	DefineMessage(CLI_BADPARAMETER, CLIFacility, "BADPARAMETER", "Parameter !S")
	DefineMessage(CLI_NEEDQUALIFIERNAME, CLIFacility, "NEEDQUALIFIERNAME", "Expected a qualifier name after '/'")
	DefineMessage(CLI_NONEGATE, CLIFacility, "NONEGATE", "Cannot negate qualifier !Q")
	DefineMessage(CLI_NOQUALIFIERVALUE, CLIFacility, "NOQUALIFIERVALUE", "Qualifier !S does not take a value")
	DefineMessage(CLI_NEEDQUALIFIERVALUE, CLIFacility, "NEEDQUALIFIERVALUE", "Required value for qualifier !S not found")
	DefineMessage(CLI_BADQUALIFIER, CLIFacility, "BADQUALIFIER", "Qualifier !S")
	DefineMessage(CLI_UNKNOWNTYPE, CLIFacility, "UNKNOWNTYPE", "Unknown type !Q")
	DefineMessage(CLI_MISSINGPARAMETER, CLIFacility, "MISSINGPARAMETER", "Required parameter !S not found")
	DefineMessage(CLI_BADQUALIFIERCOMBO, CLIFacility, "BADQUALIFIERCOMBO", "Invalid combination of qualifiers !S and !S")
	DefineMessage(CLI_BADINTEGER, CLIFacility, "BADINTEGER", "Invalid integer !Q")
	DefineMessage(CLI_PARAMNOTFOUND, CLIFacility, "PARAMNOTFOUND", "Qualifier !Q: /parameter= target !Q not found")
	DefineMessage(CLI_BADFILESPEC, CLIFacility, "BADFILESPEC", "Invalid file specification !Q")
	DefineMessage(CLI_NEEDVERSION, CLIFacility, "NEEDVERSION", "!Q requires a specific version, e.g. ;3 or ;* (DELETE never defaults to a version)")
	DefineMessage(CLI_INITFAIL, CLIFacility, "INITFAIL", "Unable to complete INITIALIZE operation on !S")
	DefineMessage(CLI_EMPTYELEMENT, CLIFacility, "EMPTYELEMENT", "Empty element in list !Q")
	DefineMessage(CLI_ASMERRORS, CLIFacility, "ASMERRORS", "!D error(s) assembling !S")
	DefineMessage(CLI_ASMWARNING, CLIFacility, "ASMWARNING", "Assembling !S")
	DefineMessage(CLI_OBJWRITE, CLIFacility, "OBJWRITE", "Writing object file !S")
	DefineMessage(CLI_LISWRITE, CLIFacility, "LISWRITE", "Writing listing file !S")
	DefineMessage(CLI_LINKING, CLIFacility, "LINKING", "Linking !S")
	DefineMessage(CLI_FORNOSOURCE, CLIFacility, "FORNOSOURCE", "FORTRAN: no source file to compile with library !S")
	DefineMessage(CLI_LIBRARY, CLIFacility, "LIBRARY", "Library !S")
	DefineMessage(CLI_LIBWARNING, CLIFacility, "LIBWARNING", "Library !S")
	DefineMessage(CLI_LIBINSERTED, LIBRFacility, "INSERTED", "module !S inserted in !S")
	DefineMessage(CLI_LIBREPLACED, LIBRFacility, "REPLACED", "module !S replaced in !S")
	DefineMessage(CLI_LIBDELETED, LIBRFacility, "DELETED", "module !S deleted from !S")
	DefineMessage(CLI_BADVERSIONS, CLIFacility, "BADVERSIONS", "Invalid /VERSIONS value !D (must be at least 1)")
	DefineMessage(CLI_MAXPARM, CLIFacility, "MAXPARM", "too many parameters - reenter command with fewer parameters")
	DefineMessage(CLI_SKPDAT, CLIFacility, "SKPDAT", `image data (records not beginning with "$") ignored`)
	DefineMessage(CLI_UNDSYM, CLIFacility, "UNDSYM", "undefined symbol - check validity and spelling")
	DefineMessage(CLI_IVOPER, CLIFacility, "IVOPER", "unrecognized operator in expression - check spelling and syntax")
	DefineMessage(CLI_IVFNAM, CLIFacility, "IVFNAM", "invalid lexical function name - check validity and spelling")
	DefineMessage(CLI_ARGREQ, CLIFacility, "ARGREQ", "missing argument - supply all required arguments")
	DefineMessage(CLI_NOPAREN, CLIFacility, "NOPAREN", "value improperly delimited - supply parenthesis")
	DefineMessage(CLI_ABFNAM, CLIFacility, "ABFNAM", "ambiguous lexical function name - supply more characters")
	DefineMessage(CLI_SYMDEL, CLIFacility, "SYMDEL", "invalid symbol or value delimiter - check command syntax")
	DefineMessage(CLI_NOCOMD, CLIFacility, "NOCOMD", "no command on line - reenter with alphabetic first character")
	DefineMessage(CLI_DEFOVF, CLIFacility, "DEFOVF", "too many command procedure parameters - limit to eight")
	DefineMessage(CLI_IVVERB, CLIFacility, "IVVERB", "unrecognized command verb - check validity and spelling")
	DefineMessage(CLI_ABVERB, CLIFacility, "ABVERB", "ambiguous command verb - supply more characters")
	DefineMessage(CLI_LEXNOTIMPL, CLIFacility, "LEXNOTIMPL", "lexical function !S is not implemented yet")
	DefineMessage(CLI_HELPNOTIMPL, CLIFacility, "HELPNOTIMPL", "HELP !S is not implemented yet")
	DefineMessage(CLI_IVPROT, CLIFacility, "IVPROT", "invalid protection code")
	DefineMessage(CLI_DIRECT, CLIFacility, "DIRECT", "invalid directory syntax - check brackets and other delimiters")
	DefineMessage(CLI_NOLIST, CLIFacility, "NOLIST", "list of parameter values not allowed - check use of comma (,)")
	DefineMessage(CLI_FORSOURCEFORM, CLIFacility, "FORSOURCEFORM", "/SOURCE_FORM=!S is neither FREE nor FIXED")
	DefineMessage(CLI_FORMODULEDIR, CLIFacility, "FORMODULEDIR", "!S names !S, which isn't a directory for module files")
	DefineMessage(CLI_NOTHEN, CLIFacility, "NOTHEN", "IF or ON statement syntax error - check placement of THEN keyword")
	DefineMessage(CLI_INSFPRM, CLIFacility, "INSFPRM", "missing command parameters - supply all required parameters")
	DefineMessage(CLI_IVCHAR, CLIFacility, "IVCHAR", "invalid numeric value - check for invalid digits")
	DefineMessage(CLI_STKOVF, CLIFacility, "STKOVF", "command procedures too deeply nested - limit to 32 levels")
	DefineMessage(CLI_NOLBLS, CLIFacility, "NOLBLS", "label ignored - use only within command procedures")
	DefineMessage(CLI_USGOTO, CLIFacility, "USGOTO", "target of GOTO not found - check spelling and presence of label")
	DefineMessage(CLI_MSNGENDS, CLIFacility, "MSNGENDS", "missing or misspelled ENDSUBROUTINE statement detected while scanning for label")
	DefineMessage(CLI_INVIFNEST, CLIFacility, "INVIFNEST", "invalid IF-THEN-ELSE nesting structure or data inconsistency")
	DefineMessage(CLI_INVGOSUB, CLIFacility, "INVGOSUB", "invalid use of the GOSUB command")
	DefineMessage(CLI_GOSUBMAX, CLIFacility, "GOSUBMAX", "GOSUB procedures too deeply nested - limit to 16 levels")
	DefineMessage(CLI_USGOSUB, CLIFacility, "USGOSUB", "target of GOSUB not found - check spelling and presence of label")
	DefineMessage(CLI_BADRET, CLIFacility, "BADRET", "RETURN was issued without a subroutine")
	DefineMessage(CLI_USCALL, CLIFacility, "USCALL", "CALL target !S either missing, misspelled, or inaccessible")
	DefineMessage(CLI_INVCALL, CLIFacility, "INVCALL", "invalid CALL nesting structure or data inconsistency detected")
	DefineMessage(CLI_IVKEYW, CLIFacility, "IVKEYW", "unrecognized keyword - check validity and spelling")
	DefineMessage(CLI_FRZNCTX, CLIFacility, "FRZNCTX", "context is frozen - either cancel this context or use alternate")
	DefineMessage(CLI_NOTCTX, CLIFacility, "NOTCTX", "symbol specified is not a valid context symbol")
	DefineMessage(CLI_INVCTXTYP, CLIFacility, "INVCTXTYP", "symbol specified is defined for a different context type")
	DefineMessage(CLI_IVSYMB, CLIFacility, "IVSYMB", "invalid symbol name - start name with an alphabetic character")
	DefineMessage(CLI_INVRANGE, CLIFacility, "INVRANGE", "field specification is out of bounds - check sign and size")
	DefineMessage(CLI_IVATIME, CLIFacility, "IVATIME", "invalid absolute time - use DD-MMM-YYYY:HH:MM:SS.CC format")
	DefineMessage(CLI_IVDTIME, CLIFacility, "IVDTIME", "invalid delta time - use DDDD-HH:MM:SS.CC format")
	DefineMessage(CLI_IVVALU, CLIFacility, "IVVALU", "invalid value syntax - see command documentation")
	DefineMessage(CLI_VALREQ, CLIFacility, "VALREQ", "missing qualifier or keyword value - supply all required values")
	DefineMessage(CLI_IVQUAL, CLIFacility, "IVQUAL", "unrecognized qualifier - check validity, spelling, and placement")
	DefineMessage(CLI_NOVALU, CLIFacility, "NOVALU", "value not allowed - remove value specification")
	DefineMessage(CLI_ABKEYW, CLIFacility, "ABKEYW", "ambiguous qualifier or keyword - supply more characters")
	DefineMessage(CLI_IVQLOC, CLIFacility, "IVQLOC", "invalid qualifier location - place after a parameter")
	DefineMessage(CLI_NUMBER, CLIFacility, "NUMBER", "invalid numeric value - supply an integer")
	DefineMessage(CLI_CONFLICT, CLIFacility, "CONFLICT", "illegal combination of command elements - check documentation")
	DefineMessage(CLI_DISALLOWAMBIGUOUS, CLIFacility, "DISALLOWAMBIGUOUS", "Entry !Q: disallow entity !Q is ambiguous - give more of its keyword path")
	DefineMessage(CLI_ONEVAL, CLIFacility, "ONEVAL", "list of values not allowed - check use of comma (,)")
	DefineMessage(CLI_NOTNEG, CLIFacility, "NOTNEG", `qualifier or keyword not negatable - remove "NO" or omit`)
	DefineMessage(CLI_PARMDEL, CLIFacility, "PARMDEL", "invalid parameter delimiter - check use of special characters")
	DefineMessage(CLI_IGNQUAL, CLIFacility, "IGNQUAL", "qualifiers appearing before this item were ignored")
	DefineMessage(CLI_NOQUAL, CLIFacility, "NOQUAL", "qualifiers not allowed - supply only verb and parameters")
	DefineMessage(CLI_CMDTABLEFILE, CLIFacility, "CMDTABLEFILE", "/!S=file is not supported: govax keeps each process's command table itself; give CONSOLE.DCL's verb /image= for every process")
	DefineMessage(CLI_INVPREFIX, CLIFacility, "INVPREFIX", "invalid prefix format string - check FAO directives")
	DefineMessage(CLI_UNDFIL, CLIFacility, "UNDFIL", "file has not been opened by DCL - check logical name")
	DefineMessage(CLI_TKNOVF, CLIFacility, "TKNOVF", "command element is too long - shorten")
	DefineMessage(CLI_ONERR, CLIFacility, "ONERR", "invalid ON condition - use WARNING, SEVERE, ERROR, or CONTROL_Y")
	DefineMessage(CLI_STRTOOLNG, CLIFacility, "STRTOOLNG", "string argument is too long - shorten")
	DefineMessage(CLI_BUFOVF, CLIFacility, "BUFOVF", "command buffer overflow - shorten expression or command line")
	DefineMessage(CLI_P1TOOSMALL, CLIFacility, "P1TOOSMALL", "P1 region too small to hold its permanent part and the user stack")
	DefineMessage(CLI_FORERRORS, CLIFacility, "FORERRORS", "!D error(s) compiling !S; no object or MACRO file written")
	DefineMessage(CLI_FORWARNINGS, CLIFacility, "FORWARNINGS", "!D warning(s) compiling !S")
	DefineMessage(CLI_FORSAMEFILE, CLIFacility, "FORSAMEFILE", "the output file !S would replace the FORTRAN source; name another with !S")
	DefineMessage(CLI_FORCONTRANGE, CLIFacility, "FORCONTRANGE", "/CONTINUATIONS=!D is out of range; give 0 to !D")
	DefineMessage(CLI_FORALIGN, CLIFacility, "FORALIGN", "!S")
	DefineMessage(CLI_FORSHOW, CLIFacility, "FORSHOW", "!S")
	DefineMessage(CLI_FORCHECK, CLIFacility, "FORCHECK", "!S")
	DefineMessage(CLI_FORWARNKEY, CLIFacility, "FORWARNKEY", "!S")
	DefineMessage(CLI_FORSTANDARD, CLIFacility, "FORSTANDARD", "!S")
	DefineMessage(CLI_FORDEBUG, CLIFacility, "FORDEBUG", "!S")
	DefineMessage(CLI_PLIERRORS, CLIFacility, "PLIERRORS", "!D error(s) compiling !S; no object or MACRO file written")
	DefineMessage(CLI_PLIWARNINGS, CLIFacility, "PLIWARNINGS", "!D warning(s) compiling !S")
	DefineMessage(CLI_PLISAMEFILE, CLIFacility, "PLISAMEFILE", "the output file !S would replace the PL/I source; name another with !S")
	DefineMessage(CLI_PLIKEYWORD, CLIFacility, "PLIKEYWORD", "!S")
	DefineMessage(CLI_PLINOSOURCE, CLIFacility, "PLINOSOURCE", "PLI: no source file to compile with library !S")
	DefineMessage(CLI_CMDNOTFND, CLIFacility, "CMDNOTFND", "command not found - use RECALL/ALL to display saved commands")
	DefineMessage(CLI_BADLIMIT, CLIFacility, "BADLIMIT", "Invalid /LIMIT value !D (must be at least 1; DELETE NAME;* removes every version)")
}

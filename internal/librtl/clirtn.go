package librtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// The CLI$ routines (the Utility Routines manual, chapter 4;
// docs/planning/PHASE-142 - DCL API support.md, Decisions 1, 5, 6, and 7):
// what a program asks DCL about the command that ran it. On VMS they are
// STARLET.OLB's module CLI$INTERFACE, which calls SYS$CLI with request
// blocks no manual at hand describes; govax's are this file's shims, which
// reach the process's DCL through Environment.CLI, and a module of govax's
// (internal/bootdata's clirtn.mar) whose entries are their stubs, which LINK
// offers before STARLET.OLB (internal/dclcmd's clirtn.go). They aren't
// LIBRTL.EXE's, so they have no place in its transfer vector (Links); their
// codes are their own, below the missing routines' (missingCodeBase).

// CLIRoutines are the CLI$ routines (CLI$DCL_PARSE and CLI$DISPATCH in
// clidclparse.go). CLI$NEXT_QUAL, the fifth entry VMS's CLI$INTERFACE has,
// which no manual at hand describes, is defined so a program naming it
// links against govax's module alone, not VMS's beside it; it signals as a
// routine govax lacks. The codes are clirtn.mar's (TestCLIModuleCodes).
var CLIRoutines = []Routine{
	{"CLI$PRESENT", 900, cliPresent},
	{"CLI$GET_VALUE", 901, cliGetValue},
	{"CLI$DCL_PARSE", 902, cliDCLParse},
	{"CLI$DISPATCH", 903, cliDispatch},
	{"CLI$NEXT_QUAL", 904, notImplemented("CLI$NEXT_QUAL")},
}

var (
	cliInvReqTyp = vmsdef.LibrarySymbols["CLI$_INVREQTYP"]
	cliAbsent    = vmsdef.LibrarySymbols["CLI$_ABSENT"]
	cliEntNF     = vmsdef.LibrarySymbols["CLI$_ENTNF"]
)

// cliSyntax is the status a query of an entity the command's table
// doesn't have returns, %CLI-F-SYNTAX: SHR$_SYNTAX in CLI's facility
// (VMS 7.1: %X000310FC; internal/dcl's StatusSyntax).
const cliSyntax = 3<<16 | 0x10F8 | 4

// cliCommand is the command the CLI$ routines ask about, the image's own
// parse (CLI$DCL_PARSE) or the command the process's DCL parsed last, or
// the status
// a CLI$ routine returns without one: CLI$_INVREQTYP for a process with no
// CLI (Decision 7), CLI$_ABSENT before DCL has parsed a command.
func cliCommand(env *corevms.Environment) (corevms.CommandQuery, uint32) {
	if env.CLI == nil {
		return nil, cliInvReqTyp
	}

	// A command the image parsed itself (CLI$DCL_PARSE) is the one asked
	// about, until a "0, 0" call gives back the one that ran it.
	if p := programParse(env); p.query != nil {
		return p.query, ssNormal
	}

	q := env.CLI.Command()
	if q == nil {
		return nil, cliAbsent
	}

	return q, ssNormal
}

// cliEntityNotFound signals that the entity name isn't in the command's
// table, as VMS 7.1 did (the probe's A02, A35): "%CLI-F-SYNTAX, error
// parsing 'NAME'" and "-CLI-E-ENTNF, specified entity not found in command
// tables". Continued, the routine returns CLI$_SYNTAX.
func cliEntityNotFound(env *corevms.Environment, q corevms.CommandQuery, name string) (uint32, error) {
	// The message names the part of a keyword path that names nothing.
	if f, ok := q.(interface{ FailedName(string) string }); ok {
		name = f.FailedName(name)
	}

	desc, err := stackString(env, name)
	if err != nil {
		return cliSyntax, nil
	}

	return env.SignalFailure([]uint32{cliSyntax, 1, desc, cliEntNF, 0}, cliSyntax)
}

// cliPresent is CLI$PRESENT (the Utility Routines manual, 4.3):
//
//	CLI$PRESENT entity_desc
//
// It returns CLI$_PRESENT, CLI$_NEGATED, CLI$_LOCPRES, CLI$_LOCNEG,
// CLI$_DEFAULTED, or CLI$_ABSENT for the entity entity_desc names in the
// command DCL parsed last (internal/dcl's Query.Present); CLI$_INVREQTYP
// with no CLI; and for an entity the command's table doesn't have, it
// signals CLI$_SYNTAX with CLI$_ENTNF and returns CLI$_SYNTAX.
func cliPresent(env *corevms.Environment, argv []uint32) (uint32, error) {
	q, status := cliCommand(env)
	if q == nil {
		return status, nil
	}

	name, err := readString(env, arg(argv, 0))
	if err != nil {
		return stringFailure(env, err)
	}

	status = q.Present(name)
	if status == cliSyntax {
		return cliEntityNotFound(env, q, name)
	}

	return status, nil
}

// cliGetValue is CLI$GET_VALUE (the Utility Routines manual, 4.3):
//
//	CLI$GET_VALUE entity_desc, retdesc [,retlength]
//
// It copies the entity's next value into retdesc, as STR$COPY_DX copies a
// string (writeString), and its length, a word, into retlength, and
// returns SS$_NORMAL for the last or only value, CLI$_COMMA or
// CLI$_CONCAT when more follow, or CLI$_ABSENT with none (an empty
// string); CLI$_INVREQTYP with no CLI. For an entity the command's table
// doesn't have, it writes the entity's name, as VMS 7.1 did, signals
// CLI$_SYNTAX with CLI$_ENTNF, and returns CLI$_SYNTAX.
func cliGetValue(env *corevms.Environment, argv []uint32) (uint32, error) {
	q, status := cliCommand(env)
	if q == nil {
		return status, nil
	}

	name, err := readString(env, arg(argv, 0))
	if err != nil {
		return stringFailure(env, err)
	}

	value, status := q.GetValue(name)

	stored, _, err := writeString(env, arg(argv, 1), value)
	if err != nil {
		return stringFailure(env, err)
	}

	if lenAddr := arg(argv, 2); lenAddr != 0 {
		if err := env.Memory().StoreWord(env.CPU(), lenAddr, uint16(stored)); err != nil {
			return memoryFault(env, writing(err))
		}
	}

	if status == cliSyntax {
		return cliEntityNotFound(env, q, name)
	}

	return status, nil
}

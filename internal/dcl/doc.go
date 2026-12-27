// Package dcl parses command lines by a grammar, and calls the Go function
// that is bound to the command.
//
// DCL, the DIGITAL Command Language, is the language of the VMS $ prompt. A
// command is a verb, then parameters, with qualifiers that start with "/":
//
//	$ PURGE/KEEP=2/LOG [TOM]*.TXT
//	  verb  qualifiers  parameter
//
// The rules of this language are the same for every command: words can be
// abbreviated, qualifiers can be negated (/NOLOG), and values can be lists,
// dates, or keywords. This package applies them once for all commands. A
// grammar file describes each command, and the code of a command only asks for
// the results.
//
// This package does not run procedures, expand symbols, or evaluate
// expressions such as IF conditions. That is the work of internal/dclshell,
// which is the DCL that users see. The debugger, AUTHORIZE, SYSMAN, and
// DISKQUOTA use this package for their own prompts. It knows nothing of files,
// processes, or the machine.
//
// # Grammar files
//
// The grammars are in internal/bootdata/files: console.dcl for the $ prompt,
// debug.dcl, authorize.dcl, sysman.dcl, and diskquota.dcl. This is part of the
// definition of PURGE:
//
//	verb purge
//	    parameter   spec      /type=$file
//	    qualifier   keep      /type=$integer
//	    qualifier   log
//	    qualifier   since     /type=$string/default=TODAY
//
// Each line is a statement: a keyword such as verb, a name, and options that
// start with "/". A "-" at the end of a line continues it, and "!" starts a
// comment. The parameter and qualifier lines belong to the verb above them.
//
// Many commands change shape after a keyword or a qualifier. SHOW MEMORY and
// SHOW DEFAULT, for example, have different qualifiers. The grammar describes
// each shape as a syntax, and a keyword or qualifier selects it:
//
//	type show_types
//	    keyword     memory    /syntax=show_memory
//	    keyword     default   /syntax=show_default
//
//	verb show
//	    parameter   show_type /type=show_types /prompt="What"
//
//	syntax show_memory
//	    ...
//
// A verb and a syntax are both an [Entry]. When the parser meets the keyword
// MEMORY, it continues with the entry SHOW_MEMORY, and that entry is the
// active one at the end.
//
// # Parsing and dispatch
//
// A program uses the package in three steps:
//
//  1. [ParseGrammar] or [LoadGrammarFile] reads the grammar file into a
//     [Grammar] (define.go), and checks that every name in it exists
//     (validate.go).
//  2. [Grammar.Bind] attaches a [Handler] to the name of each entry, such as
//     "PURGE" or "SHOW_MEMORY".
//  3. For each command line, [Grammar.Parse] returns a [Result], and
//     [Grammar.Dispatch] calls the handler of the active entry.
//
// A handler asks the Result for what it needs:
//
//	r.Present("KEEP")   the qualifier was given
//	r.Int("KEEP")       its value, 2 in the example above
//	r.Negated("LOG")    it was given as /NOLOG
//	r.List("SPEC")      the elements of a list
//
// Present is also true for the negated form, so a handler must check Negated
// for a qualifier that can be negated. A default from the grammar counts as
// present too, and [Result.Defaulted] tells the two cases apart.
//
// A required parameter that is missing is an error in [Grammar.Parse].
// [Grammar.ParsePrompting] asks the user for it instead, as DCL does at a
// terminal.
//
// # Abbreviations
//
// A verb, qualifier, or keyword matches if it is exact, or if it is the start
// of only one name. If a longer word matches nothing, its first four letters
// are tried (match.go). By the VMS convention, four letters are always enough
// for a verb. A new name can make an old abbreviation ambiguous, and users have
// procedures that depend on abbreviations. Check the four-letter forms before
// adding a name.
//
// # Command definition files
//
// On VMS users can define their own verbs. They write a file in the Command
// Definition Language, a .CLD file, and add it with SET COMMAND. [ParseCLD]
// reads such a file into a Grammar (cld.go). Its syntax differs from the .dcl
// files, but the model behind both is the same, so one parser serves both.
//
// A verb from a CLD file usually runs a program, and the program asks about the
// command through the run-time routines CLI$PRESENT and CLI$GET_VALUE. A
// [Query] answers them from a Result (query.go). An entry in a .dcl file can
// name a program too, with /image. TYPE and MOUNT do so.
//
// # Files
//
//   - Model and grammar files: grammar.go (the types), define.go, validate.go,
//     cld.go, tokens.go.
//   - Parser: parse.go, match.go, disallow.go (combinations that a command
//     refuses), entity.go (the names by which entities are found).
//   - Values: valuetypes.go (dates, numbers, quoted strings), keywords.go
//     (keywords with values), security.go (protection codes, user codes, and
//     access control lists), expression.go (addresses and expressions in
//     debugger commands). The parser checks the shape of these values, and the
//     command interprets their meaning.
//   - Use of a result: dispatch.go, query.go, and handler.go (a mark for a
//     qualifier that only the Go handler of an image command can carry out,
//     which no command uses).
//   - Errors: commanderror.go.
//
// # Errors
//
// The parser returns errors with internal codes from internal/vmserrors.
// [CommandError] converts them to the messages of VMS, such as
// %DCL-W-IVVERB, with the part of the line that caused the error. Convert an
// error once, where it is shown to the user.
//
// # Adding to a grammar
//
// To add a command, add the verb to the .dcl file and bind a handler to it. The
// package comment of internal/dclcmd lists all the steps for a DCL command. A
// grammar entry without a handler, or a handler without an entry, is a mistake.
// [Grammar.Unhandled] and [Grammar.Missing] find them, and
// TestNoCommandWithoutHandler, in both internal/console and internal/debugger,
// fails on the first kind.
//
// To add an option to the grammar language itself, add its name to tokens.go,
// read it in define.go, and store it in the type in grammar.go. If a CLD clause
// has the same meaning, read it in cld.go into the same field.
//
// # Testing
//
// Most tests parse a small grammar or console.dcl and examine the Result. The
// behavior of CLD files and queries was measured on VMS 7.1. The files are in
// testdata/cli142, and TestCLDProbeMessages and TestQueryProbeReplay compare
// this package with them.
//
// Further reading: docs/planning/PHASE-37 - DCL grammar.md for the grammar
// language, and docs/planning/PHASE-142 - DCL API support.md for CLD files and
// the CLI$ routines.
package dcl

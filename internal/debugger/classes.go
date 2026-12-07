package debugger

import (
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmserrors"
)

// Every command of debug.dcl is the program's or the machine's
// (docs/planning/PHASE-149 - debugger in any process.md, "The commands,
// classed"). The program's work on one program in one process, as the VMS
// debugger's do, and both targets have them. The machine's work on the
// machine as a whole (its page tables, its privileged registers, the
// scheduler, another process's context, the interactive assembler): only
// SYSDEBUG's session has them (Debugger.sysDebug), on the machine target.
// Single-user govax's DEBUG works on the machine target too, but is the
// VMS debugger, its commands the program's alone (the author's call,
// 2026-12-06: DEBUG is kept "pure", and SYSDEBUG, or DEBUG/SYSTEM, is
// how to work with the machine in either mode).
//
// A machine command given to any other session is refused as the VMS
// debugger refuses a command it doesn't have, %DEBUG-E-SYNTAX naming the
// word, followed by govax's hint that SYSDEBUG has it (Decision 3).

// machineCommands are the machine's commands, by the grammar's name for
// the syntax that runs them (dcl.Result.Active). A syntax that the
// machine has whole maps to ""; one that is the program's but for some
// of its qualifiers maps to those qualifiers.
var machineCommands = map[string][]string{
	"ASM": nil,

	"SET_PSL": nil, "SET_PTE": nil, "SET_FAULT_HISTORY": nil, "SET_VM": nil,
	"SET_BASE": nil, "SET_PROCESS": nil, "SET_QUANTUM": nil,

	"SHOW_CPU": nil, "SHOW_CLOCK": nil, "SHOW_BASE": nil, "SHOW_MEMORY": nil,
	"SHOW_STRING": nil, "SHOW_SHIM": nil, "SHOW_TB": nil, "SHOW_REGIONS": nil,
	"SHOW_PAGE": nil, "SHOW_SCB": nil, "SHOW_FAULT": nil, "SHOW_INSTRUCTIONS": nil,
	"SHOW_QUANTUM": nil, "SHOW_PROCESS": nil,
	"SHOW_ISP": nil, "SHOW_KSP": nil, "SHOW_ESP": nil, "SHOW_SSP": nil,

	"CANCEL_INTERRUPT": nil, "CANCEL_TB": nil, "CANCEL_STRINGS": nil, "CANCEL_SYMBOL": nil,

	// The program's commands, but for these qualifiers.
	"SET_BREAK":    {"FAULT"},
	"CANCEL_BREAK": {"FAULT"},
	"SHOW_SYMBOL":  {"ALL", "SYSTEM"},
	"EXAMINE":      {"PTE"},
}

// programCommands are the program's commands, which every target has
// (and which machineCommands lists for the qualifiers that aren't).
// TestCommandsClassed holds every command bound to a handler to one list
// or the other, so a command added later is classed when it is bound.
var programCommands = map[string]bool{
	"EXIT": true, "QUIT": true, "HELP": true, "INCLUDE": true,
	"GO": true, "CALL": true, "STEP": true, "SET_STEP": true, "SHOW_STEP": true,
	"SET_TRACE": true, "SHOW_TRACE": true, "CANCEL_TRACE": true,
	"SET_WATCH": true, "SHOW_WATCH": true, "CANCEL_WATCH": true,
	"SET_BREAK": true, "SHOW_BREAK": true, "CANCEL_BREAK": true,
	"EXAMINE": true, "SHOW_SYMBOL": true,
	"SET_LOG": true, "SET_OUTPUT": true, "SHOW_LOG": true, "SHOW_OUTPUT": true,
	"SET_SOURCE": true, "SHOW_SOURCE": true, "CANCEL_SOURCE": true, "TYPE": true,
	"SET_MODE": true, "SHOW_MODE": true, "CANCEL_MODE": true,
	"SET_RADIX": true, "SHOW_RADIX": true, "CANCEL_RADIX": true,
	"SET_LANGUAGE": true, "SHOW_LANGUAGE": true,
	"SET_TYPE": true, "SHOW_TYPE": true, "CANCEL_TYPE": true,
	"SET_MODULE": true, "SHOW_MODULE": true,
	"SET_SCOPE": true, "SHOW_SCOPE": true, "CANCEL_SCOPE": true,
	"SET_IMAGE": true, "SHOW_IMAGE": true,
	"SHOW_CALLS": true, "SHOW_STACK": true,
	"SHOW_REG": true, "SHOW_PSL": true, "SHOW_SP": true, "SHOW_USP": true,
	"DEPOSIT": true, "EVALUATE": true, "SYMBOLIZE": true,

	// SHOW with a register's name: the program's for R0 through PC, the
	// machine's for a privileged register (programRegisters).
	"SHOW": true,
}

// programRegisters are the registers SHOW names that are the program's:
// the general registers, which a process's image has as its own. The
// rest of SHOW's keywords are the privileged registers, the machine's.
var programRegisters = map[string]bool{
	"R0": true, "R1": true, "R2": true, "R3": true, "R4": true, "R5": true,
	"R6": true, "R7": true, "R8": true, "R9": true, "R10": true, "R11": true,
	"R12": true, "R13": true, "R14": true, "R15": true, "AP": true, "FP": true,
	"PC": true,
}

// machineOnly returns, for a parsed command r that is one of the
// machine's, the word the VMS debugger would name (the verb, the keyword
// after SET, SHOW, or CANCEL, or the qualifier, each as typed) and the
// command as govax's hint names it; ok is false for a command of the
// program's.
func machineOnly(r *dcl.Result, line string) (word, command string, ok bool) {
	words := commandWords(line)

	quals, machine := machineCommands[r.Active]

	switch {
	case r.Active == "SHOW":
		if programRegisters[strings.ToUpper(r.Keyword("WHAT"))] {
			return "", "", false
		}

	case !machine:
		return "", "", false

	case quals != nil:
		for _, q := range quals {
			// A qualifier with a default is present when it isn't given
			// (CANCEL BREAK's /FAULT): only one typed counts.
			if r.Present(q) && !r.Defaulted(q) {
				typed := typedQualifier(line, q)

				return typed, verbAndKeyword(r, words) + "/" + typed, true
			}
		}

		return "", "", false
	}

	if !strings.Contains(r.Active, "_") && r.Active != "SHOW" {
		return words[0], words[0], true
	}

	return words[min(1, len(words)-1)], verbAndKeyword(r, words), true
}

// verbAndKeyword is the command's verb, and for a SET, SHOW, or CANCEL
// its keyword, as typed.
func verbAndKeyword(r *dcl.Result, words []string) string {
	if strings.Contains(r.Active, "_") || r.Active == "SHOW" {
		if len(words) > 1 {
			return words[0] + " " + words[1]
		}
	}

	return words[0]
}

// commandWords are the line's words before its parameters, uppercased: the
// verb and a keyword after it, each up to a blank or a qualifier's slash.
func commandWords(line string) []string {
	var words []string

	rest := strings.TrimSpace(line)

	for len(words) < 2 && rest != "" {
		// A qualifier's text between the words is skipped ("SET/X BREAK" isn't
		// a form the debugger takes, but a slash ends a word all the same).
		if rest[0] == '/' {
			end := strings.IndexAny(rest[1:], " \t/")
			if end < 0 {
				break
			}

			rest = strings.TrimSpace(rest[end+1:])

			continue
		}

		end := strings.IndexAny(rest, " \t/")
		if end < 0 {
			end = len(rest)
		}

		words = append(words, strings.ToUpper(rest[:end]))
		rest = strings.TrimSpace(rest[end:])
	}

	if len(words) == 0 {
		words = []string{""}
	}

	return words
}

// typedQualifier is the qualifier named q as the line typed it (an
// abbreviation, uppercased), or q itself if it can't be found.
func typedQualifier(line, q string) string {
	for _, part := range strings.Split(line, "/")[1:] {
		end := strings.IndexAny(part, " \t=:(")
		if end < 0 {
			end = len(part)
		}

		w := strings.ToUpper(part[:end])
		if w != "" && strings.HasPrefix(q, w) {
			return w
		}
	}

	return q
}

// refuseMachineCommand is a process debugger's answer to one of the
// machine's commands: %DEBUG-E-SYNTAX naming the word, and govax's hint
// that SYSDEBUG has the command. The two lines are printed here and the
// error returned marked as already displayed, as parseError does for a
// console verb.
func (d *Dispatcher) refuseMachineCommand(word, command string) error {
	c := d.Debugger.Machine
	syntax := vmserrors.New(vmserrors.DBG_SYNTAX, word)

	c.Printf("%%%s\n", syntax)
	c.Printf("%%%s\n", vmserrors.New(vmserrors.DBG_SYSDEBUG, command))

	return vmserrors.InhibitMessage(syntax)
}

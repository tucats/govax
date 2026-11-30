package pli

import (
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/pli/diag"
)

// Options are the choices a compilation is made with: the PLI command's
// qualifiers, and what the MACRO file's header says.
type Options struct {
	// Libraries are the text libraries the command named with /LIBRARY,
	// as their specifications, in order. %INCLUDE module; will search
	// them (subtask 3 and Decision 18); for now the header names them.
	Libraries []string

	// Version is govax's version ("1.0-115"), named in the header as the
	// compiler's version.
	Version string

	// Compiled is when the compilation happened, for the header. Tests
	// fix it so the output doesn't change from run to run.
	Compiled time.Time

	// CommandLine is the command as typed, for the header.
	CommandLine string
}

// File is a source file to compile.
type File struct {
	// Spec is the file's full specification, as messages and the header
	// show it: a volume file's with its version (DUA1:[WORK]METRIC.PLI;1)
	// or a host file's path.
	Spec string

	// Name is the file's name without its directory, type, or version
	// (METRIC), from which the MACRO module is named until the compiler
	// can name it for its first external procedure.
	Name string

	// Lines are the file's records, without line terminators.
	Lines []string
}

// Result is what a compilation produced.
type Result struct {
	// Module is the MACRO module's name.
	Module string

	// MACRO is the MACRO-32 source file's lines, without line
	// terminators; nil when the compilation failed (an error or fatal
	// message), since then there is no file to write.
	MACRO []string

	// Messages are the messages reported, in order, ending with the
	// summary if anything was reported (diag.List.Summary).
	Messages []diag.Message

	// Errors and Warnings count the messages by severity: Errors those
	// that stop the MACRO file being written (errors and fatal ones),
	// Warnings the warnings. The summary isn't counted.
	Errors   int
	Warnings int
}

// Compile compiles one compilation: a source file, or several joined by
// + on the command line, which PL/I reads as one text, each after the one
// before (Decision 17). There must be at least one file.
func Compile(opts Options, files []File) Result {
	var (
		messages diag.List
		w        macroWriter
	)

	module := ModuleName(files[0].Name)

	writeHeader(&w, opts, files, module)

	// For now the compiler copies the source into the MACRO file as
	// comments. Later phases put each statement's code after its lines.
	for i, f := range files {
		if len(files) > 1 {
			w.comment("File " + strconv.Itoa(i+1) + ": " + f.Spec)
		}

		for n, line := range f.Lines {
			w.sourceLine(n+1, line)
		}
	}

	w.blank()
	w.directive(".END")

	result := Result{
		Module:   module,
		Messages: messages.Messages(),
		Errors:   messages.Count(diag.Error) + messages.Count(diag.Fatal),
		Warnings: messages.Count(diag.Warning),
	}

	if summary, ok := messages.Summary(); ok {
		result.Messages = append(result.Messages, summary)
	}

	if !messages.Failed() {
		result.MACRO = w.lines
	}

	return result
}

// writeHeader writes the MACRO file's opening: the module's .TITLE and
// .IDENT, then comments saying what made the file, from what, and when.
func writeHeader(w *macroWriter, opts Options, files []File, module string) {
	w.directive(".TITLE\t" + module)
	w.directive(".IDENT\t/01/")
	w.comment("")
	w.comment("Compiled by govax PL/I V" + opts.Version + " on " + vmsTime(opts.Compiled))

	for i, f := range files {
		if i == 0 {
			w.comment("from " + f.Spec)
		} else {
			w.comment("and " + f.Spec)
		}
	}

	for _, lib := range opts.Libraries {
		w.comment("with the text library " + lib)
	}

	if opts.CommandLine != "" {
		w.comment("by the command " + opts.CommandLine)
	}

	w.comment("")
	w.comment("Each line of the PL/I source appears below as a comment, with its line number.")
	w.comment("This version of the compiler generates no code yet; MACRO assembles this file")
	w.comment("into an empty module.")
	w.comment("")
}

// ModuleName is the MACRO module name for a source file named name: the
// name in capitals, any character a MACRO symbol can't hold made an
// underscore, at most 31 characters (MACRO's limit for a symbol), and not
// starting with a digit. A source file with no usable name gives PLI.
func ModuleName(name string) string {
	var b strings.Builder

	for _, c := range strings.ToUpper(name) {
		switch {
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '$', c == '_':
			b.WriteRune(c)
		default:
			b.WriteByte('_')
		}
	}

	module := b.String()

	switch {
	case module == "":
		module = "PLI"
	case module[0] >= '0' && module[0] <= '9':
		module = "P_" + module
	}

	if len(module) > 31 {
		module = module[:31]
	}

	return module
}

// vmsTime is t as VMS shows a date and time: 29-NOV-2026 14:05:11.20.
func vmsTime(t time.Time) string {
	return strings.ToUpper(t.Format("2-Jan-2006 15:04:05.00"))
}

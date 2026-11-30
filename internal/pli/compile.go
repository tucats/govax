package pli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// Options are the choices a compilation is made with: the PLI command's
// qualifiers, and what the MACRO file's header says.
type Options struct {
	// Libraries are the text libraries the command named with /LIBRARY,
	// as their specifications, in order. %INCLUDE module; will search
	// them (Phase 122 and Decision 18); for now the header names them.
	Libraries []string

	// Opener reads the files %INCLUDE statements name. With none, a
	// %INCLUDE of a file is fatal.
	Opener source.Opener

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

	// Handle is the Opener's note of where the file is, so that a file it
	// includes can be found relative to it (source.File's Handle).
	Handle any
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
		w        macgen.Writer
	)

	module := ModuleName(files[0].Name)

	// The first pass: the files' lines into one text, comments taken out
	// and %INCLUDE files read in.
	sources := make([]*source.File, len(files))
	for i, f := range files {
		sources[i] = &source.File{Spec: f.Spec, Lines: f.Lines, Handle: f.Handle}
	}

	text := source.Read(sources, opts.Opener, &messages)

	// The lexer, the parser, and semantic analysis, unless the source pass
	// stopped short: a fatal message means the text isn't all there, and
	// parsing what is would only report its missing ENDs. Sema runs even
	// after the parser's errors, to report what else is wrong. Lowering
	// runs only on a program with no errors; the code generator, which
	// will read its routines, is Phase 120's subtask 7.
	if worst, _ := messages.Worst(); worst != diag.Fatal {
		prog := sema.Analyze(parse.Parse(lex.Lex(text, &messages), &messages), &messages)

		if !messages.Failed() {
			lowerProgram(prog, &messages)
		}
	}

	writeHeader(&w, opts, files, module)
	writeSource(&w, text, len(files) > 1)

	w.Blank()
	w.Statement("", ".END", "", "")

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
		result.MACRO = w.Lines()
	}

	return result
}

// lowerProgram lowers an analyzed program to the IR and checks each
// routine. Neither can fail on a program sema accepted unless the compiler
// is wrong, so a panic in lowering or a routine Check finds malformed is
// reported as COMPILERBUG, a fatal message, rather than ending govax or
// writing wrong code; nil is returned then.
func lowerProgram(prog *sema.Program, messages *diag.List) (lowered *ir.Program) {
	defer func() {
		if r := recover(); r != nil {
			messages.Report("COMPILERBUG", diag.Position{}, fmt.Sprint(r))

			lowered = nil
		}
	}()

	lowered = ir.Lower(prog)

	for _, r := range lowered.Routines {
		if err := ir.Check(r); err != nil {
			panic(err)
		}
	}

	return lowered
}

// writeSource copies every line the source pass read into the MACRO file
// as comments, in the order read, with a comment where a file starts or
// reading goes back to one. For now that is all the file holds; later
// phases put each statement's code after its lines.
func writeSource(w *macgen.Writer, text *source.Text, joined bool) {
	var (
		current *source.File
		files   int
	)

	for _, line := range text.Lines {
		if line.File != current {
			current = line.File

			switch {
			case line.Number == 1 && line.Depth() > 0:
				w.Comment("%INCLUDE file " + strconv.Itoa(line.Depth()) + " deep: " + current.Spec)
			case line.Number == 1:
				files++

				if joined {
					w.Comment("File " + strconv.Itoa(files) + ": " + current.Spec)
				}
			default:
				w.Comment("Continuing " + current.Spec)
			}
		}

		w.SourceLineAt(line.Depth(), line.Number, line.Text)
	}
}

// writeHeader writes the MACRO file's opening: the module's .TITLE and
// .IDENT, then comments saying what made the file, from what, and when.
func writeHeader(w *macgen.Writer, opts Options, files []File, module string) {
	w.Statement("", ".TITLE", module, "")
	w.Statement("", ".IDENT", "/01/", "")
	w.Comment("")
	w.Comment("Compiled by govax PL/I V" + opts.Version + " on " + vmsTime(opts.Compiled))

	for i, f := range files {
		if i == 0 {
			w.Comment("from " + f.Spec)
		} else {
			w.Comment("and " + f.Spec)
		}
	}

	for _, lib := range opts.Libraries {
		w.Comment("with the text library " + lib)
	}

	if opts.CommandLine != "" {
		w.Comment("by the command " + opts.CommandLine)
	}

	w.Comment("")
	w.Comment("Each line of the PL/I source appears below as a comment, with its line number;")
	w.Comment("a line of a %INCLUDE file has the depth it is included at before its number.")
	w.Comment("This version of the compiler generates no code yet; MACRO assembles this file")
	w.Comment("into an empty module.")
	w.Comment("")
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

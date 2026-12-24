package pli

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/codegen"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/listing"
	"github.com/tucats/govax/internal/pli/opt"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// Options are the choices a compilation is made with: the PLI command's
// qualifiers, and what the MACRO file's header says.
type Options struct {
	// Libraries are the text libraries the command named with /LIBRARY,
	// as their specifications, in order, which the header names. The
	// Opener is what searches them for %INCLUDE module;.
	Libraries []string

	// Opener reads the files and modules %INCLUDE statements name. With
	// none, a %INCLUDE of either is fatal.
	Opener source.Opener

	// Version is govax's version ("1.0-115"), named in the header as the
	// compiler's version.
	Version string

	// Compiled is when the compilation happened, for the header. Tests
	// fix it so the output doesn't change from run to run.
	Compiled time.Time

	// CommandLine is the command as typed, for the header.
	CommandLine string

	// PageLines is how many lines a listing page has, its heading
	// included: LIB$LP_LINES less six (lnm.Database.ListingPageLines), 60
	// when it is 0.
	PageLines int

	// Variant is /VARIANT's value, which the preprocessor's VARIANT()
	// returns: "" without the qualifier or without a value (the 1983
	// manual's 3.2).
	Variant string

	// GFloat is /G_FLOAT: FLOAT of 25 to 53 bits (8 to 15 digits) is
	// G_floating rather than D_floating, and H_floating is possible (the
	// 1983 manual's Table 8-3).
	GFloat bool

	// Optimize is /OPTIMIZE: run the optimizer's passes (package opt) on
	// the IR and on each routine's instructions. The PLI command sets it
	// unless it was given /NOOPTIMIZE.
	Optimize bool

	// List is /LIST: gather what a listing needs (Result.MakeListing),
	// after errors too, and Show is what /SHOW says it holds
	// (listing.DefaultShow with no /SHOW).
	List bool
	Show listing.Show

	// CrossReference is /CROSS_REFERENCE: the listing has each block's
	// cross reference.
	CrossReference bool

	// CheckBounds is /CHECK=BOUNDS: subscripts and SUBSTR's arguments are
	// checked when the program runs (ir.Options; CheckKeywords).
	CheckBounds bool

	// MachineCode is /MACHINE_CODE's placement in the listing
	// (listing.MachineInterspersed, MachineBefore, or MachineAfter), ""
	// for none.
	MachineCode string

	// ErrorLimit is /ERROR_LIMIT: the compilation stops, with ERRLIMIT,
	// when this many errors and warnings have been reported; 0 is no
	// limit (diag.List.Limit).
	ErrorLimit int

	// Debug is /DEBUG: with Symbols, MACRO's debugger records and the
	// compiler's table for the debugger (codegen's debugtable.go); with
	// NoTraceback, no traceback records. The zero value is the default,
	// traceback records alone.
	Debug dbgtable.Debug
}

// File is a source file to compile.
type File struct {
	// Spec is the file's full specification, as messages and the header
	// show it: a volume file's with its version (DUA1:[WORK]METRIC.PLI;1)
	// or a host file's path.
	Spec string

	// Shown is the file as a message names it, if not Spec: a host
	// file's path in quotes ("/u/src/metric.pli"), so that it can't be
	// taken for a VMS name. Spec stays the plain path, which the listing
	// and the debugger's records give.
	Shown string

	// Name is the file's name without its directory, type, or version
	// (METRIC), from which the MACRO module is named until the compiler
	// can name it for its first external procedure.
	Name string

	// Lines are the file's records, without line terminators.
	Lines []string

	// Handle is the Opener's note of where the file is, so that a file it
	// includes can be found relative to it (source.File's Handle).
	Handle any

	// Revised is the file's revision date, which the listing's heading
	// shows; the zero time if it isn't known.
	Revised time.Time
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

	// Preprocessed is the preprocessor's record of the source: every line
	// read, each line's marks, and the listing control statements obeyed,
	// which the listing is made from (prep.Output; its Tokens are the
	// parser's).
	Preprocessed *prep.Output

	// listing is what the listing shows, gathered with Options.List
	// whether or not the compilation failed; MakeListing lays it out.
	listing *listing.Input
}

// MakeListing lays out the compilation's listing (package listing), each
// page's first line starting with a form feed: nil unless it was compiled
// with Options.List. The assembly's results, which the command has once it
// has assembled the MACRO, give the storage map's psect synopsis and
// /MACHINE_CODE's offsets and bytes; without them those are left out.
func (r Result) MakeListing(assembly Assembly) []string {
	if r.listing == nil {
		return nil
	}

	in := *r.listing
	in.Psects = assembly.Psects

	if in.MachinePlace != "" {
		in.Machine = machineGroups(r.MACRO, assembly.Code)
	}

	return listing.Make(in)
}

// Compile compiles one compilation: a source file, or several joined by
// + on the command line, which PL/I reads as one text, each after the one
// before (Decision 17). There must be at least one file.
func Compile(opts Options, files []File) Result {
	var (
		messages diag.List
		w        macgen.Writer
		tree     *ast.File
		prog     *sema.Program
		lowered  *ir.Program
	)

	module := ModuleName(files[0].Name)
	stats := statistics{last: time.Now()}
	messages.Limit = opts.ErrorLimit

	// The preprocessor reads the files, each through the source pass and
	// the lexer as it reaches it, %INCLUDE files where it obeys their
	// statements, and hands on the program's tokens.
	sources := make([]*source.File, len(files))
	for i, f := range files {
		sources[i] = &source.File{Spec: f.Spec, Shown: f.Shown, Lines: f.Lines, Handle: f.Handle}
	}

	pre := prep.Process(sources, prep.Options{Opener: opts.Opener, Compiled: opts.Compiled, Variant: opts.Variant}, &messages)
	stats.pass("Preprocessor", "%d tokens", len(pre.Tokens))

	// The parser and semantic analysis, unless the preprocessor stopped
	// short: a fatal message means the text isn't all there, and parsing
	// what is would only report its missing ENDs. Sema runs even after the
	// parser's errors, to report what else is wrong. Lowering and the code
	// generator run only on a program with no errors.
	if worst, _ := messages.Worst(); worst != diag.Fatal {
		tree = parse.Parse(pre.Tokens, &messages)
		stats.pass("Parser", "%d statements", listing.Statements(tree))

		// /ERROR_LIMIT reached in the parser stops the compilation there.
		if !messages.Stopped() {
			prog = sema.AnalyzeWith(tree, &messages, sema.Options{GFloat: opts.GFloat})
			stats.pass("Semantic analysis", "%d messages", len(messages.Messages()))
		}

		if !messages.Failed() {
			lowered = lowerProgram(prog, opts, &messages, &stats)

			if lowered != nil {
				writeHeader(&w, opts, files, module)
				generate(&w, lowered, pre.Lines, len(files) > 1, opts, &messages)
				stats.pass("Code generator", "%d instructions", countInstructions(w.Lines()))
			}
		}
	}

	result := Result{
		Preprocessed: pre,
		Module:       module,
		Messages:     messages.Messages(),
		Errors:       messages.Count(diag.Error) + messages.Count(diag.Fatal),
		Warnings:     messages.Count(diag.Warning),
	}

	if summary, ok := messages.Summary(); ok {
		result.Messages = append(result.Messages, summary)
	}

	if !messages.Failed() {
		result.MACRO = w.Lines()
	}

	if opts.List {
		in := listingInput(opts, files, module, pre, tree, result.Messages, stats)

		// The storage map is of a program with no errors, whose layout
		// is settled; the cross reference is made as far as sema reached.
		if !messages.Failed() {
			in.Maps, in.Definitions = storageMaps(prog)
		}

		if opts.CrossReference {
			in.CrossRefs = crossRefs(prog)
		}

		in.MachinePlace = opts.MachineCode
		result.listing = &in
	}

	return result
}

// lowerProgram lowers an analyzed program to the IR and checks each
// routine, then, under /OPTIMIZE, runs the optimizer's passes, which check
// each routine after each pass. None of this can fail on a program sema
// accepted unless the compiler is wrong, so a panic in lowering, a pass, or
// a routine Check finds malformed is reported as COMPILERBUG, a fatal
// message, rather than ending govax or writing wrong code; nil is returned
// then.
func lowerProgram(prog *sema.Program, opts Options, messages *diag.List, stats *statistics) (lowered *ir.Program) {
	defer func() {
		if r := recover(); r != nil {
			messages.Report("COMPILERBUG", diag.Position{}, fmt.Sprint(r))

			lowered = nil
		}
	}()

	lowered = ir.LowerWith(prog, ir.Options{Optimize: opts.Optimize, CheckBounds: opts.CheckBounds, Debug: opts.Debug.Symbols})

	for _, r := range lowered.Routines {
		if err := ir.Check(r); err != nil {
			panic(err)
		}
	}

	stats.pass("Lowering", "%d routines, %d blocks", len(lowered.Routines), irBlocks(lowered))

	if opts.Optimize {
		opt.Optimize(lowered)
		stats.pass("Optimizer", "%d blocks", irBlocks(lowered))
	}

	return lowered
}

// generate writes the program's MACRO after the header, reporting a fault
// in the code generator as COMPILERBUG, as lowerProgram does a fault in
// lowering: a fatal message, and no MACRO file.
func generate(w *macgen.Writer, prog *ir.Program, lines []*source.Line, joined bool, opts Options, messages *diag.List) {
	defer func() {
		if r := recover(); r != nil {
			messages.Report("COMPILERBUG", diag.Position{}, fmt.Sprint(r))
		}
	}()

	// The optimizer has two halves: passes over the IR (lowerProgram) and
	// passes over the instructions the code generator chooses, which it is
	// handed as a function value.
	var generating codegen.Options
	if opts.Optimize {
		generating = codegen.Options{Improve: opt.Improve, Optimize: true}
	}

	generating.Debug = opts.Debug.Symbols

	codegen.Generate(w, prog, lines, joined, generating)
}

// writeHeader writes the MACRO file's opening: the module's .TITLE and
// .IDENT, then comments saying what made the file, from what, and when.
func writeHeader(w *macgen.Writer, opts Options, files []File, module string) {
	w.Statement("", ".TITLE", module, "")
	w.Statement("", ".IDENT", "/01/", "")

	// /DEBUG's directives for MACRO, then, with traceback records, the
	// marker that has govax's MACRO give them the PL/I lines and routine
	// names (dbgtable.PLIMarker), a comment to any other MACRO.
	if opts.Debug.Symbols {
		w.Statement("", ".ENABLE", "DEBUG", "")
	}

	if opts.Debug.NoTraceback {
		w.Statement("", ".DISABLE", "TRACEBACK", "")
	} else {
		w.Comment(strings.TrimPrefix(dbgtable.PLIMarker, "; "))
	}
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

	if opts.Optimize {
		w.Comment("Optimized by /OPTIMIZE's passes: " + strings.Join(opt.Names(), ", "))
	}

	if opts.CheckBounds {
		w.Comment("Subscripts and SUBSTR's arguments checked (/CHECK=BOUNDS)")
	}

	w.Comment("")
	w.Comment("Each line of the PL/I source appears once, as a comment, before the code of the")
	w.Comment("first statement on it, in the routine that code is in. Lines are numbered as the")
	w.Comment("listing numbers them, every line read counted; a line of a %INCLUDE file has the")
	w.Comment("depth it is included at before its number. A number and = mark more code of a")
	w.Comment("line shown before.")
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

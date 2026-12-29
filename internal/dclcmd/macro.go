package dclcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements docs/planning/PHASE-27 - MACRO32 objects.md subtask 10's
// MACRO command, with docs/planning/PHASE-28 - MACRO32 macros.md subtask 9's
// macro libraries:
//
//	MACRO source[{,|+}...][/HOST] [/[NO]OBJECT[=object]] [/[NO]LIST[=listing]]
//	      [/[NO]SHOW=(option[,...])] [/[NO]CROSS_REFERENCE[=(option[,...])]]
//	      [/ENABLE=(function[,...])] [/DISABLE=(function[,...])]
//	      [/[NO]DEBUG[=(option[,...])]]
//	      [/LIBRARY=(library[,...])]
//
// It assembles a MACRO-32 source file with internal/asm's MACRO dialect
// and writes the object module. The source and object can each be a host
// file or a file on a mounted ODS-2 volume, decided by internal/rms's
// file-name rules (rms.Session.Locate): the source by its own name and
// /HOST, and an object name given with /OBJECT= by its name, a bare one
// following the source (same side, and on a volume the same device and
// directory). .INCLUDE names are resolved the same way, relative to the
// source.
//
// Macros the source doesn't define come from macro libraries, searched as
// VMS MACRO searches them: the libraries .LIBRARY names, the last named
// first; then /LIBRARY='s, also the last named first; then STARLET.MLB.
// .LIBRARY and /LIBRARY= names are resolved relative to the source, with
// the default type MLB. STARLET.MLB is SYS$LIBRARY:STARLET.MLB on a mounted
// volume, or STARLET.MLB in the host library directory (syslib.go), or
// else govax's own, from bootdata; it's read only when a macro is looked
// for.
//
// Every assembly error is reported, and then no object file is written:
// the object is built in memory and written only once assembly succeeds,
// so a failed assembly never leaves a partial object or replaces a good
// one.
//
// /LIST (docs/planning/PHASE-29 - MACRO 32 listings.md subtask 5) writes the
// listing internal/asm lays out, named and placed as the object is but with the
// type LIS. It's written whether or not the assembly succeeds, as real MACRO's
// is.

// BuildVersion is govax's version ("1.0-115"), set by cmd/govax. The
// object's language processor header names it, as real MACRO's names
// "VAX MACRO V5.4-3".
var BuildVersion string

// MacroOptions is one MACRO command.
type MacroOptions struct {
	// Source is the source file name, and SourceHost an explicit /HOST on
	// it.
	Source     string
	SourceHost bool

	// Joined are the files + joins to Source (MACRO A+B), read after it as one
	// input. Each takes its defaults from the file before it, and the single
	// object and listing are named for Source, as on VMS (the author's check,
	// docs/planning/PHASE-86 - FORTRAN milestone.md).
	Joined []string

	// Object is the object file name from /OBJECT=; "" means the default
	// name: the source's, with the extension OBJ in the same case as the
	// source's extension. NoObject is /NOOBJECT: assemble and report
	// errors, but write nothing.
	Object   string
	NoObject bool

	// List is /LIST: write a listing, to ListFile, or by default to the
	// source's name with the type LIS, in the default directory as the
	// object is (docs/planning/PHASE-29 - MACRO 32 listings.md subtask 5;
	// filenames.go's outputLocation).
	List     bool
	ListFile string

	// Show and NoShow are /SHOW=(...) and /NOSHOW=(...): listing options
	// (BINARY, CALLS, CONDITIONALS, DEFINITIONS, EXPANSIONS, or their
	// abbreviations) turned on or off for the whole listing, whatever the
	// source's .SHOW and .NOSHOW say.
	Show   []string
	NoShow []string

	// Xref is /CROSS_REFERENCE: the listing ends with a cross reference,
	// of the kinds XrefKinds names (SYMBOLS, MACROS, OPCODES, DIRECTIVES,
	// REGISTERS, ALL, or NONE), or of symbols and macros if it names
	// none. It needs /LIST.
	Xref      bool
	XrefKinds []string

	// Enable and Disable are /ENABLE=(...) and /DISABLE=(...): .ENABLE's
	// functions (TRACEBACK, DEBUG, SUPPRESSION, ...) turned on or off at
	// the start of the assembly, which the source can still change.
	Enable  []string
	Disable []string

	// Debug is /DEBUG, of the kinds DebugKinds names (ALL, SYMBOLS,
	// TRACEBACK, or NONE; ALL if it names none), and NoDebug /NODEBUG
	// (see debugFunctions).
	Debug      bool
	DebugKinds []string
	NoDebug    bool

	// Libraries are the macro libraries /LIBRARY= names, in the order
	// given.
	Libraries []string

	// CommandLine is the command as typed, for the object's SRC header,
	// where real MACRO records its command line.
	CommandLine string

	// Updates are /UPDATE's files for Source and each of Joined, in order:
	// nil for a file without /UPDATE (MacroSource.UpdateFiles).
	Updates [][]string
}

// debugFunctions returns the .ENABLE functions /DEBUG=(kinds) (or, with
// none, /NODEBUG) turns on and off, as the Phase 29 probe's objects show
// (testdata/mar/list/README.md): TRACEBACK writes traceback records,
// SYMBOLS debugger records and no traceback, ALL (and /DEBUG alone)
// both, and NONE and /NODEBUG neither.
func debugFunctions(none bool, kinds []string) (on, off []string, err error) {
	traceback, symbols := false, false
	named := false

	for _, kind := range kinds {
		switch strings.ToUpper(strings.TrimSpace(kind)) {
		case "":
			continue
		case "ALL":
			traceback, symbols = true, true
		case "TRACEBACK":
			traceback = true
		case "SYMBOLS":
			symbols = true
		case "NONE":
			traceback, symbols = false, false
		default:
			return nil, nil, vmserrors.New(vmserrors.GOVAX_BADKEYWORD, "/DEBUG", kind)
		}

		named = true
	}

	if !none && !named {
		traceback, symbols = true, true
	}

	for _, f := range []struct {
		name string
		set  bool
	}{{"TRACEBACK", traceback}, {"DEBUG", symbols}} {
		if f.set {
			on = append(on, f.name)
		} else {
			off = append(off, f.name)
		}
	}

	return on, off, nil
}

// defaultSourceType is the file type MACRO gives a source named without
// one, as VMS MACRO does.
const defaultSourceType = "MAR"

// MacroSource is one element of the MACRO command's list.
type MacroSource struct {
	// Name is the file's name.
	Name string

	// Joined says a + follows it, so the next element is in the same assembly.
	Joined bool

	// Library says it is a macro library the assembly searches, not a
	// source: VMS's PROG+LIB/LIBRARY (Phase 113, subtask 5).
	Library bool

	// Update says /UPDATE was given on the file (and no /NOUPDATE after
	// it), and UpdateFiles are its update files, "" for a bare /UPDATE's
	// default (Phase 117, subtask 8; sumslp.go's sumUpdates).
	Update      bool
	UpdateFiles []string

	// List and Object are /[NO]LIST and /[NO]OBJECT given after the file,
	// which its assembly takes over the command's: VMS's are positional
	// (testdata/sum117's M04).
	List, Object DifferencesValue
}

// macroAssemblies groups the command's list: each assembly's elements, from one
// a + doesn't follow to the next.
func macroAssemblies(list []MacroSource) [][]MacroSource {
	var groups [][]MacroSource

	for start, i := 0, 0; i < len(list); i++ {
		if !list[i].Joined || i == len(list)-1 {
			groups = append(groups, list[start:i+1])
			start = i + 1
		}
	}

	return groups
}

// MacroList is the MACRO command's list of sources. VMS's HELP MACRO says what
// the list means: names separated by commas are each assembled by themselves, to
// an object and listing of their own, and names joined by + are concatenated into
// one input, for a single object and listing. All have the same qualifiers.
//
// With several assemblies, a failure doesn't stop the next one. Each failure is
// shown as it happens, so the next file's messages follow it in order, and the
// command ends with the last failure's status, not shown again. FORTRAN's list
// works the same way (Context.Fortran).
func (c *Context) MacroList(sources []MacroSource, opts MacroOptions) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	groups := macroAssemblies(sources)

	libraries := opts.Libraries

	assemble := func(group []MacroSource) error {
		// The assembly's library elements join /LIBRARY's libraries, in
		// the order written; the rest are its sources, each with its
		// /UPDATE. A /LIST or /OBJECT after an element is the assembly's,
		// the last one given.
		var sources []string

		opts := opts
		opts.Libraries = slices.Clone(libraries)
		opts.Updates = nil

		for _, element := range group {
			if element.Library {
				opts.Libraries = append(opts.Libraries, element.Name)
			} else {
				sources = append(sources, element.Name)

				var files []string
				if element.Update {
					files = element.UpdateFiles
					if len(files) == 0 {
						files = []string{""}
					}
				}

				opts.Updates = append(opts.Updates, files)
			}

			if l := element.List; l.Given {
				opts.List = !l.Negated
				opts.ListFile = l.Text
			}

			if o := element.Object; o.Given {
				opts.NoObject = o.Negated
				opts.Object = o.Text
			}
		}

		if len(sources) == 0 {
			return vmserrors.New(vmserrors.CLI_INSFPRM)
		}

		opts.Source, opts.Joined = sources[0], sources[1:]

		return c.Macro(opts)
	}

	if len(groups) == 1 {
		return assemble(groups[0])
	}

	var failed uint32

	for _, group := range groups {
		if err := assemble(group); err != nil {
			if !vmserrors.MessageInhibited(err) {
				c.Printf("%%%s\n", err)
			}

			failed = conditionOf(err, stsInhibitMsg|vmserrors.StatusError)
		}
	}

	if failed != 0 && c.SetStatus != nil {
		c.SetStatus(failed | stsInhibitMsg)
	}

	return nil
}

// Macro assembles one MACRO-32 source file and, unless opts.NoObject,
// writes its object module; with opts.List, it writes the listing too.
func (c *Context) Macro(opts MacroOptions) (err error) {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A file its process's protection refused is MACRO-E-OPENIN or
	// OPENOUT, VMS 7.1's (openFailure).
	defer func() { err = c.openFailure(err, "MACRO-E", false) }()

	// Everything before the assembler is called (finding and reading the
	// source, opening the libraries) is the listing's command processing
	// phase.
	commandStart := asm.StartPhase()
	s := c.ContainerSession

	if !opts.SourceHost {
		if err := NoWildcard(opts.Source, defaultSourceType); err != nil {
			return err
		}
	}

	loc, err := s.Locate(opts.Source, opts.SourceHost)
	if err != nil {
		return TypedFailure(err, opts.Source, defaultSourceType)
	}

	loc = loc.WithDefaultType(defaultSourceType)

	lines, found, err := s.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return FileFailure(err, loc.Name)
	}

	// A file with /UPDATE is assembled as SUMSLP updates it
	// (macroupdate.go), updates[i] saying how for the ith file.
	updates := map[int]*asm.Update{}

	update := func(i int, lines [][]byte, found rms.FileLocation) ([][]byte, error) {
		if i >= len(opts.Updates) || opts.Updates[i] == nil {
			return lines, nil
		}

		out, u, err := c.macroUpdate(lines, found, opts.Updates[i])
		if u != nil {
			updates[i] = u
		}

		return out, err
	}

	if lines, err = update(0, lines, found); err != nil {
		return err
	}

	// MACRO A+B's files, each with its line count.
	files := []rms.FileLocation{found}
	counts := []int{len(lines)}

	for prev, i := found, 0; i < len(opts.Joined); i++ {
		if !opts.SourceHost {
			if err := NoWildcard(opts.Joined[i], defaultSourceType); err != nil {
				return err
			}
		}

		next, err := s.LocateRelated(opts.Joined[i], opts.SourceHost, prev)
		if err != nil {
			return TypedFailure(err, opts.Joined[i], defaultSourceType)
		}

		next = next.WithDefaultType(defaultSourceType)

		more, read, err := s.ReadRecordFile(next, rms.TextRecords)
		if err != nil {
			return FileFailure(err, next.Name)
		}

		if more, err = update(i+1, more, read); err != nil {
			return err
		}

		lines = append(lines, more...)
		prev = read

		files = append(files, read)
		counts = append(counts, len(more))
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	// The lines are recorded whether or not a listing is written: the
	// terminal shows those with messages as the listing does
	// (asm.TerminalReport). A source without .END is MISSINGEND.
	a.SetListing(true)
	a.SetRequireEnd(true)
	a.SetFileLines(counts)

	for i, u := range updates {
		a.SetUpdate(i, u)
	}

	if err := a.SetListingShow(opts.Show, opts.NoShow); err != nil {
		return err
	}

	if err := a.SetCrossReference(opts.Xref, opts.XrefKinds); err != nil {
		return err
	}

	if opts.Debug || opts.NoDebug {
		on, off, err := debugFunctions(opts.NoDebug, opts.DebugKinds)
		if err != nil {
			return err
		}

		if err := a.SetFunctions(on, off); err != nil {
			return err
		}
	}

	if err := a.SetFunctions(opts.Enable, opts.Disable); err != nil {
		return err
	}

	a.SetIncludeResolver(func(name string) (string, error) {
		incLoc, err := s.LocateRelated(name, false, found)
		if err != nil {
			return "", err
		}

		text, _, err := s.ReadRecordFile(incLoc, rms.TextRecords)

		return JoinLines(text), err
	})
	a.SetLibraryResolver(func(name string) (asm.MacroLibrary, error) {
		return c.openMacroLibrary(name, found)
	})

	libs := make([]asm.MacroLibrary, 0, len(opts.Libraries)+1)

	for k := len(opts.Libraries) - 1; k >= 0; k-- {
		lib, err := c.openMacroLibrary(opts.Libraries[k], found)
		if err != nil {
			return err
		}

		libs = append(libs, lib)
	}

	a.SetMacroLibraries(append(libs, &starletMacros{c: c})...)

	commandProcessing := commandStart.Elapsed()

	// Between reading, assembling, and writing, the machine may be given up
	// (context.go).
	c.yieldPoint()

	_, asmErr := a.Assemble(JoinLines(lines))

	c.yieldPoint()

	// The lines with errors and warnings, with their messages, and the
	// .PRINT messages are shown in the order of their lines, then the
	// summary and the command line, as VMS's MACRO shows them
	// (asm.TerminalReport).
	//
	// VMS's MACRO writes them to two streams (testdata/fil211's M01 to
	// M04): a line with an error and its message to SYS$OUTPUT, and to
	// SYS$ERROR as well when SYS$ERROR is a terminal and SYS$OUTPUT
	// isn't; the summary and the command line to SYS$ERROR alone, with a
	// listing and without one. So at a terminal the summary is always
	// shown (testdata/mar211's G and I, testdata/msg157's K06), and the
	// file that a procedure's /OUTPUT names, which is SYS$OUTPUT alone,
	// never holds it (testdata/err113's MAC113A and MAC113B).
	//
	// A command in Go has one stream, and can't tell SYS$ERROR from
	// SYS$OUTPUT (PLAN.md's candidate, "Go commands on an image's
	// footing"). Until it can, the summary goes to the terminal, and to
	// an output that isn't one only when no listing holds it, so that a
	// batch log, which is both streams, has it.
	summary := !opts.List
	if io := c.CommandIO; io != nil && io.OutputIsTerminal != nil && io.OutputIsTerminal() {
		summary = true
	}

	for _, line := range a.TerminalReport(opts.CommandLine, summary) {
		c.Printf("%s\n", line)
	}

	// The object is written whether or not the assembly succeeds, as VMS's
	// MACRO writes it, its end record's severity saying it had errors (which
	// LINK refuses); the listing is written either way, as real MACRO writes
	// it, after the object so that it can count the object's records. A
	// failure writing the listing is reported only if nothing failed before
	// it.
	var status error

	switch {
	case asmErr != nil:
		// The messages are shown: $STATUS is an error with no message of
		// its own, the inhibit bit set, as VMS 7.1's MACRO left it
		// (%X10000002: testdata/msg157's K06, testdata/mar/list).
		status = vmserrors.InhibitMessage(vmserrors.ConditionError{Status: stsInhibitMsg | vmserrors.StatusError})

		if !opts.NoObject {
			if err := c.writeObject(a, opts, files); err != nil {
				c.Printf("%%%s\n", err)
			}
		}
	case !opts.NoObject:
		status = c.writeObject(a, opts, files)
	}

	if opts.List {
		c.yieldPoint()

		if err := c.writeListing(a, opts, files, commandProcessing); err != nil && status == nil {
			status = err
		}
	}

	// Warnings alone leave $STATUS a warning, its message shown
	// (%X10000000: testdata/msg157's K06).
	if status == nil && c.SetStatus != nil && len(a.Warnings()) > 0 {
		c.SetStatus(stsInhibitMsg | vmserrors.StatusWarning)

		return nil
	}

	// MACRO's status for an assembly that worked, as LINK's and
	// LIBRARY's (testdata/link68's log: %X10000001 after each MACRO/LIST).
	if status == nil && c.SetStatus != nil {
		c.SetStatus(ssNormal | stsInhibitMsg)
	}

	return status
}

// writeObject writes the object module of a's assembly of the source
// files found (more than one for MACRO A+B).
func (c *Context) writeObject(a *asm.Assembler, opts MacroOptions, files []rms.FileLocation) error {
	s := c.ContainerSession
	found := files[0]

	var sources []obj.SourceFile

	if len(files) > 1 {
		for _, f := range files {
			src := obj.SourceFile{Spec: sourceSpec(f), Format: obj.RecordFormatStreamLF}
			if known := sourceFile(s, f); known != nil {
				src = *known
			}

			sources = append(sources, src)
		}
	}

	objLoc, err := outputLocation(s, opts.Object, found, "OBJ")
	if err != nil {
		return OutputFailure(err, opts.Object)
	}

	return c.writeObjectModule(a, objLoc, asm.ObjectOptions{
		Language:   macroAssemblerName(),
		Source:     opts.CommandLine,
		SourceFile: sourceFile(s, found),

		SourceFiles: sources,
	})
}

// writeObjectModule writes the object module of a's assembly to objLoc,
// its headers and debugger records as objOpts says: MACRO's object, or
// the PLI command's (pliobject.go).
func (c *Context) writeObjectModule(a *asm.Assembler, objLoc rms.FileLocation, objOpts asm.ObjectOptions) error {
	s := c.ContainerSession

	module, err := a.Object(objOpts)
	if err != nil {
		return vmserrors.Wrap(vmserrors.CLI_OBJWRITE, rms.ExplainOwn(err, true), objLoc.Name)
	}

	records, err := obj.Encode(module)
	if err != nil {
		return vmserrors.Wrap(vmserrors.CLI_OBJWRITE, rms.ExplainOwn(err, true), objLoc.Name)
	}

	if _, err := s.CreateRecordFile(objLoc, rms.VariableRecords, records); err != nil {
		// A volume with no room for the object: no object is left, and the
		// failure is OPENOUT with RMS$_FUL, as VMS 7.1's MACRO said it
		// (testdata/err113's FULL).
		if rms.DeviceFull(err) {
			var full *rms.DeviceFullError
			if errors.As(err, &full) && full.Spec != "" {
				_ = s.DeleteVersion(full.Spec)
			}
		}

		// Any failure making the object is the command's OPENOUT over
		// RMS's condition (RMS$_DNF, RMS$_FUL, ...), as VMS 7.1's MACRO
		// said it (testdata/msg157's O05).
		return OutputFailure(err, objLoc.Name)
	}

	return nil
}

// sourceSpec is the source's full file specification, as a listing's
// heading and the object's debugger records show it: a volume file's,
// version included, or a host file's absolute path.
func sourceSpec(found rms.FileLocation) string {
	source := found.Name
	if found.Host {
		if abs, err := filepath.Abs(source); err == nil {
			source = abs
		}
	}

	return source
}

// shownSpec is found as a compiler's message names it, if not as
// sourceSpec gives it: a host file's whole path in quotes, as every
// message names a host file; "" for a volume file.
func shownSpec(found rms.FileLocation) string {
	if !found.Host {
		return ""
	}

	return rms.QuoteHost(sourceSpec(found))
}

// shownModule is a module of the text library found as a compiler's
// message names it, if found is a host file: the library's path in
// quotes, then the module ("/u/lib/defs.tlb"(TYPES)); "" for a library
// on a volume.
func shownModule(found rms.FileLocation, module string) string {
	if !found.Host {
		return ""
	}

	return shownSpec(found) + "(" + module + ")"
}

// sourceFile is what the object's debugger records say of the source
// file found, or nil if its attributes can't be read (the records then
// leave them empty; only a debugger checking it has the right file
// notices).
func sourceFile(s *rms.Session, found rms.FileLocation) *obj.SourceFile {
	attrs, err := s.SourceAttributesOf(found)
	if err != nil {
		return nil
	}

	return &obj.SourceFile{
		Spec:      sourceSpec(found),
		Created:   attrs.Created,
		EOFBlock:  attrs.EOFBlock,
		FirstFree: attrs.FirstFree,
		Format:    attrs.Format,
	}
}

// writeListing writes the listing of a's assembly of the source files
// found, a text file with a record for each line. commandProcessing is how
// long the command took before the assembler was called.
func (c *Context) writeListing(a *asm.Assembler, opts MacroOptions, files []rms.FileLocation, commandProcessing asm.PhaseTime) error {
	s := c.ContainerSession
	found := files[0]

	var heads []asm.ListingFile

	if len(files) > 1 {
		for _, f := range files {
			revised, err := s.RevisionDate(f)
			if err != nil {
				return FileFailure(err, f.Name)
			}

			heads = append(heads, asm.ListingFile{Source: sourceSpec(f), Revised: revised})
		}
	}

	lisLoc, err := outputLocation(s, opts.ListFile, found, "LIS")
	if err != nil {
		return OutputFailure(err, opts.ListFile)
	}

	source := sourceSpec(found)

	revised, err := s.RevisionDate(found)
	if err != nil {
		return FileFailure(err, found.Name)
	}

	lines := a.Listing(asm.ListingOptions{
		Assembled:         time.Now(),
		Assembler:         macroAssemblerName(),
		Source:            source,
		Revised:           revised,
		Files:             heads,
		Command:           opts.CommandLine,
		CommandProcessing: commandProcessing,
	})

	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	if _, err := s.CreateRecordFile(lisLoc, rms.TextRecords, records); err != nil {
		return OutputFailure(err, lisLoc.Name)
	}

	return nil
}

// macroAssemblerName is how the object's language processor header and
// the listing's heading name the assembler, where real MACRO's say "VAX
// MACRO V5.4-3".
func macroAssemblerName() string {
	return buildver.Tool("MACRO", BuildVersion)
}

// openMacroLibrary reads the macro library name, a /LIBRARY= or .LIBRARY
// file, found relative to the source file.
func (c *Context) openMacroLibrary(name string, source rms.FileLocation) (asm.MacroLibrary, error) {
	s := c.ContainerSession

	if err := NoWildcard(name, "MLB"); err != nil {
		return nil, err
	}

	loc, err := s.LocateRelated(name, false, source)
	if err != nil {
		return nil, TypedFailure(err, name, "MLB")
	}

	loc = loc.WithDefaultType("MLB")

	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return nil, FileFailure(err, loc.Name)
	}

	lib, err := macroLibrary(data, found.Name)
	if err != nil {
		return nil, err
	}

	return asm.NamedMacroLibrary(lib, found.Name), nil
}

// macroLibrary reads data, the library file name, as a macro library.
func macroLibrary(data []byte, name string) (asm.MacroLibrary, error) {
	l, err := lbr.Open(data)
	if err == nil {
		var lib asm.MacroLibrary
		if lib, err = asm.NewMacroLibrary(l); err == nil {
			return lib, nil
		}
	}

	return nil, vmserrors.Wrap(vmserrors.CLI_LIBRARY, rms.ExplainOwn(err, false), name)
}

// starletMacros is STARLET.MLB, the last library MACRO searches. It's
// found and read the first time a macro is looked for in it, so a program
// that needs no library macros never reads it.
type starletMacros struct {
	c   *Context
	lib asm.MacroLibrary
	err error
}

// Macro implements asm.MacroLibrary.
func (s *starletMacros) Macro(name string) ([]string, bool, error) {
	s.open()

	if s.err != nil {
		return nil, false, s.err
	}

	return s.lib.Macro(name)
}

// LibraryName implements asm.NamedLibrary, for the listing's macro
// library statistics, which name the library even when no macro came
// from it, as real MACRO's do. So a listing opens it if nothing has yet.
func (s *starletMacros) LibraryName() string {
	s.open()

	if n, ok := s.lib.(asm.NamedLibrary); ok {
		return n.LibraryName()
	}

	return "SYS$LIBRARY:STARLET.MLB"
}

// open reads the library the first time it is needed, where RMS may be
// used (withBaton): a compiler's assembly runs offloaded.
func (s *starletMacros) open() {
	if s.lib != nil || s.err != nil {
		return
	}

	if err := s.c.withBaton(func() { s.lib, s.err = s.c.openStarlet() }); err != nil {
		s.err = err
	}
}

// openStarlet reads STARLET.MLB: SYS$LIBRARY's, the host library
// directory's, or govax's own.
func (c *Context) openStarlet() (asm.MacroLibrary, error) {
	data, loc, err := c.readLibraryFile("SYS$LIBRARY", "STARLET.MLB")
	name := loc.Name

	if err != nil {
		return nil, objectFailureAs(vmserrors.CLI_LIBRARY, err, name)
	}

	if data == nil {
		name = "GOVAX STARLET.MLB"

		if data, err = fs.ReadFile(bootdata.FS, bootdata.StarletLibrary); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	lib, err := macroLibrary(data, name)
	if err != nil {
		return nil, err
	}

	return asm.NamedMacroLibrary(lib, name), nil
}

// JoinLines turns records read from a text file back into source text.
func JoinLines(lines [][]byte) string {
	var b strings.Builder

	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}

		b.Write(l)
	}

	return b.String()
}

// objectFailureAs turns an error making a command's output file into
// the console's status for it: an unmounted device or a bad logical name
// as fileFailure reports them, and anything else as status.
func objectFailureAs(status uint32, err error, spec string) error {
	var notMounted *rms.NotMountedError
	if logicalNameFailure(err) != nil || errors.As(err, &notMounted) {
		return FileFailure(err, spec)
	}

	// A specification RMS can't parse: the command's message over RMS's
	// status (RMS$_SYN, RMS$_DIR, ...), as VMS's utilities show it, not
	// the Go error's chain (Phase 113, subtask 11).
	var bad *rms.NameError
	if errors.As(err, &bad) {
		return vmserrors.ConditionError{Status: bad.Status, Text: vmserrors.New(status, spec).Error() + "\n" + ConditionLine(bad.Status)}
	}

	// A volume with no room for the file: the command's message, then
	// RMS$_FUL in place of the volume's own words, with no STV, as VMS
	// 7.1's utilities showed it (testdata/err113's FULL).
	if rms.DeviceFull(err) {
		text := vmserrors.New(status, spec).Error() + "\n" + ConditionLine(rmsFUL)

		return vmserrors.ConditionError{Status: status, Text: text}
	}

	return vmserrors.Wrap(status, err, spec)
}

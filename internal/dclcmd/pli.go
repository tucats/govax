package dclcmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/pli"
	plidiag "github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/listing"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the PLI command (docs/planning/PHASE-119 - PLI support.md,
// Decision 17; subtask 2):
//
//	PLI source[+source...][+library/LIBRARY][,...][/HOST]
//	    [/[NO]OBJECT[=file]] [/[NO]MACRO[=file]] [/[NO]LIST[=file]]
//	    [/SHOW[=(option,...)]] [/[NO]CROSS_REFERENCE] [/[NO]CHECK[=option]]
//	    [/[NO]WARNINGS] [/[NO]ERROR_LIMIT[=n]] [/[NO]MACHINE_CODE[=option]]
//	    [/[NO]DEBUG[=(option,...)]]
//	    [/VARIANT[=string]] [/[NO]G_FLOAT]
//	    [/[NO]OPTIMIZE]
//
// It compiles each PL/I source program with internal/pli, which writes
// MACRO-32, and assembles that with govax's MACRO in the same command
// (pliobject.go), writing the object module, as VAX-11 PL/I's /OBJECT does
// by default (the 1983 manual's 3.2; docs/planning/PHASE-132 - PLI
// compiler usability.md, Decision 3). /MACRO writes the MACRO-32 source
// too, a file to read or to assemble by hand. The source and the output
// files can each be a host file or a file on a mounted volume
// (rms.Session.Locate's rules), a source named without a type is .PLI, and
// the object and the MACRO file are by default the source's name with the
// types OBJ and MAR, in the default directory (filenames.go's
// outputLocation).
//
// The compiler prints its own messages, ending with its summary. A
// compilation with errors writes no file (so a failed compilation never
// replaces a good one) and leaves $STATUS PLIG's ENDNOOBJ (compilerend.go);
// one with warnings writes them and leaves $STATUS PLIG's ENDDIAGS, a
// warning. Neither is shown: the summary has said it. Elements separated by
// commas are separate compilations, each to its own MACRO file, and the
// command's status is the last failure's. Sources joined by + are one
// compilation, PL/I reading them as one text, to one MACRO file named for
// the first; each name's missing parts come from the name before it.
//
// An element with /LIBRARY is a text library for that compilation's
// %INCLUDE module; statements (Decision 18), read and checked before
// compiling. %INCLUDE 'file'; reads a file, and %INCLUDE module; a module,
// through pliIncludes: the module from /LIBRARY's libraries, PLI$LIBRARY's,
// then SYS$LIBRARY:PLISYSDEF.TLB (the 1983 manual's 3.3; includelib.go).

// PLIOptions is one PLI command.
type PLIOptions struct {
	// Sources are the source files and text libraries, in the order given,
	// and SourceHost an explicit /HOST on them. FORTRAN's element type
	// serves: a name, /LIBRARY, and a + after it.
	Sources    []FortranSource
	SourceHost bool

	// MacroGiven is /MACRO: write the MACRO-32 source file, to Macro, or
	// with Macro "" by default to the source's name with the type MAR.
	// Without it (or with /NOMACRO, the default) none is written.
	Macro      string
	MacroGiven bool

	// Object is the object file's name from /OBJECT=; "" means the
	// default: the source's name with the type OBJ. NoObject is /NOOBJECT:
	// no object. With /NOOBJECT and no /MACRO the command only compiles
	// and reports.
	Object   string
	NoObject bool

	// CommandLine is the command as typed, for the MACRO file's header.
	CommandLine string

	// Variant is /VARIANT's value, which the preprocessor's VARIANT()
	// returns; "" without the qualifier or a value (the 1983 manual's 3.2).
	Variant string

	// GFloat is /G_FLOAT (pli.Options).
	GFloat bool

	// Optimize is /OPTIMIZE (pli.Options): the console sets it unless given
	// /NOOPTIMIZE.
	Optimize bool

	// List is /LIST, ListFile the listing's name from /LIST= ("" is the
	// source's name with the type LIS), and NoList /NOLIST. With neither,
	// a batch job makes a listing and an interactive process doesn't, as
	// the 1983 manual's 3.2 says.
	List     bool
	ListFile string
	NoList   bool

	// Show is /SHOW's options if ShowGiven says it was given (none for
	// /SHOW alone, which is ALL), and NoShow is /NOSHOW.
	Show      []string
	ShowGiven bool
	NoShow    bool

	// CrossReference is /CROSS_REFERENCE: each block's cross reference
	// in the listing. It implies /LIST and /SHOW=MAP, as the 1983
	// manual's 3.2 has /MACHINE_CODE imply /LIST (govax's reading).
	CrossReference bool

	// Check is /CHECK's keywords if CheckGiven says it was given (none
	// for /CHECK alone, which is ALL); /NOCHECK, the default, is neither.
	Check      []string
	CheckGiven bool

	// NoWarnings is /NOWARNINGS: warnings aren't shown on SYS$OUTPUT
	// (informational messages still are). They still count in the
	// summary and the status, and are in the listing.
	NoWarnings bool

	// ErrorLimit is /ERROR_LIMIT=n's n ("" for /ERROR_LIMIT alone or
	// none), and NoErrorLimit /NOERROR_LIMIT (the 1983 manual's 3.2: a
	// limit of 1000); the default is 100.
	ErrorLimit   string
	NoErrorLimit bool

	// MachineCode is /MACHINE_CODE's option, if MachineCodeGiven ("" for
	// /MACHINE_CODE alone, INTERSPERSED): AFTER, BEFORE, or INTERSPERSED.
	// It implies /LIST.
	MachineCode      string
	MachineCodeGiven bool

	// Debug is /DEBUG's keywords if DebugGiven says it was given (none for
	// /DEBUG alone, ALL). /DEBUG with SYMBOLS writes the MACRO file too,
	// which the debugger reads (Decision 3's answer 1); /NODEBUG and the
	// default are traceback records alone.
	Debug      []string
	DebugGiven bool
}

// debug is what /DEBUG asks for, or CLI_PLIKEYWORD.
func (opts PLIOptions) debug() (dbgtable.Debug, error) {
	if !opts.DebugGiven {
		return dbgtable.Debug{}, nil
	}

	d, err := dbgtable.Debug{}.With(opts.Debug)
	if err != nil {
		return d, vmserrors.New(vmserrors.CLI_PLIKEYWORD, err.Error())
	}

	return d, nil
}

// The 1983 manual's 3.2: /ERROR_LIMIT's default, /NOERROR_LIMIT's, and
// the most it takes.
const (
	pliErrorLimit   = 100
	pliNoErrorLimit = 1000
	pliMaxErrors    = 32767
)

// errorLimit is the compilation's error limit, or CLI_PLIKEYWORD.
func (opts PLIOptions) errorLimit() (int, error) {
	switch {
	case opts.NoErrorLimit:
		return pliNoErrorLimit, nil
	case opts.ErrorLimit == "":
		return pliErrorLimit, nil
	}

	n, err := strconv.Atoi(opts.ErrorLimit)
	if err != nil || n < 1 || n > pliMaxErrors {
		return 0, vmserrors.New(vmserrors.CLI_PLIKEYWORD,
			fmt.Sprintf("/ERROR_LIMIT's value %s isn't a number from 1 to %d", opts.ErrorLimit, pliMaxErrors))
	}

	return n, nil
}

// machinePlace is where /MACHINE_CODE puts the code (listing's
// MachineInterspersed, ...), "" without it, or CLI_PLIKEYWORD.
func (opts PLIOptions) machinePlace() (string, error) {
	if !opts.MachineCodeGiven {
		return "", nil
	}

	if opts.MachineCode == "" {
		return listing.MachineInterspersed, nil
	}

	places := map[string]string{
		"AFTER": listing.MachineAfter, "BEFORE": listing.MachineBefore, "INTERSPERSED": listing.MachineInterspersed,
	}

	place, matches := plidiag.FindKeyword(places, opts.MachineCode)
	if matches != 1 {
		return "", vmserrors.New(vmserrors.CLI_PLIKEYWORD,
			fmt.Sprintf("/MACHINE_CODE takes AFTER, BEFORE, or INTERSPERSED, not %s", strings.ToUpper(opts.MachineCode)))
	}

	return place, nil
}

// checkBounds is whether /CHECK asks for BOUNDS, or CLI_PLIKEYWORD.
func (opts PLIOptions) checkBounds() (bool, error) {
	if !opts.CheckGiven {
		return false, nil
	}

	on, err := pli.CheckKeywords(opts.Check)
	if err != nil {
		return false, vmserrors.New(vmserrors.CLI_PLIKEYWORD, err.Error())
	}

	return on, nil
}

// listingShow is what /SHOW asks for, or CLI_PLIKEYWORD if it has a
// keyword that isn't one.
func (opts PLIOptions) listingShow() (listing.Show, error) {
	show := listing.DefaultShow()

	switch {
	case opts.NoShow:
		show = listing.Show{}
	case opts.ShowGiven:
		with, err := show.With(opts.Show)
		if err != nil {
			return with, vmserrors.New(vmserrors.CLI_PLIKEYWORD, err.Error())
		}

		show = with
	}

	if opts.CrossReference {
		show.Map = true
	}

	return show, nil
}

// pliListing reports whether the command makes a listing: /LIST, or in a
// batch job no /NOLIST.
func (c *Context) pliListing(opts PLIOptions) bool {
	if opts.List || opts.CrossReference || opts.MachineCodeGiven {
		return true
	}

	if opts.NoList {
		return false
	}

	return c.RTL != nil && c.RTL.JobModeName() == "BATCH"
}

// defaultPLIType is the file type PLI gives a source named without one,
// as VMS's PLI command does.
const defaultPLIType = "PLI"

// PLI compiles each compilation of the command's list and, unless
// opts.NoMacro, writes its MACRO file.
func (c *Context) PLI(opts PLIOptions) (err error) {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A file its process's protection refused is PLIG-F-OPENIN or OPENOUT,
	// the compiler's facility (openFailure).
	defer func() { err = c.openFailure(err, "PLIG-F", false) }()

	if _, err := opts.listingShow(); err != nil {
		return err
	}

	if _, err := opts.checkBounds(); err != nil {
		return err
	}

	if _, err := opts.errorLimit(); err != nil {
		return err
	}

	if _, err := opts.machinePlace(); err != nil {
		return err
	}

	if d, err := opts.debug(); err != nil {
		return err
	} else if d.Symbols {
		opts.MacroGiven = true
	}

	groups := fortranCompilations(opts.Sources)
	if len(groups) == 1 {
		return c.compilePLI(groups[0], opts)
	}

	// With several compilations, each failure is shown as it happens, so
	// the next one's messages follow it in order, and the command ends with
	// the last failure's status, not shown again.
	var failed uint32

	for _, group := range groups {
		if err := c.compilePLI(group, opts); err != nil {
			err = c.openFailure(err, "PLIG-F", false)
			if !vmserrors.MessageInhibited(err) {
				c.Printf("%%%s\n", err)
			}

			failed = conditionOf(err, compilationEnd(vmsdef.PLIGFacility, true, true))
		}
	}

	if failed != 0 && c.SetStatus != nil {
		c.SetStatus(failed | stsInhibitMsg)
	}

	return nil
}

// compilePLI does one compilation: its source files, and the text
// libraries among them.
func (c *Context) compilePLI(group []FortranSource, opts PLIOptions) error {
	s := c.ContainerSession

	var (
		files     []pli.File
		libraries []string
		first     rms.FileLocation
		prev      rms.FileLocation
	)

	includes := &pliIncludes{c: c, libraries: textLibraries{c: c, search: &pliModuleSearch}}

	for i, item := range group {
		var (
			loc rms.FileLocation
			err error
		)

		if i == 0 {
			loc, err = s.Locate(item.Name, opts.SourceHost)
		} else {
			loc, err = s.LocateRelated(item.Name, opts.SourceHost, prev)
		}

		if err != nil {
			typ := defaultPLIType
			if item.Library {
				typ = "TLB"
			}

			return TypedFailure(err, item.Name, typ)
		}

		if item.Library {
			lib, found, err := c.readTextLibrary(loc)
			if err != nil {
				return err
			}

			includes.libraries.named = append(includes.libraries.named, lib)
			libraries = append(libraries, sourceSpec(found))
			prev = found

			continue
		}

		loc = loc.WithDefaultType(defaultPLIType)

		records, found, err := s.ReadRecordFile(loc, rms.TextRecords)
		if err != nil {
			return FileFailure(err, loc.Name)
		}

		if len(files) == 0 {
			first = found
		}

		prev = found

		files = append(files, pli.File{
			Spec:   sourceSpec(found),
			Shown:  shownSpec(found),
			Name:   sourceStem(found),
			Lines:  recordLines(records),
			Handle: found,
		})
	}

	if len(files) == 0 {
		return vmserrors.New(vmserrors.CLI_PLINOSOURCE, group[0].Name)
	}

	// The MACRO file's name is settled before compiling, so that a source
	// that would be its own MACRO file is refused before the compiler reads
	// it as PL/I.
	var macLoc rms.FileLocation

	if opts.MacroGiven {
		loc, err := c.pliOutputLocation(opts.Macro, first, "MAR", "/MACRO=")
		if err != nil {
			return err
		}

		macLoc = loc
	}

	// So is the object's, whose name may be wrong too.
	var objLoc rms.FileLocation

	if !opts.NoObject {
		loc, err := outputLocation(c.ContainerSession, opts.Object, first, "OBJ")
		if err != nil {
			return OutputFailure(err, opts.Object)
		}

		objLoc = loc
	}

	// The listing's name too, though it is written after errors.
	list := c.pliListing(opts)

	var listLoc rms.FileLocation

	if list {
		loc, err := c.pliOutputLocation(opts.ListFile, first, "LIS", "/LIST=")
		if err != nil {
			return err
		}

		listLoc = loc
	}

	show, _ := opts.listingShow()   // checked by PLI
	bounds, _ := opts.checkBounds() // so are these
	limit, _ := opts.errorLimit()
	machine, _ := opts.machinePlace()
	debug, _ := opts.debug()

	for i := range files {
		files[i].Revised = c.revisionDate(files[i].Handle)
	}

	// The compile and its assembly run offloaded, the machine going on
	// meanwhile (context.go); what they say is shown after.
	var (
		result    pli.Result
		assembled *asm.Assembler
		problems  []error
	)

	assemble := func() bool { return result.Errors == 0 && (!opts.NoObject || machine != "" && list) }

	// A listing's page is LIB$LP_LINES less six (SYS$LP_LINES's value, 66
	// by default), read here, before the compiler runs on its own goroutine.
	pageLines := c.Logicals.ListingPageLines()

	c.offload(func() {
		result = pli.Compile(pli.Options{
			Libraries:      libraries,
			Version:        BuildVersion,
			Compiled:       time.Now(),
			CommandLine:    opts.CommandLine,
			PageLines:      pageLines,
			Opener:         includes,
			Variant:        opts.Variant,
			GFloat:         opts.GFloat,
			Optimize:       opts.Optimize,
			List:           list,
			Show:           show,
			CrossReference: opts.CrossReference,
			CheckBounds:    bounds,
			ErrorLimit:     limit,
			MachineCode:    machine,
			Debug:          debug,
		}, files)

		if assemble() {
			assembled, problems = c.assembleCompiled(result.MACRO, machine != "" && list)
		}
	})

	// /SHOW=NOTERMINAL leaves the messages to the listing, and
	// /NOWARNINGS the warnings.
	if show.Terminal {
		for _, m := range result.Messages {
			if opts.NoWarnings && m.Severity == plidiag.Warning {
				continue
			}

			c.Printf("%s\n", m)
		}
	}

	// The MACRO is assembled before anything is written (pliobject.go),
	// then the listing (which shows the object's psects), the MACRO file,
	// so that the object's records can describe it, and the object.
	if assemble() {
		if err := c.assemblyProblems(problems); err != nil {
			return err
		}
	}

	// The listing is written after errors too. A failure to write it is
	// reported only if the compilation had none of its own.
	var listingErr error

	if list {
		var assembly pli.Assembly

		if assembled != nil {
			for _, ps := range assembled.Psects() {
				assembly.Psects = append(assembly.Psects, listing.Psect{Name: ps.Name, Size: ps.Size, Attributes: ps.Attributes})
			}

			code := assembled.LineCode()
			assembly.Code = func(line int) (uint32, []byte, bool) {
				c, ok := code[line]

				return c.Offset, c.Bytes, ok
			}
		}

		if _, err := c.ContainerSession.CreateRecordFile(listLoc, rms.TextRecords, linesToRecords(result.MakeListing(assembly))); err != nil {
			listingErr = OutputFailure(err, listLoc.Name)
		}
	}

	// Errors end the compilation with ENDNOOBJ, or ENDDIAGS if no file
	// was to be written, after the SUMMARY that closes its messages
	// (compilerend.go).
	if result.Errors > 0 {
		return pliCompilationEnd(true, !opts.NoObject || opts.MacroGiven)
	}

	if listingErr != nil {
		return listingErr
	}

	var written *rms.FileLocation

	if opts.MacroGiven {
		created, err := c.ContainerSession.CreateRecordFile(macLoc, rms.TextRecords, linesToRecords(result.MACRO))
		if err != nil {
			return OutputFailure(err, macLoc.Name)
		}

		written = &created
	}

	if assembled != nil && !opts.NoObject {
		if err := c.writePLIObject(assembled, objLoc, written, opts); err != nil {
			return err
		}
	}

	if c.SetStatus != nil {
		if result.Warnings > 0 {
			c.SetStatus(compilationEnd(vmsdef.PLIGFacility, false, false))
		} else {
			c.SetStatus(ssNormal | stsInhibitMsg)
		}
	}

	return nil
}

// pliOutputLocation is where an output file for the source found goes:
// the file named name, or by default the source's name with the type typ
// (MAR, LIS); qualifier names the qualifier that names it, for a message.
func (c *Context) pliOutputLocation(name string, found rms.FileLocation, typ, qualifier string) (rms.FileLocation, error) {
	loc, err := outputLocation(c.ContainerSession, name, found, typ)
	if err != nil {
		return loc, OutputFailure(err, name)
	}

	// A host source that already has the output's type would be its own
	// default output file: refuse rather than overwrite the source. (On a
	// volume the output is a new version, and the source survives.)
	if loc.Host && found.Host && samePath(loc.Name, found.Name) {
		return loc, vmserrors.New(vmserrors.CLI_PLISAMEFILE, loc.Name, qualifier)
	}

	return loc, nil
}

// revisionDate is a source file's revision date, for the listing's
// heading; the zero time if it can't be had.
func (c *Context) revisionDate(handle any) time.Time {
	loc, ok := handle.(rms.FileLocation)
	if !ok {
		return time.Time{}
	}

	t, err := c.ContainerSession.RevisionDate(loc)
	if err != nil {
		return time.Time{}
	}

	return t
}

// linesToRecords makes text lines the records of a file.
func linesToRecords(lines []string) [][]byte {
	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	return records
}

// pliIncludes reads the files and modules a compilation's %INCLUDE
// statements name (source.Opener): "if a file in an %INCLUDE statement does
// not specify a device and/or directory, the compiler uses the device and
// directory of the file in which the %INCLUDE statement was read" (the 1983
// manual's 4.3.3), and a name without a type is of type PLI (7.4.3).
type pliIncludes struct {
	c *Context

	// libraries are the text libraries %INCLUDE module; searches.
	libraries textLibraries
}

// OpenModule reads the text library module named module, from the first
// library in the search that has it; one in none wraps source.ErrNoModule.
func (pi *pliIncludes) OpenModule(module string, from *source.File) (f *source.File, err error) {
	if berr := pi.c.withBaton(func() { f, err = pi.openModule(module, from) }); berr != nil {
		return nil, berr
	}

	return f, err
}

// openModule is OpenModule, run where RMS may be used (withBaton).
func (pi *pliIncludes) openModule(module string, from *source.File) (*source.File, error) {
	found, err := pi.libraries.find(module)

	switch {
	case errors.Is(err, errNoModule):
		return nil, fmt.Errorf("%w %s", source.ErrNoModule, module)
	case err != nil:
		return nil, err
	}

	handle := found.handle
	if handle == nil {
		handle = from.Handle
	}

	return &source.File{Spec: found.spec, Shown: found.shown, Lines: found.lines, Handle: handle}, nil
}

// OpenInclude reads the file named name, which the file from includes.
func (pi *pliIncludes) OpenInclude(name string, from *source.File) (f *source.File, err error) {
	if berr := pi.c.withBaton(func() { f, err = pi.openInclude(name, from) }); berr != nil {
		return nil, berr
	}

	return f, err
}

// openInclude is OpenInclude, run where RMS may be used (withBaton).
func (pi *pliIncludes) openInclude(name string, from *source.File) (*source.File, error) {
	s := pi.c.ContainerSession
	related, _ := from.Handle.(rms.FileLocation)

	loc, err := relatedInclude(s, name, related)
	if err != nil {
		return nil, err
	}

	loc = loc.WithDefaultType(defaultPLIType)

	records, found, err := s.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return nil, pi.c.includeFailure(err, loc.Name)
	}

	return &source.File{Spec: sourceSpec(found), Shown: shownSpec(found), Lines: recordLines(records), Handle: found}, nil
}

// pliCompilationEnd is the status a PLI compilation with errors ends
// with: ENDNOOBJ, or ENDDIAGS if no file was to be written (object), in
// PLIG's facility. Its message isn't shown: the SUMMARY that closed the
// compilation's messages said it (compilerend.go).
func pliCompilationEnd(errors, object bool) error {
	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: compilationEnd(vmsdef.PLIGFacility, errors, object)})
}

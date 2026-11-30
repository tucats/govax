package dclcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/govax/internal/fortran"
	"github.com/tucats/govax/internal/fortran/diag"
	"github.com/tucats/govax/internal/fortran/listing"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/fortran/source"
	"github.com/tucats/govax/internal/fortran/sysdef"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the FORTRAN command (docs/planning/PHASE-74 - FORTRAN plan.md,
// Decision 18; subtask 2):
//
//	FORTRAN source[+source...][+library/LIBRARY][,...][/HOST] [/MACRO[=file] | /NOMACRO]
//	        [/[NO]EXTEND_SOURCE] [/[NO]D_LINES] [/CONTINUATIONS=n] [/[NO]I4]
//	        [/[NO]G_FLOATING] [/ALIGN[=value] | /NOALIGN] [/[NO]OPTIMIZE]
//	        [/LIST[=file] | /NOLIST] [/SHOW[=(keyword,...)] | /NOSHOW]
//	        [/[NO]CROSS_REFERENCE] [/CHECK[=(keyword,...)] | /NOCHECK]
//	        [/WARNINGS[=(keyword,...)] | /NOWARNINGS]
//	        [/STANDARD[=(keyword,...)] | /NOSTANDARD]
//	        [/DEBUG[=(keyword,...)] | /NODEBUG] [/OBJECT[=file] | /NOOBJECT]
//	        [/[NO]F77] [/[NO]RECURSIVE] [/[NO]F90] [/SOURCE_FORM={FREE|FIXED}]
//	        [/MODULE=directory] [/MODULE_PATH=(directory,...)]
//
// It compiles each FORTRAN source file with internal/fortran and writes a
// MACRO-32 source file, which the MACRO command assembles. As MACRO does
// with its source and object, the source and the MACRO file can each be
// a host file or a file on a mounted volume (rms.Session.Locate's rules),
// a source named without a type is .FOR (or, if there's none, .F90:
// docs/planning/PHASE-99 - Fortran 90.md, Decision 3), and the MACRO file is by default
// the source's name with the type MAR, in the default directory
// (filenames.go's outputLocation). /LIST writes a
// listing the same way, of type LIS, even after errors (docs/planning/PHASE-85).
//
// The compiler prints its own messages. A compilation with errors writes
// no MACRO file (so a failed compilation never replaces a good one) and
// ends with CLI_FORERRORS; one with warnings writes the file and leaves
// $STATUS a warning. Several sources, separated by commas, are compiled
// one after another, each to its own MACRO file, and the command's
// status is the last failure's. Sources joined by + are one compilation, to
// one MACRO file, named by default for the first (which VAX FORTRAN's object
// file is named for isn't in the manuals to hand; govax's choice, unconfirmed);
// each name's missing parts come from the name before it in the list.
//
// A source's INCLUDE 'file' statements name files found as MACRO's
// .INCLUDE finds them: relative to the file that includes them (on the
// host, in its directory, for a bare name or a relative path; on a
// volume, on its device and in its directory), with the default type FOR
// (subtask 3), then F90. Whether VAX
// FORTRAN looks beside the including file or in the default directory
// isn't in the manuals to hand; for a source in the default directory
// the two agree. govax's choice, unconfirmed.
//
// A file's form is its type's: .F90 is free form (Fortran 90's), any other
// type fixed form (VAX FORTRAN's). /SOURCE_FORM=FREE or FIXED gives the files
// the command names that form whatever their types; an INCLUDE'd file always
// has its own type's (the HP Fortran manual's rule), and a text library's
// module is fixed form. /F90 not given is the first file's form (fortran.Options).
//
// INCLUDE '(module)' searches, in order and unconfirmed (the VAX FORTRAN User
// Manual isn't to hand; docs/planning/PHASE-83 - FORTRAN and VMS.md, Decision 2): the
// libraries named with /LIBRARY in the source's +-list, the library or search
// list the logical name FORT$LIBRARY names, SYS$LIBRARY:FORSYSDEF.TLB if
// there is one, and last the definition modules built into govax
// (internal/fortran/sysdef). INCLUDE 'lib(module)' reads only lib, found as an
// INCLUDE file is, of default type TLB.

// FortranOptions is one FORTRAN command.
type FortranOptions struct {
	// Sources are the source files and text libraries, in the order given,
	// and SourceHost an explicit /HOST on them.
	Sources    []FortranSource
	SourceHost bool

	// Macro is the MACRO file's name from /MACRO=; "" means the default:
	// the source's name with the type MAR. With several sources it names
	// a directory, or a file each compilation replaces (a new version on
	// a volume). NoMacro is /NOMACRO: compile and report, but write
	// nothing.
	Macro   string
	NoMacro bool

	// ExtendSource and DLines are /EXTEND_SOURCE and /D_LINES
	// (fortran.Options).
	ExtendSource bool
	DLines       bool

	// NoI4 is /NOI4 (fortran.Options).
	NoI4 bool

	// NoF77 is /NOF77 (fortran.Options).
	NoF77 bool

	// F90 is /F90 or /NOF90, if F90Given says one was given (fortran.Options).
	F90      bool
	F90Given bool

	// SourceForm is /SOURCE_FORM's value, FREE or FIXED; "" when not given,
	// and each source's type decides.
	SourceForm string

	// Recursive is /RECURSIVE (fortran.Options).
	Recursive bool

	// GFloating is /G_FLOATING (fortran.Options).
	GFloating bool

	// Align is /ALIGN's values, if AlignGiven says it was given; /NOALIGN is
	// the default, so nothing need say it (sema.Alignment).
	Align      []string
	AlignGiven bool

	// NoAlign is /NOALIGN given explicitly, which packs Fortran 90 derived
	// types without SEQUENCE too (sema.Alignment's RecordsGiven).
	NoAlign bool

	// Optimize is /OPTIMIZE (fortran.Options): the console sets it unless given /NOOPTIMIZE.
	Optimize bool

	// List is /LIST, and ListFile the listing's name from /LIST=: "" means the
	// source's name with the type LIS.
	List     bool
	ListFile string

	// Show is /SHOW's keywords if ShowGiven says it was given (none for /SHOW
	// alone), and NoShow is /NOSHOW.
	Show      []string
	ShowGiven bool
	NoShow    bool

	// CrossReference is /CROSS_REFERENCE (fortran.Options).
	CrossReference bool

	// Check is /CHECK's keywords, if CheckGiven says it was given (none for /CHECK
	// alone); /NOCHECK is the default, so nothing need say it (sema.Checks).
	Check      []string
	CheckGiven bool

	// Warnings is /WARNINGS's keywords, if WarningsGiven says it was given (none for
	// /WARNINGS alone), and NoWarnings is /NOWARNINGS (diag.Warnings).
	Warnings      []string
	WarningsGiven bool
	NoWarnings    bool

	// Standard is /STANDARD's keywords, if StandardGiven says it was given (none for
	// /STANDARD alone). /NOSTANDARD is the default (sema.Conformance).
	Standard      []string
	StandardGiven bool

	// Debug is /DEBUG's keywords, if DebugGiven says it was given (none for /DEBUG
	// alone). /NODEBUG is the default (fortran.Debug).
	Debug      []string
	DebugGiven bool

	// Object is /OBJECT: run MACRO on the MACRO file written, to ObjectFile, or by
	// default to the source's name with the type OBJ.
	Object     bool
	ObjectFile string

	// Continuations is /CONTINUATIONS=n.
	Continuations FortranContinuations

	// ModuleDir is /MODULE=directory, where module files are written and
	// looked for first; "" means the default directory. ModulePath is
	// /MODULE_PATH's directories, searched last for a module file, in place of
	// FORT$MODULES's (fortranmodules.go).
	ModuleDir  string
	ModulePath []string

	// CommandLine is the command as typed, for the MACRO file's header.
	CommandLine string
}

// FortranSource is one element of the FORTRAN command's list.
type FortranSource struct {
	// Name is the file's name, and Library says it has /LIBRARY: a text
	// library for this compilation's INCLUDE statements.
	Name    string
	Library bool

	// Joined says a + follows it, so the next element is in the same
	// compilation.
	Joined bool
}

// FortranSources makes a list of source files, each its own compilation.
func FortranSources(names ...string) []FortranSource {
	sources := make([]FortranSource, len(names))
	for i, name := range names {
		sources[i].Name = name
	}

	return sources
}

// fortranCompilations groups the command's list: each compilation's elements,
// from one a + doesn't follow to the next.
func fortranCompilations(list []FortranSource) [][]FortranSource {
	var groups [][]FortranSource

	for start, i := 0, 0; i < len(list); i++ {
		if !list[i].Joined || i == len(list)-1 {
			groups = append(groups, list[start:i+1])
			start = i + 1
		}
	}

	return groups
}

// FortranContinuations is /CONTINUATIONS=n: whether it was given, and
// n, the most continuation lines one statement may have.
type FortranContinuations struct {
	Given bool
	Lines int64
}

// limit is the compiler's Options.Continuations for the qualifier, or an
// error if n is out of range.
func (fc FortranContinuations) limit() (int, error) {
	switch {
	case !fc.Given:
		return 0, nil
	case fc.Lines < 0 || fc.Lines > source.MaxContinuations:
		return 0, vmserrors.New(vmserrors.CLI_FORCONTRANGE, fc.Lines, source.MaxContinuations)
	case fc.Lines == 0:
		return source.NoContinuations, nil
	}

	return int(fc.Lines), nil
}

// alignment is the compiler's Options.Align for /ALIGN, or an error if a value
// isn't one.
func (opts FortranOptions) alignment() (sema.Alignment, error) {
	if opts.NoAlign && !opts.AlignGiven {
		return sema.Alignment{}.WithNoAlign(), nil
	}

	if !opts.AlignGiven {
		return sema.Alignment{}, nil
	}

	al, err := sema.Alignment{}.WithAlign(opts.Align)
	if err != nil {
		return al, vmserrors.New(vmserrors.CLI_FORALIGN, err.Error())
	}

	return al, nil
}

// listingShow is what the listing holds, or an error if /SHOW has a keyword that
// isn't one.
func (opts FortranOptions) listingShow() (listing.Show, error) {
	switch {
	case opts.NoShow:
		return listing.Show{}, nil
	case !opts.ShowGiven:
		return listing.DefaultShow(), nil
	}

	show, err := listing.DefaultShow().With(opts.Show)
	if err != nil {
		return show, vmserrors.New(vmserrors.CLI_FORSHOW, err.Error())
	}

	return show, nil
}

// checks is what the compiled code looks out for, or an error if /CHECK has a keyword
// that isn't one.
func (opts FortranOptions) checks() (sema.Checks, error) {
	if !opts.CheckGiven {
		return sema.Checks{}, nil
	}

	checks, err := sema.Checks{}.With(opts.Check)
	if err != nil {
		return checks, vmserrors.New(vmserrors.CLI_FORCHECK, err.Error())
	}

	return checks, nil
}

// warnings is what the compiler is to say, beyond errors, or an error if /WARNINGS has
// a keyword that isn't one. /NOWARNINGS is NONE.
func (opts FortranOptions) warnings() (diag.Warnings, error) {
	switch {
	case opts.NoWarnings:
		return diag.Warnings{}.With([]string{"NONE"})
	case !opts.WarningsGiven:
		return diag.Warnings{}, nil
	}

	warnings, err := diag.Warnings{}.With(opts.Warnings)
	if err != nil {
		return warnings, vmserrors.New(vmserrors.CLI_FORWARNKEY, err.Error())
	}

	return warnings, nil
}

// standard is what /STANDARD asks to have flagged, or an error if it has a keyword that
// isn't one.
func (opts FortranOptions) standard() (sema.Conformance, error) {
	if !opts.StandardGiven {
		return sema.Conformance{}, nil
	}

	standard, err := sema.Conformance{}.With(opts.Standard)
	if err != nil {
		return standard, vmserrors.New(vmserrors.CLI_FORSTANDARD, err.Error())
	}

	return standard, nil
}

// debug is what /DEBUG asks MACRO to write, or an error if it has a keyword that isn't
// one.
func (opts FortranOptions) debug() (fortran.Debug, error) {
	if !opts.DebugGiven {
		return fortran.Debug{}, nil
	}

	debug, err := fortran.Debug{}.With(opts.Debug)
	if err != nil {
		return debug, vmserrors.New(vmserrors.CLI_FORDEBUG, err.Error())
	}

	return debug, nil
}

// defaultFortranType is the file type FORTRAN gives a source named
// without one, as VMS's FORTRAN command does, and defaultTextLibraryType a
// text library's. fortLibraryName and forSysDefFile name the libraries
// searched by default.
const (
	defaultFortranType     = "FOR"
	fortran90Type          = "F90"
	defaultTextLibraryType = "TLB"
	fortLibraryName        = "FORT$LIBRARY"
	forSysDefFile          = "FORSYSDEF.TLB"
	builtinModuleSpec      = "FORSYSDEF.TLB (built into govax)"
)

// Fortran compiles each source file and, unless opts.NoMacro, writes its
// MACRO file.
func (c *Context) Fortran(opts FortranOptions) (err error) {
	// A file its process's protection refused is FORT-F-OPENIN or
	// OPENOUT, the compiler's (unconfirmed: govax has no VAX FORTRAN to ask) (openFailure).
	defer func() { err = openFailure(err, "FORT-F", false) }()

	if _, err := opts.Continuations.limit(); err != nil {
		return err
	}

	if _, err := opts.alignment(); err != nil {
		return err
	}

	if _, err := opts.listingShow(); err != nil {
		return err
	}

	if _, err := opts.checks(); err != nil {
		return err
	}

	warnings, err := opts.warnings()
	if err != nil {
		return err
	}

	if _, err := opts.standard(); err != nil {
		return err
	}

	if _, err := opts.debug(); err != nil {
		return err
	}

	if _, err := opts.sourceForm(); err != nil {
		return err
	}

	if opts.ModuleDir != "" {
		if _, err := c.moduleDirectoryOf(opts.ModuleDir, "/MODULE", true); err != nil {
			return err
		}
	}

	for _, p := range opts.ModulePath {
		if _, err := c.moduleDirectoryOf(p, "/MODULE_PATH", false); err != nil {
			return err
		}
	}

	// MACRO reads a file, and the plan keeps the MACRO file (Decision 17).
	if opts.Object && opts.NoMacro {
		return vmserrors.New(vmserrors.CLI_FOROBJECT)
	}

	noListing := func(qualifier string) {
		var messages diag.List

		if m := messages.Report("NOLISTING", diag.Position{}, qualifier); !warnings.Held(m) {
			c.Printf("%s\n", m)
		}
	}

	if (opts.ShowGiven || opts.NoShow) && !opts.List {
		noListing("/SHOW")
	}

	if opts.CrossReference && !opts.List {
		noListing("/CROSS_REFERENCE")
	}

	groups := fortranCompilations(opts.Sources)
	if len(groups) == 1 {
		return c.compileFortran(groups[0], opts)
	}

	// With several sources, each failure is shown as it happens, so the
	// next file's messages follow it in order, and the command ends with
	// the last failure's status, not shown again.
	var failed uint32

	for _, group := range groups {
		if err := c.compileFortran(group, opts); err != nil {
			c.Printf("%%%s\n", err)

			failed = vmserrors.CLI_FORERRORS

			var vmsErr vmserrors.VMSError
			if errors.As(err, &vmsErr) {
				failed = vmsErr.Status
			}
		}
	}

	if failed != 0 && c.SetStatus != nil {
		c.SetStatus(failed | stsInhibitMsg)
	}

	return nil
}

// compileFortran does one compilation: its source files, and the text
// libraries among them.
func (c *Context) compileFortran(group []FortranSource, opts FortranOptions) error {
	s := c.ContainerSession
	includes := &fortranIncludes{c: c}

	var (
		files []fortran.File
		prev  rms.FileLocation
	)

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
			return FileFailure(err, item.Name)
		}

		if item.Library {
			lib, found, err := includes.readLibrary(loc)
			if err != nil {
				return err
			}

			includes.named = append(includes.named, lib)
			prev = found

			continue
		}

		records, found, err := readFortranSource(s, loc)
		if err != nil {
			return FileFailure(err, found.Name)
		}

		prev = found

		free, _ := opts.sourceForm() // checked by Fortran
		if free == formByType {
			free = formOfType(found)
		}

		files = append(files, fortran.File{
			Spec:   sourceSpec(found),
			Name:   sourceStem(found),
			Lines:  recordLines(records),
			Free:   free == formFree,
			Handle: found,
		})
	}

	if len(files) == 0 {
		return vmserrors.New(vmserrors.CLI_FORNOSOURCE, group[0].Name)
	}

	found, _ := files[0].Handle.(rms.FileLocation)

	continuations, _ := opts.Continuations.limit() // checked by Fortran
	align, _ := opts.alignment()                   // checked by Fortran
	show, _ := opts.listingShow()                  // checked by Fortran
	checks, _ := opts.checks()                     // checked by Fortran
	warnings, _ := opts.warnings()                 // checked by Fortran
	standard, _ := opts.standard()                 // checked by Fortran
	debug, _ := opts.debug()                       // checked by Fortran

	result := fortran.CompileAll(fortran.Options{
		ExtendSource:   opts.ExtendSource,
		DLines:         opts.DLines,
		NoI4:           opts.NoI4,
		NoF77:          opts.NoF77,
		F90:            opts.F90,
		F90Given:       opts.F90Given,
		Recursive:      opts.Recursive,
		GFloating:      opts.GFloating,
		Align:          align,
		Optimize:       opts.Optimize,
		List:           opts.List,
		Show:           show,
		CrossReference: opts.CrossReference,
		Checks:         checks,
		Warnings:       warnings,
		Standard:       standard,
		Debug:          debug,
		Continuations:  continuations,
		Includes:       includes,
		Modules:        &fortranModules{c: c, source: found, opts: opts},
		Version:        BuildVersion,
		Compiled:       time.Now(),
		CommandLine:    opts.CommandLine,
	}, files)

	for _, m := range result.Messages {
		c.Printf("%s\n", m)
	}

	// A listing is written first, since it is written after errors too. A failure
	// to write it is reported only if the compilation had none of its own.
	var listingErr error

	if opts.List {
		_, listingErr = c.writeCompilerFile(result.Listing, opts.ListFile, found, "LIS", "/LIST=")
	}

	if result.Errors > 0 {
		return vmserrors.New(vmserrors.CLI_FORERRORS, result.Errors, found.Name)
	}

	if err := c.writeModuleFiles(result.Modules, opts, found); err != nil {
		return err
	}

	if !opts.NoMacro {
		written, err := c.writeCompilerFile(result.MACRO, opts.Macro, found, "MAR", "/MACRO=")
		if err != nil {
			return err
		}

		if opts.Object {
			if err := c.assembleFortran(written, found, opts); err != nil {
				return err
			}
		}
	}

	if listingErr != nil {
		return listingErr
	}

	if c.SetStatus != nil {
		if result.Warnings > 0 {
			c.SetStatus(vmserrors.CLI_FORWARNINGS | stsInhibitMsg)
		} else {
			c.SetStatus(ssNormal | stsInhibitMsg)
		}
	}

	return nil
}

// assembleFortran is /OBJECT: MACRO on the MACRO file just written, with its own
// messages, as if run by hand. The MACRO file says what /DEBUG asked for, so MACRO needs
// telling nothing else. The object takes its name from the FORTRAN source, as the listing
// and the MACRO file do, not from a MACRO file /MACRO= named otherwise.
func (c *Context) assembleFortran(written, found rms.FileLocation, opts FortranOptions) error {
	object, err := outputLocation(c.ContainerSession, opts.ObjectFile, found, "OBJ")
	if err != nil {
		return FileFailure(err, opts.ObjectFile)
	}

	return c.Macro(MacroOptions{
		Source:      written.Name,
		SourceHost:  written.Host,
		Object:      object.Name,
		CommandLine: "MACRO " + written.Name,
	})
}

// fortranIncludes reads the files and modules a compilation's INCLUDE
// statements name (source.Opener).
type fortranIncludes struct {
	c *Context

	// named are the libraries /LIBRARY named, in order.
	named []*includeLibrary

	// defaults are the libraries found by name, read at the first
	// INCLUDE '(module)' that gets past named; searched says they have been.
	defaults []*includeLibrary
	searched bool
}

// includeLibrary is a text library a compilation has read.
type includeLibrary struct {
	lib   *lbr.Library
	found rms.FileLocation
}

// readLibrary reads the text library at loc, of default type TLB.
func (fi *fortranIncludes) readLibrary(loc rms.FileLocation) (*includeLibrary, rms.FileLocation, error) {
	loc = loc.WithDefaultType(defaultTextLibraryType)

	data, found, err := fi.c.ContainerSession.ReadRawFile(loc)
	if err != nil {
		return nil, found, FileFailure(err, loc.Name)
	}

	lib, err := openTextLibrary(data, found)
	if err != nil {
		return nil, found, err
	}

	return lib, found, nil
}

// openTextLibrary makes a library's bytes an includeLibrary, if it is a
// text library.
func openTextLibrary(data []byte, found rms.FileLocation) (*includeLibrary, error) {
	lib, err := lbr.Open(data)
	if err != nil {
		return nil, vmserrors.Wrap(vmserrors.CLI_LIBRARY, err, found.Name)
	}

	if lib.Type != lbr.TypeText {
		err := fmt.Errorf("%s is a %s library, not a text library", found.Name, lib.Type)

		return nil, vmserrors.Wrap(vmserrors.CLI_LIBRARY, err, found.Name)
	}

	return &includeLibrary{lib: lib, found: found}, nil
}

// module returns the library's module of that name, as an included file, or
// nil if it has none. A name is tried as written, then in capitals, as
// LIBRARY writes a name given without quotes.
func (il *includeLibrary) module(name string) (*source.File, error) {
	rfa, ok := il.lib.Lookup(name)
	if !ok {
		name = strings.ToUpper(name)

		if rfa, ok = il.lib.Lookup(name); !ok {
			return nil, nil
		}
	}

	m, err := il.lib.Module(rfa)
	if err != nil {
		return nil, err
	}

	return &source.File{Spec: sourceSpec(il.found) + "(" + name + ")", Lines: recordLines(m.Records), Handle: il.found}, nil
}

// defaultLibraries finds the libraries searched after those /LIBRARY names:
// FORT$LIBRARY's, then SYS$LIBRARY:FORSYSDEF.TLB. A name that doesn't lead to
// a file adds nothing; one that leads to anything but a text library is an
// error, as a /LIBRARY's is.
func (fi *fortranIncludes) defaultLibraries() ([]*includeLibrary, error) {
	if fi.searched {
		return fi.defaults, nil
	}

	fi.searched = true

	s := fi.c.ContainerSession

	db := fi.c.Logicals
	if db == nil && s != nil {
		db = s.Logicals
	}

	if db != nil {
		for _, table := range []string{"LNM$PROCESS", "LNM$JOB", "LNM$GROUP", "LNM$SYSTEM"} {
			e, err := db.Translate(table, fortLibraryName, lnm.User, 0)
			if err != nil {
				continue
			}

			for _, equivalence := range e.Equivalences {
				loc, err := s.Locate(equivalence.Value, false)
				if err != nil {
					return nil, FileFailure(err, equivalence.Value)
				}

				lib, _, err := fi.readLibrary(loc)
				if err != nil {
					return nil, err
				}

				fi.defaults = append(fi.defaults, lib)
			}

			break
		}
	}

	data, found, err := fi.c.readLibraryFile("SYS$LIBRARY", forSysDefFile)
	if err != nil {
		return nil, FileFailure(err, forSysDefFile)
	}

	if data != nil {
		lib, err := openTextLibrary(data, found)
		if err != nil {
			return nil, err
		}

		fi.defaults = append(fi.defaults, lib)
	}

	return fi.defaults, nil
}

// OpenModule reads a text library's module (source.Opener).
func (fi *fortranIncludes) OpenModule(library, module string, from *source.File) (*source.File, error) {
	var search []*includeLibrary

	if library != "" {
		loc, err := fi.related(library, from)
		if err != nil {
			return nil, err
		}

		lib, _, err := fi.readLibrary(loc)
		if err != nil {
			return nil, err
		}

		search = []*includeLibrary{lib}
	} else {
		defaults, err := fi.defaultLibraries()
		if err != nil {
			return nil, err
		}

		search = append(append(search, fi.named...), defaults...)
	}

	for _, lib := range search {
		file, err := lib.module(module)
		if err != nil {
			return nil, err
		}

		if file != nil {
			return file, nil
		}
	}

	if library != "" {
		return nil, fmt.Errorf("the library has no module %s", module)
	}

	if lines, ok := sysdef.Module(module); ok {
		return &source.File{Spec: builtinModuleSpec + "(" + strings.ToUpper(module) + ")", Lines: lines, Handle: from.Handle}, nil
	}

	return nil, fmt.Errorf("no library has a module %s", module)
}

// OpenInclude reads the file named name, which the file from includes:
// name is resolved relative to from, with the default type FOR.
func (fi *fortranIncludes) OpenInclude(name string, from *source.File) (*source.File, error) {
	s := fi.c.ContainerSession

	loc, err := fi.related(name, from)
	if err != nil {
		return nil, err
	}

	records, found, err := readFortranSource(s, loc)
	if err != nil {
		// A missing file is the commonest failure: its message alone,
		// without the reasons beneath it, reads best inside the
		// compiler's.
		if isMissingFile(err) {
			return nil, vmserrors.New(vmserrors.SS_NOSUCHFILE, found.Name)
		}

		return nil, FileFailure(err, found.Name)
	}

	return &source.File{Spec: sourceSpec(found), Lines: recordLines(records), Free: formOfType(found) == formFree, Handle: found}, nil
}

// readFortranSource reads the FORTRAN source file at loc. A name with no type
// is looked for as .FOR, then as .F90 (docs/planning/PHASE-99 - Fortran 90.md,
// Decision 3; the author's answer 1). When neither is there, the error is the
// .FOR file's, so a missing source is reported as it always was; found is the
// file read, or after an error the name the .FOR file was looked for by.
func readFortranSource(s *rms.Session, loc rms.FileLocation) ([][]byte, rms.FileLocation, error) {
	asFOR := loc.WithDefaultType(defaultFortranType)

	records, found, err := s.ReadRecordFile(asFOR, rms.TextRecords)

	switch {
	case err == nil:
		return records, found, nil
	case !isMissingFile(err):
		return nil, asFOR, err
	}

	// A name that has a type (or a host file that exists without one) is the
	// same name both ways, and was the only file to look for.
	asF90 := loc.WithDefaultType(fortran90Type)
	if asF90.Name == asFOR.Name {
		return nil, asFOR, err
	}

	records, found, err90 := s.ReadRecordFile(asF90, rms.TextRecords)
	if err90 != nil {
		return nil, asFOR, err
	}

	return records, found, nil
}

// isMissingFile reports whether err says a file isn't there.
func isMissingFile(err error) bool {
	var notFound *rms.NotFoundError

	return errors.As(err, &notFound) || errors.Is(err, fs.ErrNotExist)
}

// sourceForm is a FORTRAN source's form: by its type, or as /SOURCE_FORM says.
type sourceForm int

const (
	formByType sourceForm = iota
	formFree
	formFixed
)

// sourceForm is /SOURCE_FORM's form, or an error if its value is neither FREE
// nor FIXED (the grammar's keywords allow only those, but govax fortran's
// --source-form passes any text on).
func (opts FortranOptions) sourceForm() (sourceForm, error) {
	switch strings.ToUpper(opts.SourceForm) {
	case "":
		return formByType, nil
	case "FREE":
		return formFree, nil
	case "FIXED":
		return formFixed, nil
	}

	return formByType, vmserrors.New(vmserrors.CLI_FORSOURCEFORM, opts.SourceForm)
}

// formOfType is the form a file's type gives it: free for .F90, whatever the
// case it is written in, fixed for any other (Decision 3).
func formOfType(found rms.FileLocation) sourceForm {
	var typ string

	if found.Host {
		typ = strings.TrimPrefix(filepath.Ext(found.Name), ".")
	} else {
		name, _ := rms.SplitVersion(found.Name)
		name = rms.NameType(name)

		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			typ = name[i+1:]
		}
	}

	if strings.EqualFold(typ, fortran90Type) {
		return formFree
	}

	return formFixed
}

// related finds the file named name, relative to the file from.
func (fi *fortranIncludes) related(name string, from *source.File) (rms.FileLocation, error) {
	related, _ := from.Handle.(rms.FileLocation)

	return relatedInclude(fi.c.ContainerSession, name, related)
}

// relatedInclude finds the file a compiler's include statement names, relative
// to the file related that includes it: a name without a device or directory is
// in related's, on the same side (FORTRAN's and PL/I's rule).
func relatedInclude(s *rms.Session, name string, related rms.FileLocation) (rms.FileLocation, error) {
	loc, err := s.LocateRelated(name, false, related)
	if err != nil {
		return loc, FileFailure(err, name)
	}

	// A relative host path (inc/limits.for) is relative to the including
	// file's directory too, as a bare name is.
	if loc.Host && related.Host && strings.ContainsAny(name, `/\`) && !filepath.IsAbs(name) {
		loc.Name = filepath.Join(filepath.Dir(related.Name), name)
	}

	return loc, nil
}

// recordLines is a text file's records as strings.
func recordLines(records [][]byte) []string {
	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = string(r)
	}

	return lines
}

// writeCompilerFile writes a file the compiler made, of the lines given, for the
// source found: one named name, or by default the source's name with the type typ.
// qualifier is what names another, for the message if it's needed.
func (c *Context) writeCompilerFile(lines []string, name string, found rms.FileLocation, typ, qualifier string) (rms.FileLocation, error) {
	s := c.ContainerSession

	macLoc, err := outputLocation(s, name, found, typ)
	if err != nil {
		return macLoc, FileFailure(err, name)
	}

	// A host source that is already a .MAR or .LIS file would be its own
	// default output file: refuse rather than overwrite the source. (On a
	// volume the output is a new version, and the source survives.)
	if macLoc.Host && found.Host && samePath(macLoc.Name, found.Name) {
		return macLoc, vmserrors.New(vmserrors.CLI_FORSAMEFILE, macLoc.Name, qualifier)
	}

	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	if _, err := s.CreateRecordFile(macLoc, rms.TextRecords, records); err != nil {
		return macLoc, FileFailure(err, macLoc.Name)
	}

	return macLoc, nil
}

// sourceStem is the source file's name without its directory, type, or
// version: SQUARES for DUA0:[WORK]SQUARES.FOR;1 or /tmp/squares.for.
func sourceStem(found rms.FileLocation) string {
	if found.Host {
		base := filepath.Base(found.Name)

		return strings.TrimSuffix(base, filepath.Ext(base))
	}

	name, _ := rms.SplitVersion(found.Name)
	name = rms.NameType(name)

	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}

	return name
}

// samePath reports whether two host paths name the same file, as far as
// their absolute, cleaned forms show (case matters, as it does to the
// host's file system on most systems).
func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)

	return errA == nil && errB == nil && absA == absB
}

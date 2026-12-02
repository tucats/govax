package dclcmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the PLI command (docs/planning/PHASE-119 - PLI support.md,
// Decision 17; subtask 2):
//
//	PLI source[+source...][+library/LIBRARY][,...][/HOST] [/MACRO[=file] | /NOMACRO]
//	    [/VARIANT[=string]] [/[NO]G_FLOAT]
//
// It compiles each PL/I source program with internal/pli and writes a
// MACRO-32 source file, which the MACRO command assembles, as FORTRAN does
// (fortran.go). The source and the MACRO file can each be a host file or a
// file on a mounted volume (rms.Session.Locate's rules), a source named
// without a type is .PLI, and the MACRO file is by default the source's
// name with the type MAR, in the default directory (filenames.go's
// outputLocation), where MACRO's /OBJECT writes its file.
//
// The compiler prints its own messages, ending with its summary. A
// compilation with errors writes no MACRO file (so a failed compilation
// never replaces a good one) and ends with CLI_PLIERRORS; one with warnings
// writes the file and leaves $STATUS a warning. Elements separated by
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

	// Macro is the MACRO file's name from /MACRO=; "" means the default:
	// the source's name with the type MAR. NoMacro is /NOMACRO: compile and
	// report, but write nothing.
	Macro   string
	NoMacro bool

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
}

// defaultPLIType is the file type PLI gives a source named without one,
// as VMS's PLI command does.
const defaultPLIType = "PLI"

// PLI compiles each compilation of the command's list and, unless
// opts.NoMacro, writes its MACRO file.
func (c *Context) PLI(opts PLIOptions) (err error) {
	// A file its process's protection refused is PLIG-F-OPENIN or OPENOUT,
	// the compiler's facility (openFailure).
	defer func() { err = openFailure(err, "PLIG-F", false) }()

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
			c.Printf("%%%s\n", openFailure(err, "PLIG-F", false))

			failed = vmserrors.CLI_PLIERRORS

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
			return FileFailure(err, item.Name)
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

	if !opts.NoMacro {
		loc, err := c.pliMacroLocation(opts.Macro, first)
		if err != nil {
			return err
		}

		macLoc = loc
	}

	result := pli.Compile(pli.Options{
		Libraries:   libraries,
		Version:     BuildVersion,
		Compiled:    time.Now(),
		CommandLine: opts.CommandLine,
		Opener:      includes,
		Variant:     opts.Variant,
		GFloat:      opts.GFloat,
		Optimize:    opts.Optimize,
	}, files)

	for _, m := range result.Messages {
		c.Printf("%s\n", m)
	}

	if result.Errors > 0 {
		return vmserrors.New(vmserrors.CLI_PLIERRORS, result.Errors, first.Name)
	}

	if !opts.NoMacro {
		if _, err := c.ContainerSession.CreateRecordFile(macLoc, rms.TextRecords, linesToRecords(result.MACRO)); err != nil {
			return FileFailure(err, macLoc.Name)
		}
	}

	if c.SetStatus != nil {
		if result.Warnings > 0 {
			c.SetStatus(vmserrors.CLI_PLIWARNINGS | stsInhibitMsg)
		} else {
			c.SetStatus(ssNormal | stsInhibitMsg)
		}
	}

	return nil
}

// pliMacroLocation is where the MACRO file for the source found goes: the
// file named name, or by default the source's name with the type MAR.
func (c *Context) pliMacroLocation(name string, found rms.FileLocation) (rms.FileLocation, error) {
	macLoc, err := outputLocation(c.ContainerSession, name, found, "MAR")
	if err != nil {
		return macLoc, FileFailure(err, name)
	}

	// A host source that is already a .MAR file would be its own default
	// MACRO file: refuse rather than overwrite the source. (On a volume the
	// MACRO file is a new version, and the source survives.)
	if macLoc.Host && found.Host && samePath(macLoc.Name, found.Name) {
		return macLoc, vmserrors.New(vmserrors.CLI_PLISAMEFILE, macLoc.Name)
	}

	return macLoc, nil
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
func (pi *pliIncludes) OpenModule(module string, from *source.File) (*source.File, error) {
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

	return &source.File{Spec: found.spec, Lines: found.lines, Handle: handle}, nil
}

// OpenInclude reads the file named name, which the file from includes.
func (pi *pliIncludes) OpenInclude(name string, from *source.File) (*source.File, error) {
	s := pi.c.ContainerSession
	related, _ := from.Handle.(rms.FileLocation)

	loc, err := relatedInclude(s, name, related)
	if err != nil {
		return nil, err
	}

	loc = loc.WithDefaultType(defaultPLIType)

	records, found, err := s.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		// A missing file is the commonest failure: its message alone reads
		// best inside the compiler's.
		if isMissingFile(err) {
			return nil, vmserrors.New(vmserrors.SS_NOSUCHFILE, loc.Name)
		}

		return nil, FileFailure(err, loc.Name)
	}

	return &source.File{Spec: sourceSpec(found), Lines: recordLines(records), Handle: found}, nil
}

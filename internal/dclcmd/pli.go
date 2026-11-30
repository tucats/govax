package dclcmd

import (
	"errors"
	"time"

	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the PLI command (docs/planning/PHASE-119 - PLI support.md,
// Decision 17; subtask 2):
//
//	PLI source[+source...][+library/LIBRARY][,...][/HOST] [/MACRO[=file] | /NOMACRO]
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
// %INCLUDE module; statements (Decision 18). It must be one, and is
// checked now; the search itself is subtask 3's.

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
			includes := &fortranIncludes{c: c}

			_, found, err := includes.readLibrary(loc)
			if err != nil {
				return err
			}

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
			Spec:  sourceSpec(found),
			Name:  sourceStem(found),
			Lines: recordLines(records),
		})
	}

	if len(files) == 0 {
		return vmserrors.New(vmserrors.CLI_PLINOSOURCE, group[0].Name)
	}

	result := pli.Compile(pli.Options{
		Libraries:   libraries,
		Version:     BuildVersion,
		Compiled:    time.Now(),
		CommandLine: opts.CommandLine,
	}, files)

	for _, m := range result.Messages {
		c.Printf("%s\n", m)
	}

	if result.Errors > 0 {
		return vmserrors.New(vmserrors.CLI_PLIERRORS, result.Errors, first.Name)
	}

	if !opts.NoMacro {
		if err := c.writePLIMacro(result.MACRO, opts.Macro, first); err != nil {
			return err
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

// writePLIMacro writes the MACRO file's lines for the source found: the
// file named name, or by default the source's name with the type MAR.
func (c *Context) writePLIMacro(lines []string, name string, found rms.FileLocation) error {
	s := c.ContainerSession

	macLoc, err := outputLocation(s, name, found, "MAR")
	if err != nil {
		return FileFailure(err, name)
	}

	// A host source that is already a .MAR file would be its own default
	// MACRO file: refuse rather than overwrite the source. (On a volume the
	// MACRO file is a new version, and the source survives.)
	if macLoc.Host && found.Host && samePath(macLoc.Name, found.Name) {
		return vmserrors.New(vmserrors.CLI_PLISAMEFILE, macLoc.Name)
	}

	if _, err := s.CreateRecordFile(macLoc, rms.TextRecords, linesToRecords(lines)); err != nil {
		return FileFailure(err, macLoc.Name)
	}

	return nil
}

// linesToRecords makes text lines the records of a file.
func linesToRecords(lines []string) [][]byte {
	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	return records
}

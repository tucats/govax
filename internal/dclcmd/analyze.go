package dclcmd

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tucats/govax/internal/anl"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/govax/internal/vmsimage"
)

// ANALYZE/OBJECT (docs/planning/PHASE-38.md) describes object files, and
// ANALYZE/IMAGE (docs/planning/PHASE-40.md) image files, as VMS's ANALYZE does:
// internal/anl writes the report, and this file finds the files and sends
// the report where it goes.
//
// Every file can be a host file or a file on a mounted ODS-2 volume, by
// the rules MACRO, LINK, and LIBRARY use (rms.Session.Locate), with the
// default type OBJ (EXE for an image); a file's bare name is found beside
// the file before it. The report goes to the console, or with /OUTPUT to a
// text file, by default NAME.ANL (NAME.ANI) in the default directory
// (filenames.go's outputLocation). Each input file's report is
// paged on its own, one after another.

// AnalyzeOptions is one ANALYZE/OBJECT or ANALYZE/IMAGE command.
type AnalyzeOptions struct {
	// Files are the files to analyze, and Host an explicit /HOST on
	// them.
	Files []string
	Host  bool

	// Output is /OUTPUT, to OutputFile, or to NAME.ANL (the first
	// input's name) in the default directory when OutputFile is empty.
	Output     bool
	OutputFile string

	// Include is /INCLUDE: Modules names the modules of an object
	// library to analyze (* and % match), or every module when empty. A
	// file that is an object library is analyzed module by module even
	// without /INCLUDE.
	Include bool
	Modules []string

	// Select limits the records shown (/MHD, /GSD, /TIR, /TBT, /DBG,
	// /LNK, /EOM); empty shows every record.
	Select []obj.RecordType

	// Header and Fixups are ANALYZE/IMAGE's /HEADER and /FIXUP_SECTION
	// (anl.ImageOptions).
	Header bool
	Fixups bool

	// CommandLine is the command as typed, which closes each report.
	CommandLine string
}

// AnalyzeObject runs one ANALYZE/OBJECT command. A file that can't be
// read stops the command; a file the analysis finds errors in doesn't,
// and the command then ends with CLI_ANALYZEERRORS once every file's
// report is written.
func (c *Context) AnalyzeObject(opts AnalyzeOptions) (err error) {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A file its process's protection refused is ANALYZE-E-OPENIN or
	// OPENOUT, ANALYZE/OBJECT's (unconfirmed: the probe ran ANALYZE/RMS_FILE) (openFailure).
	defer func() { err = c.openFailure(err, "ANALYZE-E", false) }()

	return c.analyzeFiles(opts, "OBJ", "ANL", anl.TitleObject, func(loc rms.FileLocation) ([]anl.Line, int, rms.FileLocation, error) {
		records, found, err := c.analyzeRecords(loc, opts)
		if err != nil {
			return nil, 0, found, err
		}

		rep := anl.AnalyzeObject(records, anl.ObjectOptions{Select: opts.Select})

		return rep.Lines, rep.Errors, found, nil
	})
}

// AnalyzeImage runs one ANALYZE/IMAGE command (docs/planning/PHASE-40.md), as
// AnalyzeObject runs ANALYZE/OBJECT: the default input type is EXE, and
// the default output NAME.ANI.
func (c *Context) AnalyzeImage(opts AnalyzeOptions) (err error) {
	// A file its process's protection refused is ANALYZE-E-OPENIN or
	// OPENOUT, ANALYZE/IMAGE's (unconfirmed: the probe ran ANALYZE/RMS_FILE) (openFailure).
	defer func() { err = c.openFailure(err, "ANALYZE-E", false) }()

	return c.analyzeFiles(opts, "EXE", "ANI", anl.TitleImage, func(loc rms.FileLocation) ([]anl.Line, int, rms.FileLocation, error) {
		data, found, err := c.ContainerSession.ReadRawFile(loc)
		if err != nil {
			return nil, 0, found, FileFailure(err, loc.Name)
		}

		img, err := vmsimage.ReadImage(data)
		if err != nil {
			return nil, 0, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, err, found.Name)
		}

		rep := anl.AnalyzeImage(img, anl.ImageOptions{Header: opts.Header, Fixups: opts.Fixups})

		return rep.Lines, rep.Errors, found, nil
	})
}

// analyzeOne analyzes the file at loc, returning its report's lines, the
// errors the analysis found, and the file as found.
type analyzeOne func(loc rms.FileLocation) ([]anl.Line, int, rms.FileLocation, error)

// analyzeFiles runs an ANALYZE command's analysis on each of its files,
// inputType being their default type, and writes the reports, each paged
// on its own under title, to the console or the /OUTPUT file (default
// type outputType), each followed by its count of errors
// (analysisCount). A file that can't be read stops the command; a file
// the analysis finds errors in doesn't, and the command then ends with
// CLI_ANALYZEERRORS once every report is written, its message inhibited:
// the count said it, and VMS shows nothing more.
func (c *Context) analyzeFiles(opts AnalyzeOptions, inputType, outputType, title string, analyze analyzeOne) error {
	s := c.ContainerSession

	var (
		report   bytes.Buffer
		first    rms.FileLocation
		prev     rms.FileLocation
		problems error
	)

	for i, name := range opts.Files {
		var (
			loc rms.FileLocation
			err error
		)

		if i == 0 {
			loc, err = s.Locate(name, opts.Host)
		} else {
			loc, err = s.LocateRelated(name, opts.Host, prev)
		}

		if err != nil {
			return FileFailure(err, name)
		}

		loc = loc.WithDefaultType(inputType)

		// Between reading, analyzing, and writing, the machine may be given
		// up (context.go).
		c.yieldPoint()

		lines, count, found, err := analyze(loc)
		if err != nil {
			return err
		}

		c.yieldPoint()

		if i == 0 {
			first = found
		}

		prev = found

		p := anl.NewPager(&report, title, analyzedFileName(found), strings.TrimSpace(opts.CommandLine))
		if err := p.Write(lines); err != nil {
			return vmserrors.Wrap(vmserrors.CLI_ANALYZE, err, found.Name)
		}

		if err := p.Close(); err != nil {
			return vmserrors.Wrap(vmserrors.CLI_ANALYZE, err, found.Name)
		}

		if count > 0 && problems == nil {
			problems = vmserrors.InhibitMessage(vmserrors.New(vmserrors.CLI_ANALYZEERRORS, found.Name))
		}

		if !opts.Output {
			c.Printf("%s", latin1ToUTF8(report.Bytes()))
			report.Reset()
		}

		c.Printf("%s\n", analysisCount(found.Name, count))
	}

	if opts.Output {
		if err := c.writeAnalysis(opts.OutputFile, first, outputType, report.Bytes()); err != nil {
			return err
		}
	}

	if problems == nil && c.SetStatus != nil {
		c.SetStatus(anlErrors | stsInhibitMsg)
	}

	return problems
}

// anlErrors is the condition value of ANALYZE's ERRORS message (the
// facility's informational), which VMS's ANALYZE/IMAGE leaves as its
// $STATUS when it found no errors: %X10B18033, with STS$M_INHIB_MSG
// (testdata/link68's round 2). What it leaves after finding errors is
// unconfirmed; govax's is CLI_ANALYZEERRORS.
const anlErrors = 0x00B18033

// analysisCount is the message ANALYZE shows after each file's report,
// with the number of errors its analysis found, as VMS 7's ANALYZE words
// it: the count ends in column 76 (every VMS log in testdata has it
// there). Where a name too long for that puts the count is unconfirmed;
// here a blank always separates them.
func analysisCount(name string, count int) string {
	const prefix = "%ANALYZE-I-ERRORS, "

	number := strconv.Itoa(count)
	pad := 76 - len(prefix) - len(name) - len(number)
	pad = max(pad, 1)

	return prefix + name + strings.Repeat(" ", pad) + number + " errors"
}

// analyzeRecords reads the object records to analyze at loc: an object
// file's, or the records of an object library's modules, one module after
// another (all of them in name order, or those /INCLUDE names).
func (c *Context) analyzeRecords(loc rms.FileLocation, opts AnalyzeOptions) ([][]byte, rms.FileLocation, error) {
	s := c.ContainerSession

	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return nil, found, FileFailure(err, loc.Name)
	}

	lib, libErr := lbr.Open(data)

	switch {
	case libErr == nil && lib.Type == lbr.TypeObject:
	case libErr == nil:
		return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, fmt.Errorf("%s is a %s library, not an object library", found.Name, lib.Type), found.Name)
	case opts.Include:
		return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, fmt.Errorf("/INCLUDE needs an object library: %w", libErr), found.Name)
	default:
		records, found, err := s.ReadRecordFile(loc, rms.VariableRecords)
		if err != nil {
			return nil, found, FileFailure(err, loc.Name)
		}

		return records, found, nil
	}

	patterns := opts.Modules
	if len(patterns) == 0 {
		patterns = []string{"*"}
	}

	var records [][]byte

	for _, pattern := range patterns {
		keys := lib.Match(pattern)
		if len(keys) == 0 {
			return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, fmt.Errorf("%s has no module %s", found.Name, pattern), found.Name)
		}

		for _, k := range keys {
			m, err := lib.Module(k.RFA)
			if err != nil {
				return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, err, found.Name)
			}

			records = append(records, m.Records...)
		}
	}

	return records, found, nil
}

// writeAnalysis writes a report to the output file name (or NAME.typ,
// input's name, in the default directory), one record per line.
//
// The null device, NL:, takes the report and keeps nothing, as VMS's
// ANALYZE/RMS_FILE/OUTPUT=NL: did (docs/planning/PHASE-93 - file
// protection.md's probe, Part B); it was a "not mounted" error before.
func (c *Context) writeAnalysis(name string, input rms.FileLocation, typ string, text []byte) error {
	if nullDevice(name) {
		return nil
	}

	s := c.ContainerSession

	out, err := outputLocation(s, name, input, typ)
	if err != nil {
		return FileFailure(err, name)
	}

	out = out.WithDefaultType(typ)

	lines := bytes.Split(bytes.TrimSuffix(text, []byte("\n")), []byte("\n"))

	if _, err := s.CreateRecordFile(out, rms.TextRecords, lines); err != nil {
		return objectFailureAs(vmserrors.CLI_ANALYZE, err, out.Name)
	}

	return nil
}

// analyzedFileName is the file specification a report's page headers
// show: a volume file's full specification, as the volume found it, or a
// host file's absolute path.
func analyzedFileName(found rms.FileLocation) string {
	if found.Host {
		if abs, err := filepath.Abs(found.Name); err == nil {
			return abs
		}
	}

	return found.Name
}

// latin1ToUTF8 converts a report's ISO Latin-1 bytes (a hex dump shows
// DEC Multinational characters as themselves) to UTF-8 for the console.
// A report written to a file keeps its bytes, as VMS's does.
func latin1ToUTF8(b []byte) string {
	var sb strings.Builder

	for _, c := range b {
		if c < utf8.RuneSelf {
			sb.WriteByte(c)
		} else {
			sb.WriteRune(rune(c))
		}
	}

	return sb.String()
}

// analyzeRecordQualifiers are ANALYZE/OBJECT's record-type qualifiers and
// the record types each selects. /EOM selects both end of module records,
// and /GSD, /TIR, ... their own types; /MHD selects every header record,
// whose first is the module header.
var analyzeRecordQualifiers = []struct {
	name  string
	types []obj.RecordType
}{
	{"MHD", []obj.RecordType{obj.RecHDR}},
	{"GSD", []obj.RecordType{obj.RecGSD}},
	{"TIR", []obj.RecordType{obj.RecTIR}},
	{"TBT", []obj.RecordType{obj.RecTBT}},
	{"DBG", []obj.RecordType{obj.RecDBG}},
	{"LNK", []obj.RecordType{obj.RecLNK}},
	{"EOM", []obj.RecordType{obj.RecEOM, obj.RecEOMW}},
}

// AnalyzeRecordTypes are the record types ANALYZE/OBJECT's record-type
// qualifiers select (/GSD, /TIR, ...; analyzeRecordQualifiers): those
// for which selected, given a qualifier's name, is true.
func AnalyzeRecordTypes(selected func(qualifier string) bool) []obj.RecordType {
	var types []obj.RecordType

	for _, q := range analyzeRecordQualifiers {
		if selected(q.name) {
			types = append(types, q.types...)
		}
	}

	return types
}

// nullDevice reports whether name is the null device, NL: (or NLA0:, with
// or without the "_" of a physical name).
func nullDevice(name string) bool {
	switch strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(name)), "_") {
	case "NL:", "NLA0:", "NL", "NLA0":
		return true
	}

	return false
}

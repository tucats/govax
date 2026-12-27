package dclcmd

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tucats/govax/internal/anl"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/govax/internal/vmsimage"
)

// ANALYZE/OBJECT (docs/planning/PHASE-38 - ANALYZE OBJ.md) describes object
// files, and ANALYZE/IMAGE (docs/planning/PHASE-40 - ANALYZE IMAGE.md) image
// files, as VMS's ANALYZE does: internal/anl writes the report, and this file
// finds the files and sends the report where it goes.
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
// and the command then ends with ANALYZE's error status once every
// file's report is written (analyzeFiles).
func (c *Context) AnalyzeObject(opts AnalyzeOptions) (err error) {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A file ANALYZE couldn't open is ANALYZE-E-OPENIN or
	// ANALYZE-F-OPENOUT (analyzeFailure).
	defer func() { err = c.analyzeFailure(err) }()

	return c.analyzeFiles(opts, "OBJ", "ANL", anl.TitleObject, func(loc rms.FileLocation) (analysis, error) {
		records, found, err := c.analyzeRecords(loc, opts)
		if err != nil {
			return analysis{found: found}, err
		}

		rep := anl.AnalyzeObject(records, anl.ObjectOptions{Select: opts.Select})

		return analysis{lines: rep.Lines, errors: rep.Errors, found: found, status: anlObjectErrors}, nil
	})
}

// AnalyzeImage runs one ANALYZE/IMAGE command (docs/planning/PHASE-40 - ANALYZE
// IMAGE.md), as AnalyzeObject runs ANALYZE/OBJECT: the default input type is
// EXE, and the default output NAME.ANI. A file that isn't an image is reported
// as one, an error of the analysis (anl.NotImage).
func (c *Context) AnalyzeImage(opts AnalyzeOptions) (err error) {
	defer func() { err = c.analyzeFailure(err) }()

	return c.analyzeFiles(opts, "EXE", "ANI", anl.TitleImage, func(loc rms.FileLocation) (analysis, error) {
		data, found, err := c.ContainerSession.ReadRawFile(loc)
		if err != nil {
			return analysis{found: found}, FileFailure(err, loc.Name)
		}

		img, err := vmsimage.ReadImage(data)
		if err != nil {
			rep := anl.NotImage()

			return analysis{lines: rep.Lines, errors: rep.Errors, found: found, status: anlNotImage, noCommand: rep.NoCommand}, nil
		}

		rep := anl.AnalyzeImage(img, anl.ImageOptions{Header: opts.Header, Fixups: opts.Fixups})

		return analysis{lines: rep.Lines, errors: rep.Errors, found: found, status: anlObjectErrors}, nil
	})
}

// analysis is one file's analysis: its report's lines, the errors the
// analysis found, and the file as found; status is the $STATUS ANALYZE
// leaves when the errors were found at the terminal, and noCommand says
// the report doesn't end with the command line (anl.ImageReport).
type analysis struct {
	lines     []anl.Line
	errors    int
	found     rms.FileLocation
	status    uint32
	noCommand bool
}

// analyzeOne analyzes the file at loc.
type analyzeOne func(loc rms.FileLocation) (analysis, error)

// ANALYZE's statuses, as VMS 7.1's left them (testdata/msg157's K04 and
// O12; testdata/link68's round 2), each with STS$M_INHIB_MSG, as ANALYZE
// shows no message for any: success at the terminal (%X10B18009); the
// ERRORS message, after a report to a file (%X10B18033); errors found in
// an object file at the terminal (%X10B1869A); and a file that isn't an
// image (%X10B18652). An image's errors at the terminal are taken as
// an object file's, and a report to a file with errors leaves ERRORS as
// one without does (unconfirmed: no probe showed either).
const (
	anlSuccess      = 0x00B18009
	anlErrors       = 0x00B18033
	anlObjectErrors = 0x00B1869A
	anlNotImage     = 0x00B18652
)

// analyzeFiles runs an ANALYZE command's analysis on each of its files,
// inputType being their default type, and writes the reports, each paged
// on its own under title, to the console or the /OUTPUT file (default
// type outputType). VMS 7.1's ANALYZE opened its /OUTPUT before it read
// a file, and showed the count of each file's errors after writing its
// report there (analysisCount), but not at the terminal, where the
// report's own closing line says it (testdata/msg157's K04 and O12).
//
// A file that can't be read stops the command; a file the analysis finds
// errors in doesn't, and at the terminal the command then ends with the
// first such file's error status (analysis.status), its message
// inhibited.
func (c *Context) analyzeFiles(opts AnalyzeOptions, inputType, outputType, title string, analyze analyzeOne) error {
	s := c.ContainerSession

	var (
		report  bytes.Buffer
		prev    rms.FileLocation
		out     rms.FileLocation
		failure uint32
	)

	// /OUTPUT=SYS$OUTPUT is the terminal: the report is shown there, and
	// the count of its errors after it, as with a file.
	toTerminal := opts.Output && sysOutput(opts.OutputFile)
	toFile := opts.Output && !nullDevice(opts.OutputFile) && !toTerminal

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
			return TypedFailure(err, name, inputType)
		}

		loc = loc.WithDefaultType(inputType)

		if i == 0 && toFile {
			if out, err = c.analysisOutput(opts.OutputFile, loc, outputType); err != nil {
				return err
			}
		}

		// Between reading, analyzing, and writing, the machine may be given
		// up (context.go).
		c.yieldPoint()

		a, err := analyze(loc)
		if err != nil {
			return err
		}

		c.yieldPoint()

		prev = a.found

		p := anl.NewPager(&report, title, analyzedFileName(a.found), strings.TrimSpace(opts.CommandLine))
		if err := p.Write(a.lines); err != nil {
			return vmserrors.Wrap(vmserrors.CLI_ANALYZE, rms.ExplainOwn(err, false), a.found.Name)
		}

		if !a.noCommand {
			if err := p.Close(); err != nil {
				return vmserrors.Wrap(vmserrors.CLI_ANALYZE, rms.ExplainOwn(err, false), a.found.Name)
			}
		}

		if a.errors > 0 && failure == 0 {
			failure = a.status
		}

		if toTerminal {
			c.Printf("%s", latin1ToUTF8(report.Bytes()))
			report.Reset()
		}

		if opts.Output {
			c.Printf("%s\n", analysisCount(a.found.Name, a.errors))
		} else {
			c.Printf("%s", latin1ToUTF8(report.Bytes()))
			report.Reset()
		}
	}

	if toFile {
		lines := bytes.Split(bytes.TrimSuffix(report.Bytes(), []byte("\n")), []byte("\n"))

		if _, err := s.CreateRecordFile(out, rms.TextRecords, lines); err != nil {
			return c.analysisOutputFailure(err, opts.OutputFile, out)
		}
	}

	switch {
	case opts.Output:
		failure = anlErrors
	case failure != 0:
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: failure | stsInhibitMsg, Text: "ANALYZE found errors"})
	default:
		failure = anlSuccess
	}

	if c.SetStatus != nil {
		c.SetStatus(failure | stsInhibitMsg)
	}

	return nil
}

// analysisCount is the message ANALYZE shows after writing each file's
// report to its /OUTPUT file, with the number of errors its analysis
// found, as VMS 7's ANALYZE words it: the count ends in column 76 (every
// VMS log in testdata has it there), and one is "1 error"
// (testdata/legacy72). Where a name too long for that puts the count is
// unconfirmed; here a blank always separates them.
func analysisCount(name string, count int) string {
	const prefix = "%ANALYZE-I-ERRORS, "

	number := strconv.Itoa(count)
	pad := 76 - len(prefix) - len(name) - len(number)
	pad = max(pad, 1)

	word := " errors"
	if count == 1 {
		word = " error"
	}

	return prefix + name + strings.Repeat(" ", pad) + number + word
}

// analysisOutput is where the report of an analysis of input goes, the
// /OUTPUT file name (or NAME.typ, input's name, in the default
// directory), checked as VMS's ANALYZE opened it before it read a file:
// a file it can't make is analysisOutputFailure's.
func (c *Context) analysisOutput(name string, input rms.FileLocation, typ string) (rms.FileLocation, error) {
	s := c.ContainerSession

	out, err := outputLocation(s, name, input, typ)
	if err != nil {
		return out, c.analysisOutputFailure(err, name, out)
	}

	out = out.WithDefaultType(typ)

	if err := s.OutputPossible(out); err != nil {
		return out, c.analysisOutputFailure(err, name, out)
	}

	return out, nil
}

// analysisOutputFailure is ANALYZE's report of an output file it
// couldn't make, as VMS 7.1's said it (testdata/msg157's O12):
// ANALYZE-F-OPENOUT, naming the file as the command gave it, not
// expanded, then RMS's condition (conditionLines):
//
//	%ANALYZE-F-OPENOUT, error opening [.NOSUCHDIR]Y.ANL as output
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
//
// The default name, when /OUTPUT gave none, is out's name. A host file's
// name is in quotes.
func (c *Context) analysisOutputFailure(err error, spec string, out rms.FileLocation) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	cond := c.ContainerSession.Condition(err, spec, "", true)

	cond.Name = spec
	if spec == "" {
		cond.Name = out.Name
	}

	// A host file is named in quotes, as every message names one.
	if cond.Host || out.Host {
		cond.Name = rms.QuoteHost(cond.Name)
	}

	return fileConditionMessage("ANALYZE-F", "OPENOUT", cond)
}

// analyzeFailure is err as VMS 7.1's ANALYZE reported a file it couldn't
// open (testdata/msg157's F26 and F27): ANALYZE-E-OPENIN, then RMS's
// secondary condition alone (analyzeConditionLine):
//
//	%ANALYZE-E-OPENIN, error opening DUA1:[MSG157]NOSUCH.OBJ; as input
//	-SYSTEM-W-NOSUCHFILE, no such file
//
// A refusal or a lock is ANALYZE-E-OPENIN or OPENOUT by every utility's
// rule (openFailure).
func (c *Context) analyzeFailure(err error) error {
	var problem *FileProblem
	if !errors.As(err, &problem) || problem.Output {
		return c.openFailure(err, "ANALYZE-E", false)
	}

	cond := c.ContainerSession.Condition(problem.err, problem.Spec, problem.DNA, false)

	return sharedFileMessage("ANALYZE-E", "OPENIN", cond, analyzeConditionLine(cond))
}

// analyzeConditionLine is the line VMS 7.1's ANALYZE showed under its
// OPENIN (testdata/msg157's F26 and F27): RMS's secondary condition,
// SS$_NOSUCHFILE for a file or directory not found and SS$_NOSUCHDEV for
// a device the system hasn't, and RMS's own condition when it has none
// (RMS$_PRV for a host file refused).
func analyzeConditionLine(cond rms.FileCondition) string {
	switch {
	case cond.Status == rmsFileNotFound:
		return ConditionLine(ssNoSuchFile)
	case cond.STV != 0:
		return ConditionLine(cond.STV)
	}

	return ConditionLine(cond.Status)
}

// ssNoSuchFile is SS$_NOSUCHFILE, the secondary condition RMS gives
// RMS$_FNF (rmsFileNotFound).
var ssNoSuchFile = vmsdef.Symbols["SS$_NOSUCHFILE"]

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
		return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, vmserrors.Reason(fmt.Sprintf("%s is a %s library, not an object library", found.Name, lib.Type)), found.Name)
	case opts.Include:
		return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, vmserrors.Reason("/INCLUDE needs an object library"), found.Name)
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
			return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, vmserrors.Reason(fmt.Sprintf("%s has no module %s", found.Name, pattern)), found.Name)
		}

		for _, k := range keys {
			m, err := lib.Module(k.RFA)
			if err != nil {
				return nil, found, vmserrors.Wrap(vmserrors.CLI_ANALYZE, rms.ExplainOwn(err, false), found.Name)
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
// sysOutput says the /OUTPUT file name is SYS$OUTPUT, the process's
// output: ANALYZE/RMS_FILE/OUTPUT=SYS$OUTPUT shows its report at the
// terminal on VMS (testdata/idx88's idx88c.com). That /IMAGE and /OBJECT
// do the same, the count of errors after the report, is unconfirmed.
func sysOutput(name string) bool {
	name = strings.TrimSuffix(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(name)), "_"), ":")

	return name == "SYS$OUTPUT"
}

func nullDevice(name string) bool {
	switch strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(name)), "_") {
	case "NL:", "NLA0:", "NL", "NLA0":
		return true
	}

	return false
}

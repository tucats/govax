package dclcmd

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/edt"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is EDT's files (edt.FileSystem) over RMS: the input EDIT/EDT
// names, read when the session starts, and the files EXIT and WRITE make
// (docs/planning/PHASE-166 - EDT plan and core.md, Decision 16; the
// records' side is rms/edtfile.go). Volume files and host files are found
// by RMS's rules (Decision 3).

// edtFiles is an EDT session's FileSystem: the files of the DCL's
// process, through its RMS session.
type edtFiles struct {
	c *Context

	// host says the input is a host file, whose output names are host
	// paths too.
	host bool
}

// edtPrefix is EDT's messages' facility and severity before OPENIN.
const edtPrefix = "EDT-F"

// Open reads the input. A name RMS can't use, or a file that can't be
// read, is EDT's OPENIN, which ends EDT (A.5's X04):
//
//	%EDT-F-OPENIN, error opening SYS$SYSDEVICE:[NOSUCHDIR]X.TXT; as input
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
func (f *edtFiles) Open(spec string) (*edt.InputFile, error) {
	s := f.c.ContainerSession

	if strings.ContainsAny(spec, "*%") {
		return nil, f.openIn(&rms.NameError{Spec: spec, Status: rmsWLD}, spec)
	}

	loc, err := s.Locate(spec, false)
	if err != nil {
		return nil, f.openIn(err, spec)
	}

	f.host = loc.Host

	in, err := s.ReadEDTInput(loc)

	var notFound *rms.NotFoundError

	switch {
	case err != nil && f.host && !hostExists(s, loc.Name):
		// A host file that isn't there is new if its directory is;
		// otherwise its OPENIN is RMS$_DNF.
		if !hostExists(s, filepath.Dir(loc.Name)) {
			return nil, f.openIn(err, loc.Name)
		}

		return &edt.InputFile{Name: loc.Name, Missing: true}, nil

	case errors.As(err, &notFound):
		// A file that isn't there is new, if its directory is (A.5's
		// E02); otherwise OPENIN says what is missing (X04).
		missing := s.NotFound(spec)
		if missing.Status != rmsFileNotFound {
			return nil, f.openIn(missing, spec)
		}

		return &edt.InputFile{Name: f.missingName(spec, loc), Missing: true}, nil
	}

	if err != nil {
		return nil, f.openIn(err, spec)
	}

	file := &edt.InputFile{Name: f.shownName(in.Name, spec), NotText: in.NotText, Keep: in.Format}

	file.Lines = make([]string, len(in.Lines))
	for i, l := range in.Lines {
		file.Lines[i] = string(l)
	}

	if in.Sequence != nil {
		file.Sequence = make([]int, len(in.Sequence))
		for i, n := range in.Sequence {
			file.Sequence[i] = int(n)
		}
	}

	return file, nil
}

// hostExists reports whether the host file path is there.
func hostExists(s *rms.Session, path string) bool {
	_, err := s.HostStat(path)

	return err == nil
}

// missingName is the name of an input that isn't there, without a
// version: what EXIT's file takes what it leaves out from.
func (f *edtFiles) missingName(spec string, loc rms.FileLocation) string {
	if loc.Host {
		return loc.Name
	}

	p, _, err := f.c.ContainerSession.Parse(spec, "", "", true, false)
	if err != nil {
		return spec
	}

	return p.Device + p.Directory + p.Name + p.Type
}

// openIn is EDT's OPENIN for spec, which err kept EDT from reading.
func (f *edtFiles) openIn(err error, spec string) error {
	return f.openInAt(err, spec, f.host)
}

// openInAt is openIn for spec, a host file's name if host.
func (f *edtFiles) openInAt(err error, spec string, host bool) error {
	if host {
		err = hostOpenFailure(f.c, err, spec)
	} else {
		err = f.c.fileMessage(edtPrefix, "OPENIN", err, spec, "")
	}

	var cond vmserrors.ConditionError
	if errors.As(err, &cond) {
		return &edt.OpenError{Text: "%" + cond.Text, Status: cond.Status}
	}

	return &edt.OpenError{Text: err.Error(), Status: conditionOf(err, rmsWLD)}
}

// hostOpenFailure is OPENIN for a host input.
func hostOpenFailure(c *Context, err error, spec string) error {
	return fileConditionMessage(edtPrefix, "OPENIN", c.hostFileCondition(err, spec, false))
}

// Write makes the file req names: req.Spec with what it leaves out from
// the input's name, or the input's name itself, a new version of it.
func (f *edtFiles) Write(req edt.WriteRequest) (string, error) {
	s := f.c.ContainerSession

	loc, shown, err := f.outputName(req)
	if err != nil {
		return "", f.createError(err, shown)
	}

	out := rms.EDTOutput{Lines: make([][]byte, len(req.Lines))}
	for i, l := range req.Lines {
		out.Lines[i] = []byte(l)
	}

	if req.Sequence != nil {
		out.Sequence = make([]uint16, len(req.Sequence))
		for i, n := range req.Sequence {
			out.Sequence[i] = uint16(n)
		}
	}

	if format, ok := req.Keep.(rms.EDTFormat); ok {
		out.Format = format
	}

	made, err := s.WriteEDTFile(loc, out)
	if err != nil {
		if w, ok := rms.IsEDTWriteError(err); ok {
			name := f.shownName(w.Name, loc.Name)

			return "", &edt.WriteError{Name: name, Text: f.reasons(w.Err, name, loc.Host)}
		}

		return "", f.createError(err, shown)
	}

	return f.shownName(made.Name, loc.Name), nil
}

// shownName is a volume file's name as EDT shows it: its device and
// directory as spec gave them (a concealed device, SYS$SYSDEVICE:, kept,
// as RMS's resultant name keeps it; A.5's I02), its name, type, and
// version as found or made.
func (f *edtFiles) shownName(name, spec string) string {
	if f.host {
		return name
	}

	s := f.c.ContainerSession

	at, _, err := s.Parse(spec, "", "", true, false)
	if err != nil {
		return name
	}

	file, _, err := s.Parse(name, "", "", true, false)
	if err != nil {
		return name
	}

	return at.Device + at.Directory + file.Name + file.Type + file.Version
}

// outputName is where the file req names goes, and the name EDT shows if
// it can't be made: the name as EXIT gave it (A.5's X02,
// "File name:[NOSUCHDIR]OTHER.TXT"), or the input's.
func (f *edtFiles) outputName(req edt.WriteRequest) (rms.FileLocation, string, error) {
	s := f.c.ContainerSession
	def, _ := rms.SplitVersion(req.Default)

	if req.Spec == "" {
		if f.host {
			return rms.FileLocation{Host: true, Name: req.Default}, req.Default, nil
		}

		return rms.FileLocation{Name: def}, def, nil
	}

	shown := req.Spec

	if f.host && rms.BareName(req.Spec) {
		// A bare name beside a host input is in its directory, with its
		// type if it gives none (govax's rule for host files).
		name := req.Spec
		if filepath.Ext(name) == "" {
			name += filepath.Ext(req.Default)
		}

		loc, err := s.LocateRelated(name, false, rms.FileLocation{Host: true, Name: req.Default})

		return loc, shown, err
	}

	loc, err := s.LocateOutput(req.Spec, false)
	if err != nil || loc.Host {
		return loc, shown, err
	}

	if f.host {
		def = ""
	}

	p, _, err := s.Parse(req.Spec, def, "", true, false)
	if err != nil {
		return rms.FileLocation{}, shown, err
	}

	name := p.Device + p.Directory + p.Name + p.Type
	if p.Version != ";" {
		name += p.Version
	}

	return rms.FileLocation{Name: name}, shown, nil
}

// createError is EDT's "Output file could not be created" for the file
// shown, which err kept it from making.
func (f *edtFiles) createError(err error, shown string) error {
	return &edt.CreateError{Name: shown, Text: f.reasons(err, shown, f.host)}
}

// reasons are RMS's condition for err and the secondary condition under
// it, as EDT shows them under a file it couldn't write (A.5's X02 and
// F02), the first with "%":
//
//	%RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
func (f *edtFiles) reasons(err error, spec string, host bool) string {
	var cond rms.FileCondition
	if host {
		cond = f.c.hostFileCondition(err, spec, true)
	} else {
		cond = f.c.ContainerSession.Condition(err, spec, "", true)
	}

	return "%" + strings.TrimPrefix(conditionLines(cond), "-")
}

// rmsFNM is RMS$_FNM, "error in file name": INCLUDE's for a wildcard
// (testdata/edt167c's X05).
var rmsFNM = vmsdef.Symbols["RMS$_FNM"]

// Include reads the lines of the file INCLUDE names (testdata/edt167b's
// W01, edt167c's X05): spec, its name or type left out taken from def,
// the input's name (INCLUDE PART is PART.TXT, INCLUDE .DAT is LIST.DAT),
// and a field that is "*" alone too (INCLUDE *.TXT is LIST.TXT). Any
// other wildcard is RMS$_FNM, the name shown as typed. A file that isn't
// there is EDT's "does not exist", its name shown with ";" and no
// version; a directory that isn't, "could not be opened".
func (f *edtFiles) Include(spec, def string) ([]string, error) {
	s := f.c.ContainerSession
	def, _ = rms.SplitVersion(def)

	name := spec

	if !f.host || !rms.BareName(spec) {
		p, _, err := s.Parse(spec, def, "", true, false)
		if err != nil {
			return nil, &edt.IncludeError{Name: spec, Text: f.reasons(err, spec, f.host)}
		}

		if d, _, err := s.Parse(def, "", "", true, false); err == nil {
			if p.Name == "*" {
				p.Name = d.Name
			}

			if p.Type == ".*" {
				p.Type = d.Type
			}
		}

		if strings.ContainsAny(p.String(), "*%") {
			return nil, &edt.IncludeError{Name: spec, Text: f.reasons(&rms.NameError{Spec: spec, Status: rmsFNM}, spec, false)}
		}

		name = p.Device + p.Directory + p.Name + p.Type + p.Version
		if p.Version == "" {
			name += ";"
		}
	}

	var (
		loc rms.FileLocation
		err error
	)

	if f.host && rms.BareName(spec) {
		if filepath.Ext(name) == "" {
			name += filepath.Ext(def)
		}

		loc, err = s.LocateRelated(name, false, rms.FileLocation{Host: true, Name: def})
	} else {
		loc, err = s.Locate(name, false)
	}

	return f.readLines(name, loc, err, f.host)
}

// Command reads a startup file's lines (testdata/edt171's C01 to C08):
// spec, what it leaves out taken from def (SYS$DISK:[].EDT, or
// SYS$LIBRARY:.EDT for EDTSYS). RMS's name rules translate a logical name
// (EDTINI defined as B is B.EDT in the default directory). A wildcard is
// RMS$_FNM, as INCLUDE's; a file that isn't there is an edt.IncludeError
// that says so.
func (f *edtFiles) Command(spec, def string) ([]string, error) {
	s := f.c.ContainerSession

	p, _, err := s.Parse(spec, def, "", true, false)
	if err != nil {
		return nil, &edt.IncludeError{Name: spec, Text: f.reasons(err, spec, false)}
	}

	if strings.ContainsAny(p.String(), "*%") {
		return nil, &edt.IncludeError{Name: spec, Text: f.reasons(&rms.NameError{Spec: spec, Status: rmsFNM}, spec, false)}
	}

	name := p.Device + p.Directory + p.Name + p.Type + p.Version
	if p.Version == "" {
		name += ";"
	}

	loc, err := s.Locate(name, false)

	return f.readLines(name, loc, err, false)
}

// readLines reads the lines of the file name, found at loc, for INCLUDE
// and the startup files: a file that isn't there an edt.IncludeError with
// Missing set; a directory that isn't, or any other failure, one without.
// err is Locate's, if it failed, host whether name was a host file's.
func (f *edtFiles) readLines(name string, loc rms.FileLocation, err error, host bool) ([]string, error) {
	s := f.c.ContainerSession

	if err != nil {
		return nil, &edt.IncludeError{Name: name, Text: f.reasons(err, name, host)}
	}

	in, err := s.ReadEDTInput(loc)
	if err != nil {
		var notFound *rms.NotFoundError

		switch {
		case loc.Host && !hostExists(s, loc.Name) && hostExists(s, filepath.Dir(loc.Name)):
			return nil, &edt.IncludeError{Missing: true, Name: loc.Name, Text: f.reasons(err, loc.Name, true)}

		case errors.As(err, &notFound):
			missing := s.NotFound(name)
			if missing.Status == rmsFileNotFound {
				return nil, &edt.IncludeError{Missing: true, Name: name, Text: f.reasons(missing, name, false)}
			}

			return nil, &edt.IncludeError{Name: name, Text: f.reasons(missing, name, false)}
		}

		return nil, &edt.IncludeError{Name: name, Text: f.reasons(err, name, loc.Host)}
	}

	lines := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		lines[i] = string(l)
	}

	return lines, nil
}

// Locate finds the help library SET HELP names (testdata/edt167b's G02):
// spec, what it leaves out taken from def (SYS$HELP:.HLB), on a volume.
// It returns the library's full name, or, if there's none, the name it
// looked for, with ";" and no version, in an edt.IncludeError. Where VMS
// showed SYS$HELP translated (SYS$COMMON:[SYSHLP]), govax shows the name
// as parsed (unconfirmed).
func (f *edtFiles) Locate(spec, def string) (string, error) {
	s := f.c.ContainerSession

	p, _, err := s.Parse(spec, def, "", true, false)
	if err != nil {
		return spec, &edt.IncludeError{Name: spec}
	}

	name := p.Device + p.Directory + p.Name + p.Type + p.Version

	found, err := s.Search(name)
	if err != nil || len(found) == 0 {
		if p.Version == "" {
			name += ";"
		}

		return name, &edt.IncludeError{Missing: true, Name: name}
	}

	return found[0], nil
}

// OpenHelp opens EDT's help library (edt.HelpReader): the file name
// names, SET HELP's. EDT's own library, SYS$HELP:EDTHELP.HLB, falls back
// to govax's embedded copy when the file can't be read, as the other
// utilities' libraries do (OpenHelpLibrary).
func (f *edtFiles) OpenHelp(name string, standard bool) (help.Library, error) {
	if standard {
		return f.c.OpenHelpLibrary(name, bootdata.EDTHelpLibrary)
	}

	l, err := f.c.openHelpLibrary(name)
	if err != nil {
		return nil, err
	}

	return l.lib, nil
}

// journalType is a journal's type: its name is the input's name with it,
// in the default directory whatever the input's (testdata/edt171b's J03:
// [.SUB]OTHER.TXT's journal is OTHER.JOU).
const journalType = ".JOU"

// CreateJournal makes the session's journal (edt.Journaler): spec,
// /JOURNAL's file, "" for none, what it leaves out taken from the input's
// name with the type .JOU in the default directory (/JOURNAL=SAVE is
// SAVE.JOU, =[.SUB] [.SUB]name.JOU, =.XJ name.XJ: J03), a new version. A
// default directory on the host gets a host file. A journal that can't be
// made is EDT's OPENOUT, which ends EDT (unconfirmed: no probe case made
// one fail).
func (f *edtFiles) CreateJournal(spec, input string) (edt.Journal, error) {
	s := f.c.ContainerSession

	target, def := f.journalName(spec, input)

	loc, err := s.LocateOutput(target, false)
	if err != nil {
		return nil, f.openOut(err, target, def)
	}

	if loc.Host {
		if filepath.Ext(loc.Name) == "" {
			loc.Name += journalType
		}
	} else {
		p, _, err := s.Parse(target, def, "", true, false)
		if err != nil {
			return nil, f.openOut(err, target, def)
		}

		name := p.Device + p.Directory + p.Name + p.Type
		if p.Version != ";" {
			name += p.Version
		}

		if strings.ContainsAny(name, "*%") {
			return nil, f.openOut(&rms.NameError{Spec: target, Status: rmsFNM}, target, "")
		}

		loc.Name = name
	}

	j, err := s.CreateEDTJournal(loc)
	if err != nil {
		return nil, f.openOut(err, loc.Name, "")
	}

	return j, nil
}

// journalName is the journal's name as spec gives it ("" for none), and
// what it leaves out (the input's name with the type .JOU).
func (f *edtFiles) journalName(spec, input string) (target, def string) {
	def = journalType
	if name := f.inputName(input); name != "" {
		def = name + journalType
	}

	target = spec
	if target == "" {
		target = def
	}

	return target, def
}

// OpenJournal reads the journal /RECOVER replays (edt.Recoverer), named
// as CreateJournal names one, its highest version, and with write opens
// it to add the recovered session's records. One that isn't there is
// EDT's OPENIN, its name without a version (testdata/edt171b's R03):
//
//	%EDT-F-OPENIN, error opening SYS$SYSDEVICE:[EDT171]J01.JOU; as input
//	-RMS-E-FNF, file not found
func (f *edtFiles) OpenJournal(spec, input string, write bool) ([]string, edt.Journal, error) {
	s := f.c.ContainerSession

	target, def := f.journalName(spec, input)

	loc, err := s.Locate(target, false)
	if err != nil {
		return nil, nil, f.openInAt(err, target, false)
	}

	if !loc.Host {
		p, _, err := s.Parse(target, def, "", true, false)
		if err != nil {
			return nil, nil, f.openInAt(err, target, false)
		}

		loc.Name = p.Device + p.Directory + p.Name + p.Type + p.Version
		if p.Version == "" {
			loc.Name += ";"
		}
	} else if filepath.Ext(loc.Name) == "" {
		loc.Name += journalType
	}

	in, err := s.ReadEDTInput(loc)
	if err != nil {
		var notFound *rms.NotFoundError
		if errors.As(err, &notFound) {
			err = s.NotFound(loc.Name)
		}

		return nil, nil, f.openInAt(err, loc.Name, loc.Host)
	}

	records := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		records[i] = string(l)
	}

	if !write {
		return records, nil, nil
	}

	at := rms.FileLocation{Name: in.Name, Host: in.Host}

	j, err := s.AppendEDTJournal(at)
	if err != nil {
		return nil, nil, f.openInAt(err, in.Name, in.Host)
	}

	return records, j, nil
}

// inputName is the name field of the input's name, input: a volume
// file's NAME, a host file's base name without its type.
func (f *edtFiles) inputName(input string) string {
	if f.host {
		base := filepath.Base(input)

		return strings.TrimSuffix(base, filepath.Ext(base))
	}

	p, _, err := f.c.ContainerSession.Parse(input, "", "", true, false)
	if err != nil {
		return ""
	}

	return p.Name
}

// openOut is EDT's OPENOUT for spec (with the default name dna), which
// err kept EDT from making:
//
//	%EDT-F-OPENOUT, error opening SYS$SYSDEVICE:[NOSUCH]J01.JOU; as output
//	-RMS-E-DNF, directory not found
func (f *edtFiles) openOut(err error, spec, dna string) error {
	err = f.c.fileMessage(edtPrefix, "OPENOUT", err, spec, dna)

	var cond vmserrors.ConditionError
	if errors.As(err, &cond) {
		return &edt.OpenError{Text: "%" + cond.Text, Status: cond.Status}
	}

	return &edt.OpenError{Text: err.Error(), Status: conditionOf(err, rmsWLD)}
}

package dclcmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file holds the file naming rules MACRO, LINK, and the other
// utilities share: an input's default file type, an output's default name
// (the input's, with the output's type, in the case of the input's type,
// in the default directory), and how a failure to find or read a file is
// reported.

// outputLocation is where an output file goes: the name given (MACRO's
// /OBJECT=, LINK's /EXECUTABLE=), or by default the input's name with the
// type typ, in the process's default directory. A name that is only a
// directory (an existing host directory, or a VMS specification with no
// name or type) gets the default name in it, and a VMS name with no type
// gets typ.
//
// The input is a related file only for the name and type, as RMS's output
// file parse (FAB$V_OFP) uses one: its device and directory never carry
// over, so MACRO [SRC]A and MACRO [SRC]A/OBJECT=B both write into the
// default directory, as VMS's utilities do, not into [SRC].
//
// A host input's default directory is the host's current directory, by
// the author's choice: a host file in, a host file out, as a Unix compiler
// writes src/a.c's object in the current directory, so that a one-shot
// build from host files works whether or not the session's default
// directory is on a volume. A bare output name given for a host input
// goes there too.
//
// An output that ends up on the host, by any of these rules, is one the
// process must be allowed to make there (vax.sysprv.host): a refusal is
// an *rms.DeniedError with Host and Output set.
func outputLocation(s *rms.Session, name string, input rms.FileLocation, typ string) (rms.FileLocation, error) {
	loc, err := placeOutput(s, name, input, typ)
	if err == nil && loc.Host && !s.MayUseHost() {
		return rms.FileLocation{}, &rms.DeniedError{Name: loc.Name, Host: true, Output: true}
	}

	return loc, err
}

// placeOutput is outputLocation's rules, without its question of whether
// the process may make a host file.
func placeOutput(s *rms.Session, name string, input rms.FileLocation, typ string) (rms.FileLocation, error) {
	if name == "" {
		return defaultOutputLocation(s, input, typ)
	}

	loc, err := s.Side(name, false)
	if err != nil {
		// A device with no volume may be a printer, which takes a
		// listing's records directly (rms's printerloc.go).
		if printer, ok := s.PrinterLocation(name, err); ok {
			return printer, nil
		}

		return loc, err
	}

	// A bare name (not a logical name, which stands for its translation)
	// given for a host input is in the host's current directory.
	if input.Host && rms.BareName(name) && loc.Name == name {
		loc = rms.FileLocation{Host: true, Name: inCurrentDirectory(name)}
	}

	if loc.Host {
		if a, err := s.HostStat(loc.Name); err == nil && a.Directory {
			loc.Name = filepath.Join(loc.Name, outputFileName(input, typ))

			return loc, nil
		}

		return loc, nil
	}

	if rest, _ := rms.SplitVersion(loc.Name); rms.NameType(rest) == "" {
		loc.Name = rest + strings.ToUpper(outputFileName(input, typ))

		return loc, nil
	}

	// A VMS name without a type gets typ, as VMS gives /OBJECT=NAME the
	// type OBJ.
	return loc.WithDefaultType(typ), nil
}

// defaultOutputLocation is the input's name with the type typ, in the
// default directory: for a volume input the process's (on the default
// volume if there is one, otherwise the host's current directory), and
// for a host input the host's current directory.
func defaultOutputLocation(s *rms.Session, source rms.FileLocation, typ string) (rms.FileLocation, error) {
	name := outputFileName(source, typ)

	if source.Host || !s.DefaultOnVolume() {
		return rms.FileLocation{Host: true, Name: inCurrentDirectory(name)}, nil
	}

	return rms.FileLocation{Name: strings.ToUpper(name)}, nil
}

// inCurrentDirectory is name, a host file's, in the host's current
// directory as a whole path, so that what names the file (a map's "in
// file" line, a message) says where it is, as a VMS file specification
// would; name as it is if there's no current directory to be had.
func inCurrentDirectory(name string) string {
	if path, err := filepath.Abs(name); err == nil {
		return path
	}

	return name
}

// outputFileName is the input's name with the type typ and no directory or
// version: "A.OBJ" for DUA1:[SRC]A.MAR;3. A host input's type is given in
// the case of its own ("a.obj" for "src/a.mar"), so that a host directory
// of lowercase names stays one.
func outputFileName(source rms.FileLocation, typ string) string {
	if source.Host {
		base := filepath.Base(source.Name)
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		ext = strings.TrimPrefix(ext, ".")

		return stem + "." + rms.MatchCase(ext, typ, base)
	}

	name, _ := rms.SplitVersion(source.Name)
	nameType := rms.NameType(name)

	if i := strings.LastIndexByte(nameType, '.'); i >= 0 {
		nameType = nameType[:i]
	}

	return nameType + "." + typ
}

// FileFailure turns an error finding, reading, or creating a file into
// the console's status for it.
//
// A refusal by the process's protection is a *DeniedFailure, a file
// another opener keeps the process from a *LockedFailure, and any other
// failure a *FileProblem: a utility turns each into its own OPENIN or
// OPENOUT (Context.openFailure). A command with no facility of its own
// shows RMS's condition alone (docs/planning/PHASE-157 - normalized
// messages.md, D.2).
func FileFailure(err error, spec string) error {
	return fileFailure(err, spec, false)
}

// TypedFailure is FileFailure for an input file the command gives the
// default file type typ ("MAR"), which the message's name then shows, as
// VMS's utilities name a file they couldn't find:
// "NOSUCHDEV:[MSG157]NOSUCH.MAR;" (testdata/msg157's F23).
func TypedFailure(err error, spec, typ string) error {
	return typedFailure(err, spec, typ, false)
}

// TypedOutputFailure is TypedFailure for a file the command was to make.
func TypedOutputFailure(err error, spec, typ string) error {
	return typedFailure(err, spec, typ, true)
}

// typedFailure is TypedFailure, output saying the file was one to make.
func typedFailure(err error, spec, typ string, output bool) error {
	err = fileFailure(err, spec, output)

	var problem *FileProblem
	if errors.As(err, &problem) && problem.DNA == "" {
		problem.DNA = "." + typ
	}

	return err
}

// NoWildcard is the failure of an input file named with a wildcard, for
// a command that takes one file by name: LIB$_NOWILD under the
// command's OPENIN, as VMS 7.1's MACRO and LINK said it (testdata/
// msg157's W01). nil if spec, a VMS file name, has no wildcard; typ is
// the command's default file type.
func NoWildcard(spec, typ string) error {
	if !hasWildcard(spec) {
		return nil
	}

	return &FileProblem{Spec: spec, DNA: "." + typ, err: &rms.NameError{Spec: spec, Status: libNoWild}}
}

// libNoWild is LIB$_NOWILD, "no wildcard permitted", and rmsWLD RMS$_WLD,
// "invalid wildcard operation".
var (
	libNoWild = vmsdef.Symbols["LIB$_NOWILD"]
	rmsWLD    = vmsdef.Symbols["RMS$_WLD"]
)

// OutputFailure is FileFailure for a file the command was making or
// writing: a utility reports it with its OPENOUT.
func OutputFailure(err error, spec string) error {
	return fileFailure(err, spec, true)
}

// fileFailure is FileFailure, output saying whether the file was one
// being made or written.
func fileFailure(err error, spec string, output bool) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	// A failure already read passes through.
	var (
		problem *FileProblem
		denied  *DeniedFailure
		locked  *LockedFailure
	)

	if errors.As(err, &problem) || errors.As(err, &denied) || errors.As(err, &locked) {
		return err
	}

	var lockedErr *rms.LockedError
	if errors.As(err, &lockedErr) {
		return &LockedFailure{Name: lockedErr.Name, err: err}
	}

	if deniedErr, ok := rms.IsDenied(err); ok {
		f := &DeniedFailure{Name: strings.ToUpper(spec), Output: output, err: err}
		if deniedErr != nil {
			f.Output = f.Output || deniedErr.Output

			if deniedErr.Name != "" {
				f.Name = deniedErr.Name
			}

			// A host file is named by its path in quotes, so that it
			// can't be taken for a VMS name (D.3).
			if deniedErr.Host {
				f.Name = rms.QuoteHost(strings.Trim(f.Name, `"`))
			}
		}

		return f
	}

	var ambiguous *rms.AmbiguousError
	if errors.As(err, &ambiguous) {
		return vmserrors.Wrap(vmserrors.CLI_AMBIGUOUS, err, "file specification", spec)
	}

	return &FileProblem{Spec: spec, Output: output, err: err}
}

// FileProblem is a file a command couldn't find, open, read, or make, for
// any reason but protection or a lock: Spec is the file as the command
// named it, and Output says it was one being made or written. Its text is
// RMS's condition alone (rms.Session.Condition, without a session); a
// utility shows its own OPENIN or OPENOUT over it (Context.openFailure).
type FileProblem struct {
	Spec   string
	Output bool
	// DNA is the default name the message's name takes its missing
	// parts from (".MAR"), if any.
	DNA string
	err error
}

func (e *FileProblem) Error() string {
	var s *rms.Session

	return strings.TrimPrefix(conditionLines(s.Condition(e.err, e.Spec, e.DNA, e.Output)), "-")
}

func (e *FileProblem) Unwrap() error { return e.err }

// Status is the failure's RMS condition, as $STATUS takes it.
func (e *FileProblem) Status() uint32 {
	var s *rms.Session

	return s.Condition(e.err, e.Spec, e.DNA, e.Output).Status
}

// expandedName is specText as RMS's $PARSE expands it ("DUA1:[A]B.DAT;"),
// which a utility's message names a file by when it couldn't find the
// file itself; the text uppercased if it can't be expanded.
func (c *Context) expandedName(specText string) string {
	name, err := c.ContainerSession.ExpandName(specText)
	if err != nil {
		return strings.ToUpper(specText)
	}

	return name
}

// hostDenied is err's *rms.DeniedError if err is a refusal of a host file
// (vax.sysprv.host: docs/planning/PHASE-97 - host file access.md), nil
// otherwise: for a command that shows that refusal in its own words.
func hostDenied(err error) *rms.DeniedError {
	if denied, ok := rms.IsDenied(err); ok && denied != nil && denied.Host {
		return denied
	}

	return nil
}

// DeniedFailure is a file a utility's process may not open, read, or make
// (docs/planning/PHASE-93 - file protection.md, subtask 9): Name is the
// file's whole name, with its version if it was found, and Output says it
// was one the utility was making. A utility reports it with its own
// facility's message (openFailure); one that doesn't shows RMS$_PRV.
type DeniedFailure struct {
	Name   string
	Output bool
	err    error
}

func (e *DeniedFailure) Error() string {
	return strings.TrimPrefix(ConditionLine(rmsPRV), "-")
}

func (e *DeniedFailure) Unwrap() error { return e.err }

// LockedFailure is a file another opener had in a way that kept the
// utility from reading it (RMS$_FLK; docs/planning/PHASE-155 - library
// updates.md, decision 9): Name is its whole name, with its version. A
// utility reports it with its own facility's OPENIN (openFailure); one
// that doesn't shows RMS$_FLK.
type LockedFailure struct {
	Name string
	err  error
}

func (e *LockedFailure) Error() string {
	return strings.TrimPrefix(ConditionLine(rmsFLK), "-")
}

func (e *LockedFailure) Unwrap() error { return e.err }

// utilityFacilities is the facility number of each utility whose shared
// messages (OPENIN, OPENOUT, SEARCHFAIL, READERR) VMS 7.1 showed a
// $STATUS for, by its message prefix's facility: testdata/shr155, and
// the msg157 probe's round 2 (docs/planning/PHASE-157 - normalized
// messages.md, V.6). MACRO's messages are CLI's (3); PURGE's are
// DELETE's. The compilers' are govax's choice (vmsdef.FORTFacility).
var utilityFacilities = map[string]uint32{
	"MACRO": 3, "CDU": 17, "LINK": 100, "MESSAGE": 151, "COPY": 103, "DIFF": 108, "APPEND": 113, "MOUNT": 114,
	"SET": 119, "SHOW": 120, "DIRECT": 121, "LIBRAR": 134, "RENAME": 144, "DELETE": 147,
	"PURGE": 147, "TYPE": 149, "BACKUP": 163, "ANALYZE": 177, "CONV": 178, "FDL": 180,
	"CREATE": 145, "PRINT": 191, "SUBMIT": 193, "DUMP": 205, "SEARCH": 215, "EDT": 133,
	"FORT": vmsdef.FORTFacility, "PLIG": vmsdef.PLIGFacility,
}

// utilityStatus is the condition value of a utility's shared message msg
// (SHR$_OPENIN, say) under prefix ("MACRO-E"): the message in the
// utility's facility at the prefix's severity, the inhibit bit set as VMS
// 7.1's utilities left $STATUS after showing it (%X1003109A for
// MACRO-E-OPENIN). ok is false for a facility not in utilityFacilities.
func utilityStatus(prefix string, msg uint32) (uint32, bool) {
	facility, severity, _ := strings.Cut(prefix, "-")

	number, ok := utilityFacilities[facility]
	if !ok {
		return 0, false
	}

	level := map[string]uint32{"W": 0, "S": 1, "E": 2, "I": 3, "F": 4}[severity]

	return stsInhibitMsg | number<<16 | msg&^7 | level, true
}

// sharedFileMessages are the texts of the utilities' shared messages that
// name a file, by identifier, each with its SHR$ message number.
var sharedFileMessages = map[string]struct {
	text   string
	number string
}{
	"OPENIN":     {"error opening %s as input", "SHR$_OPENIN"},
	"OPENOUT":    {"error opening %s as output", "SHR$_OPENOUT"},
	"SEARCHFAIL": {"error searching for %s", "SHR$_SEARCHFAIL"},
	"READERR":    {"error reading %s", "SHR$_READERR"},
}

// fileMessage is the message a utility shows for a file it couldn't
// find, open, read, or make (docs/planning/PHASE-157 - normalized
// messages.md, D.2): its own shared message ident (OPENIN, OPENOUT,
// SEARCHFAIL, READERR) under prefix ("MACRO-E"), naming the file as RMS
// expanded spec with the default name dna (or a host file's path, in
// quotes), then RMS's condition, and the secondary condition where VMS
// shows one (conditionLines):
//
//	%MACRO-E-OPENIN, error opening DUA1:[MSG157]NOSUCH.MAR; as input
//	-RMS-E-FNF, file not found
//
// $STATUS is the shared message in the utility's facility with the
// inhibit bit set (utilityStatus), or RMS's condition for a utility
// whose facility no probe showed.
func (c *Context) fileMessage(prefix, ident string, err error, spec, dna string) error {
	cond := c.ContainerSession.Condition(err, spec, dna, ident == "OPENOUT")

	return fileConditionMessage(prefix, ident, cond)
}

// outputFailure is a utility's OPENOUT for an output file it couldn't
// make, spec with the default name dna (fileMessage), as VMS 7.1's
// DIRECTORY, DIFFERENCES, SEARCH, and ANALYZE/RMS_FILE said one in a
// directory or on a device that isn't there (testdata/msg157, O13 to
// O16), or the logical name failure when spec's logical name can't be
// translated:
//
//	%DIRECT-F-OPENOUT, error opening DUA1:[MSG157.NOSUCHDIR]Y.LIS; as output
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
func (c *Context) outputFailure(prefix string, err error, spec, dna string) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	return c.fileMessage(prefix, "OPENOUT", err, spec, dna)
}

// checkOutput is outputFailure for spec, an output file a command will
// make when its work is done, if it can't be made: a utility that opens
// its output first fails before it does anything (ANALYZE/RMS_FILE:
// testdata/msg157, O13). typ is the default type.
func (c *Context) checkOutput(prefix, spec, typ string) error {
	s := c.ContainerSession

	out, err := outputLocation(s, spec, rms.FileLocation{}, typ)
	if err == nil {
		err = s.OutputPossible(out.WithDefaultType(typ))
	}

	if err == nil {
		return nil
	}

	return c.outputFailure(prefix, err, spec, "."+typ)
}

// ssUnsupported is SS$_UNSUPPORTED, "unsupported operation or function".
var ssUnsupported = vmsdef.Symbols["SS$_UNSUPPORTED"]

// hostNameCondition is the condition for spec when it is a host name
// given to a command that works on volume files alone (DIRECTORY,
// DELETE, RENAME): RMS$_FNF for a host file that isn't there, RMS$_DNF
// with SS$_NOSUCHFILE for one whose directory isn't, RMS$_PRV for one the
// process may not use, and SS$_UNSUPPORTED for one that is there (govax's
// choice: these commands don't work on host files), the name the host
// path in quotes, without a version (docs/planning/PHASE-157 - normalized
// messages.md, S.2). ok is false for a name that isn't a host path.
func (c *Context) hostNameCondition(spec string) (rms.FileCondition, bool) {
	s := c.ContainerSession

	path := strings.Trim(strings.TrimSpace(spec), `"`)
	if s == nil || !s.HostPath(path) {
		return rms.FileCondition{}, false
	}

	// A host name has no version: "./x.txt;" is ./x.txt.
	if i := strings.LastIndexByte(path, ';'); i > strings.LastIndexAny(path, `/\`) {
		path = path[:i]
	}

	if _, err := s.HostStat(path); err != nil {
		cond := s.Condition(err, path, "", false)
		cond.Name, cond.Host = rms.QuoteHost(path), true

		return cond, true
	}

	return rms.FileCondition{Name: rms.QuoteHost(path), Host: true, Status: ssUnsupported}, true
}

// hostFileCondition is the condition of err, the failure of a command to
// find, open, or make the host file at path (as the command was given
// it): Condition's, but RMS$_DNF with SS$_NOSUCHFILE when the file's own
// directory isn't there, and the name the path in double quotes, as it
// was given (docs/planning/PHASE-157 - normalized messages.md, D.3). write
// says the file was one the command was making.
func (c *Context) hostFileCondition(err error, path string, write bool) rms.FileCondition {
	s := c.ContainerSession
	path = strings.Trim(path, `"`)

	cond := s.Condition(err, path, "", write)
	if cond.Status == rmsFileNotFound {
		if _, derr := s.HostStat(filepath.Dir(path)); derr != nil {
			cond.Status, cond.STV = rmsDNF, ssNoSuchFile
		}
	}

	cond.Name, cond.Host = rms.QuoteHost(path), true

	return cond
}

// fileConditionMessage is fileMessage for a condition already read.
func fileConditionMessage(prefix, ident string, cond rms.FileCondition) error {
	return sharedFileMessage(prefix, ident, cond, conditionLines(cond))
}

// sharedFileMessage is fileConditionMessage with the lines under the
// message given, for a utility that shows other lines than most do
// (ANALYZE: analyzeConditionLine).
func sharedFileMessage(prefix, ident string, cond rms.FileCondition, lines string) error {
	m := sharedFileMessages[ident]

	status, ok := utilityStatus(prefix, vmsdef.LibrarySymbols[m.number])
	if !ok {
		status = cond.Status
	}

	return vmserrors.ConditionError{
		Status: status,
		Text:   prefix + "-" + ident + ", " + fmt.Sprintf(m.text, cond.Name) + "\n" + lines,
	}
}

// conditionOf is err's condition value, as $STATUS takes it: a
// VMSError's or a ConditionError's status, or other for any other error.
func conditionOf(err error, other uint32) uint32 {
	var (
		vmsErr vmserrors.VMSError
		cond   vmserrors.ConditionError
	)

	switch {
	case errors.As(err, &vmsErr):
		return vmsErr.Status
	case errors.As(err, &cond):
		return cond.Status
	}

	return other
}

// includeFailure is err, a compiler's failure to read the include file
// spec, as the text its diagnostic ends with: the file as RMS expanded
// it, then RMS's condition and the secondary condition under it:
//
//	%PLIG-F-INCLOPEN, can't read the %INCLUDE file 'GONE': error opening DUA0:[000000]GONE.PLI; as input
//	-RMS-E-FNF, file not found
func (c *Context) includeFailure(err error, spec string) error {
	cond := c.ContainerSession.Condition(err, spec, "", false)

	return vmserrors.ConditionError{
		Status: cond.Status,
		Text:   fmt.Sprintf(sharedFileMessages["OPENIN"].text, cond.Name) + "\n" + conditionLines(cond),
	}
}

// conditionLines are RMS's condition and the secondary condition under
// it, as VMS 7.1's utilities showed them (V.1): the secondary under
// RMS$_DNF (SS$_NOSUCHFILE), RMS$_CRE (its reason), and RMS$_DNR (a
// refusal), and none under RMS$_DEV, RMS$_FNF, or the rest.
func conditionLines(cond rms.FileCondition) string {
	text := ConditionLine(cond.Status)

	if cond.STV != 0 && secondaryShown[cond.Status] {
		text += "\n" + ConditionLine(cond.STV)
	}

	return text
}

// StatusLines is conditionLines for a status and its secondary value:
// the lines under a message that names a file.
func StatusLines(status, stv uint32) string {
	return conditionLines(rms.FileCondition{Status: status, STV: stv})
}

// secondaryShown are the RMS conditions a utility's message shows the
// secondary condition under.
var secondaryShown = map[uint32]bool{
	vmsdef.Symbols["RMS$_DNF"]: true,
	vmsdef.Symbols["RMS$_CRE"]: true,
	vmsdef.Symbols["RMS$_DNR"]: true,

	// VMS 7.1's DIRECTORY after a tape volume's REMOUNT aborted:
	// "-RMS-E-FND, ACP file or directory lookup failed", then
	// "-SYSTEM-F-ABORT, abort" (testdata/rms200b's third run).
	vmsdef.Symbols["RMS$_FND"]: true,

	// The file system refused the access for the reason in the STV: a
	// job with no file left of its open file limit is "-RMS-E-ACC, ACP
	// file access failed" over "-SYSTEM-F-EXQUOTA, process quota
	// exceeded".
	vmsdef.Symbols["RMS$_ACC"]: true,
}

// tapeVolumeAborted is the name of the file a command looked for on a
// labeled tape (specText, wildcards for the name and type it leaves out
// with wild) and the condition when the volume of the set that it
// needed was refused or no one could load it: RMS$_FND over SS$_ABORT.
// ok is false for an err that isn't such a failure.
func (c *Context) tapeVolumeAborted(err error, specText string, wild bool) (cond rms.FileCondition, ok bool) {
	if !errors.Is(err, rms.ErrTapeVolumeAborted) {
		return rms.FileCondition{}, false
	}

	name := strings.ToUpper(specText)

	if tn, isTape := c.ContainerSession.TapeNameOf(specText); isTape {
		file, typ, version := tn.Name, tn.Type, tn.Version
		if wild {
			file, typ, version = orWild(file), orWild(typ), orWild(version)
		}

		name = tn.Shown + "[]" + file + "." + typ + ";" + version
	}

	return rms.FileCondition{Name: name, Status: vmsdef.Symbols["RMS$_FND"], STV: vmsdef.Symbols["SS$_ABORT"]}, true
}

// orWild is s, or "*" when s is empty.
func orWild(s string) string {
	if s == "" {
		return "*"
	}

	return s
}

// lockedOpenIn is a utility's OPENIN for a file another opener kept it
// from, as VMS 7.1's said it (testdata/shr155), named with its version:
//
//	%MACRO-E-OPENIN, error opening SYS$SYSDEVICE:[S155]S155M.MAR;2 as input
//	-RMS-E-FLK, file currently locked by another user
func lockedOpenIn(name, prefix string) error {
	return fileConditionMessage(prefix, "OPENIN", rms.FileCondition{Name: name, Status: rmsFLK})
}

// openFailure is err as the utility whose message prefix is prefix
// ("MACRO-E", "LINK-F") reports a file it couldn't use, as VMS 7.1's did
// (the probe's A.4 in Phase 93, testdata/shr155, testdata/msg157):
//
//	%MACRO-E-OPENIN, error opening DUA1:[A]B.MAR;1 as input
//	-RMS-E-PRV, insufficient privilege or file protection violation
//
// OPENOUT and "as output" for a file it was making. With bare, a found
// input's name is shown without its version number, as LIBRARY's was
// ("ULIBNONE.OLB;"). An err that FileFailure didn't make is returned as
// it is.
func (c *Context) openFailure(err error, prefix string, bare bool) error {
	var (
		locked  *LockedFailure
		denied  *DeniedFailure
		problem *FileProblem
		cond    rms.FileCondition
		output  bool
	)

	s := c.ContainerSession

	switch {
	case errors.As(err, &locked):
		cond = s.Condition(locked.err, locked.Name, "", false)
	case errors.As(err, &denied):
		cond, output = s.Condition(denied.err, denied.Name, "", denied.Output), denied.Output
		if bare && !output && !cond.Host {
			if i := strings.LastIndexByte(cond.Name, ';'); i >= 0 {
				cond.Name = cond.Name[:i+1]
			}
		}
	case errors.As(err, &problem):
		cond, output = s.Condition(problem.err, problem.Spec, problem.DNA, problem.Output), problem.Output
	default:
		return err
	}

	ident := "OPENIN"
	if output {
		ident = "OPENOUT"
	}

	return fileConditionMessage(prefix, ident, cond)
}

// libraryFormatFailure is a utility's OPENIN, under prefix ("LINK-F"),
// for a file found that isn't a library, whose bytes are data: over
// RMS$_EOF if it is empty, LBR$_ILLFMT otherwise, as VMS 7.1's LINK and
// LIBRARY said it (testdata/msg157's K02 and K03).
func libraryFormatFailure(prefix string, found rms.FileLocation, data []byte) error {
	status := uint32(vmsdef.ImageSymbols["LBR$_ILLFMT"].Value)
	if len(data) == 0 {
		status = vmsdef.LibrarySymbols["RMS$_EOF"]
	}

	name := found.Name
	if found.Host {
		name = rms.QuoteHost(name)
	}

	return fileConditionMessage(prefix, "OPENIN", rms.FileCondition{Name: name, Host: found.Host, Status: status})
}

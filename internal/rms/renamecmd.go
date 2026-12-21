package rms

import (
	"errors"
	"strconv"
	"strings"

	"github.com/tucats/ods2/filespec"
)

// This file is the console RENAME command's half in this package:
// Session.Rename, which does what VMS's DCL RENAME does. DCL's RENAME
// (VMS V7.3 CLIUTL RENAME.B32) hands each input file specification to
// LIB$RENAME_FILE (LIBRTL LIBRENAME.BLI), which searches for the files
// it matches and, for each one, works out its new name and calls $RENAME.
// Session.Rename follows LIB$RENAME_FILE, and calls the same code
// SYS$RENAME uses (renameText, rename.go) for each file, so the console
// and a VAX program get the same checks and the same RMS statuses.
//
// # How each file's new name is worked out
//
// The output specification is parsed with the old file's full name as
// its "related file": any field the output leaves out -- device,
// directory, name, type -- is the old file's. So "RENAME [A]X.TXT [B]"
// gives [B]X.TXT, and "RENAME X.TXT .DAT" gives X.DAT. A field written as
// "*" is the old file's too, which is how one output name serves several
// files: "RENAME *.TXT *.OLD". A name with a wildcard among other
// characters ("A*B") is RMS$_FNM, any other wildcard in the output
// RMS$_WLD.
//
// The version follows the DCL Dictionary's RENAME rules, which
// LIB$RENAME_FILE's are (VMS 7.1: testdata/lib58):
//
//   - an output version is used as given, and ";*" means the old file's;
//   - with no output version, the old file keeps its version if the input
//     named all of them (";*"), or if /NONEW_VERSION was given;
//   - otherwise the file gets the next version of its new name (1 when
//     there's none): an input that named a version (";3") doesn't keep it.
//
// # Several input files
//
// RENAME takes a list of inputs and one output. Each input's device and
// directory carry over to the next one as its defaults, the "temporary
// defaults" of the User's Manual §4.3.3: "RENAME [A]X.TXT,Y.TXT [B]"
// renames [A]Y.TXT too. A failure with one file is reported and the rest
// are still renamed.

// RenameOptions are the RENAME qualifiers that change what's renamed.
type RenameOptions struct {
	// NewVersion is /NEW_VERSION, on unless /NONEW_VERSION: with it off,
	// a file keeps its version even when the input named none.
	NewVersion bool

	// Selection is the file selection qualifiers: which of the files an
	// input finds are renamed. An input with none selected is RMS$_FNF,
	// as one that finds no file is (unconfirmed: docs/planning/PHASE-139
	// - file selection qualifiers.md's probe).
	Selection FileSelection
}

// RenameStage says how far one file's rename got: LIB$RENAME_FILE's
// "error source", which decides which message DCL's RENAME shows.
type RenameStage int

const (
	// RenameSearching: looking for the files an input names.
	RenameSearching RenameStage = iota

	// RenameParsing: working out a file's new name.
	RenameParsing

	// RenameRenaming: the $RENAME itself.
	RenameRenaming
)

// RenamedFile is one file RENAME renamed, or failed to.
type RenamedFile struct {
	// Old and New are the file's full names, "DUA0:[DIR]NAME.TYP;VER",
	// before and after. For a failed search, Old is the input as
	// expanded and New is empty; for a failed parse, New is the output
	// as far as it could be expanded (as typed, if not at all).
	Old, New string

	// Status is the RMS status (RMS$_NORMAL on success) and STV its
	// secondary value, as $RENAME leaves them in the FAB.
	Status, STV uint32

	// Stage is where a failure happened (see RenameStage).
	Stage RenameStage

	// LeftOut is a failed search whose files the file selection
	// qualifiers left out every one of: RENAME says nothing of it unless
	// no input gave a file (VMS 7.1's NOFILES, testdata/sel139's N02).
	LeftOut bool
}

// OK reports whether the file was renamed.
func (r RenamedFile) OK() bool { return r.Status == rmsNormal }

// renameSource is one file an input matched.
type renameSource struct {
	spec filespec.Spec // its full name, with its version
	name parsedName    // the name it was found through, which says how to show it

	// wildVersion says the input's version was ";*" (see this file's
	// opening comment).
	wildVersion bool
}

// Rename renames every file inputs match to output (see this file's
// opening comment), returning one result per file, or per input that
// matched nothing. It never fails as a whole; each result says how its
// file fared.
func (s *Session) Rename(inputs []string, output string, opts RenameOptions) []RenamedFile {
	ctx := &Context{Mounts: s.Mounts, Logicals: s.Logicals, Session: s}

	var (
		results []RenamedFile
		sticky  *defaultName
	)

	confirm := opts.Selection.Confirm

	for _, input := range inputs {
		// QUIT at a /CONFIRM question ends the list.
		if confirm.Quit() {
			break
		}

		// A tape's files can't be renamed (taperefuse.go).
		if refused, ok := s.renameOnTape(input); ok {
			results = append(results, refused...)

			continue
		}

		sources, failed, next := s.findRenameInputs(input, sticky, opts.Selection)
		if next != nil {
			sticky = next
		}

		if failed != nil {
			results = append(results, *failed)
			confirm.acted(*failed)

			continue
		}

		for i, src := range sources {
			// Between two files the machine may be given up (yield.go):
			// each rename opens what it needs afresh.
			if i > 0 || len(results) > 0 {
				s.yieldPoint()
			}

			r, taken := s.renameOne(ctx, src, output, opts)
			if !taken {
				continue
			}

			results = append(results, r)
			confirm.acted(r)
		}
	}

	return results
}

// findRenameInputs resolves one input and searches for the files it
// names: every match, in every element of a search list, when it has
// wildcards, and otherwise the first element's file that exists, as
// $SEARCH does. sticky, when set, is the previous input's device and
// directory, the defaults for an input that names no device. It returns
// the files, or the search failure to report, and this input's device and
// directory for the next. Only the files sel selects are found.
func (s *Session) findRenameInputs(input string, sticky *defaultName, sel FileSelection) ([]renameSource, *RenamedFile, *defaultName) {
	fail := func(expanded string, sts uint32) *RenamedFile {
		// A missing directory's secondary status is SS$_NOSUCHFILE, a
		// missing device's SS$_NOSUCHDEV, as VMS 7.1's said them
		// (testdata/msg157, F04); the rest carry the status twice.
		stv := sts

		switch sts {
		case rmsDirNotFound:
			stv = ssNoSuchFile
		case rmsDeviceError:
			stv = ssNoSuchDevice
		}

		return &RenamedFile{Old: expanded, Status: sts, STV: stv, Stage: RenameSearching}
	}

	leftOut := false

	specs, err := s.expandRenameInput(input, sticky)
	if err != nil {
		var lne *LogicalNameError
		if errors.As(err, &lne) {
			return nil, fail(input, rmsLogicalNameError), nil
		}

		return nil, fail(input, rmsSyntaxError), nil
	}

	next := specs[0].name.defaults()
	next.Recursive, next.Name, next.Type = false, "", ""

	// A terminal has no files: its search passes the name through, and
	// the $RENAME finds no file there, as VMS 7.1's RENAME of TTA2: and
	// of TT: said (testdata/mu151, case T02), the name shown with its
	// device as typed (TT:, not the terminal it stands for) and the
	// default directory.
	ctx := &Context{Logicals: s.Logicals, Session: s}
	if terminal, _ := ctx.terminalDevice(specs[0].Spec.Device); terminal {
		shown := specs[0].name
		if typed, sts := scanName(input); sts == 0 && typed.Dev != "" {
			shown.Dev = strings.ToUpper(typed.Dev)
		}

		return nil, &RenamedFile{Old: shown.String(), Status: rmsFileNotFound, STV: rmsFileNotFound, Stage: RenameRenaming}, next
	}

	var sources []renameSource

	sts := rmsFileNotFound
	expanded := specs[0].name.String()

	for _, r := range specs {
		wild := hasWildcard(r.Spec)

		found, elementSts, out := searchRenameElement(s, r, sel)
		if len(found) == 0 {
			sts, expanded, leftOut = elementSts, r.name.String(), out

			continue
		}

		for _, m := range found {
			sources = append(sources, renameSource{
				spec: filespec.Spec{
					Device:  r.Spec.Device,
					Dirs:    m.Dirs,
					Name:    m.Name,
					Type:    m.Type,
					Version: strconv.Itoa(int(m.Version)),
				},
				name:        r.name,
				wildVersion: r.Spec.Version == "*",
			})
		}

		if !wild {
			break
		}
	}

	if len(sources) == 0 {
		f := fail(expanded, sts)
		f.LeftOut = leftOut

		return nil, f, next
	}

	return sources, nil, next
}

// expandRenameInput resolves one input: against the process defaults, or,
// when sticky is set and the input names no device of its own, against
// sticky's device and directory.
func (s *Session) expandRenameInput(input string, sticky *defaultName) ([]resolvedSpec, error) {
	if sticky == nil {
		return expandSpec(s.Logicals, input, s.Default)
	}

	names, err := expandText(s.Logicals, filespec.Spec{}, nameInputs{Primary: input, ThroughPermanent: true, Against: sticky})
	if err != nil {
		return nil, err
	}

	if names[0].FNB&fnbExpDev != 0 {
		return expandSpec(s.Logicals, input, s.Default)
	}

	return resolvedAll(names), nil
}

// searchRenameElement finds the files one resolved input names, or the
// status saying why there are none: RMS$_DEV (no such device), RMS$_DNR
// (nothing mounted there), RMS$_DNF (no
// such directory), RMS$_PRV (a directory the process may not search), or
// RMS$_FNF, which is also the status when sel selects none of the files
// found, leftOut then set.
func searchRenameElement(s *Session, r resolvedSpec, sel FileSelection) (matches []filespec.Match, sts uint32, leftOut bool) {
	vol, ok := s.lookupVolume(r.Spec.Device)
	if !ok {
		sts, _ := s.unmounted(&NotMountedError{Device: r.Spec.Device})

		return nil, sts, false
	}

	if !r.Spec.Recursive && !strings.ContainsAny(strings.Join(r.Spec.Dirs, "."), "*%") {
		if _, err := filespec.ResolveDirectory(vol, r.Spec.Dirs); err != nil {
			return nil, rmsDirNotFound, false
		}
	}

	matches, err := s.globChecked(vol, r.Spec)
	if _, denied := IsDenied(err); denied {
		return nil, rmsPrivilegeViolation, false
	}

	if err != nil {
		return nil, rmsDirNotFound, false
	}

	found := len(matches)

	matches = selectMatches(vol, matches, sel)

	if len(matches) == 0 {
		return nil, rmsFileNotFound, found > 0
	}

	return matches, 0, false
}

// renameOne works out src's new name from output and renames it. taken
// is false for a file /CONFIRM's answer passed over, which has no result.
func (s *Session) renameOne(ctx *Context, src renameSource, output string, opts RenameOptions) (result RenamedFile, taken bool) {
	result = RenamedFile{Old: src.name.resultFor(src.spec)}

	target, shown, sts := s.renameTarget(src, output, opts)
	if sts != 0 {
		result.New, result.Status, result.STV, result.Stage = output, sts, sts, RenameParsing
		if target.Device != "" {
			result.New = shown.resultFor(target)
		}

		return result, true
	}

	result.New = shown.resultFor(target)

	// A new name whose directory or device isn't there can't be made:
	// RMS$_DNF (with SS$_NOSUCHFILE) or RMS$_DEV (with SS$_NOSUCHDEV),
	// which RENAME shows as OPENOUT, as VMS 7.1's did (testdata/msg157,
	// O03). A device that exists with nothing mounted is left to $RENAME.
	if sts, stv := s.renameTargetMissing(target); sts != 0 {
		result.Status, result.STV, result.Stage = sts, stv, RenameParsing

		return result, true
	}

	// /CONFIRM names both files, the new one's version the one it will
	// get, as VMS 7.1's RENAME asked (testdata/sel139's K10).
	if opts.Selection.Confirm != nil {
		asked := target
		if asked.Version == "" {
			asked.Version = strconv.Itoa(int(s.nextVersion(ctx, target)))
		}

		if !opts.Selection.Confirm.Confirm("RENAME " + result.Old + " to " + shown.resultFor(asked)) {
			return result, false
		}
	}

	r, sts, stv := renameText(ctx, src.spec.String(), target.String())
	result.Status, result.STV, result.Stage = sts, stv, RenameRenaming

	if sts == rmsNormal {
		target.Version = strconv.Itoa(int(r.Version))
		result.New = shown.resultFor(target)
	}

	return result, true
}

// renameTarget parses output with src as its related file, and applies
// the output wildcards and the version rules (see this file's opening
// comment). A search list in output uses its first element. On RMS$_WLD
// the parsed target is still returned, for the message to show. The name
// it returns is how to show the target.
func (s *Session) renameTarget(src renameSource, output string, opts RenameOptions) (filespec.Spec, parsedName, uint32) {
	old := src.spec

	// The output's defaults are the old file's fields: its directory where
	// the file really is, which a wildcard search may have found below the
	// name it was looked for through.
	related := src.name.defaults()
	related.Dirs = src.name.relative(old.Dirs)
	related.Recursive, related.Name = false, old.Name
	related.Type = "." + old.Type

	if old.Type == "" {
		related.Type = ""
	}

	// A relative directory in the output ("[.LIB]", "[-]", "[]") applies
	// to the process default directory, not the old file's: "RMS uses the
	// default directory with relative directory references" (Guide to
	// OpenVMS File Applications, 6.3). VMS 7.1 renamed [.LIB]EDTSYS.EDT
	// to [.LIB]EDTSYS1.EDT in [.LIB] (testdata/edt171's C06).
	if f, sts := scanName(output); sts == 0 && f.Dir != "" {
		if d, ok := scanDir(dirBody(f.Dir)); ok && d.Relative {
			related.Dirs = s.Default.Dirs
		}
	}

	names, sts := expandNames(s.Logicals, filespec.Spec{}, nameInputs{Primary: output, ThroughPermanent: true, Against: related})
	if sts != 0 {
		return filespec.Spec{}, parsedName{}, sts
	}

	target := names[0].spec()

	if target.Name == "*" {
		target.Name = old.Name
	}

	if target.Type == "*" {
		target.Type = old.Type
	}

	switch {
	case target.Version == "*":
		target.Version = old.Version
	case target.Version == "" && (src.wildVersion || !opts.NewVersion):
		target.Version = old.Version
	}

	if strings.ContainsAny(target.Name, "*%") {
		return target, names[0], rmsFileNameError
	}

	if hasWildcard(target) {
		return target, names[0], rmsWildcardError
	}

	return target, names[0], 0
}

// RenameTarget is one file's new name for LIB$RENAME_FILE, which, unlike
// Session.Rename, searches for the files itself and calls back to the
// program between finding a file and renaming it (docs/planning/PHASE-58,
// subtask 6). old is the file's full name as $SEARCH's resultant string
// gives it, output the new-filespec, and inputVersion the version field
// of the old specification as $PARSE expanded it ("" for none, "*", or a
// number); newVersion is false for LIB$M_FIL_CUR_VER, /NONEW_VERSION. The
// rules are Rename's (see this file's opening comment), and the new
// name's directory must exist, when its device is a mounted volume
// (RMS$_DNF, with SS$_NOSUCHFILE; VMS 7.1: testdata/lib58). It returns
// the new name as a resultant name and 0, or an RMS status and status
// value and the new name as far as it was worked out ("" when not at
// all).
func (s *Session) RenameTarget(old, output, inputVersion string, newVersion bool) (string, uint32, uint32) {
	spec, sts := scanSpec(old)
	if sts != 0 {
		return "", rmsSyntaxError, 0
	}

	// The new name must be well formed by name processing's rules first
	// (";Q" is RMS$_SYN; VMS 7.1: testdata/lib58's RF bad syntax new).
	if _, sts := scanName(output); sts != 0 {
		return "", sts, 0
	}

	found, sts := expandNames(s.Logicals, filespec.Spec{}, nameInputs{Primary: old, ThroughPermanent: true})
	if sts != 0 {
		return "", rmsSyntaxError, 0
	}

	spec = found[0].spec()
	spec.Version = strings.TrimPrefix(found[0].Ver, ";")

	src := renameSource{spec: spec, name: found[0], wildVersion: inputVersion == "*"}

	target, shown, sts := s.renameTarget(src, output, RenameOptions{NewVersion: newVersion})

	name := ""
	if target.Device != "" {
		name = shown.resultFor(target)
	}

	if sts != 0 {
		return name, sts, 0
	}

	if vol, ok := s.lookupVolume(target.Device); ok {
		if _, err := filespec.ResolveDirectory(vol, target.Dirs); err != nil {
			return name, rmsDirNotFound, ssNoSuchFile
		}
	}

	return name, 0, 0
}

// renameTargetMissing is the status and STV for target, a new name,
// whose directory (RMS$_DNF, SS$_NOSUCHFILE) or device (RMS$_DEV,
// SS$_NOSUCHDEV) isn't there, or zeros.
func (s *Session) renameTargetMissing(target filespec.Spec) (uint32, uint32) {
	vol, ok := s.lookupVolume(target.Device)
	if !ok {
		if sts, stv := s.unmounted(&NotMountedError{Device: target.Device}); sts == rmsDeviceError {
			return sts, stv
		}

		return 0, 0
	}

	if _, err := filespec.ResolveDirectory(vol, target.Dirs); err != nil {
		return rmsDirNotFound, ssNoSuchFile
	}

	return 0, 0
}

// RenameFile renames the file old to target, both full names (target as
// RenameTarget gives it), with $RENAME's own code. It returns the new
// name with the version the file got, and $RENAME's status and STV
// (RMS$_NORMAL on success; target as given on failure).
func (s *Session) RenameFile(old, target string) (string, uint32, uint32) {
	ctx := &Context{Mounts: s.Mounts, Logicals: s.Logicals, Session: s}

	r, sts, stv := renameText(ctx, old, target)
	if sts != rmsNormal {
		return target, sts, stv
	}

	semi := strings.LastIndexByte(target, ';')
	if semi < 0 {
		return target, sts, stv
	}

	return target[:semi+1] + strconv.Itoa(int(r.Version)), sts, stv
}

// nextVersion is the version a new file named target gets: one past the
// highest of its name in its directory, or 1.
func (s *Session) nextVersion(ctx *Context, target filespec.Spec) uint16 {
	specs, sts := ctx.resolveFileSpec(target.String())
	if sts != 0 || len(specs) == 0 {
		return 1
	}

	vol, ok := s.lookupVolume(specs[0].Spec.Device)
	if !ok {
		return 1
	}

	dir, err := filespec.ResolveDirectory(vol, specs[0].Spec.Dirs)
	if err != nil {
		return 1
	}

	e, err := dir.Lookup(specs[0].Spec.Name+"."+specs[0].Spec.Type, 0)
	if err != nil {
		return 1
	}

	return e.Version + 1
}

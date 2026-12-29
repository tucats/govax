package rms

import (
	"strings"

	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/volume"
)

// What DCL's F$PARSE and F$SEARCH lexical functions ask of RMS
// (docs/planning/PHASE-50 - DCL command procedures.md, subtask 14): a file
// specification taken apart, with the defaults RMS's $PARSE applies, and
// the files a specification (wildcards and all) names, as $SEARCH finds
// them.

// ParsedName is a file specification taken apart, each field written as
// RMS writes it in an expanded string: "DUA0:", "[WORK]", "LOGIN",
// ".COM", ";" (no version given) or ";3". Node is always "": govax has no
// network.
type ParsedName struct {
	Node, Device, Directory, Name, Type, Version string
}

// String is the whole specification: "DUA0:[WORK]LOGIN.COM;".
func (p ParsedName) String() string {
	return p.Node + p.Device + p.Directory + p.Name + p.Type + p.Version
}

// Parse takes spec apart as F$PARSE does: its logical names translated,
// and each field it leaves out taken from def (a default specification,
// "" for none), then the name and type from related (a related file),
// then the device (SYS$DISK) and directory of the process's default.
// The device is shown as the user named it: a concealed logical name
// stays, unless noConceal. Unless syntaxOnly, the device must be mounted
// and the directory (one with no wildcards) must be on it, or be a device
// that holds no files (DeviceExists, DeviceFileStructured); found is false when one isn't. A specification RMS can't parse is an error. With no
// device at all (no SYS$DISK, as when the default is on the host), there
// is nothing to check, and the fields are returned.
//
// A name that leads to a process-permanent file (ppf.go), itself or as
// the default, is parsed as $PARSE parses it: the logical name as the
// device, no directory, the name, type, and version given, and nothing
// to check (VMS 7.1: "SYS$OUTPUT:.;", "SYS$OUTPUT:X.DAT;";
// testdata/ppf71).
func (s *Session) Parse(spec, def, related string, syntaxOnly, noConceal bool) (p ParsedName, found bool, err error) {
	if related != "" {
		if _, sts := scanName(related); sts != 0 {
			return ParsedName{}, false, &NameError{Spec: related, Status: sts}
		}
	}

	names, err := expandText(s.Logicals, s.Default, nameInputs{
		Primary:   spec,
		Default:   def,
		Related:   related,
		OFP:       true,
		NoConceal: noConceal,
	})
	if err != nil {
		return ParsedName{}, false, err
	}

	n := names[0]
	p = ParsedName{Device: n.Dev, Directory: n.Dir, Name: n.Name, Type: n.Type, Version: n.Ver}

	if n.Permanent != nil || syntaxOnly || n.Lookup == "" {
		return p, true, nil
	}

	full := n.spec()

	// A labeled tape has no directories to check: its name is its syntax
	// (VMS 7.1, testdata/rms200's C08).
	if s.onTape(n.String()) {
		return p, true, nil
	}

	vol, ok := s.lookupVolume(full.Device)
	if !ok {
		// A device that holds no files, a terminal, has nothing to
		// check: VMS 7.1's F$PARSE("TT") was "TT:[000000].;"
		// (testdata/ppf71). A disk drive whose volume isn't mounted is
		// no name: its F$PARSE was "" (testdata/dcl211b's X21).
		device := normalizeDeviceName(full.Device)
		found := s.DeviceExists != nil && s.DeviceExists(device)

		if found && s.DeviceFileStructured != nil {
			if structured, _ := s.DeviceFileStructured(device); structured {
				found = false
			}
		}

		return p, found, nil
	}

	// The levels above the last must let the process look in them, as
	// $PARSE's (access.go): a path it can't walk is no name (unconfirmed
	// for F$PARSE; VMS 7.1's $PARSE failed with RMS$_PRV, the probe's
	// A.4, answer 1).
	if !full.Recursive && !strings.ContainsAny(strings.Join(full.Dirs, "."), "*%") {
		if _, err := resolveChecked(s.Identity(), vol, full.Dirs); err != nil {
			return p, false, nil
		}
	}

	return p, true, nil
}

// Search returns every file spec names, as successive calls of F$SEARCH
// (or $SEARCH) find them: each element of a search list in turn, and in
// each directory the files in directory order, the newest version only
// unless spec gives one. A field spec leaves out is not a wildcard: with
// no type, only files with an empty type match, as $SEARCH matches them
// with no default name. Each is written with its device as the user
// named it ("DUA0:[WORK]LOGIN.COM;3"). A device that isn't mounted, or a
// directory that isn't there (or that ods2 can't search), adds nothing;
// a specification that can't be parsed is an error. On a labeled tape
// the files are those a search of the tape finds, in its order
// (TapeFiles).
func (s *Session) Search(spec string) ([]string, error) {
	var names []string

	// A labeled tape's files are found by a search of the tape
	// (TapeFiles), each named "MUA0:[]NAME.TYPE;v".
	if n, ok := s.TapeNameOf(spec); ok {
		files, err := s.TapeFilesWaiting(n)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}

			return nil, err
		}

		for _, e := range files {
			names = append(names, n.Spec(e.Name, e.Version))
		}

		return names, nil
	}

	err := s.eachSpec(spec, func(vol *volume.Volume, r resolvedSpec) error {
		// A directory that isn't there holds no files, nor does one the
		// process may not search: VMS 7.1's F$SEARCH of *.DAT in a
		// directory giving E alone was "" (the probe's Part B).
		matches, err := s.globChecked(vol, r.Spec)
		if err != nil {
			return nil
		}

		for _, m := range matches {
			if (r.Spec.Name == "" && m.Name != "") || (r.Spec.Type == "" && m.Type != "") {
				continue
			}

			// The MFD is [000000], as VMS 7.3's F$SEARCH wrote it
			// (testdata/dcl50's round 5), where the match writes "[]".
			names = append(names, r.shownFile(m))
		}

		return nil
	})

	if err != nil && !isNotFound(err) {
		return nil, err
	}

	return names, nil
}

// DefaultDirectory is the default directory alone, as F$DIRECTORY returns
// it: "[WORK]", or "[000000]" for the master file directory.
func (s *Session) DefaultDirectory() string {
	return filespec.Spec{Dirs: s.Default.Dirs}.String()
}

package rms

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/filespec"
)

// Finding a shareable image's file (docs/planning/PHASE-68 - link shareable
// images.md, Decision 3 and subtask 10). A program's shareable image
// list holds only names ("SHR1", "LIBRTL"); the file each names is found
// the same way by RUN's two loaders (copying and mapping), by LINK for
// the images it reads, and by LIB$FIND_IMAGE_SYMBOL:
//
//  1. When govax's shims stand for the image (LIBRTL, LIBRTL2, ...), the
//     shims, unless a logical name of the image's own name is defined:
//     DEFINE LIBRTL DUA1:[X]LIBRTL.EXE asks for that file instead.
//  2. RMS's parse of the name with the default SYS$SHARE:.EXE, as VMS's
//     image activator parses it (the Linker manual, 4.4): a logical name
//     of the image's name leads to the file, its missing fields taken
//     from SYS$SHARE's translation, else SYS$SHARE does. VMS 7.1's runs
//     (testdata/link68, R1 to R4) showed each of these, and that a
//     search list in SYS$SHARE is searched in order.
//  3. The host: the host library directory (vax.library), then the name
//     as given (the current directory).
//  4. An image built into govax (FTNRTL, docs/planning/PHASE-74 - FORTRAN
//     plan.md, Decision 13), so that it is always there, but anywhere
//     above may hold a version of one's own.

// ShareableDefault is the default file specification of a shareable
// image's name.
const ShareableDefault = "SYS$SHARE:.EXE"

// ImageLocator finds shareable images' files by the rules above.
type ImageLocator struct {
	// Session gives the mounted volumes and the logical names; nil for
	// neither.
	Session *Session

	// Library is the host library directory, "" for none.
	Library string

	// Emulated reports whether govax's shims stand for the image name;
	// nil for none, as for LINK, which reads an image's file whenever
	// there is one.
	Emulated func(name string) bool

	// Builtin returns the contents of an image govax carries, named
	// name, and true, or false for none (rule 4); nil means none.
	Builtin func(name string) ([]byte, bool)

	// VolumesOnly finds the image only on the mounted volumes, and among
	// the images govax carries (Emulated, Builtin), never on the host:
	// for an image installed with privileges, whose shareable images
	// must be known images (machine.PrivInstallError), which a host file
	// can't be.
	VolumesOnly bool

	// Default is the default file specification on the volumes, ""
	// for ShareableDefault: LIB$FIND_IMAGE_SYMBOL's image-name argument
	// (SYS$DISK:[].EXE, say) for the image it names, though not for the
	// images that image needs.
	Default string
}

// FoundImage is where a shareable image is: its shims (Emulated), a file
// on a mounted volume or the host (Location), or an image built into
// govax (Builtin, its contents; Location.Name is then BuiltinSpec's).
type FoundImage struct {
	Emulated bool
	Location FileLocation
	Builtin  []byte
}

// BuiltinSpec is how an image built into govax is named where a file's
// specification would be (SHOW PROCESS's image, a map): its name, the
// type EXE, and a note that it is govax's own.
func BuiltinSpec(name string) string {
	return strings.ToUpper(name) + ".EXE (built into govax)"
}

// ImageNotFoundError is a shareable image no rule found. Spec is the file
// specification RMS tried last on the volumes, as DCL's IMAGEFNF message
// shows it ("DUA0:[SYSLIB]SHR1.EXE;").
type ImageNotFoundError struct {
	Image, Spec string
}

func (e *ImageNotFoundError) Error() string {
	return fmt.Sprintf("image file not found %s", e.Spec)
}

// Unwrap gives govax's status for a missing image, RMS_IMAGENOTFOUND,
// which the process machinery turns into RMS$_FNF.
func (e *ImageNotFoundError) Unwrap() error {
	return vmserrors.New(vmserrors.RMS_IMAGENOTFOUND, e.Image)
}

// Find finds the shareable image name.
func (l ImageLocator) Find(name string) (FoundImage, error) {
	name = strings.TrimSpace(name)
	upper := strings.ToUpper(name)

	if l.Emulated != nil && l.Emulated(upper) && !l.Session.definesName(upper) {
		return FoundImage{Emulated: true}, nil
	}

	tried := upper + ".EXE;"

	if l.Session != nil {
		def := l.Default
		if def == "" {
			def = ShareableDefault
		}

		loc, _, spec, err := l.Session.findFile(name, def)
		if err == nil {
			return FoundImage{Location: loc}, nil
		}

		if spec != "" {
			tried = spec
		}
	}

	if !l.VolumesOnly {
		if path, ok := l.hostFile(name); ok {
			return FoundImage{Location: FileLocation{Host: true, Name: path}}, nil
		}
	}

	if l.Builtin != nil {
		if data, ok := l.Builtin(upper); ok {
			return FoundImage{Builtin: data, Location: FileLocation{Name: BuiltinSpec(upper)}}, nil
		}
	}

	return FoundImage{}, &ImageNotFoundError{Image: upper, Spec: tried}
}

// hostFile is the absolute path of the host file of the image name, and
// true, or false when there is none: name in the library directory, then
// as given, each with the type .exe added when
// it has none, as written, then in lowercase, then in any case
// (FoldHostPath).
func (l ImageLocator) hostFile(name string) (string, bool) {
	file := name
	if !strings.HasSuffix(strings.ToLower(file), ".exe") {
		file += ".exe"
	}

	var candidates []string

	if l.Library != "" {
		candidates = append(candidates, filepath.Join(l.Library, file))
	}

	candidates = append(candidates, file)

	for _, c := range candidates {
		for _, path := range []string{c, filepath.Join(filepath.Dir(c), strings.ToLower(filepath.Base(c)))} {
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(path); err == nil {
					path = abs
				}

				return path, true
			}
		}
	}

	// A host whose file system has case (Linux's): each in any case, as
	// VMS file names are.
	for _, c := range candidates {
		if path, ok := FoldHostPath(c); ok {
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(path); err == nil {
					path = abs
				}

				return path, true
			}
		}
	}

	return "", false
}

// InnerModes returns a copy of s whose logical names are only those of
// mode or an inner one (lnm.Database.InnerModes): the image activator's
// session for an image installed with privileges, which finds its
// shareable images by executive- and kernel-mode names only.
func (s *Session) InnerModes(mode lnm.Mode) *Session {
	if s == nil {
		return nil
	}

	view := *s
	if s.Logicals != nil {
		view.Logicals = s.Logicals.InnerModes(mode)
	}

	return &view
}

// definesName reports whether name is a logical name in the tables file
// names are translated through (LNM$FILE_DEV). A nil Session has none.
func (s *Session) definesName(name string) bool {
	if s == nil || s.Logicals == nil {
		return false
	}

	_, err := s.Logicals.Translate(lnm.FileDevName, name, lnm.User, 0)

	return err == nil
}

// FindShareableImage finds the file of the shareable image name on the
// mounted volumes: RMS's parse of name with the default ShareableDefault,
// each element of SYS$SHARE's search list in turn (and each of name's, if
// its logical name is one), the highest version, as the image activator
// opens it. It returns the file's location (Name its resultant
// specification, Physical with its physical device) and the last
// specification tried, in its physical form as the activator's IMAGEFNF
// names it; when none is there, a *NotFoundError, with that specification.
// A name RMS can't parse (a host path) finds nothing.
func (s *Session) FindShareableImage(name string) (FileLocation, string, error) {
	loc, _, physical, err := s.findFile(name, ShareableDefault)
	if err != nil {
		return loc, physical, &NotFoundError{Spec: physical}
	}

	return loc, physical, nil
}

// FindImageFile is FindShareableImage with another default file
// specification than SYS$SHARE:.EXE, and with the last specification tried
// as RMS shows it, a concealed name and all, for a utility's messages. LINK
// looks for a shareable image a library names in the library's own directory
// first ("DUA1:[000000].EXE"), then in SYS$LIBRARY (the Linker manual,
// 6.3.3.2).
func (s *Session) FindImageFile(name, defaultSpec string) (FileLocation, string, error) {
	loc, shown, _, err := s.findFile(name, defaultSpec)

	return loc, shown, err
}

// MessageFileDefault is the default file specification of the file that a
// message pointer in an image names: the file is in SYS$MESSAGE, with the
// type .EXE, in whatever fields the pointer leaves out. VMS 7.1 found a
// pointer's MSG214PF as SYS$MESSAGE:MSG214PF.EXE (testdata/msg214b, T03).
// SET MESSAGE's file has another default, the process's own directory.
const MessageFileDefault = "SYS$MESSAGE:.EXE"

// FindMessageFile finds the file that a message pointer names: RMS's
// parse of name with the default MessageFileDefault, the highest version,
// on the mounted volumes. A name that RMS can't parse, a wildcard, and a
// host path find nothing, and the error is a *NotFoundError.
func (s *Session) FindMessageFile(name string) (FileLocation, error) {
	loc, _, _, err := s.findFile(name, MessageFileDefault)

	return loc, err
}

// SystemImageDefault is MCR's default file specification: the image MCR
// names is in SYS$SYSTEM, with the type .EXE, in whatever fields the name
// leaves out. "MCR FOO" runs SYS$SYSTEM:FOO.EXE; "MCR DUA1:[TOM]FOO" runs
// DUA1:[TOM]FOO.EXE.
const SystemImageDefault = "SYS$SYSTEM:.EXE"

// SystemDirectoryDefined reports whether SYS$SYSTEM is a logical name,
// as it is once a system volume is mounted. Without one there is no
// system directory for MCR to look in.
func (s *Session) SystemDirectoryDefined() bool {
	return s.definesName("SYS$SYSTEM")
}

// FindSystemImage finds the image MCR names: RMS's parse of name with the
// default SystemImageDefault, each element of SYS$SYSTEM's search list in
// turn, the highest version. It returns the file's location and the last
// specification tried in its physical form, as DCL's IMAGEFNF names it
// when there is no such file ("SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSEXE]
// P5INFO.EXE;", VMS 7.3: testdata/mp/probe5, step 9).
func (s *Session) FindSystemImage(name string) (FileLocation, string, error) {
	loc, _, physical, err := s.findFile(name, SystemImageDefault)

	return loc, physical, err
}

// findFile is the search of FindShareableImage and FindImageFile. It returns
// the file's location and the last specification tried, as RMS shows it and
// in its physical form.
func (s *Session) findFile(name, defaultSpec string) (FileLocation, string, string, error) {
	ctx := &Context{Mounts: s.Mounts, Logicals: s.Logicals, Session: s}

	// The default's search list, an element at a time. Each is its text up
	// to any concealed name, for the file to be shown by that name
	// (SYS$SYSROOT:[SYSLIB]X.EXE;1).
	defaults := []string{defaultSpec}
	if fs, err := translateSpec(s.Logicals, defaultSpec); err == nil && len(fs) > 0 {
		defaults = defaults[:0]
		for _, f := range fs {
			defaults = append(defaults, f.Display)
		}
	}

	shown, physical := "", ""

	for _, def := range defaults {
		names, sts := ctx.expandName(nameInputs{Primary: name, Default: def})
		if sts != 0 {
			continue
		}

		for _, p := range names {
			spec := p.spec()
			shown, physical = p.String(), p.physical()

			if p.FNB&fnbWildcard != 0 || spec.Name == "" || s.Mounts == nil {
				continue
			}

			if loc, ok := s.findVersion(p, spec); ok {
				return loc, shown, physical, nil
			}
		}
	}

	return FileLocation{}, shown, physical, &NotFoundError{Spec: shown}
}

// findVersion is the file p (spec, for the volume layer) names, if it's
// there: its location, and true.
func (s *Session) findVersion(p parsedName, spec filespec.Spec) (FileLocation, bool) {
	vol, ok := s.lookupVolume(spec.Device)
	if !ok {
		return FileLocation{}, false
	}

	dir, err := filespec.ResolveDirectory(vol, spec.Dirs)
	if err != nil {
		return FileLocation{}, false
	}

	entry, sts := lookupVersion(dir, specFileName(spec), spec.Version)
	if sts != 0 {
		return FileLocation{}, false
	}

	n, fileType := splitEntryName(entry.Name)
	version := strconv.Itoa(int(entry.Version))
	file := n + "." + fileType + ";" + version
	found := p.Dev + p.shownDir(p.relative(spec.Dirs)) + file

	return FileLocation{Name: found, Physical: p.physicalFile(spec.Dirs, file)}, true
}

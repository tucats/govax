package hfsrtl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// imageKey is the key of an image's HFSRTL state (ImageData).
type imageKey struct{}

// imageState is what HFSRTL keeps for the running image: its open files
// and searches by handle, and the last failure's host error text.
type imageState struct {
	files     map[uint32]*openFile
	searches  map[uint32][]string
	next      uint32
	lastError string
}

// openFile is one handle's file, and its last failure's text.
type openFile struct {
	file      *hfs.File
	lastError string
}

// Rundown closes the files the image left open, at its exit: a file being
// written whole is committed, as RMS's rundown closes an image's files.
func (s *imageState) Rundown() {
	for h, f := range s.files {
		_ = f.file.Close()
		delete(s.files, h)
	}

	s.searches = nil
}

// state is env's image's HFSRTL state, made the first time it is asked
// for.
func state(env *corevms.Environment) *imageState {
	return env.ImageData(imageKey{}, func() any {
		return &imageState{files: map[uint32]*openFile{}, searches: map[uint32][]string{}}
	}).(*imageState)
}

// handle returns a new handle: never 0, which a program's handle holds when
// nothing is open, and never one still in use.
func (s *imageState) handle() uint32 {
	for {
		s.next++
		if s.next == 0 {
			continue
		}

		if _, used := s.files[s.next]; used {
			continue
		}

		if _, used := s.searches[s.next]; used {
			continue
		}

		return s.next
	}
}

// hostContext is the hfs context of env's process: the system's table of
// host file openers, the process's privilege gate, and RMS's reader for
// govax's own files by a bare name.
func hostContext(env *corevms.Environment) *hfs.Context {
	c := &hfs.Context{MayUse: func() bool { return env.HostAllowed() == 0 }}

	if env.System != nil {
		c.Openers = &env.System.HostOpeners
	}

	if env.Session != nil {
		c.Fallback = env.Session.HostFallback
	}

	return c
}

// failed records err's host text as the image's last error (and f's, for
// a handle's), and returns its condition value.
func failed(env *corevms.Environment, f *openFile, err error) uint32 {
	s := state(env)
	s.lastError = err.Error()

	if f != nil {
		f.lastError = s.lastError
	}

	return hfs.Status(err)
}

// fault is the return of a routine whose argument couldn't be read or
// written: an access violation signaled, or LIB$_INVSTRDES for a
// descriptor of no string class (librtl.StringFailure).
func fault(env *corevms.Environment, err error) (uint32, error) {
	return librtl.StringFailure(env, err)
}

// longArg is the longword argument i points to, 0 for an omitted one.
func longArg(env *corevms.Environment, argv []uint32, i int) (uint32, error) {
	addr := arg(argv, i)
	if addr == 0 {
		return 0, nil
	}

	return env.Memory().LoadLongword(env.CPU(), addr)
}

// storeLong stores v in the longword argument i points to, if given.
func storeLong(env *corevms.Environment, argv []uint32, i int, v uint32) error {
	if addr := arg(argv, i); addr != 0 {
		return env.Memory().StoreLongword(env.CPU(), addr, v)
	}

	return nil
}

// storeWord stores v in the word argument i points to, if given (a
// string's length returned).
func storeWord(env *corevms.Environment, argv []uint32, i int, v int) error {
	if addr := arg(argv, i); addr != 0 {
		return env.Memory().StoreWord(env.CPU(), addr, uint16(min(v, 0xFFFF)))
	}

	return nil
}

// stringArg is the string argument i describes, its trailing blanks
// dropped (a PL/I CHARACTER string's padding is no part of a host name),
// "" for an omitted one.
func stringArg(env *corevms.Environment, argv []uint32, i int) (string, error) {
	addr := arg(argv, i)
	if addr == 0 {
		return "", nil
	}

	s, err := librtl.ReadString(env, addr)

	return strings.TrimRight(s, " "), err
}

// fileArg is the open file the handle argument i names, nil when it names
// none (RMS$_IFI).
func fileArg(env *corevms.Environment, argv []uint32, i int) (*openFile, error) {
	h, err := longArg(env, argv, i)
	if err != nil {
		return nil, err
	}

	return state(env).files[h], nil
}

// errNoFileName is a name argument that was omitted or blank.
var errNoFileName = errors.New("no file name given")

// hostName is the host path the name argument i names, as RMS places it
// (rms.Session.Side): host is HFS$M_HOST, a name that is a host file
// whatever it looks like. A name RMS places on a volume (a device's,
// a bracketed directory's, a bare name with the default directory on one)
// is HFS$_NOTHOSTFILE, which an HFS$ routine that names a file returns as
// its failure (the low bit clear). A process with no session takes every
// name as a host file.
func hostName(env *corevms.Environment, argv []uint32, i int, host bool) (string, uint32, error) {
	name, err := stringArg(env, argv, i)
	if err != nil {
		return "", 0, err
	}

	if name == "" {
		return "", failed(env, nil, &hfs.Error{Op: "name", Status: hfs.StatusFNM, Err: errNoFileName}), nil
	}

	if env.Session == nil {
		return name, hfs.StatusNormal, nil
	}

	loc, err := env.Session.Side(name, host)
	if err != nil || !loc.Host {
		return name, vmsdef.HFSNotHostFile, nil
	}

	return loc.Name, hfs.StatusNormal, nil
}

// withDefaultType is path with default, a file type such as ".LIS", added
// as RMS's commands add one to a host name (rms.FileLocation's
// WithDefaultType: none when the name has an extension or a file is there
// as named; the extension in the name's case). The default's leading dot
// is optional.
func withDefaultType(path, def string) string {
	def = strings.TrimPrefix(strings.TrimRight(def, " "), ".")
	if def == "" {
		return path
	}

	return rms.FileLocation{Host: true, Name: path}.WithDefaultType(def).Name
}

// folded is path as the host spells it, found regardless of case
// (rms.FoldHostPath), or path itself when nothing matches.
func folded(path string) string {
	if p, ok := rms.FoldHostPath(path); ok {
		return p
	}

	return path
}

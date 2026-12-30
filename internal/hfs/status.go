package hfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	// For its init function: the text of HFS's own conditions comes from
	// the library's compiled messages, which libmsg offers to
	// vmsdef.LookupMessage. Whatever shows one of this package's errors
	// then has the text.
	_ "github.com/tucats/govax/internal/libmsg"
	"github.com/tucats/govax/internal/vmsdef"
)

// The condition values this package returns. A VMS condition value is a
// longword: the facility in bits 16-27, the message number in bits 3-15,
// and the severity in bits 0-2 (odd is success). RMS's are RMS's own,
// looked up by name in vmsdef's tables; HFS's are vmsdef's.
var (
	StatusNormal      = cond("RMS$_NORMAL")     // success
	StatusEOF         = cond("RMS$_EOF")        // end of file detected
	StatusFNF         = cond("RMS$_FNF")        // file not found
	StatusDNF         = cond("RMS$_DNF")        // directory not found
	StatusFEX         = cond("RMS$_FEX")        // file already exists, not superseded
	StatusFLK         = cond("RMS$_FLK")        // file currently locked by another user
	StatusPRV         = cond("RMS$_PRV")        // insufficient privilege or file protection violation
	StatusRTB         = cond("RMS$_RTB")        // record too large for user's buffer
	StatusIFI         = cond("RMS$_IFI")        // invalid internal file identifier
	StatusNMF         = cond("RMS$_NMF")        // no more files found
	StatusDEV         = cond("RMS$_DEV")        // error in device name or inappropriate device type
	StatusWLK         = cond("RMS$_WLK")        // device currently write locked
	StatusFUL         = cond("RMS$_FUL")        // device full
	StatusFNM         = cond("RMS$_FNM")        // error in file name
	StatusRER         = cond("RMS$_RER")        // file read error
	StatusWER         = cond("RMS$_WER")        // file write error
	StatusFAC         = cond("RMS$_FAC")        // record operation not permitted by specified file access
	StatusIOP         = cond("RMS$_IOP")        // operation invalid for file organization or device
	StatusRSZ         = cond("RMS$_RSZ")        // invalid record size
	StatusCreated     = cond("SS$_CREATED")     // a directory was made
	StatusDirNotEmpty = cond("SS$_DIRNOTEMPTY") // directory file is not empty

	StatusIsDir       uint32 = vmsdef.HFSIsDir       // file is a directory
	StatusHostFile    uint32 = vmsdef.HFSHostFile    // a host file (HFS$IS_HOST_FILE)
	StatusNotHostFile uint32 = vmsdef.HFSNotHostFile // not a host file
)

// cond is the condition value vmsdef names name. It panics for a name
// vmsdef hasn't, a mistake TestStatusNames reports.
func cond(name string) uint32 {
	v, ok := vmsdef.Symbols[name]
	if !ok {
		panic("hfs: no condition " + name)
	}

	return uint32(v)
}

// Error is a failure of this package: the condition value a program is
// given, and the host's own error, whose text says what the condition
// can't (HFS$GET_ERROR).
type Error struct {
	Op     string // what was being done: "open", "read", "delete", ...
	Path   string // the host path, "" for none
	Status uint32 // the condition value
	Err    error  // the host's error, nil when there was none
}

// Error is the host's view of the failure, for a log or HFS$GET_ERROR:
// the operation, the path, and the host's error, or the condition's
// message text when the host had none.
func (e *Error) Error() string {
	cause := ""

	switch {
	case e.Err != nil:
		cause = e.Err.Error()

		// The host's error names the path already (an *fs.PathError).
		var pe *fs.PathError
		if errors.As(e.Err, &pe) {
			return cause
		}
	default:
		if m, ok := vmsdef.LookupMessage(e.Status); ok {
			cause = m.Text
		} else {
			cause = fmt.Sprintf("status %08X", e.Status)
		}
	}

	if e.Path == "" {
		return e.Op + ": " + cause
	}

	return e.Op + " " + e.Path + ": " + cause
}

// Unwrap is the host's error.
func (e *Error) Unwrap() error { return e.Err }

// Status is the condition value of err: StatusNormal for nil, an
// *Error's own, and otherwise the condition the host error means
// (hostStatus), taken as a failure to open or look at a file.
func Status(err error) uint32 {
	if err == nil {
		return StatusNormal
	}

	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}

	return hostStatus(err, StatusDEV)
}

// fail is an *Error for op on path with the condition status and no
// host error.
func fail(op, path string, status uint32) *Error {
	return &Error{Op: op, Path: path, Status: status}
}

// hostError is the *Error for the host error err from op on path: its
// condition by hostStatus, other the one for an error hostStatus has no
// rule for (RMS$_DEV for an open, RMS$_RER for a read, RMS$_WER for a
// write). An *Error passes through.
func hostError(op, path string, err error, other uint32) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}

	return &Error{Op: op, Path: path, Status: hostStatus(err, other), Err: err}
}

// hostStatus is the condition a host error means, where one clearly
// matches (docs/planning/PHASE-156 - host file system library.md, D.10),
// and other where none does. Missing is the case that needs a look: a
// path whose directory isn't there is RMS$_DNF, as RMS says for a volume
// file's, and a file that isn't is RMS$_FNF.
func hostStatus(err error, other uint32) uint32 {
	// The error numbers first: Go counts ENOTEMPTY as fs.ErrExist, which
	// would make a directory that isn't empty a file that exists.
	if s, ok := errnoStatus(err); ok {
		return s
	}

	switch {
	case errors.Is(err, io.EOF):
		return StatusEOF
	case errors.Is(err, fs.ErrPermission):
		return StatusPRV
	case errors.Is(err, fs.ErrExist):
		return StatusFEX
	case errors.Is(err, fs.ErrNotExist):
		return missingStatus(err)
	}

	return other
}

// missingStatus is RMS$_DNF when the directory of the path err names
// isn't there, and RMS$_FNF when it is (or err names no path).
func missingStatus(err error) uint32 {
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		return StatusFNF
	}

	if dir := filepath.Dir(pe.Path); dir != "." && dir != pe.Path {
		if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
			return StatusDNF
		}
	}

	return StatusFNF
}

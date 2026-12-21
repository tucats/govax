package rms

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/hfs"
)

// FileCondition is what went wrong with a file a command couldn't find,
// open, read, or make, as a utility's message reports it
// (docs/planning/PHASE-157 - normalized messages.md, D.1):
//
//	%MACRO-E-OPENIN, error opening DUA1:[MSG157.NOSUCHDIR]NOSUCH.MAR; as input
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
//
// Name is the file as the message names it: a volume file's name as RMS
// expanded it (with ";" and no version for a file that wasn't found, its
// version for one that was), or a host file's path in double quotes, so
// that it can't be taken for a VMS name. Status is RMS's condition, and
// STV the secondary condition under it, 0 for none.
type FileCondition struct {
	Name   string
	Host   bool
	Status uint32
	STV    uint32
}

// Condition reads err, the failure of a command given spec (with the
// default name dna, "" for none) to find, open, read, or make a file, as
// a FileCondition; write says the file was one the command was making or
// writing. It knows every error this package and hfs return: a file or
// directory not found (RMS$_FNF; RMS$_DNF with SS$_NOSUCHFILE), a device
// with no volume (RMS$_DEV with SS$_NOSUCHDEV for a device the system
// hasn't, RMS$_DNR for one it has), protection (RMS$_PRV), a lock
// (RMS$_FLK), a bad name (its own status), a full volume (RMS$_FUL), a
// header not made (RMS$_CRE and its reason), and a host error (the
// condition hfs.Status gives it, RMS$_FNF or HFS$_ISDIR say). Anything
// else is RMS$_RER, or RMS$_WER for a write, as RMS reports a failure it
// has no condition for: never Go's text.
//
// A nil Session reads err alone: the name is spec uppercased, a host file
// is one only if err says so, and a volume file not found is RMS$_FNF.
func (s *Session) Condition(err error, spec, dna string, write bool) FileCondition {
	c := FileCondition{Name: s.conditionName(spec, dna)}

	if host, path := s.hostFailed(err, spec); host {
		c.Host, c.Name = true, QuoteHost(path)
	}

	var (
		locked     *LockedError
		denied     *DeniedError
		dclFile    *DCLFileError
		convert    *ConvertOpenError
		input      *InputOpenError
		notMounted *NotMountedError
		bad        *NameError
		notFound   *NotFoundError
		hostErr    *hfs.Error
	)

	switch {
	case errors.As(err, &locked):
		c.Status = rmsFileLocked
		c.Name = s.foundName(c, locked.Name)
	case errors.As(err, &denied):
		c.Status = rmsPrivilegeViolation
		if denied.Name != "" {
			c.Name = s.foundName(c, denied.Name)
		}
	case errors.Is(err, ErrNoPrivilege):
		c.Status = rmsPrivilegeViolation
	case errors.As(err, &dclFile):
		c.Status, c.STV = dclFile.Status, dclFile.STV
		c.Name = s.foundName(c, dclFile.Name)
	case errors.As(err, &convert):
		c.Status, c.STV = convert.Status, convert.STV
		c.Name = s.foundName(c, convert.Name)
	case errors.As(err, &input):
		c.Status = input.Status
		c.Name = s.foundName(c, input.Spec)
	case errors.As(err, &notMounted):
		c.Status, c.STV = s.unmounted(notMounted)
	case errors.As(err, &bad):
		c.Status = bad.Status
	case errors.Is(err, ErrACPWriteLocked) || errors.As(err, new(*ReadOnlyError)):
		c.Status = rmsWriteLocked
	case DeviceFull(err):
		c.Status = rmsDeviceFull
	case isCreateFailure(err):
		ce, _ := AsCreateError(err)
		c.Status, c.STV = rmsCreateFailed, ce.STV
	case c.Host && (errors.As(err, &hostErr) || errors.Is(err, fs.ErrNotExist) || hasPathError(err)):
		c.Status = hfs.Status(err)
		if c.Status == hfs.StatusDNF {
			c.STV = ssNoSuchFile
		}
	case errors.As(err, &notFound) && notFound.Tape:
		c.Name, c.Status = notFound.Spec, rmsFileNotFound
	case errors.As(err, &notFound) || errors.Is(err, fs.ErrNotExist):
		c.Status, c.STV = s.missing(spec, dna)
	case write && !c.Host && s.dirMissing(spec, dna):
		// A file made in a directory that isn't there (ods2's own error
		// says so in words alone): RMS$_DNF, as VMS 7.1's MACRO said it
		// (testdata/msg157's O05).
		c.Status, c.STV = rmsDirNotFound, ssNoSuchFile
	case write:
		c.Status = rmsWriteError
	default:
		c.Status = rmsReadError
	}

	return c
}

// QuoteHost is a host path as a message names it: in double quotes, as
// it may be typed on a command line, so that it can't be taken for a VMS
// file name.
func QuoteHost(path string) string {
	return `"` + path + `"`
}

// conditionName is spec as RMS's $PARSE expands it with the default name
// dna, as a message names a file that wasn't found
// ("DUA1:[MSG157]NOSUCH.MAR;"), or spec uppercased when it can't be
// expanded.
func (s *Session) conditionName(spec, dna string) string {
	if s == nil {
		return strings.ToUpper(spec)
	}

	if p, _, err := s.Parse(spec, dna, "", true, false); err == nil {
		return p.String()
	}

	return strings.ToUpper(spec)
}

// foundName is name, a file's name an error carries, as c names it: in
// quotes for a host file.
func (s *Session) foundName(c FileCondition, name string) string {
	if c.Host {
		return QuoteHost(strings.Trim(name, `"`))
	}

	return name
}

// hostFailed reports whether err is the failure of a host file, and its
// path: the path the host's error names, or spec as the session places
// it.
func (s *Session) hostFailed(err error, spec string) (bool, string) {
	var (
		hostErr *hfs.Error
		pe      *fs.PathError
		denied  *DeniedError
	)

	switch {
	case errors.As(err, &denied) && denied.Host:
		return true, denied.Name
	case errors.As(err, &hostErr) && hostErr.Path != "":
		return true, hostErr.Path
	case errors.As(err, &pe):
		return true, pe.Path
	}

	if spec == "" || s == nil {
		return false, ""
	}

	if loc, lerr := s.Side(spec, false); lerr == nil && loc.Host {
		return true, loc.Name
	}

	return false, ""
}

// hasPathError reports whether err holds a host error that names a path.
func hasPathError(err error) bool {
	var pe *fs.PathError

	return errors.As(err, &pe)
}

// isCreateFailure reports whether err is a header the volume couldn't
// make.
func isCreateFailure(err error) bool {
	_, ok := AsCreateError(err)

	return ok
}

// missing is the condition of spec, a volume file that wasn't found:
// RMS$_DNF and SS$_NOSUCHFILE when its directory isn't on the volume,
// RMS$_FNF when it is.
func (s *Session) missing(spec, dna string) (uint32, uint32) {
	if s == nil {
		return rmsFileNotFound, 0
	}

	if _, found, err := s.Parse(spec, dna, "", false, false); err == nil && !found {
		return rmsDirNotFound, ssNoSuchFile
	}

	return rmsFileNotFound, 0
}

// dirMissing says spec's directory isn't on its volume.
func (s *Session) dirMissing(spec, dna string) bool {
	status, _ := s.missing(spec, dna)

	return status == rmsDirNotFound
}

// unmounted is the condition of a device with no volume the process may
// reach: RMS$_DEV and SS$_NOSUCHDEV for a name no device has, RMS$_DNR
// for a device the system has (with the refusal's status for a volume
// mounted there that the process may not reach).
func (s *Session) unmounted(e *NotMountedError) (uint32, uint32) {
	switch {
	case e.Refused != 0:
		return rmsDeviceNotReady, e.Refused
	case s == nil:
		return rmsDeviceError, ssNoSuchDevice
	case s.DeviceExists != nil && !s.DeviceExists(normalizeDeviceName(e.Device)):
		return rmsDeviceError, ssNoSuchDevice
	case s.DeviceExists == nil:
		return rmsDeviceError, ssNoSuchDevice
	}

	return rmsDeviceNotReady, 0
}

package hfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
)

// TestStatusMessages checks each condition this package returns has its
// message: RMS's (and the system's) are VMS's, HFS's under HFS's name.
func TestStatusMessages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status uint32
		ident  string
	}{
		{StatusFNF, "RMS-FNF"}, {StatusDNF, "RMS-DNF"}, {StatusFLK, "RMS-FLK"},
		{StatusPRV, "RMS-PRV"}, {StatusWLK, "RMS-WLK"}, {StatusDirNotEmpty, "SYSTEM-DIRNOTEMPTY"},
		{StatusCreated, "SYSTEM-CREATED"},
		{StatusHostFile, "HFS-HOSTFILE"}, {StatusNotHostFile, "HFS-NOTHOSTFILE"}, {StatusIsDir, "HFS-ISDIR"},
	}

	for _, tc := range cases {
		m, ok := vmsdef.LookupMessage(tc.status)
		if !ok || m.Facility+"-"+m.Ident != tc.ident {
			t.Errorf("%08X: %s-%s (%v), want %s", tc.status, m.Facility, m.Ident, ok, tc.ident)
		}
	}

	// HFS$IS_HOST_FILE's answers are told apart by the low bit.
	if StatusHostFile&1 != 1 || StatusNotHostFile&1 != 0 {
		t.Errorf("HOSTFILE %08X and NOTHOSTFILE %08X: want success and warning", StatusHostFile, StatusNotHostFile)
	}

	// The facility's name comes with the library's messages, as the
	// cases above show. The system has no name for the number: a status
	// of the facility with no message is NONAME's, as on VMS.
	if name, ok := vmsdef.FacilityName(vmsdef.HFSFacility); ok {
		t.Errorf("facility %X is %q in the system's tables", vmsdef.HFSFacility, name)
	}
}

// TestFacilityUnused checks no condition of VMS's is in HFS's facility.
func TestFacilityUnused(t *testing.T) {
	t.Parallel()

	for name, v := range vmsdef.Symbols {
		if strings.Contains(name, "$_") && uint32(v)>>16&0xFFF == vmsdef.HFSFacility {
			t.Errorf("%s (%08X) is in HFS's facility", name, v)
		}
	}
}

func TestHostStatus(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := func(n string) *fs.PathError {
		return &fs.PathError{Op: "open", Path: filepath.Join(dir, n), Err: syscall.ENOENT}
	}

	cases := []struct {
		err  error
		want uint32
	}{
		{nil, StatusNormal},
		{path("missing.txt"), StatusFNF},
		{&fs.PathError{Op: "open", Path: filepath.Join(dir, "no", "a"), Err: syscall.ENOENT}, StatusDNF},
		{fs.ErrNotExist, StatusFNF},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.EACCES}, StatusPRV},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.EEXIST}, StatusFEX},
		{&fs.PathError{Op: "write", Path: "x", Err: syscall.EROFS}, StatusWLK},
		{&fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}, StatusFUL},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.EISDIR}, StatusIsDir},
		{&os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EXDEV}, StatusDEV},
		{&fs.PathError{Op: "remove", Path: "x", Err: syscall.ENOTEMPTY}, StatusDirNotEmpty},
		{io.EOF, StatusEOF},
		{errors.New("something else"), StatusDEV},
		{fmt.Errorf("wrapped: %w", fail("open", "x", StatusFLK)), StatusFLK},
	}

	for _, tc := range cases {
		if got := Status(tc.err); got != tc.want {
			t.Errorf("Status(%v) = %08X, want %08X", tc.err, got, tc.want)
		}
	}

	// An error other than one hostStatus knows is the caller's.
	if got := Status(hostError("read", "x", errors.New("odd"), StatusRER)); got != StatusRER {
		t.Errorf("a read's unknown error: %08X, want RMS$_RER", got)
	}
}

func TestErrorText(t *testing.T) {
	t.Parallel()

	if got := fail("open", "/tmp/x", StatusFLK).Error(); got != "open /tmp/x: file currently locked by another user" {
		t.Errorf("no host error: %q", got)
	}

	host := &fs.PathError{Op: "open", Path: "/tmp/x", Err: syscall.EACCES}
	if got := hostError("open", "/tmp/x", host, StatusDEV).Error(); got != host.Error() {
		t.Errorf("a host error: %q, want the host's %q", got, host.Error())
	}
}

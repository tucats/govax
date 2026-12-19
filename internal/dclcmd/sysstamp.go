package dclcmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// The system volume's refresh stamp (docs/PERFORMANCE.md, "Check: the
// system volume's refresh at every start", R1).
//
// Bringing the system volume up to date (sysvol.Refresh) reads every file
// govax supplied and compares it with govax's own copy: tens of
// milliseconds at each start, more with each file govax adds, though
// nearly every start finds nothing to do. A refresh can find something to
// do only if govax's files have changed (a new govax) or the volume has
// (a file the user changed or deleted). The stamp is a small host file
// beside the container, FILE.refreshed, that says neither has since the
// last full refresh: which govax made it (SystemVolume.Identity), and the
// container's size and modification time when the session that refreshed
// it ended. A start that finds the stamp with this govax's identity and
// the container as the stamp describes it skips the refresh.
//
// The stamp is deleted as soon as the volume is mounted for writing, and
// made again when the session ends (SystemStamp.Finish) only if nothing
// wrote to the volume after its refresh (or after its mount, when the
// refresh was skipped): the mount table's count of the container's block
// writes is the same, and so is the container's modification time. A
// session that changed the volume (an edit, a DELETE, a page file
// written), or that ended without reaching FinishSystemVolume (a crash),
// leaves no stamp, and the next start refreshes in full, restoring a
// supplied file the user deleted as it always has. --system-refresh
// (SystemVolume.Refresh) refreshes in full whatever the stamp says.

// stampSuffix is added to the container's path to name its stamp:
// govax-system.dsk.refreshed.
const stampSuffix = ".refreshed"

// stampHeader is the stamp's first line, for a person who reads it, and
// a check that the file is a stamp.
const stampHeader = "govax system volume refresh stamp"

// containerState is what the stamp records of the container: its size in
// bytes and its modification time in nanoseconds.
type containerState struct {
	size, modified int64
}

// statContainer returns the container at path's state.
func statContainer(path string) (containerState, error) {
	info, err := os.Stat(path)
	if err != nil {
		return containerState{}, err
	}

	return containerState{size: info.Size(), modified: info.ModTime().UnixNano()}, nil
}

// systemStamp is a refresh stamp's contents.
type systemStamp struct {
	identity  string
	container containerState
}

// encode is the stamp as its file holds it: the header, then a line for
// the identity and one for the container.
func (s systemStamp) encode() []byte {
	return fmt.Appendf(nil, "%s\nidentity %s\ncontainer %d %d\n", stampHeader, s.identity, s.container.size, s.container.modified)
}

// decodeStamp reads a stamp's file; anything that isn't one is an error,
// and a start that finds one refreshes in full.
func decodeStamp(data []byte) (systemStamp, error) {
	var s systemStamp

	bad := errors.New("not a refresh stamp")

	lines := bufio.NewScanner(bytes.NewReader(data))
	if !lines.Scan() || lines.Text() != stampHeader {
		return s, bad
	}

	if !lines.Scan() {
		return s, bad
	}

	identity, ok := strings.CutPrefix(lines.Text(), "identity ")
	if !ok || strings.TrimSpace(identity) == "" {
		return s, bad
	}

	if !lines.Scan() {
		return s, bad
	}

	fields := strings.Fields(lines.Text())
	if len(fields) != 3 || fields[0] != "container" {
		return s, bad
	}

	size, err1 := strconv.ParseInt(fields[1], 10, 64)
	modified, err2 := strconv.ParseInt(fields[2], 10, 64)

	if err1 != nil || err2 != nil {
		return s, bad
	}

	s.identity = identity
	s.container = containerState{size: size, modified: modified}

	return s, nil
}

// stampCurrent reports whether the stamp beside the container at path
// says the volume needs no refresh by the govax identity: its identity is
// this one, and the container is as it describes.
func stampCurrent(path, identity string) bool {
	data, err := os.ReadFile(path + stampSuffix)
	if err != nil {
		return false
	}

	stamp, err := decodeStamp(data)
	if err != nil || stamp.identity != identity {
		return false
	}

	now, err := statContainer(path)

	return err == nil && now == stamp.container
}

// SystemStamp is what a session that mounted the system volume for
// writing needs to make its stamp at the end (Finish): the volume, the
// govax that refreshed it, and the container's block writes and state
// when the refresh (or the mount) was done. MountSystemVolume returns it
// in SystemVolumeResult.Stamp.
type SystemStamp struct {
	device, path, identity string

	writes    uint64
	container containerState
}

// beginStamp handles the stamp as the system volume, the container at
// path, is mounted for writing, before it is refreshed: the stamp is
// deleted, since this session may change the volume, and whether it said
// the volume is current is returned. With no identity (a test's system,
// a govax that can't name itself), on a volume just made, or with a
// refresh asked for (--system-refresh), it isn't.
func beginStamp(path, identity string, created, refresh bool) bool {
	current := identity != "" && !created && !refresh && stampCurrent(path, identity)

	// A stamp that can't be deleted is left; the container's state, which
	// this session's writes change, still keeps it from being trusted at
	// the next start.
	_ = os.Remove(path + stampSuffix)

	return current
}

// armStamp returns, once the system volume on device is current
// (refreshed or found current), what SystemStamp.Finish compares at the
// session's end; nil with no identity, when no stamp is made.
func (c *Context) armStamp(device, path, identity string) *SystemStamp {
	if identity == "" {
		return nil
	}

	writes, ok := c.Mounts.BlocksWritten(device)
	if !ok {
		return nil
	}

	state, err := statContainer(path)
	if err != nil {
		return nil
	}

	return &SystemStamp{device: device, path: path, identity: identity, writes: writes, container: state}
}

// Finish makes the system volume's refresh stamp as the session ends,
// after its volumes are dismounted (rms.MountTable.DismountAll), if
// nothing wrote to the volume since its refresh (or its mount, when the
// refresh was skipped): the container's block writes and its state, in
// mounts, are what they were then. It does nothing otherwise, and nothing
// on a nil SystemStamp. A stamp that can't be written only means the next
// start refreshes in full.
func (s *SystemStamp) Finish(mounts *rms.MountTable) {
	if s == nil {
		return
	}

	writes, ok := mounts.BlocksWritten(s.device)
	if !ok || writes != s.writes {
		return
	}

	state, err := statContainer(s.path)
	if err != nil || state != s.container {
		return
	}

	stamp := systemStamp{identity: s.identity, container: state}

	// Written beside the container and renamed into place, so a stamp is
	// whole or not there.
	temp := s.path + stampSuffix + ".new"
	if err := os.WriteFile(temp, stamp.encode(), 0o600); err != nil {
		return
	}

	if err := os.Rename(temp, s.path+stampSuffix); err != nil {
		_ = os.Remove(temp)
	}
}

package console_test

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
)

// peekRecords reads every record of the file loc names, a volume file in
// a top-level directory ("DUA0:[000000]PAGES.DAT", its highest version),
// straight from the volume, as a check from outside the machine: not as
// a reader among the file's openers. A test that looks at a file a
// program still has open to write needs it, since RMS keeps every reader
// out of such a file, as VMS does (docs/planning/PHASE-155 - library
// updates.md, decision 8). A file another process is writing reads as its
// header and blocks are now.
func peekRecords(c *console.Console, loc rms.FileLocation) ([][]byte, error) {
	device, rest, ok := strings.Cut(loc.Name, ":")
	if !ok {
		return nil, fmt.Errorf("peekRecords: %s names no device", loc.Name)
	}

	_, name, ok := strings.Cut(rest, "]")
	if !ok {
		return nil, fmt.Errorf("peekRecords: %s names no directory", loc.Name)
	}

	vol, ok := c.ContainerSession.Mounts.Lookup(device)
	if !ok {
		return nil, fmt.Errorf("peekRecords: %s isn't mounted", device)
	}

	mfd, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		return nil, err
	}

	entry, err := mfd.Lookup(name, 0)
	if err != nil {
		return nil, fmt.Errorf("peekRecords: %s: %w", loc.Name, err)
	}

	f, err := vol.OpenFID(entry.Fid)
	if err != nil {
		return nil, err
	}

	r, err := odsrms.NewReader(f)
	if err != nil {
		return nil, err
	}

	var records [][]byte

	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return records, nil
		}

		if err != nil {
			return nil, err
		}

		records = append(records, rec)
	}
}

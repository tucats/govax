package console

import (
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/tucats/govax/internal/backup"
)

// saveSetCopy is the COPY command that brings the host save set at path
// onto a volume as to, the way VMS's BACKUP needs to find it: fixed-length
// records as long as its blocks, the block size read from its first
// block's header. COPY/BINARY alone makes undefined 512-byte records,
// which BACKUP refuses, as VMS's does (docs/planning/PHASE-196 - save sets
// from elsewhere.md, Decision 2).
func saveSetCopy(t *testing.T, path, to string) string {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	first := make([]byte, 512)
	if _, err := io.ReadFull(f, first); err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	size := backup.ParseHeader(first).BlockSize

	return fmt.Sprintf(`COPY/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=%d "%s" %s`, size, path, to)
}

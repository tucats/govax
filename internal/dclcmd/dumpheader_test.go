package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestDumpHeader: DUMP/HEADER/BLOCKS=COUNT:0 shows a file's header
// interpreted, laid out as VMS 7.1's DUMP showed BIG.DAT's
// (testdata/inc202's V01), and nothing more.
func TestDumpHeader(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[H202]")
	s.WriteText("[H202]A.TXT", "alpha", "beta")

	got := s.Run("DUMP/HEADER/BLOCKS=COUNT=0/WIDTH=132 SYS$SYSDEVICE:[H202]A.TXT")

	for _, want := range []string{
		"\n                             File Header\n\nHeader area\n    Identification area offset:           40\n",
		"\n    Structure level and version:          2, 1\n",
		"\n    VAX-11 RMS attributes\n        Record type:                      Variable\n",
		"\n        File organization:                Sequential\n",
		"\n        Record attributes:                Implied carriage control\n",
		"\n    File characteristics:                 <none specified>\n",
		"\n    Active recovery units:                None\n",
		"\nIdentification area\n    File name:                            A.TXT;1" + strings.Repeat(" ", 86-len("A.TXT;1")) + "\n",
		"\n    Expiration date:                      <none specified>\n",
		"\nMap area\n    Retrieval pointers\n        Count:",
		"\n\nChecksum:                                 ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}

	if strings.Contains(got, "Virtual block number") {
		t.Errorf("COUNT=0 dumped blocks:\n%s", got)
	}

	// Without COUNT=0 the blocks follow the header.
	got = s.Run("DUMP/HEADER/WIDTH=132 SYS$SYSDEVICE:[H202]A.TXT")
	if !strings.Contains(got, "Checksum:") || !strings.Contains(got, "Virtual block number 1 (00000001)") ||
		strings.Index(got, "Checksum:") > strings.Index(got, "Virtual block number 1") {
		t.Errorf("DUMP/HEADER:\n%s", got)
	}
}

// TestDumpFileHeader: /FILE_HEADER shows each block that is a file
// header interpreted: INDEXF.SYS's headers, its other blocks in
// hexadecimal.
func TestDumpFileHeader(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	got := s.Run("DUMP/FILE_HEADER/WIDTH=132/BLOCKS=(START:1,COUNT:6) SYS$SYSDEVICE:[000000]INDEXF.SYS")
	if !strings.Contains(got, "File identification:                  (1,1,0)") {
		t.Errorf("INDEXF.SYS's own header not interpreted:\n%s", got)
	}

	if !strings.Contains(got, "Virtual block number 1 (00000001)") {
		t.Errorf("no block 1:\n%s", got)
	}
}

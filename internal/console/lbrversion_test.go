package console

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/rms"
)

// TestLBROpenLibrarianVersion: a library LBRSHR's LBR$OPEN creates names
// its librarian with the running govax's version, as LIBRARY/CREATE does
// (docs/planning/PHASE-195 - build versions.md, Decision 9). Case 6 of
// testdata/help90's LBR90X.MAR creates X6.TLB with LBR$OPEN.
func TestLBROpenLibrarianVersion(t *testing.T) {
	t.Parallel()

	d, c, buf := shareFindConsole(t, false)
	mountFreshContainerSized(t, c, "DUA3:", 20000)

	// What cmd/govax gives the machine, and the machine each System.
	c.ProcessOne().GovaxVersion = "1.3-1779"

	src, err := filepath.Abs(filepath.Join("..", "..", "testdata", "help90", "lbr90x.mar"))
	if err != nil {
		t.Fatal(err)
	}

	for _, cmd := range []string{
		`COPY "` + src + `"/HOST DUA3:[000000]LBR90X.MAR`,
		"DEFINE H90DIR DUA3:[000000]",
		"SET DEFAULT DUA3:[000000]",
		"MACRO LBR90X",
		"LINK LBR90X",
		`LBR90X := $DUA3:[000000]LBR90X`,
		"LBR90X 6",
	} {
		buf.Reset()
		shareFindRun(t, d, cmd)
	}

	data, _, err := c.ContainerSession.ReadRawFile(rms.FileLocation{Name: "DUA3:[000000]X6.TLB;1"})
	if err != nil {
		t.Fatalf("X6.TLB: %v\n%s", err, buf.String())
	}

	l, err := lbr.Open(data)
	if err != nil {
		t.Fatal(err)
	}

	if l.Librarian != "GOVAX Librarian V1.3-1779" {
		t.Errorf("LBR$OPEN's library names its librarian %q, want GOVAX Librarian V1.3-1779", l.Librarian)
	}
}

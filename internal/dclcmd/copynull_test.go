package dclcmd

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// TestCopyNull checks COPY with the null device: COPY NL: file makes an
// empty text file (variable-length records, carriage-return carriage
// control), and COPY file NL: reads its input and throws it away; neither
// takes NL: for a volume that isn't mounted, as COPY once did.
func TestCopyNull(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{"A.TXT": {"one", "two"}})
	s := c.ContainerSession

	for _, source := range []string{"NL:", "_NLA0:", "nla0:"} {
		out.Reset()

		if err := c.Copy(source, false, "EMPTY.TXT", false, rms.CopyOptions{Log: true}); err != nil {
			t.Fatalf("COPY %s EMPTY.TXT: %v", source, err)
		}

		if got := out.String(); !strings.Contains(got, "%COPY-S-COPIED, _NLA0: copied to DUA0:[000000]EMPTY.TXT;") {
			t.Errorf("COPY/LOG %s EMPTY.TXT said %q", source, got)
		}
	}

	// FAB$C_VAR is 2, FAB$M_CR 2; the file has no records, so its
	// end-of-file is its first byte of block 1.
	attr, err := s.FileAttributes("DUA0:[000000]EMPTY.TXT;1")
	if err != nil {
		t.Fatal(err)
	}

	if attr.Format != 2 || attr.RecordAttributes&2 == 0 || attr.LongestRecord != 0 || attr.FirstFreeByte != 0 {
		t.Errorf("EMPTY.TXT;1: %+v, want an empty file of variable-length records, CR carriage control", attr)
	}

	out.Reset()

	if err := c.Copy("A.TXT", false, "NL:", false, rms.CopyOptions{Log: true}); err != nil {
		t.Fatalf("COPY A.TXT NL:: %v", err)
	}

	// The output as given, and the records copied (VMS 7.1, testdata/
	// mu151's case V04).
	if got := out.String(); !strings.Contains(got, "%COPY-S-COPIED, DUA0:[000000]A.TXT;1 copied to NL: (2 records)") {
		t.Errorf("COPY/LOG A.TXT NL: said %q", got)
	}

	if err := c.Copy("NONE.TXT", false, "NL:", false, rms.CopyOptions{}); err == nil || !strings.Contains(err.Error(), "SEARCHFAIL") {
		t.Errorf("COPY NONE.TXT NL:: %v, want SEARCHFAIL", err)
	}
}

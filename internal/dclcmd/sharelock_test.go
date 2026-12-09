package dclcmd

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// The utilities refused a file another process has open to write
// (docs/planning/PHASE-155 - library updates.md, decisions 8 to 11): each
// fails at once with RMS$_FLK under its own message, with the $STATUS
// VMS 7.1's left (testdata/shr155).

// lockedFLK is RMS$_FLK's line under a utility's message.
const lockedFLK = "-RMS-E-FLK, file currently locked by another user"

// shareLockContext is a Context on a volume holding the probe's files,
// and a second process's session on it, which holds name open as DCL's
// OPEN/WRITE does, a new version with one record, until the test ends.
func shareLockContext(t *testing.T, name string, files map[string][]string) (*Context, *bytes.Buffer) {
	t.Helper()

	c, out := newFortranContext(t, files)

	holder := rms.NewSession(c.ContainerSession.Mounts)
	if err := holder.SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	f, err := holder.OpenDCLFile(rms.FileLocation{Name: name}, rms.DCLAccess{Write: true})
	if err != nil {
		t.Fatalf("OPEN/WRITE %s: %v", name, err)
	}

	if sts := f.Put([]byte("a record the holder wrote")); sts&1 == 0 {
		t.Fatalf("writing %s: %%X%08X", name, sts)
	}

	t.Cleanup(func() { _ = f.Close() })

	return c, out
}

// statusAndText is err's condition value and text, the message shown when
// it isn't marked shown.
func statusAndText(err error) (uint32, string) {
	var ce vmserrors.ConditionError
	if errors.As(err, &ce) {
		return ce.Status, ce.Text
	}

	return 0, fmt.Sprint(err)
}

// TestUtilitiesRefuseLockedFile: MACRO, LINK, COPY, LIBRARY's input, and
// DIFFERENCES of a new version another process is writing, each its
// OPENIN over RMS$_FLK, the file named with its version, and $STATUS as
// VMS 7.1's (testdata/shr155's M1, L1, W1).
func TestUtilitiesRefuseLockedFile(t *testing.T) {
	t.Parallel()

	files := map[string][]string{
		"S155M.MAR": {"\t.ENTRY\tGO,0", "\tRET", "\t.END\tGO"},
		"S155L.OBJ": {"x"},
		"ONE.TXT":   {"one"},
		"NEWW.TXT":  {"there before"},
	}

	cases := []struct {
		name   string
		held   string
		run    func(c *Context) error
		text   string
		status uint32
	}{
		{"MACRO", "S155M.MAR", func(c *Context) error { return c.Macro(MacroOptions{Source: "S155M"}) },
			"MACRO-E-OPENIN, error opening DUA0:[000000]S155M.MAR;2 as input", 0x1003109A},
		{"LINK", "S155L.OBJ", func(c *Context) error { return c.Link(LinkOptions{Objects: []string{"S155L"}}) },
			"LINK-F-OPENIN, error opening DUA0:[000000]S155L.OBJ;2 as input", 0x1064109C},
		{"COPY", "NEWW.TXT", func(c *Context) error { return c.Copy("NEWW.TXT", false, "X1.TXT", false, rms.CopyOptions{}) },
			"COPY-E-OPENIN, error opening DUA0:[000000]NEWW.TXT;2 as input", 0x1067109A},
		{"LIBRARY", "NEWW.TXT", func(c *Context) error {
			if err := c.Library(LibraryOptions{Library: "S155.TLB", Create: true, Text: true}); err != nil {
				return err
			}

			return c.Library(LibraryOptions{Library: "S155.TLB", Text: true, Inputs: []string{"NEWW.TXT"}})
		}, "LIBRAR-W-OPENIN, error opening DUA0:[000000]NEWW.TXT;2 as input", 0x10861098},
		{"DIFFERENCES", "NEWW.TXT", func(c *Context) error { return c.Differences(DifferencesRequest{Master: "NEWW.TXT", Revision: "ONE.TXT"}) },
			"DIFF-F-OPENIN, error opening DUA0:[000000]NEWW.TXT;2 as input", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _ := shareLockContext(t, tc.held, files)

			status, text := statusAndText(tc.run(c))
			if want := tc.text + "\n" + lockedFLK; text != want {
				t.Errorf("%s:\n got %q\nwant %q", tc.name, text, want)
			}

			if tc.status != 0 && status != tc.status {
				t.Errorf("%s: $STATUS %%X%08X, want %%X%08X", tc.name, status, tc.status)
			}
		})
	}
}

// TestAppendAndSearchLockedFile: APPEND to a file another process is
// writing is OPENOUT over RMS$_FLK, the name without its version, not
// RMS$_FNF; SEARCH of it is OPENIN over RMS$_FLK, then NOMATCHES
// (testdata/shr155's W1).
func TestAppendAndSearchLockedFile(t *testing.T) {
	t.Parallel()

	c, out := shareLockContext(t, "NEWW.TXT", map[string][]string{"ONE.TXT": {"one"}})

	status, text := statusAndText(c.Append(AppendOptions{Inputs: []string{"ONE.TXT"}, Output: "NEWW.TXT"}))
	if want := "APPEND-E-OPENOUT, error opening DUA0:[000000]NEWW.TXT; as output\n" + lockedFLK; text != want || status != appendOpenOutStatus {
		t.Errorf("APPEND: %%X%08X %q, want %q", status, text, want)
	}

	out.Reset()

	status, _ = statusAndText(c.Search(SearchOptions{Files: []string{"NEWW.TXT"}, Strings: []string{"HOLDER"}}))
	want := "%SEARCH-W-OPENIN, error opening DUA0:[000000]NEWW.TXT;1 as input\n" + lockedFLK + "\n%SEARCH-I-NOMATCHES, no strings matched\n"

	if out.String() != want || status&^stsInhibitMsg != searchNoMatches {
		t.Errorf("SEARCH: %%X%08X\n%s\nwant\n%s", status, out.String(), want)
	}
}

// TestDeleteLockedFile: DELETE and PURGE of a version another process is
// writing are FILNOTDEL and FILNOTPUR over RMS$_FLK, the file left, with
// VMS 7.1's $STATUS (testdata/shr155's W1, U1).
func TestDeleteLockedFile(t *testing.T) {
	t.Parallel()

	c, _ := shareLockContext(t, "NEWW.TXT", map[string][]string{"NEWW.TXT": {"there before"}, "ONE.TXT": {"one"}})

	status, text := statusAndText(c.Delete([]string{"NEWW.TXT;2"}, false))
	if want := "DELETE-W-FILNOTDEL, error deleting DUA0:[000000]NEWW.TXT;2\n" + lockedFLK; text != want || status != 0x109311F0 {
		t.Errorf("DELETE: %%X%08X %q, want %q", status, text, want)
	}

	// A version above the held one is made at once (VMS 7.1's U1), and
	// PURGE then reaches the held one.
	if err := c.Copy("ONE.TXT", false, "NEWW.TXT", false, rms.CopyOptions{}); err != nil {
		t.Fatalf("COPY a version above the held one: %v", err)
	}

	status, text = statusAndText(c.Purge("NEWW.TXT", 1, false))
	if !strings.Contains(text, "PURGE-W-FILNOTPUR, error deleting DUA0:[000000]NEWW.TXT;2\n"+lockedFLK) || status != 0x10931230 {
		t.Errorf("PURGE: %%X%08X %q", status, text)
	}
}

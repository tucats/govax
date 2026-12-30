package dclcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// These tests run the MESSAGE command on a Context of its own, with the
// sources of Phase 214's probe, and hold it to what VMS 7.1's MESSAGE did
// with the same commands (testdata/msg214, the cases named C, A, and E).

// messageProbe is the probe's directory.
var messageProbe = filepath.Join("..", "..", "testdata", "msg214")

// newMessageContext is a Context on a fresh volume that holds the probe's
// sources named, each as NAME.MSG.
func newMessageContext(t *testing.T, names ...string) (*Context, *bytes.Buffer) {
	t.Helper()

	files := map[string][]string{}

	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(messageProbe, name+".msg"))
		if err != nil {
			t.Fatal(err)
		}

		files[strings.ToUpper(name)+".MSG"] = strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	}

	return newFortranContext(t, files)
}

// vmsObjectRecords is the records of an object module that VMS wrote.
func vmsObjectRecords(t *testing.T, name string) [][]byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(messageProbe, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	records, err := obj.ReadRecords(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return records
}

// checkMessageObject compares an object module on the volume with VMS's.
// The first record has the time, and the second names the compiler, so
// those are compared by their fields: the module's name and version.
func checkMessageObject(t *testing.T, c *Context, file, vmsFile string) {
	t.Helper()

	got, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]" + file}, rms.VariableRecords)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}

	want := vmsObjectRecords(t, vmsFile)

	if len(got) != len(want) {
		t.Fatalf("%s has %d records, VMS's %s has %d", file, len(got), vmsFile, len(want))
	}

	for i := 2; i < len(want); i++ {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("%s: record %d differs from VMS's %s", file, i, vmsFile)
		}
	}

	gotModule, err := obj.Decode(got)
	if err != nil {
		t.Fatal(err)
	}

	wantModule, err := obj.Decode(want)
	if err != nil {
		t.Fatal(err)
	}

	g, w := gotModule.Records[0].(*obj.MainHeader), wantModule.Records[0].(*obj.MainHeader)
	if g.Name != w.Name || g.Version != w.Version || g.MaxRecordSize != w.MaxRecordSize || g.Created != g.Patched {
		t.Errorf("%s: header %+v, VMS's %+v", file, *g, *w)
	}

	if text := gotModule.Records[1].(*obj.TextHeader).Text; !strings.HasPrefix(text, "GOVAX MESSAGE") {
		t.Errorf("%s: the compiler's name is %q", file, text)
	}
}

// TestMessageFiles checks which files each form of the command writes, and
// that the object modules are VMS's.
func TestMessageFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		options MessageOptions
		object  string // the object file that the command writes, or empty
		vms     string // VMS's object module of the same command
		listing string // the listing that it writes, or empty
	}{
		{"C01", MessageOptions{Sources: []string{"MA"}}, "MA.OBJ", "ma.obj", ""},
		{"C02", MessageOptions{Sources: []string{"MA"}, List: true}, "MA.OBJ", "ma.obj", "MA.LIS"},
		{"C03", MessageOptions{Sources: []string{"MA"}, NoObject: true, List: true, ListFile: "C03.LIS"}, "", "", "C03.LIS"},
		{"C04", MessageOptions{Sources: []string{"MA"}, Object: "C04.OBJ"}, "C04.OBJ", "c04.obj", ""},
		{"C07", MessageOptions{Sources: []string{"MA", "MG"}, Object: "C07.OBJ", List: true, ListFile: "C07.LIS"}, "C07.OBJ", "c07.obj", "C07.LIS"},
		{"C08", MessageOptions{Sources: []string{"MG", "MA"}, Object: "C08.OBJ"}, "C08.OBJ", "c08.obj", ""},
		{"C09", MessageOptions{Sources: []string{"MA"}, Object: "C09.OBJ", NoSymbols: true, NoText: true}, "C09.OBJ", "c09.obj", ""},
		{"C11", MessageOptions{Sources: []string{"MG"}, Object: "C11.OBJ"}, "C11.OBJ", "c11.obj", ""},
		{"C12", MessageOptions{Sources: []string{"MA.MSG"}, Object: "C12.OBJ"}, "C12.OBJ", "c12.obj", ""},
		{"A02", MessageOptions{Sources: []string{"MA"}, Object: "MA_NS.OBJ", NoSymbols: true}, "MA_NS.OBJ", "ma_ns.obj", ""},
		{"A03", MessageOptions{Sources: []string{"MA"}, Object: "MA_NT.OBJ", NoText: true}, "MA_NT.OBJ", "ma_nt.obj", ""},
		{"A04", MessageOptions{Sources: []string{"MA"}, Object: "MA_FN.OBJ", FileName: "probe_dir:mafile"}, "MA_FN.OBJ", "ma_fn.obj", ""},
		{"A05", MessageOptions{Sources: []string{"MA"}, Object: "MA_FS.OBJ", FileName: "MSG214NF"}, "MA_FS.OBJ", "ma_fs.obj", ""},
		{"F03", MessageOptions{Sources: []string{"ML"}, List: true}, "ML.OBJ", "ml.obj", "ML.LIS"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, out := newMessageContext(t, "ma", "mg", "ml")

			status := uint32(1)
			c.SetStatus = func(s uint32) { status = s }

			tc.options.CommandLine = "MESSAGE " + tc.name

			if err := c.Message(tc.options); err != nil || out.Len() != 0 || status != 1 {
				t.Fatalf("err %v, status %08X, output %q", err, status, out)
			}

			// The files written are the ones expected and no others.
			for _, file := range []string{"MA.OBJ", "MA.LIS", "MG.OBJ", "ML.OBJ", "ML.LIS", "C03.LIS", "C07.LIS"} {
				want := file == tc.object || file == tc.listing
				if got := volumeFileExists(c, "DUA0:[000000]"+file); got != want {
					t.Errorf("%s exists: %v, want %v", file, got, want)
				}
			}

			if tc.object != "" {
				checkMessageObject(t, c, tc.object, tc.vms)
			}

			if tc.listing != "" {
				checkMessageListing(t, c, tc.listing, strings.ToLower(tc.listing), "MESSAGE "+tc.name)
			}
		})
	}
}

// checkMessageListing compares a listing on the volume with VMS's. The
// headings have times, the compiler's name, and the files' specifications,
// which differ. Everything else is the same, the places of the page breaks
// too. The last line is the command.
func checkMessageListing(t *testing.T, c *Context, file, vmsFile, command string) {
	t.Helper()

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]" + file}, rms.TextRecords)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}

	data, err := os.ReadFile(filepath.Join(messageProbe, "vax", vmsFile))
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")

	if len(records) != len(want) {
		t.Fatalf("%s has %d lines, VMS's has %d", file, len(records), len(want))
	}

	for i, w := range want {
		g := string(records[i])

		switch {
		case strings.HasPrefix(w, "\f"):
			// The module's name, the title, and the page number
			// are VMS's. The compiler is govax's.
			if g[:62] != w[:62] || g[len(g)-8:] != w[len(w)-8:] || !strings.Contains(g, "  GOVAX MESSAGE") {
				t.Errorf("%s line %d:\n got %q\nwant %q", file, i+1, g, w)
			}
		case i > 0 && strings.HasPrefix(want[i-1], "\f"):
			// The source's date and specification.
			name := strings.TrimSpace(w[strings.LastIndex(w, "]")+1:])
			if !strings.HasSuffix(strings.TrimSpace(g), "DUA0:[000000]"+name) {
				t.Errorf("%s line %d:\n got %q\nwant the file %s", file, i+1, g, name)
			}
		case i == len(want)-1:
			if g != command {
				t.Errorf("%s ends with %q", file, g)
			}
		case g != w:
			t.Errorf("%s line %d:\n got %q\nwant %q", file, i+1, g, w)
		}
	}
}

// TestMessageErrors checks what the command shows and leaves for sources
// with something wrong, and for a source that is not there.
func TestMessageErrors(t *testing.T) {
	t.Parallel()

	t.Run("E32: two diagnostics", func(t *testing.T) {
		t.Parallel()

		c, out := newMessageContext(t, "e32")

		err := c.Message(MessageOptions{Sources: []string{"E32.MSG"}, Object: "E32.OBJ", List: true, ListFile: "E32.LIS", CommandLine: "X"})

		want := "                                      4 \t.SEVERITY\tBOGUS\n" +
			"%MESSAGE-F-SYNTAX, error parsing 'BOGUS'\n" +
			"                                      5 GOOD\t<a good message after the question>\n" +
			"%MESSAGE-E-NOSEVER, severity unspecified, ERROR used\n" +
			"\n" +
			"There were 2 errors, 0 warnings, and 0 informational messages issued.\n"
		if out.String() != want {
			t.Errorf("output:\n%s\nwant:\n%s", out, want)
		}

		// $STATUS is the syntax error's value with the bit that says
		// the message was shown, and nothing more is shown for it.
		if got := conditionOf(err, 0); got != 0x109710FC || !messageShown(err) {
			t.Errorf("status %08X, err %v", got, err)
		}

		if volumeFileExists(c, "DUA0:[000000]E32.OBJ") {
			t.Error("an object module was written")
		}

		checkMessageListing(t, c, "E32.LIS", "e32.lis", "X")
	})

	t.Run("E38: no messages", func(t *testing.T) {
		t.Parallel()

		c, out := newMessageContext(t, "e38")

		err := c.Message(MessageOptions{Sources: []string{"E38"}, List: true})

		want := "%MESSAGE-E-NOMSGS, no messages defined\n\n" +
			"There were 0 errors, 0 warnings, and 0 informational messages issued.\n"
		if out.String() != want {
			t.Errorf("output:\n%s\nwant:\n%s", out, want)
		}

		if got := conditionOf(err, 0); got != 0x1097801A || !messageShown(err) {
			t.Errorf("status %08X, err %v", got, err)
		}

		// VMS leaves an object file with nothing in it.
		records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]E38.OBJ"}, rms.VariableRecords)
		if err != nil || len(records) != 0 {
			t.Errorf("E38.OBJ: %d records, err %v", len(records), err)
		}

		checkMessageListing(t, c, "E38.LIS", "e38.lis", "")
	})

	t.Run("C06: no such source", func(t *testing.T) {
		t.Parallel()

		c, out := newMessageContext(t, "ma")

		err := c.Message(MessageOptions{Sources: []string{"nosuch"}, Object: "C06.OBJ"})

		want := "MESSAGE-F-SEARCHFAIL, error searching for NOSUCH\n-RMS-E-FNF, file not found"
		if err == nil || err.Error() != want || out.Len() != 0 {
			t.Errorf("err %q, output %q, want err %q", err, out, want)
		}

		if got := conditionOf(err, 0); got != 0x1097123C {
			t.Errorf("status %08X", got)
		}

		if volumeFileExists(c, "DUA0:[000000]C06.OBJ") {
			t.Error("an object module was written")
		}
	})

	t.Run("the second source is not there", func(t *testing.T) {
		t.Parallel()

		c, _ := newMessageContext(t, "ma")

		err := c.Message(MessageOptions{Sources: []string{"MA", "NOSUCH"}})

		want := "MESSAGE-F-SEARCHFAIL, error searching for NOSUCH\n-RMS-E-FNF, file not found"
		if err == nil || err.Error() != want || volumeFileExists(c, "DUA0:[000000]MA.OBJ") {
			t.Errorf("err %q, want %q", err, want)
		}
	})

	t.Run("a directory that is not there", func(t *testing.T) {
		t.Parallel()

		c, _ := newMessageContext(t, "ma")

		err := c.Message(MessageOptions{Sources: []string{"[NODIR]MA"}})

		want := "MESSAGE-F-SEARCHFAIL, error searching for [NODIR]MA\n-RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file"
		if err == nil || err.Error() != want {
			t.Errorf("err %q, want %q", err, want)
		}
	})

	t.Run("an object file that can't be made", func(t *testing.T) {
		t.Parallel()

		c, _ := newMessageContext(t, "ma")

		err := c.Message(MessageOptions{Sources: []string{"MA"}, Object: "[NODIR]MA.OBJ"})
		if err == nil || !strings.HasPrefix(err.Error(), "MESSAGE-F-OPENOUT, error opening DUA0:[NODIR]MA.OBJ; as output\n-RMS-E-DNF") {
			t.Errorf("err %q", err)
		}
	})
}

// messageShown reports whether err is one whose message the command has
// already shown.
func messageShown(err error) bool {
	return vmserrors.MessageInhibited(err)
}

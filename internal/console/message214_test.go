package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// msg214Lines is a source of Phase 214's probe (testdata/msg214).
func msg214Lines(t *testing.T, name string) []string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(testdataDir, "msg214", name))
	if err != nil {
		t.Fatal(err)
	}

	return sourceLines(string(b))
}

// TestMessageCommand runs the MESSAGE command as DCL takes it, and holds
// what the terminal shows and what $STATUS is left to VMS 7.1's answers
// (testdata/msg214's capture, the cases named). dclcmd's tests hold the
// files that the command writes.
func TestMessageCommand(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)

	for _, name := range []string{"MA", "MG", "E32", "E38", "E39"} {
		writeText(t, c, "[TEST]"+name+".MSG", msg214Lines(t, strings.ToLower(name)+".msg")...)
	}

	status := func() string {
		return strings.TrimSpace(run("SHOW SYMBOL $STATUS"))
	}

	tests := []struct {
		name    string
		command string
		output  string
		status  string
	}{
		{"C01", "MESSAGE MA", "", "%X00000001"},
		{"C02", "MESSAGE/LIST MA", "", "%X00000001"},
		{"C03", "MESSAGE/NOOBJECT/LIST=C03.LIS MA", "", "%X00000001"},
		{
			"C05", "MESSAGE/FILE_NAME=MAFILE/TEXT/OBJECT=C05.OBJ MA",
			"%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\FILE_NAME\\\n",
			"%X00038258",
		},
		{
			"C06", "MESSAGE/OBJECT=C06.OBJ NOSUCH",
			"%MESSAGE-F-SEARCHFAIL, error searching for NOSUCH\n-RMS-E-FNF, file not found\n",
			"%X1097123C",
		},
		{"C07", "MESSAGE/LIST=C07.LIS/OBJECT=C07.OBJ MA+MG", "", "%X00000001"},
		{"C08", "MESSAGE/LIST=C08.LIS/OBJECT=C08.OBJ MG,MA", "", "%X00000001"},
		{"C09", "MESSAGE/NOSYMBOLS/NOTEXT/LIST=C09.LIS/OBJECT=C09.OBJ MA", "", "%X00000001"},
		{"C10", "MESSAGE/VAX/OBJECT=C10.OBJ MA", "", "%X00000001"},
		{"C12", "MESSAGE/OBJECT=C12.OBJ MA.MSG", "", "%X00000001"},
		{"A04", "MESSAGE/FILE_NAME=PROBE_DIR:MAFILE/LIST=MA_FN.LIS/OBJECT=MA_FN.OBJ MA", "", "%X00000001"},
		// The manual's own example: a pointer with /NOTEXT.
		{"/FILE_NAME/NOTEXT", "MESSAGE/FILE_NAME=MAFILE/NOTEXT/OBJECT=PTR.OBJ MA", "", "%X00000001"},
		{
			"E32", "MESSAGE/LIST=E32.LIS/OBJECT=E32.OBJ E32.MSG",
			"                                      4 \t.SEVERITY\tBOGUS\n" +
				"%MESSAGE-F-SYNTAX, error parsing 'BOGUS'\n" +
				"                                      5 GOOD\t<a good message after the question>\n" +
				"%MESSAGE-E-NOSEVER, severity unspecified, ERROR used\n" +
				"\n" +
				"There were 2 errors, 0 warnings, and 0 informational messages issued.\n",
			"%X109710FC",
		},
		{
			"E38", "MESSAGE/LIST=E38.LIS/OBJECT=E38.OBJ E38.MSG",
			"%MESSAGE-E-NOMSGS, no messages defined\n\n" +
				"There were 0 errors, 0 warnings, and 0 informational messages issued.\n",
			"%X1097801A",
		},
		{
			"E39", "MESSAGE/LIST=E39.LIS/OBJECT=E39.OBJ E39.MSG",
			"                                      9 \t.FACILITY\tMSGH,1010 /PREFIX=H_\n" +
				"%MESSAGE-E-CONFFAC, facility definition conflicts with previous definition\n" +
				"\n" +
				"There were 1 error, 0 warnings, and 0 informational messages issued.\n",
			"%X10978032",
		},
	}

	for _, tc := range tests {
		if out := run(tc.command); out != tc.output {
			t.Errorf("%s: %s\n got %q\nwant %q", tc.name, tc.command, out, tc.output)
		}

		if got := status(); got != `$STATUS == "`+tc.status+`"` {
			t.Errorf("%s: %s leaves %s, want %s", tc.name, tc.command, got, tc.status)
		}
	}

	// The listing ends with the command as DCL read it.
	listing, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "[TEST]E39.LIS"}, rms.TextRecords)
	if err != nil {
		t.Fatal(err)
	}

	if last := string(listing[len(listing)-1]); last != "MESSAGE/LIST=E39.LIS/OBJECT=E39.OBJ E39.MSG" {
		t.Errorf("E39.LIS ends with %q", last)
	}

	// What F$MESSAGE makes of the statuses (the probe's ST lines): VMS
	// knows the facility's name and the messages that every utility
	// shares. The utility's own messages are in its image, which is not
	// running.
	for value, want := range map[string]string{
		"%X109710FC": "%MESSAGE-F-SYNTAX, error parsing '!AS'",
		"%X1097123C": "%MESSAGE-F-SEARCHFAIL, error searching for !AS",
		"%X10978032": "%MESSAGE-E-NOMSG, Message number 10978032",
		"%X1097801A": "%MESSAGE-E-NOMSG, Message number 1097801A",
	} {
		if got := strings.TrimSpace(run("WRITE SYS$OUTPUT F$MESSAGE(" + value + ")")); got != want {
			t.Errorf("F$MESSAGE(%s) = %q, want %q", value, got, want)
		}
	}
}

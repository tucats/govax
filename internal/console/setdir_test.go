package console

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestSetDirectory: SET DIRECTORY through the grammar: /VERSION_LIMIT on
// one directory, on [A...] (the directory and those below), and as new
// files take it; /OWNER_UIC on [A.*] with /EXCLUDE; nothing selected,
// which says nothing; a directory not found, SET's SYNTAX over RMS$_DNF.
func TestSetDirectory(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[A.B]", "DUA0:[A.C]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return buf.String()
	}

	steps := []struct{ line, want string }{
		{"SET DIRECTORY/VERSION_LIMIT=2/LOG DUA0:[A.B]", "%SET-I-MODIFIED, DUA0:[A.B] modified\n"},
		{"SET DIRECTORY/VERSION_LIMIT=5/LOG DUA0:[A...]", "%SET-I-MODIFIED, DUA0:[A] modified\n%SET-I-MODIFIED, DUA0:[A.B] modified\n%SET-I-MODIFIED, DUA0:[A.C] modified\n"},
		{"SET DIRECTORY/VERSION_LIMIT=2 DUA0:[A.B]", ""},
		{"SET DIRECTORY/OWNER_UIC=[200,1]/LOG DUA0:[A.*]/EXCLUDE=C.DIR", "%SET-I-MODIFIED, DUA0:[A.B] modified\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING/OWNER DUA0:[A]", ""},
		{"SET DIRECTORY/VERSION_LIMIT=1/LOG DUA0:[A.*]/BEFORE=YESTERDAY", ""},
		// VMS 7.1's (testdata/sel139's G03).
		{"SET DIRECTORY/LOG DUA0:[A.NONE]", "%SET-F-SYNTAX, error parsing 'DUA0:[A.NONE]'\n-RMS-E-DNF, directory not found\n"},
	}

	for _, tc := range steps {
		got := run(tc.line)

		if strings.HasPrefix(tc.line, "DIRECTORY") {
			if !strings.Contains(got, "B.DIR;1") || !strings.Contains(got, "[200,1]") || strings.Count(got, "[200,1]") != 1 {
				t.Errorf("%s: %q, want B.DIR alone owned by [200,1]", tc.line, got)
			}

			continue
		}

		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}

	// New files in [A.B] keep two versions.
	for range 3 {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[A.B]X.TXT"}, rms.TextRecords, [][]byte{[]byte("x")}); err != nil {
			t.Fatal(err)
		}
	}

	if got := run("DIRECTORY/NOHEADING/NOTRAILING DUA0:[A.B]"); got != "DUA0:[A.B]X.TXT;3\nDUA0:[A.B]X.TXT;2\n" {
		t.Errorf("[A.B] after three versions: %q", got)
	}
}

// TestHeaderChangesRevise: each SET command's change revises the file
// once, its revision count one more, as VMS 7.1's did (testdata/sel139's
// round 2, docs/planning/PHASE-139 - file selection qualifiers.md, C.3):
// SET FILE/PROTECTION, SET SECURITY with an owner and an ACL together,
// SET FILE/EXPIRATION_DATE, and SET DIRECTORY on a directory's file.
func TestHeaderChangesRevise(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[A.B]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[A]F.TXT"}, rms.TextRecords, [][]byte{[]byte("f")}); err != nil {
		t.Fatal(err)
	}

	revised := func(file string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch("DIRECTORY/FULL " + file); err != nil {
			t.Fatal(err)
		}

		for line := range strings.SplitSeq(buf.String(), "\n") {
			if strings.HasPrefix(line, "Revised:") {
				return line[strings.LastIndex(line, " ")+1:]
			}
		}

		return ""
	}

	for _, step := range []struct{ line, file, want string }{
		{"", "DUA0:[A]F.TXT", "(1)"},
		{"SET FILE/PROTECTION=W:R DUA0:[A]F.TXT", "DUA0:[A]F.TXT", "(2)"},
		{"SET SECURITY/OWNER=[355,1]/ACL=(IDENTIFIER=[355,1],ACCESS=READ) DUA0:[A]F.TXT", "DUA0:[A]F.TXT", "(3)"},
		{"SET FILE/EXPIRATION_DATE=1-JAN-2030 DUA0:[A]F.TXT", "DUA0:[A]F.TXT", "(4)"},
		{"SET DIRECTORY/VERSION_LIMIT=3/OWNER_UIC=[355,1] DUA0:[A.B]", "DUA0:[A]B.DIR", "(1)"},
	} {
		if step.line != "" {
			buf.Reset()

			if err := d.Dispatch(step.line); err != nil && !vmserrors.MessageInhibited(err) {
				t.Fatalf("%s: %v", step.line, err)
			}
		}

		if got := revised(step.file); got != step.want {
			t.Errorf("after %q, %s's revision count %s, want %s", step.line, step.file, got, step.want)
		}
	}
}

// TestDirectoryDates: DIRECTORY/DATE's keywords, each date a column in
// CREATED, MODIFIED, EXPIRED, BACKUP, EFFECTIVE, RECORDING order however
// they are given, a date never set "<None specified>" and a backup never
// made "<No backup recorded>", with /SIZE before and /OWNER after, and
// another keyword IVKEYW, as VMS 7.1's (testdata/sel139's round 2, W01
// to W11).
func TestDirectoryDates(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]A.TXT"}, rms.TextRecords, [][]byte{[]byte("x")}); err != nil {
		t.Fatal(err)
	}

	run := func(line string) (string, error) {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)

		return buf.String(), err
	}

	if _, err := run("SET FILE/EXPIRATION_DATE=1-JAN-1990 DUA0:[000000]A.TXT"); err != nil {
		t.Fatal(err)
	}

	// A date is 23 characters, its day two: a one-digit day is padded with
	// a blank, which the pattern counts as the date's, not the gap's.
	date := `[ 1-3]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`
	cases := []struct{ qual, want string }{
		{"/DATE", `^A\.TXT;1 {14}` + date + `\n$`},
		{"/DATE=MODIFIED", `^A\.TXT;1 {14}` + date + `\n$`},
		{"/DATE=EXP", `^A\.TXT;1 {15}1-JAN-1990 00:00:00\.00\n$`},
		{"/DATE=BACKUP", `^A\.TXT;1 {15}<No backup recorded>\n$`},
		{"/DATE=EFFECTIVE", `^A\.TXT;1 {15}<None specified>\n$`},
		{"/DATE=(MODIFIED,CREATED)", `^A\.TXT;1 {14}` + date + `  ` + date + `\n$`},
		{"/DATE=ALL/OWNER/SIZE", `^A\.TXT;1 +1  ` + date + `  ` + date + `   1-JAN-1990 00:00:00\.00   <No backup recorded>   <None specified>   <None specified>  \[[A-Z0-9,]+\] *\n$`},
	}

	for _, tc := range cases {
		out, err := run("DIRECTORY/NOTRAILING" + tc.qual + " DUA0:[000000]A.TXT")
		_, got, _ := strings.Cut(out, "\n\nA.TXT")
		got = "A.TXT" + got

		if err != nil {
			t.Errorf("DIRECTORY%s: %v", tc.qual, err)

			continue
		}

		if !regexp.MustCompile(tc.want).MatchString(got) {
			t.Errorf("DIRECTORY%s:\n got %q\nwant %s", tc.qual, got, tc.want)
		}
	}

	if _, err := run("DIRECTORY/DATE=GARBAGE DUA0:[000000]A.TXT"); !hasStatus(err, vmserrors.CLI_IVKEYW) {
		t.Errorf("/DATE=GARBAGE: %v, want IVKEYW", err)
	}
}

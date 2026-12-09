package console

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestParseTimeSessionWords: the file selection qualifiers' BOOT and
// LOGIN, alone and with a delta, are the system's boot time and the
// process's login time; F$CVTIME's words still parse, and a word that
// only starts with BOOT is no time.
func TestParseTimeSessionWords(t *testing.T) {
	t.Parallel()

	c, _ := newTestConsole(t)

	boot, login := c.RTL.BootTime, c.RTL.Process.LoginTime
	hour := uint64(3600 * vmsdef.TicksPerSecond)

	for text, want := range map[string]uint64{
		"BOOT":        boot,
		"boot":        boot,
		"LOGIN":       login,
		"BOOT+1:00":   boot + hour,
		"LOGIN-1:00":  login - hour,
		"LOGIN+1-0:0": login + 24*hour,
	} {
		if got, ok := c.ParseTime(text); !ok || got != want {
			t.Errorf("%s: %d, %v, want %d", text, got, ok, want)
		}
	}

	if _, ok := c.ParseTime("TODAY"); !ok {
		t.Error("TODAY: not a time")
	}

	for _, text := range []string{"BOOTS", "BOOT+", "LOGIN+SOON"} {
		if _, ok := c.ParseTime(text); ok {
			t.Errorf("%s: a time", text)
		}
	}
}

// TestSelectionQualifiersDates: BACKUP's input file-selection qualifiers
// read through the shared binding: BACKUP's default date is /MODIFIED,
// one date kind is taken, and two are CLI-F-CONFQUAL.
func TestSelectionQualifiersDates(t *testing.T) {
	t.Parallel()

	g := loadEvaxGrammar(t)

	parse := func(line string) (rms.DateKind, error) {
		t.Helper()

		r, err := g.Parse(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		cmd, err := backupCommand(r, line)

		return cmd.Selection.Date, err
	}

	for line, want := range map[string]rms.DateKind{
		"BACKUP [A]*.* X.BCK/SAVE_SET":                      rms.DateModified,
		"BACKUP [A]*.*/SINCE=TODAY/EXPIRED X.BCK/SAVE_SET":  rms.DateExpired,
		"BACKUP [A]*.*/BEFORE=TODAY/CREATED X.BCK/SAVE_SET": rms.DateCreated,
		"BACKUP [A]*.*/BACKUP/SINCE=TODAY X.BCK/SAVE_SET":   rms.DateBackup,
	} {
		if got, err := parse(line); err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", line, got, err, want)
		}
	}

	var cond vmserrors.ConditionError
	if _, err := parse("BACKUP [A]*.*/CREATED/MODIFIED X.BCK/SAVE_SET"); !errors.As(err, &cond) || cond.Status != vmsdef.CLIConfQual {
		t.Errorf("/CREATED/MODIFIED: %v, want CONFQUAL", err)
	}
}

// TestSelectionReadingCommands: DIRECTORY, TYPE, and SHOW SECURITY take
// the file selection qualifiers through the grammar: /EXCLUDE,
// /BY_OWNER, /SINCE and /BEFORE with no value (TODAY), a time that isn't
// one, two date kinds, and nothing selected, which says nothing.
func TestSelectionReadingCommands(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"A.TXT", "B.LIS", "C.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) (string, error) {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)

		return buf.String(), err
	}

	if _, err := run("SET SECURITY/OWNER=[200,201] DUA0:[S]B.LIS"); err != nil {
		t.Fatal(err)
	}

	listed := []struct{ line, want string }{
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/EXCLUDE=*.LIS", "DUA0:[S]A.TXT;1\nDUA0:[S]C.TXT;1\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/BY_OWNER=[200,201]", "DUA0:[S]B.LIS;1\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/SINCE/CREATED", "DUA0:[S]A.TXT;1\nDUA0:[S]B.LIS;1\nDUA0:[S]C.TXT;1\n"},
		{"TYPE DUA0:[S]*.*/EXCLUDE=(A.TXT,B.LIS)", " \nDUA0:[S]C.TXT;1\n \nin C.TXT\n"},
		// A list, the second taking the first's device and directory,
		// a file from the second element on under a heading
		// (testdata/msg157's TYPE T.TXT,NOSUCH.TXT; testdata/sel139's
		// T06), and one with nothing selected in its first element.
		{"TYPE DUA0:[S]A.TXT,C.TXT", "in A.TXT\n \nDUA0:[S]C.TXT;1\n \nin C.TXT\n"},
		{"TYPE DUA0:[S]A.TXT,C.TXT/EXCLUDE=A.TXT", " \nDUA0:[S]C.TXT;1\n \nin C.TXT\n"},
		// A NO form selects everything (testdata/sel139's D57).
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/NOSINCE", "DUA0:[S]A.TXT;1\nDUA0:[S]B.LIS;1\nDUA0:[S]C.TXT;1\n"},
	}

	for _, tc := range listed {
		if got, err := run(tc.line); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", tc.line, got, err, tc.want)
		}
	}

	if got, err := run("SHOW SECURITY DUA0:[S]*.*/BY_OWNER=[200,201]"); err != nil || !strings.Contains(got, "B.LIS;1 object") || strings.Contains(got, ".TXT") {
		t.Errorf("SHOW SECURITY/BY_OWNER: %q, %v", got, err)
	}

	// SHOW's messages are shown as it goes, its error the last one's
	// status.
	// Nothing selected says nothing (VMS 7.1, testdata/sel139's S03, T02).
	for _, line := range []string{"SHOW SECURITY DUA0:[S]*.*/EXCLUDE=*.*", "TYPE DUA0:[S]A.TXT/BEFORE=YESTERDAY"} {
		if got, err := run(line); err != nil || got != "" {
			t.Errorf("%s: %q, %v, want nothing", line, got, err)
		}
	}

	refused := []struct{ line, want string }{
		{"DIRECTORY DUA0:[S]/BEFORE", "NOFILES"},
		{"TYPE DUA0:[S]NONE.TXT/BEFORE=YESTERDAY", "SEARCHFAIL"},
		{"DIRECTORY DUA0:[S]/SINCE=SOON", "IVATIME"},
		{"TYPE DUA0:[S]A.TXT/CREATED/MODIFIED", "CONFQUAL"},
		// VMS 7.1's (testdata/sel139's D25, D42, D54).
		{"DIRECTORY DUA0:[S]/MODIFIED", "CLI-F-QUALMISS, qualifier, /BEFORE or /SINCE, missing from command line"},
		{"DIRECTORY DUA0:[S]/EXCLUDE=DUA0:*.LIS", "CLI-F-INVQUAVAL, value 'DUA0:*.LIS' invalid for /EXCLUDE qualifier"},
		{"DIRECTORY DUA0:[S]/BY_OWNER=[GARBAGE]", "CLI-F-NOSUCHID, unknown rights identifier"},
	}

	for _, tc := range refused {
		_, err := run(tc.line)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %s", tc.line, err, tc.want)
		}
	}
}

// TestSelectionDeletingCommands: DELETE and PURGE take the file selection
// qualifiers through the grammar; what they leave out stays, and nothing
// selected is reported as nothing found.
func TestSelectionDeletingCommands(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"A.TXT", "B.LIS", "C.TXT", "P.DAT", "P.DAT", "P.DAT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) (string, error) {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)

		return buf.String(), err
	}

	if _, err := run("SET SECURITY/OWNER=[200,201] DUA0:[S]C.TXT"); err != nil {
		t.Fatal(err)
	}

	steps := []struct{ line, want string }{
		{"DELETE/LOG DUA0:[S]*.TXT;*/BY_OWNER=[200,201]", "%DELETE-I-FILDEL, DUA0:[S]C.TXT;1 deleted (1 block)\n"},
		{"PURGE/LOG DUA0:[S]/EXCLUDE=P.DAT", "%PURGE-I-NOFILPURG, no files purged\n"},
		{"PURGE/LOG DUA0:[S]/BEFORE", "%PURGE-I-NOFILPURG, no files purged\n"},
		{"PURGE DUA0:[S]/SINCE", ""},
		{"DELETE DUA0:[S]*.*;*/EXCLUDE=(*.TXT,P.DAT)", ""},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]", "DUA0:[S]A.TXT;1\nDUA0:[S]P.DAT;3\n"},
	}

	for _, tc := range steps {
		if got, err := run(tc.line); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", tc.line, got, err, tc.want)
		}
	}

	refused := []struct{ line, want string }{
		{"DELETE DUA0:[S]NONE.*;*/BEFORE=YESTERDAY", "SEARCHFAIL"},
		{"DELETE DUA0:[S]A.TXT;1/SINCE=SOON", "IVATIME"},
		{"PURGE DUA0:[S]/BACKUP/EXPIRED", "CONFQUAL"},
	}

	for _, tc := range refused {
		_, err := run(tc.line)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %s", tc.line, err, tc.want)
		}
	}

	if got, err := run("DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]"); err != nil || got != "DUA0:[S]A.TXT;1\nDUA0:[S]P.DAT;3\n" {
		t.Errorf("after the refused commands: %q, %v", got, err)
	}
}

// TestSelectionCopyRename: COPY and RENAME take the file selection
// qualifiers through the grammar and choose among their input files;
// nothing selected says nothing (RENAME's NOFILES), nothing found
// SEARCHFAIL.
func TestSelectionCopyRename(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[S]", "DUA0:[T]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"A.TXT", "B.LIS", "C.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) (string, error) {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)

		return buf.String(), err
	}

	if _, err := run("SET SECURITY/OWNER=[200,201] DUA0:[S]C.TXT"); err != nil {
		t.Fatal(err)
	}

	steps := []struct{ line, want string }{
		{"COPY DUA0:[S]*.* DUA0:[T]/EXCLUDE=*.LIS/BY_OWNER=[200,201]", ""},
		{"RENAME/LOG DUA0:[S]*.*;* DUA0:[S]*.OLD/EXCLUDE=C.TXT/SINCE", "%RENAME-I-RENAMED, DUA0:[S]A.TXT;1 renamed to DUA0:[S]A.OLD;1\n%RENAME-I-RENAMED, DUA0:[S]B.LIS;1 renamed to DUA0:[S]B.OLD;1\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S],[T]", "DUA0:[S]A.OLD;1\nDUA0:[S]B.OLD;1\nDUA0:[S]C.TXT;1\nDUA0:[T]C.TXT;1\n"},
	}

	for _, tc := range steps {
		if got, err := run(tc.line); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", tc.line, got, err, tc.want)
		}
	}

	refused := []struct{ line, want string }{
		{"COPY DUA0:[S]NONE.* DUA0:[T]/BEFORE=YESTERDAY", "SEARCHFAIL"},
		{"COPY DUA0:[S]C.TXT DUA0:[T]X.TXT/SINCE=SOON", "IVATIME"},
		{"RENAME DUA0:[S]C.TXT DUA0:[T]/EXPIRED/BACKUP", "CONFQUAL"},
	}

	for _, tc := range refused {
		_, err := run(tc.line)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %s", tc.line, err, tc.want)
		}
	}

	// RENAME with nothing selected says NOFILES, a success
	// (testdata/sel139's N02).
	if got, err := run("RENAME DUA0:[S]*.*;* DUA0:[T]/BY_OWNER=[300,1]"); err != nil || got != "%RENAME-I-NOFILES, no files selected\n" {
		t.Errorf("RENAME of nothing selected: %q, %v", got, err)
	}
}

// TestSelectionSetCommands: SET FILE (without /EXPIRED, as the DCL
// Dictionary gives it) and SET SECURITY take the file selection
// qualifiers through the grammar and change only the files selected;
// nothing selected says nothing, as VMS 7.1's SET did.
func TestSelectionSetCommands(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"A.TXT", "B.LIS", "C.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) (string, error) {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)

		return buf.String(), err
	}

	steps := []struct{ line, want string }{
		{"SET FILE/OWNER_UIC=[200,201]/LOG DUA0:[S]*.*/EXCLUDE=A.TXT/SINCE", "%SET-I-MODIFIED, DUA0:[S]B.LIS;1 modified\n%SET-I-MODIFIED, DUA0:[S]C.TXT;1 modified\n"},
		{"SET SECURITY/PROTECTION=(W:R)/LOG DUA0:[S]*.*/BY_OWNER=[200,201]/EXCLUDE=*.LIS/MODIFIED/SINCE=YESTERDAY", "%SET-I-MODIFIED, DUA0:[S]C.TXT;1 modified\n"},
		{"SET SECURITY/OWNER=[300,1]/LOG DUA0:[S]*.*/BY_OWNER", "%SET-I-MODIFIED, DUA0:[S]A.TXT;1 modified\n"},
		{"SET FILE/PROTECTION=(W:RE)/LOG DUA0:[S]*.*/BY_OWNER=[300,1]/CREATED/BEFORE=TOMORROW", "%SET-I-PROTECTED, DUA0:[S]A.TXT;1 file protection changed to S:RWED,O:RWED,G:RE,W:RE\n"},
	}

	for _, tc := range steps {
		if got, err := run(tc.line); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", tc.line, got, err, tc.want)
		}
	}

	if got, err := run("SET SECURITY/PROTECTION=(W:R) DUA0:[S]*.*/BEFORE"); err != nil || got != "" {
		t.Errorf("SET SECURITY of nothing selected: %q, %v", got, err)
	}

	refused := []struct{ line, want string }{
		// SET FILE has no /EXPIRED: VMS took it as /EXPIRATION_DATE by its
		// first four letters (testdata/sel139's F03).
		{"SET FILE/PROTECTION=(W:R) DUA0:[S]*.*/EXPIRED", "VALREQ"},
		{"SET FILE/PROTECTION=(W:R) DUA0:[S]*.*/SINCE=SOON", "IVATIME"},
		{"SET SECURITY/PROTECTION=(W:R) DUA0:[S]*.*/EXPIRED/BACKUP", "CONFQUAL"},
	}

	for _, tc := range refused {
		_, err := run(tc.line)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %s", tc.line, err, tc.want)
		}
	}

	if got, err := run("SHOW SECURITY DUA0:[S]*.*/BY_OWNER=[300,1]"); err != nil || !strings.Contains(got, "A.TXT;1 object") || strings.Contains(got, "C.TXT") {
		t.Errorf("SHOW SECURITY after: %q, %v", got, err)
	}
}

// TestSelectionSubmit: SUBMIT takes the file selection qualifiers through
// the grammar, and its job runs only the files selected; a specification
// with none selected is SUBMIT's OPENIN over RMS$_FNF, as one with none
// found, and no job is entered.
func TestSelectionSubmit(t *testing.T) {
	t.Parallel()

	c, dispatch := jobConsole(t)

	if out := dispatch("INITIALIZE/QUEUE/BATCH SEL139"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("INITIALIZE/QUEUE: %s", out)
	}

	if out := dispatch("SET SECURITY/OWNER=[200,10] DUA1:[000000]BAT98WRN.COM"); out != "" {
		t.Fatalf("SET SECURITY: %s", out)
	}

	entryText := regexp.MustCompile(`entry (\d+)\)`)

	files := func(out string) []string {
		t.Helper()

		m := entryText.FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("SUBMIT said %q", out)
		}

		entry, _ := strconv.Atoi(m[1])

		d, err := jobqueue.Read(c.QueueFile)
		if err != nil {
			t.Fatal(err)
		}

		var specs []string
		for _, f := range d.Job(entry).Files {
			specs = append(specs, f.Spec[strings.Index(f.Spec, "]")+1:])
		}

		return specs
	}

	for line, want := range map[string]string{
		"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98*/EXCLUDE=BAT98OK.COM":     "BAT98WRN.COM;1",
		"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98*/BY_OWNER=[200,10]":       "BAT98WRN.COM;1",
		"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98*/BY_OWNER/SINCE/MODIFIED": "BAT98OK.COM;1",
		"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98*/CREATED/BEFORE=TOMORROW": "BAT98OK.COM;1 BAT98WRN.COM;1",
	} {
		if got := strings.Join(files(dispatch(line)), " "); got != want {
			t.Errorf("%s: the job's files %q, want %q", line, got, want)
		}
	}

	refused := []struct{ line, want string }{
		{"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98*/BEFORE", "%SUBMIT-F-CREJOB, error creating job\n-LIB-W-FILFAIMAT, file failed to match selection criteria\n"},
		{"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98OK/SINCE=SOON", "IVATIME"},
		{"SUBMIT/QUEUE=SEL139/HOLD DUA1:[000000]BAT98OK/EXPIRED/BACKUP", "CONFQUAL"},
	}

	for _, tc := range refused {
		if got := dispatch(tc.line); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.line, got, tc.want)
		}
	}

	// /CONFIRM: a file passed over isn't the job's; every file passed
	// over is no job, CREJOB over FILFAIMAT (testdata/sel139's K14).
	c.In = strings.NewReader("n\ny\n")

	line := "SUBMIT/QUEUE=SEL139/HOLD/CONFIRM DUA1:[000000]BAT98*"
	if got := strings.Join(files(dispatch(line)), " "); got != "BAT98WRN.COM;1" {
		t.Errorf("%s: the job's files %q", line, got)
	}

	c.In = strings.NewReader("n\nn\n")

	want := "SUBMIT DUA1:[000000]BAT98OK.COM;1 ? [N]: SUBMIT DUA1:[000000]BAT98WRN.COM;1 ? [N]: " +
		"%SUBMIT-F-CREJOB, error creating job\n-LIB-W-FILFAIMAT, file failed to match selection criteria\n"
	if got := dispatch(line); got != want {
		t.Errorf("%s, every file passed over: %q, want %q", line, got, want)
	}
}

// TestSelectionConfirm: /CONFIRM asks at the terminal about each file the
// other qualifiers selected, "VERB file ? [N]: ", as VMS 7.3's DELETE
// asked it; YES, NO, RETURN, ALL, and QUIT (and their abbreviations)
// answer it, anything else is CLI-W-INVALANS and the question again, and
// each file's /LOG line or text comes before the next question. With
// nothing to read (Ctrl/Z) no file is taken and nothing is an error.
func TestSelectionConfirm(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[S]", "DUA0:[T]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"A.TXT", "B.TXT", "C.TXT", "D.TXT", "P.DAT", "P.DAT", "P.DAT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line, typed string) string {
		t.Helper()
		buf.Reset()
		c.In = strings.NewReader(typed)

		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		return buf.String()
	}

	steps := []struct{ line, typed, want string }{
		// Each file asked about; a /LOG line follows its answer.
		{"DELETE/CONFIRM/LOG DUA0:[S]*.TXT;*", "y\n\nx\nno\nT\n",
			"DELETE DUA0:[S]A.TXT;1 ? [N]: " +
				"%DELETE-I-FILDEL, DUA0:[S]A.TXT;1 deleted (1 block)\n" +
				"DELETE DUA0:[S]B.TXT;1 ? [N]: " +
				"DELETE DUA0:[S]C.TXT;1 ? [N]: %CLI-W-INVALANS, X is an invalid answer\n" +
				"DELETE DUA0:[S]C.TXT;1 ? [N]: " +
				"DELETE DUA0:[S]D.TXT;1 ? [N]: " +
				"%DELETE-I-FILDEL, DUA0:[S]D.TXT;1 deleted (1 block)\n" +
				"%DELETE-I-TOTAL, 2 files deleted (2 blocks)\n"},
		// QUIT ends the command; nothing after it is asked.
		{"TYPE/CONFIRM DUA0:[S]*.TXT", "1\nq\n",
			"TYPE DUA0:[S]B.TXT;1 ? [N]:  \nDUA0:[S]B.TXT;1\n \nin B.TXT\n" +
				"TYPE DUA0:[S]C.TXT;1 ? [N]: "},
		// ALL takes the rest unasked.
		{"COPY/CONFIRM/LOG DUA0:[S]*.TXT DUA0:[T]", "a\n",
			"COPY DUA0:[S]B.TXT;1 to DUA0:[T]B.TXT;1 ? [N]: " +
				"%COPY-S-COPIED, DUA0:[S]B.TXT;1 copied to DUA0:[T]B.TXT;1 (1 block)\n" +
				"%COPY-S-COPIED, DUA0:[S]C.TXT;1 copied to DUA0:[T]C.TXT;1 (1 block)\n" +
				"%COPY-S-NEWFILES, 2 files created\n"},
		{"RENAME/CONFIRM/LOG DUA0:[T]*.TXT DUA0:[T]*.OLD", "n\ny\n",
			"RENAME DUA0:[T]B.TXT;1 to DUA0:[T]B.OLD;1 ? [N]: " +
				"RENAME DUA0:[T]C.TXT;1 to DUA0:[T]C.OLD;1 ? [N]: " +
				"%RENAME-I-RENAMED, DUA0:[T]C.TXT;1 renamed to DUA0:[T]C.OLD;1\n"},
		// PURGE asks DELETE's question of the versions it would delete,
		// newest first (testdata/sel139's K07).
		{"PURGE/CONFIRM/LOG DUA0:[S]P.DAT", "n\ny\n",
			"DELETE DUA0:[S]P.DAT;2 ? [N]: " +
				"DELETE DUA0:[S]P.DAT;1 ? [N]: " +
				"%PURGE-I-FILPURG, DUA0:[S]P.DAT;1 deleted (1 block)\n"},
		{"SET FILE/CONFIRM/LOG/PROTECTION=W:RE DUA0:[S]*.TXT", "\ny\n",
			"Change protection of file DUA0:[S]B.TXT;1? [N]: " +
				"Change protection of file DUA0:[S]C.TXT;1? [N]: " +
				"%SET-I-PROTECTED, DUA0:[S]C.TXT;1 file protection changed to S:RWED,O:RWED,G:RE,W:RE\n"},
		// SET SECURITY asks of the file's name alone (testdata/sel139's
		// K13).
		{"SET SECURITY/CONFIRM/PROTECTION=W:R DUA0:[S]*.TXT", "y\nq\n",
			"Modify security attributes on B.TXT;1 [N]: Modify security attributes on C.TXT;1 [N]: "},
		// Ctrl/Z: nothing taken, no error.
		{"DELETE/CONFIRM DUA0:[S]*.*;*", "",
			"DELETE DUA0:[S]B.TXT;1 ? [N]: "},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S],DUA0:[T]", "",
			"DUA0:[S]B.TXT;1\nDUA0:[S]C.TXT;1\nDUA0:[S]P.DAT;3\nDUA0:[S]P.DAT;2\n" +
				"DUA0:[T]B.TXT;1\nDUA0:[T]C.OLD;1\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line, tc.typed); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

// TestExpirationAndRecord: SET FILE/EXPIRATION_DATE sets a file's
// expiration date (and revises the file), /NOEXPIRATION_DATE takes it
// away, and BACKUP/RECORD gives the files it saved a backup date after
// %BACKUP-I-STARTRECORD, so that /EXPIRED and /BACKUP select them, as
// VMS 7.1's did (testdata/sel139's fixture).
func TestExpirationAndRecord(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"A.TXT", "B.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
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
		{"SET FILE/EXPIRATION_DATE=1-JAN-1990 DUA0:[S]A.TXT", ""},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/EXPIRED/BEFORE=TODAY", "DUA0:[S]A.TXT;1\n"},
		// A file with no expiration date is selected by neither.
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]/EXPIRED/SINCE=1-JAN-1980", "DUA0:[S]A.TXT;1\n"},
		// The change revised the file.
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]*.TXT/MODIFIED/SINCE=TODAY", "DUA0:[S]A.TXT;1\nDUA0:[S]B.TXT;1\n"},
		{"SET FILE/NOEXPIRATION_DATE DUA0:[S]A.TXT", ""},
		{"DIRECTORY DUA0:[S]/EXPIRED/BEFORE=TODAY", "%DIRECT-W-NOFILES, no files found\n"},
		{"SET FILE/EXPIRATION_DATE=SOON DUA0:[S]A.TXT", "%DCL-W-IVATIME, invalid absolute time - use DD-MMM-YYYY:HH:MM:SS.CC format\n \\SOON\\\n"},
		{"BACKUP/RECORD DUA0:[S]A.TXT DUA0:[S]R.BCK/SAVE_SET", "%BACKUP-I-STARTRECORD, starting backup date recording pass\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]*.TXT/BACKUP/SINCE=TODAY", "DUA0:[S]A.TXT;1\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA0:[S]*.TXT/BACKUP/BEFORE=TOMORROW", "DUA0:[S]A.TXT;1\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestQueueDisplaysAtEightyColumns holds the queue displays to VMS 7.1's
// lines at a terminal of 80 columns (testdata/prt211): they wrap at the
// terminal's width, not at 132 columns. A form's attributes that fill 80
// columns end at their last character, and those of 79 with the blank
// that separates them from the next. A form's title longer than a form's
// name has a line of its own. A queue's first line breaks before the
// mounted form's stock.
func TestQueueDisplaysAtEightyColumns(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly("SET TERMINAL/WIDTH=80")

	const margins = "/LENGTH=20/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/WRAP/STOCK=DEFAULT"

	s.Quietly("DEFINE/FORM P211L100 2179/WIDTH=100" + margins)
	s.Quietly("DEFINE/FORM P211L040 2176/WIDTH=40" + margins)
	s.Quietly("DEFINE/FORM P211EABCDEFGHIJK 2146/WIDTH=80/STOCK=DEFAULT")

	for _, c := range []struct{ command, want string }{
		{"SHOW QUEUE/FORM/FULL P211L100", `Form name                            Number   Description
---------                            ------   -----------
P211L100 (stock=DEFAULT)               2179   P211L100
    /LENGTH=20 /MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4) /STOCK=DEFAULT /WIDTH=100
    /WRAP
`},
		{"SHOW QUEUE/FORM/FULL P211L040", `Form name                            Number   Description
---------                            ------   -----------
P211L040 (stock=DEFAULT)               2176   P211L040
    /LENGTH=20 /MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4) /STOCK=DEFAULT /WIDTH=40 ` + `
    /WRAP
`},
		{"SHOW QUEUE/FORM P211EABCDEFGHIJK", `Form name                            Number   Description
---------                            ------   -----------
P211EABCDEFGHIJK (stock=DEFAULT)
                                       2146   P211EABCDEFGHIJK
`},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.command, got, c.want)
		}
	}

	// A queue whose mounted form has another name for its stock: the
	// first line is 85 columns, and breaks at its last blank.
	s.Quietly("INITIALIZE/QUEUE/ON=LPA0: PRT211_LONG_Q")
	s.Quietly("SET QUEUE/FORM_MOUNTED=P211L100 PRT211_LONG_Q")

	got := s.Run("SHOW QUEUE/FULL PRT211_LONG_Q")
	lines := strings.Split(got, "\n")

	if len(lines) < 4 || !strings.HasSuffix(lines[0], ", mounted form P211L100") || lines[1] != " (stock=DEFAULT)" {
		t.Errorf("SHOW QUEUE/FULL's first lines: %q", got)
	}

	for _, line := range lines {
		if len(line) > 80 {
			t.Errorf("a line of %d columns at a terminal of 80: %q", len(line), line)
		}
	}
}

// TestShowQueueOutput is SHOW QUEUE/OUTPUT=file and /NOOUTPUT: the
// display goes to the file, a listing whose default type is .LIS, and
// nothing to the terminal. The file's lines don't wrap at the terminal's
// 80 columns (unconfirmed: testdata/prt211b asks VMS).
func TestShowQueueOutput(t *testing.T) {
	t.Parallel()

	s := queueSystem(t)
	s.Quietly("SET TERMINAL/WIDTH=80")
	s.Quietly("DEFINE/FORM P211L100 2179/WIDTH=100/STOCK=DEFAULT")
	s.Quietly("INITIALIZE/QUEUE/ON=LPA0: PRT211_LONG_Q")
	s.Quietly("SET QUEUE/FORM_MOUNTED=P211L100 PRT211_LONG_Q")

	// The listing is a host file in the test's own directory, named
	// without a type: the command gives it .LIS.
	listing := filepath.Join(t.TempDir(), "QUEUES")

	if got := s.Run(`SHOW QUEUE/FULL/OUTPUT="` + listing + `" PRT211_LONG_Q`); got != "" {
		t.Errorf("SHOW QUEUE/OUTPUT displayed %q", got)
	}

	text, err := os.ReadFile(listing + ".LIS")
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(string(text), "\n")

	if !strings.HasSuffix(first, ", mounted form P211L100 (stock=DEFAULT)") {
		t.Errorf("the listing's first line: %q", text)
	}

	if got := s.Run("SHOW QUEUE/NOOUTPUT PRT211_LONG_Q"); got != "" {
		t.Errorf("SHOW QUEUE/NOOUTPUT displayed %q", got)
	}

	// The display itself is as it was: at the terminal, the first line
	// still breaks before the stock.
	lines := strings.Split(s.Run("SHOW QUEUE/FULL PRT211_LONG_Q"), "\n")
	if len(lines) < 2 || lines[1] != " (stock=DEFAULT)" {
		t.Errorf("SHOW QUEUE/FULL after /OUTPUT: %q", lines)
	}
}

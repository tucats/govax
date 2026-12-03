package dclcmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestFileSelection: the qualifiers' text read into an rms.FileSelection:
// the times through ParseTime, /BY_OWNER with a UIC or none (the
// process's own), the date kind kept, /EXCLUDE's patterns; and the
// conditions for a time or UIC that isn't one.
func TestFileSelection(t *testing.T) {
	c := &Context{ParseTime: func(text string) (uint64, bool) {
		switch text {
		case "TODAY":
			return 1000, true
		case "YESTERDAY":
			return 500, true
		}

		return 0, false
	}}

	owner := "[200,*]"

	sel, err := c.FileSelection(SelectionQualifiers{
		Exclude: []string{"*.LIS", "[A]X.TXT"},
		Since:   "YESTERDAY", Before: "TODAY",
		Date:    rms.DateBackup,
		ByOwner: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}

	if sel.Since != 500 || sel.Before != 1000 || sel.Date != rms.DateBackup || len(sel.Exclude) != 2 {
		t.Errorf("selection %+v", sel)
	}

	if sel.Owner == nil || *sel.Owner != (rms.OwnerPattern{Group: 0o200, AnyMember: true}) {
		t.Errorf("/BY_OWNER=[200,*]: %+v", sel.Owner)
	}

	x := rms.SelectFile{Dirs: []string{"A"}, Name: "X", Type: "TXT", Version: "1"}
	if !sel.Excludes(x) {
		t.Error("[A]X.TXT;1 not excluded")
	}

	// /BY_OWNER with no value is the process's own UIC, here SYSTEM's.
	own := ""

	sel, err = c.FileSelection(SelectionQualifiers{ByOwner: &own})
	if err != nil || sel.Owner == nil || *sel.Owner != (rms.OwnerPattern{Group: 1, Member: 4}) {
		t.Errorf("/BY_OWNER: %+v, %v", sel.Owner, err)
	}

	// Nothing given selects every file.
	if sel, err := c.FileSelection(SelectionQualifiers{}); err != nil || !sel.Empty() {
		t.Errorf("no qualifiers: %+v, %v", sel, err)
	}

	var cond vmserrors.ConditionError

	var vmsErr vmserrors.VMSError

	if _, err := c.FileSelection(SelectionQualifiers{Since: "NOT A TIME"}); !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_IVATIME {
		t.Errorf("/SINCE=NOT A TIME: %v, want IVATIME", err)
	}

	bad := "[1,9]"
	if _, err := c.FileSelection(SelectionQualifiers{ByOwner: &bad}); !errors.As(err, &cond) ||
		cond.Text != "CLI-F-NOSUCHID, unknown rights identifier" {
		t.Errorf("/BY_OWNER=[1,9]: %v, want CLI-F-NOSUCHID", err)
	}

	if _, err := c.FileSelection(SelectionQualifiers{Exclude: []string{"x$y:*.lis"}}); !errors.As(err, &cond) ||
		cond.Text != "CLI-F-INVQUAVAL, value 'X$Y:*.LIS' invalid for /EXCLUDE qualifier" {
		t.Errorf("/EXCLUDE with a device: %v, want CLI-F-INVQUAVAL", err)
	}
}

// TestConfirmReply: /CONFIRM's answers, the DCL Dictionary's: the words
// in either case and abbreviated, 1 and 0, and RETURN alone for NO.
func TestConfirmReply(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]rms.ConfirmReply{
		"": rms.ConfirmNo, "  ": rms.ConfirmNo, "0": rms.ConfirmNo, "n": rms.ConfirmNo, "No": rms.ConfirmNo,
		"F": rms.ConfirmNo, "false": rms.ConfirmNo,
		"1": rms.ConfirmYes, "y": rms.ConfirmYes, "YES": rms.ConfirmYes, "t": rms.ConfirmYes, "TRU": rms.ConfirmYes,
		"a": rms.ConfirmAll, "All": rms.ConfirmAll,
		"q": rms.ConfirmQuit, "QUIT": rms.ConfirmQuit,
	} {
		if got, ok := confirmReply(text); !ok || got != want {
			t.Errorf("%q: %v, %v; want %v", text, got, ok, want)
		}
	}

	for _, text := range []string{"x", "YESS", "2", "NOPE", "ALLL"} {
		if _, ok := confirmReply(text); ok {
			t.Errorf("%q: taken for an answer", text)
		}
	}
}

// TestConfirmerNoTerminal: with no terminal to ask at (a batch job), no
// file is taken and nothing is said, as VMS 7.3's DELETE/CONFIRM in a
// batch job; an answer that isn't one is INVALANS and the question again.
func TestConfirmerNoTerminal(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	c := &Context{Out: &out}
	conf := c.confirmer()

	if conf.Confirm("DELETE X") || !conf.Quit() || out.String() != "" {
		t.Errorf("no terminal: want nothing taken, quit, and nothing said; got %q", out.String())
	}

	replies := []string{"maybe", "y"}
	c.AskConfirm = func(prompt string) (string, bool) {
		out.WriteString(prompt)

		r := replies[0]
		replies = replies[1:]

		return r, true
	}

	if !c.confirmer().Confirm("DELETE X") {
		t.Error("YES after a bad answer: not taken")
	}

	want := "DELETE X ? [N]: %CLI-W-INVALANS, MAYBE is an invalid answer\nDELETE X ? [N]: "
	if out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}
}

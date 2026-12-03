package dclcmd

import (
	"errors"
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
	if _, err := c.FileSelection(SelectionQualifiers{ByOwner: &bad}); !errors.As(err, &cond) {
		t.Errorf("/BY_OWNER=[1,9]: %v, want a condition", err)
	}
}

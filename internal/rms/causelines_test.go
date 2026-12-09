package rms

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// TestCauseLines holds the lines under a message of govax's to what
// each kind of error says, and never to Go's text.
func TestCauseLines(t *testing.T) {
	t.Parallel()

	missing := &fs.PathError{Op: "open", Path: "/no/such/file", Err: fs.ErrNotExist}

	cases := []struct {
		name  string
		err   error
		write bool
		want  string
	}{
		{"nil", nil, false, ""},
		{"a host directory not found", missing, false, "-RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file"},
		{"a reason", vmserrors.Reason("it has no EXIT"), false, "-GOVAX-I-REASON, it has no EXIT"},
		{"a message", vmserrors.New(vmserrors.SS_DEVMOUNT), false, "-SYSTEM-F-DEVMOUNT, device is already mounted"},
		{"a condition", vmserrors.ConditionError{Text: "%RMS-E-FNF, file not found"}, false, "-RMS-E-FNF, file not found"},
		{"anything else, read", errors.New("lbr: bad header"), false, "-RMS-F-RER, file read error"},
		{"anything else, written", errors.New("disk on fire"), true, "-RMS-F-WER, file write error"},
	}

	for _, tc := range cases {
		if got := CauseLines(tc.err, tc.write); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestExplainOwn: one of govax's own sentences is a REASON line without
// its package's prefix, a file's failure RMS's condition, and either one
// still reaches the error it was made from.
func TestExplainOwn(t *testing.T) {
	t.Parallel()

	own := fmt.Errorf("lbr: module %s is already in the library", "A")
	msg := vmserrors.Wrap(vmserrors.CLI_LIBRARY, ExplainOwn(own, false), "X.OLB")

	if want := "-GOVAX-I-REASON, module A is already in the library"; !containsLine(msg.Error(), want) {
		t.Errorf("own sentence: %q, want a line %q", msg.Error(), want)
	}

	if !errors.Is(msg, own) {
		t.Error("the sentence's error isn't reached by errors.Is")
	}

	missing := &fs.PathError{Op: "open", Path: "/no/such/file", Err: fs.ErrNotExist}
	msg = vmserrors.Wrap(vmserrors.CLI_LIBRARY, ExplainOwn(missing, false), "X.OLB")

	if want := "-RMS-E-DNF, directory not found"; !containsLine(msg.Error(), want) {
		t.Errorf("a file's failure: %q, want a line %q", msg.Error(), want)
	}

	var pe *fs.PathError
	if !errors.As(msg, &pe) {
		t.Error("the file's error isn't reached by errors.As")
	}

	if reason := vmserrors.Reason("as it is"); ExplainOwn(reason, false) != reason {
		t.Error("a Reason wasn't returned as it is")
	}
}

// containsLine reports whether text has line as one of its lines.
func containsLine(text, line string) bool {
	return slices.Contains(strings.Split(text, "\n"), line)
}

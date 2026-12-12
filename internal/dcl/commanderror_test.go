package dcl

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// TestCommandErrorVerb: a verb the grammar doesn't know is IVVERB, its
// segment the line's first word up to a semicolon (VMS 7.1: INSERT;A
// gave \INSERT\, testdata/edt171b's J01).
func TestCommandErrorVerb(t *testing.T) {
	for _, tc := range []struct{ token, segment string }{
		{"FOOBAR", "FOOBAR"},
		{"INSERT;A", "INSERT"},
		{"%%", "%%"},
	} {
		var ve vmserrors.VMSError
		if err := CommandError(unrecognizedError("verb", tc.token)); !errors.As(err, &ve) ||
			ve.Status != vmserrors.CLI_IVVERB || ve.Segment != tc.segment {
			t.Errorf("%s: %v, want IVVERB with \\%s\\", tc.token, err, tc.segment)
		}
	}
}

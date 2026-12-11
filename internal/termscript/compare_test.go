package termscript

import "testing"

// TestCompareCapture checks CompareCapture's answers: nil for the same
// text, and the first differing line with its neighbours otherwise.
func TestCompareCapture(t *testing.T) {
	t.Parallel()

	same := "| a\n| b\n"
	if err := CompareCapture(same, same); err != nil {
		t.Errorf("same: %v", err)
	}

	got := "| 1\n| 2\n| 3\n| 4\n| X\n| 6\n"
	want := "| 1\n| 2\n| 3\n| 4\n| 5\n| 6\n"

	wantErr := "the capture differs at line 5\n  | 2\n  | 3\n  | 4\n- | 5\n- | 6\n- \n+ | X\n+ | 6\n+ "
	if err := CompareCapture(got, want); err == nil || err.Error() != wantErr {
		t.Errorf("differ: %q", err)
	}

	wantErr = "the capture differs at line 2 (it has 2 lines, the expected 3)\n  | a\n- | b\n- \n+ "
	if err := CompareCapture("| a\n", "| a\n| b\n"); err == nil || err.Error() != wantErr {
		t.Errorf("shorter: %q", err)
	}
}

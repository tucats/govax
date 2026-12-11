package dclcmd

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
)

// TestRepairAnswer: /CONFIRM's question about a repair, as VMS 7.1 asked
// it (the Phase 163 probe, V3C and V4B), read by the answer's first
// letter; D only for a lost file, anything else asked again; no terminal,
// or Ctrl/Z, is N.
func TestRepairAnswer(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	c := &Context{Out: &out}
	if got := c.repairAnswer(anldisk.Finding{}); got != anldisk.AnswerNo {
		t.Errorf("no terminal: %v", got)
	}

	for _, tc := range []struct {
		replies []string
		delete  bool
		want    anldisk.Answer
		asked   string
	}{
		{[]string{"y"}, false, anldisk.AnswerYes, "Repair this error? (Y or N): "},
		{[]string{"No"}, false, anldisk.AnswerNo, "Repair this error? (Y or N): "},
		{[]string{"d", "", "yes"}, false, anldisk.AnswerYes, strings.Repeat("Repair this error? (Y or N): ", 3)},
		{[]string{"D"}, true, anldisk.AnswerDelete, "Repair this error (D to delete)? (D, Y or N): "},
	} {
		out.Reset()

		replies := tc.replies
		c.AskConfirm = func(prompt string) (string, bool) {
			out.WriteString(prompt)

			r := replies[0]
			replies = replies[1:]

			return r, true
		}

		f := anldisk.Finding{Repair: anldisk.Repair{MayDelete: tc.delete}}
		if got := c.repairAnswer(f); got != tc.want || out.String() != tc.asked {
			t.Errorf("%v: answer %v, asked %q; want %v, %q", tc.replies, got, out.String(), tc.want, tc.asked)
		}
	}

	c.AskConfirm = func(string) (string, bool) { return "", false }
	if got := c.repairAnswer(anldisk.Finding{}); got != anldisk.AnswerNo {
		t.Errorf("Ctrl/Z: %v", got)
	}
}

package corevms

import "testing"

// TestReplyShown holds REPLY's text to what VMS 7.1 sent a terminal
// (testdata/tty211's R01): a period for an escape, a form feed, a
// delete, and the 8-bit CSI; a bell, a tab, a line feed, a return, and
// an 8-bit letter as they are; and nothing from a null on.
func TestReplyShown(t *testing.T) {
	t.Parallel()

	cases := []struct{ text, want string }{
		{"r a bell >\a<", "r a bell >\a<"},
		{"r an escape sequence >\x1b[7mreverse\x1b[0m<", "r an escape sequence >.[7mreverse.[0m<"},
		{"r a line feed >\n<", "r a line feed >\n<"},
		{"r a return >\r<", "r a return >\r<"},
		{"r a form feed >\f<", "r a form feed >.<"},
		{"r a tab >\t<", "r a tab >\t<"},
		{"r a null >\x00<", "r a null >"},
		{"r a delete >\x7f<", "r a delete >.<"},
		{"r an 8-bit CSI >\x9b7mreverse\x9b0m<", "r an 8-bit CSI >.7mreverse.0m<"},
		{"r an e acute >\xe9<", "r an e acute >\xe9<"},
		{"plain text", "plain text"},
		{"", ""},
	}

	for _, c := range cases {
		if got := replyShown(c.text); got != c.want {
			t.Errorf("replyShown(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

package termscript

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// TestToken checks the notation of single bytes, worked by hand from the
// phase doc's Decision 4.
func TestToken(t *testing.T) {
	t.Parallel()

	cases := []struct {
		b    byte
		want string
	}{
		{0x00, "<NUL>"},
		{0x07, "<BEL>"},
		{0x08, "<BS>"},
		{0x09, "<HT>"},
		{0x0A, "<LF>"},
		{0x0D, "<CR>"},
		{0x1A, "<SUB>"},
		{0x1B, "<ESC>"},
		{0x1F, "<US>"},
		{' ', " "},
		{'A', "A"},
		{'<', "<LT>"},
		{'>', ">"},
		{'~', "~"},
		{0x7F, "<DEL>"},
		{0x80, "<x80>"},
		{0x8F, "<SS3>"},
		{0x9B, "<CSI>"},
		{0xE9, "<xE9>"},
		{0xFF, "<xFF>"},
	}

	for _, c := range cases {
		if got := token(c.b); got != c.want {
			t.Errorf("token(%#02x) = %q, want %q", c.b, got, c.want)
		}
	}
}

// TestEncodeString checks whole strings in the notation.
func TestEncodeString(t *testing.T) {
	t.Parallel()

	cases := []struct{ in, want string }{
		{"", ""},
		{"DIRECTORY\r", "DIRECTORY<CR>"},
		{"\x1b[24;1H", "<ESC>[24;1H"},
		{"a<b>c", "a<LT>b>c"},
		{"\x1aEXIT", "<SUB>EXIT"},
		{"trailing ", "trailing "}, // <SP> is the capture's, not the string's
	}

	for _, c := range cases {
		if got := EncodeString([]byte(c.in)); got != c.want {
			t.Errorf("EncodeString(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestDecodeString checks what a script's strings may say.
func TestDecodeString(t *testing.T) {
	t.Parallel()

	groups := [][]byte{[]byte("0042"), []byte("SMITH")}

	cases := []struct{ in, want string }{
		{"plain text", "plain text"},
		{"Y<CR>", "Y\r"},
		{"<esc>[A", "\x1b[A"}, // names are case-blind
		{"<Esc>OP", "\x1bOP"},
		{"<^Z>", "\x1a"},
		{"<^z>", "\x1a"},
		{"<^@><^[><^\\><^]><^^><^_><^?>", "\x00\x1b\x1c\x1d\x1e\x1f\x7f"},
		{"<x1B><x9b><xff>", "\x1b\x9b\xff"},
		{"<SP><LT><DEL><CSI><SS3>", " <\x7f\x9b\x8f"},
		{"REPLY/TO=<$1> <$2>", "REPLY/TO=0042 SMITH"},
		{"a > b", "a > b"}, // a lone ">" is just a character
	}

	for _, c := range cases {
		got, err := DecodeString(c.in, groups)
		if err != nil {
			t.Errorf("DecodeString(%q): %v", c.in, err)

			continue
		}

		if string(got) != c.want {
			t.Errorf("DecodeString(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestDecodeStringErrors checks the strings the notation refuses, and
// where it says the trouble starts.
func TestDecodeStringErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in     string
		offset int
		reason string
	}{
		{"a < b", 2, "a < with no closing >, write <LT> for a less-than sign"},
		{"<FOO>", 0, "<FOO> is not a name the notation knows"},
		{"ok<>", 2, "<> is not a name the notation knows"},
		{"<xG1>", 0, "<xG1> is not a name the notation knows"},
		{"<^1>", 0, "<^1> is not a name the notation knows"},
		{"<$0>", 0, "<$0> is not a name the notation knows"},
		{"<$3>", 0, "<$3> has no value, no WAIT MATCH has set it"},
	}

	for _, c := range cases {
		_, err := DecodeString(c.in, [][]byte{[]byte("x")})

		var ne *NotationError
		if !errors.As(err, &ne) {
			t.Errorf("DecodeString(%q): error %v, want a NotationError", c.in, err)

			continue
		}

		if ne.Offset != c.offset || ne.Reason != c.reason {
			t.Errorf("DecodeString(%q): offset %d %q, want %d %q", c.in, ne.Offset, ne.Reason, c.offset, c.reason)
		}
	}
}

// TestCheckString checks that a group's form is enough before the run.
func TestCheckString(t *testing.T) {
	t.Parallel()

	if err := CheckString("REPLY/TO=<$9>"); err != nil {
		t.Errorf("CheckString with a group: %v", err)
	}

	if err := CheckString("<NOPE>"); err == nil {
		t.Error("CheckString(<NOPE>) = nil, want an error")
	}
}

// TestStringRoundTrip checks that every byte comes back from its
// notation.
func TestStringRoundTrip(t *testing.T) {
	t.Parallel()

	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}

	got, err := DecodeString(EncodeString(all), nil)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, all) {
		t.Fatalf("round trip of all 256 bytes differs:\n%q", got)
	}

	// The encoding is printable ASCII only, so a capture is plain text.
	for _, r := range EncodeString(all) {
		if r < 0x20 || r > 0x7E {
			t.Fatalf("EncodeString wrote %q, not printable ASCII", r)
		}
	}
}

// FuzzStringRoundTrip checks EncodeString and DecodeString on any bytes.
func FuzzStringRoundTrip(f *testing.F) {
	f.Add([]byte("\x1b[1;24r<x>\r\n"))

	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := DecodeString(EncodeString(b), nil)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(got, b) {
			t.Fatalf("round trip of %q gave %q", b, got)
		}
	})
}

// TestNameTable checks that every control character's name decodes to
// it: the table and the map agree.
func TestNameTable(t *testing.T) {
	t.Parallel()

	for i, name := range controlNames {
		got, err := DecodeString("<"+strings.ToLower(name)+">", nil)
		if err != nil || len(got) != 1 || got[0] != byte(i) {
			t.Errorf("<%s> decodes to %q, %v; want %#02x", name, got, err, i)
		}
	}
}

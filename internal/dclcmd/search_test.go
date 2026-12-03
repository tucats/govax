package dclcmd

import (
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// TestSearchMatch: /MATCH's six ways with two strings, and /EXACT.
func TestSearchMatch(t *testing.T) {
	t.Parallel()

	records := map[string][]byte{"both": []byte("an apple, a pear"), "apple": []byte("an Apple"), "none": []byte("a plum")}

	cases := []struct {
		match string
		want  map[string]bool
	}{
		{"", map[string]bool{"both": true, "apple": true, "none": false}},
		{"AND", map[string]bool{"both": true, "apple": false, "none": false}},
		{"NOR", map[string]bool{"both": false, "apple": false, "none": true}},
		{"NAND", map[string]bool{"both": false, "apple": true, "none": true}},
		{"EQV", map[string]bool{"both": true, "apple": false, "none": true}},
		{"XOR", map[string]bool{"both": false, "apple": true, "none": false}},
	}

	for _, tc := range cases {
		m, err := newSearchMatcher(SearchOptions{Strings: []string{"APPLE", "PEAR"}, Match: tc.match})
		if err != nil {
			t.Fatal(err)
		}

		for name, want := range tc.want {
			if got := m.matches(records[name]); got != want {
				t.Errorf("/MATCH=%s of %q: %v, want %v", tc.match, records[name], got, want)
			}
		}
	}

	m, _ := newSearchMatcher(SearchOptions{Strings: []string{"apple"}, Exact: true})
	if m.matches([]byte("an Apple")) || !m.matches([]byte("an apple")) {
		t.Error("/EXACT matched without its case")
	}

	if _, err := newSearchMatcher(SearchOptions{Strings: []string{"X"}, Match: "SOME"}); err == nil {
		t.Error("/MATCH=SOME taken")
	}
}

// TestSearchWindow: /WINDOW's forms and /REMAINING, the windows merged
// where they meet and ruled off where they don't, and /NUMBERS.
func TestSearchWindow(t *testing.T) {
	t.Parallel()

	f := rms.SearchedFile{Name: "DUA0:[W]F.TXT;1"}
	for _, r := range []string{"a", "b", "X1", "c", "d", "e", "f", "X2", "g"} {
		f.Records = append(f.Records, []byte(r))
	}

	cases := []struct {
		window    []string
		has, rest bool
		numbers   bool
		headed    bool
		want      string
	}{
		{want: "X1\nX2\n"},
		{headed: true, want: searchHeading + "\nDUA0:[W]F.TXT;1\nX1\nX2\n"},
		{has: true, window: []string{"1", "1"}, want: "b\nX1\nc\n" + searchWindowRule + "\nf\nX2\ng\n"},
		// A match among the last one's after-lines starts its own window
		// (VMS 7.1, testdata/sel139's H06).
		{has: true, window: []string{"0", "4"}, want: "X1\nc\nd\ne\nf\n" + searchWindowRule + "\nX2\ng\n"},
		{has: true, want: "a\nb\nX1\nc\nd\n" + searchWindowRule + "\ne\nf\nX2\ng\n"},
		// Four in all: one before, two after.
		{has: true, window: []string{"4"}, want: "b\nX1\nc\nd\n" + searchWindowRule + "\nf\nX2\ng\n"},
		{has: true, window: []string{"0"}, want: "DUA0:[W]F.TXT;1\n"},
		{rest: true, want: "X1\nc\nd\ne\nf\nX2\ng\n"},
		{numbers: true, want: "     3\tX1\n     8\tX2\n"},
	}

	for _, tc := range cases {
		m, err := newSearchMatcher(SearchOptions{Strings: []string{"X"}, Window: tc.window, HasWindow: tc.has, Remaining: tc.rest, Numbers: tc.numbers})
		if err != nil {
			t.Fatal(err)
		}

		if got, hits := m.file(f, tc.headed); got != tc.want || hits != 2 {
			t.Errorf("/WINDOW=%v has %v remaining %v: %q, %d, want %q", tc.window, tc.has, tc.rest, got, hits, tc.want)
		}
	}
}

// TestSearchFormat: /FORMAT's ways of showing control characters.
func TestSearchFormat(t *testing.T) {
	t.Parallel()

	record := []byte("a\tb\x03c\fd\x00e\x7f")

	for format, want := range map[string]string{
		"":        "a\tb<ETX>c\fd<NUL>e<DEL>",
		"TEXT":    "a\tb<ETX>c\fd<NUL>e<DEL>",
		"NOFF":    "a\tb<ETX>c<FF>d<NUL>e<DEL>",
		"DUMP":    "a<HT>b<ETX>c<FF>d<NUL>e<DEL>",
		"NONULLS": "a<HT>b<ETX>c<FF>de<DEL>",
		"PASSALL": string(record),
	} {
		m, err := newSearchMatcher(SearchOptions{Strings: []string{"A"}, Format: format})
		if err != nil {
			t.Fatal(err)
		}

		if got := m.shown(record); got != want {
			t.Errorf("/FORMAT=%s: %q, want %q", format, got, want)
		}
	}
}

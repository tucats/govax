package rms

import "testing"

// TestNextReelName: the last run of digits in the file's name counted
// up, its width kept, the directory and type left alone.
func TestNextReelName(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ name, next string }{
		{"WEEKLY_01.TAP", "WEEKLY_02.TAP"},
		{"/tapes/2026/weekly_09.tap", "/tapes/2026/weekly_10.tap"},
		{"reel9.tap", "reel10.tap"},
		{"r1_set007", "r1_set008"},
		{"~/t/a99b.tap", "~/t/a100b.tap"},
		{"set1.tap2", "set2.tap2"},
		{"MONDAY", ""},
		{"/tapes/2026/plain.tap", ""},
	} {
		got, ok := NextReelName(c.name)
		if ok != (c.next != "") || got != c.next {
			t.Errorf("NextReelName(%q) = %q, %v; want %q", c.name, got, ok, c.next)
		}
	}
}

// TestNextVolumeLabel: four characters of the last label, padded with
// underscores, and the volume's number.
func TestNextVolumeLabel(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		last string
		n    int
		want string
	}{
		{"MV0001", 2, "MV0002"},
		{"SET1", 2, "SET102"},
		{"AB", 3, "AB__03"},
		{"", 2, "____02"},
	} {
		if got := NextVolumeLabel(c.last, c.n); got != c.want {
			t.Errorf("NextVolumeLabel(%q, %d) = %q, want %q", c.last, c.n, got, c.want)
		}
	}
}

package dclcmd

import "testing"

// TestBackupLabelMatches: a reel's label against the one BACKUP asks
// for, by the manual's /LABEL rules and its table (backupvolumes.go).
func TestBackupLabelMatches(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		volume, requested string
		want              bool
	}{
		{"MAR", "MAR", true}, {"MAR_", "MAR", true}, {"MAR_01", "MAR", true},
		{"MAR_", "MAR_", true}, {"MAR_02", "MAR_", true}, {"MAR", "MAR_", false},
		{"MARK", "MARK", true}, {"MARK12", "MARK", true}, {"MARKER", "MARK", false},
		{"MARKER", "MARKER", true}, {"MARK07", "MARKER", true},
		{"ABN_", "ABN", true}, {"ABN_", "ABNE", false},
		{"MV0002", "MV0002", true}, {"MV0001", "MV0002", true}, {"MV0001", "MW0001", false},
		{"WEEKLY", "WEEKLY", true}, {"BCK001", "OTHER", false}, {"EXA001", "EXB001", false},
		{"weekly", "WEEKLY", true},
	} {
		if got := backupLabelMatches(c.volume, c.requested); got != c.want {
			t.Errorf("%q for %q: %t, want %t", c.volume, c.requested, got, c.want)
		}
	}
}

// TestNextVolumeLabel: a later volume's label is /LABEL's entry for it,
// else the first four characters of the volume before's and its number,
// MV0001's next MV0002 as VMS 7.1 labeled it (testdata/bck201's M01).
func TestNextVolumeLabel(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		labels []string
		last   string
		volume int
		want   string
	}{
		{nil, "MV0001", 2, "MV0002"}, {nil, "AS0001", 2, "AS0002"}, {nil, "AAAABB", 2, "AAAA02"},
		{nil, "AAAA02", 3, "AAAA03"}, {nil, "MAR", 2, "MAR_02"}, {[]string{"TAPE1", "tape2"}, "TAPE1", 2, "TAPE2"},
		{[]string{"TAPE1", "TAPE2"}, "TAPE2", 3, "TAPE03"}, {[]string{"A", "LONGLABEL"}, "A", 2, "LONGLA"},
	} {
		if got := nextVolumeLabel(c.labels, c.last, c.volume); got != c.want {
			t.Errorf("%v after %q, volume %d: %q, want %q", c.labels, c.last, c.volume, got, c.want)
		}
	}
}

// TestLabelWanted: the first volume takes any label /LABEL's list gives;
// a later one only its own.
func TestLabelWanted(t *testing.T) {
	t.Parallel()

	cmd := BackupCommand{Output: &BackupSpecifier{Label: []string{"MA1684", "MB1685", "MC1686"}}}

	if !labelWanted(cmd, "MC1686", tapePlace{label: "MA1684"}) {
		t.Error("the first volume refused the list's third label")
	}

	if labelWanted(cmd, "MC1686", tapePlace{label: "MB1685", volume: 2}) {
		t.Error("the second volume took the list's third label")
	}

	if labelWanted(cmd, "OTHER1", tapePlace{label: "MA1684"}) {
		t.Error("the first volume took a label not in the list")
	}
}

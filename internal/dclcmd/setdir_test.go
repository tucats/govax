package dclcmd

import (
	"slices"
	"testing"
)

// TestDirectoryFiles: a directory specification's directory files, and a
// directory file's name as the directory it is.
func TestDirectoryFiles(t *testing.T) {
	t.Parallel()

	for spec, want := range map[string][]string{
		"DUA1:[A.B]":   {"DUA1:[A]B.DIR;1"},
		"[A]":          {"[000000]A.DIR;1"},
		"X$Y:[A.*]":    {"X$Y:[A]*.DIR;1"},
		"[A...]":       {"[000000]A.DIR;1", "[A...]*.DIR;1"},
		"[A.B...]":     {"[A]B.DIR;1", "[A.B...]*.DIR;1"},
		"[.SUB]":       {"[]SUB.DIR;1"},
		"[A]B.DIR;1":   {"[A]B.DIR;1"},
		"SYS$LOGIN:":   {"SYS$LOGIN:"},
		"DUA1:<A.B.C>": {"DUA1:[A.B]C.DIR;1"},
	} {
		if got := directoryFiles(spec); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", spec, got, want)
		}
	}

	for file, want := range map[string]string{
		"DUA1:[SEL139W]SUB.DIR;1": "DUA1:[SEL139W.SUB]",
		"DUA1:[000000]A.DIR;1":    "DUA1:[A]",
	} {
		if got := directoryName(file); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

package rms

import (
	"slices"
	"strings"
	"testing"
)

// TestSaveSearchDirectoryFiles: a [dir...] search goes into every
// subdirectory but finds a directory file only when the name pattern
// matches it (VMS 7.1: [.T196...]*.TXT saved no directory file,
// [.T196...]*.*;* SUB1.DIR and SUB2.DIR, testdata/bck196's D01 to D04;
// docs/planning/PHASE-196 - save sets from elsewhere.md, Decision 10).
func TestSaveSearchDirectoryFiles(t *testing.T) {
	t.Parallel()

	s := newRestoreSession(t, 4000, 1)
	set := readSaveSet(t, "b69.bck")

	for _, f := range set.Files {
		target, err := s.Locate(underR1(f.Name), false)
		if err != nil {
			t.Fatalf("Locate(%s): %v", f.Name, err)
		}

		if _, err := s.RestoreFile(target, f, RestoreOptions{}); err != nil {
			t.Fatalf("RestoreFile(%s): %v", f.Name, err)
		}
	}

	search := func(spec string) (names, walked []string) {
		t.Helper()

		err := s.SaveSearch(spec, func(f *SaveFile) error {
			names = append(names, f.Name)
			if f.Walked {
				walked = append(walked, f.Name)
			}

			return nil
		})
		if err != nil {
			t.Fatalf("SaveSearch(%s): %v", spec, err)
		}

		return names, walked
	}

	isDir := func(name string) bool { return strings.Contains(name, ".DIR;") }

	names, walked := search("DUA1:[R1.B69...]*.TXT")
	if len(names) == 0 || slices.ContainsFunc(names, isDir) || len(walked) != 0 {
		t.Errorf("[R1.B69...]*.TXT found %q (walked %q): want its text files, no directory file", names, walked)
	}

	// The text files below the top level are found all the same.
	if !slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, "[R1.B69.SUB1]") }) {
		t.Errorf("[R1.B69...]*.TXT went into no subdirectory: %q", names)
	}

	names, walked = search("DUA1:[R1.B69...]*.*;*")
	if !slices.Contains(names, "DUA1:[R1.B69]SUB1.DIR;1") || !slices.Equal(walked, slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !isDir(n) })) {
		t.Errorf("[R1.B69...]*.*;* found %q (walked %q): want every directory file, each walked", names, walked)
	}
}

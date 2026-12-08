package rms

import "testing"

func TestMatchCase(t *testing.T) {
	cases := []struct{ model, word, whole, want string }{
		{"mar", "OBJ", "hello.mar", "obj"},
		{"MAR", "obj", "HELLO.MAR", "OBJ"},
		{"Mar", "OBJ", "Hello.Mar", "Obj"},
		{"mAR", "obj", "x.mAR", "oBJ"},
		{"m", "OBJ", "x.m", "obj"},
		{"M", "obj", "x.M", "OBJ"},
		{"", "OBJ", "prog", "obj"},
		{"", "obj", "Prog", "OBJ"},
	}

	for _, c := range cases {
		if got := MatchCase(c.model, c.word, c.whole); got != c.want {
			t.Errorf("MatchCase(%q, %q, %q) = %q, want %q", c.model, c.word, c.whole, got, c.want)
		}
	}
}

// TestDefaultTypeLocation: the default type goes where the name, after
// translation, has none: a plain name, a wildcard, a version; not a name
// with a type, or with "." for none; a logical name for a file with a
// type is left alone, and one for a file without is translated and given
// the type.
func TestDefaultTypeLocation(t *testing.T) {
	s, _, _ := newTwoVolumeSession(t)
	defineTestLogical(t, s.Logicals, "WITHTYPE", "DUA1:[X]T.DAT")
	defineTestLogical(t, s.Logicals, "NOTYPE", "DUA1:[X]T")

	for _, c := range []struct{ name, want string }{
		{"A", "A.LIS"},
		{"*", "*.LIS"},
		{"A;2", "A.LIS;2"},
		{"[X]A", "[X]A.LIS"},
		{"A.TXT", "A.TXT"},
		{"A.", "A."},
		{"WITHTYPE:", "WITHTYPE:"},
		{"WITHTYPE", "WITHTYPE"},
		{"NOTYPE:", "DUA1:[X]T.LIS;"},
		{"NOTYPE", "DUA1:[X]T.LIS;"},
	} {
		if got := s.DefaultTypeLocation(FileLocation{Name: c.name}, "LIS").Name; got != c.want {
			t.Errorf("DefaultTypeLocation(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

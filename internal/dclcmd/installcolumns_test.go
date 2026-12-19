package dclcmd

import (
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// TestInstallColumns holds INSTALL LIST's attribute columns to the lines
// VMS 7.1 showed: an ordinary shareable image (testdata/legacy72), and
// DISMNTSHR, installed protected and /NOPURGE (testdata/mnt193's A01).
func TestInstallColumns(t *testing.T) {
	t.Parallel()

	cases := []struct {
		attributes []string
		want       string
	}{
		{[]string{"OPEN", "HEADER_RESIDENT", "SHARED"}, "Open Hdr Shar          Lnkbl "},
		{[]string{"OPEN", "HEADER_RESIDENT", "SHARED", "PROTECTED"}, "Open Hdr Shar     Prot Lnkbl "},
		{[]string{"OPEN", "HEADER_RESIDENT", "SHARED", "PROTECTED", "NOPURGE"}, "Open Hdr Shar     Prot Lnkbl                Nopurg "},
	}

	for _, c := range cases {
		kf := corevms.KnownFile{Attributes: map[string]bool{}, Linkable: true}
		for _, a := range c.attributes {
			kf.Attributes[a] = true
		}

		if got := installColumns(kf); got != c.want {
			t.Errorf("%v: %q, want %q", c.attributes, got, c.want)
		}
	}
}

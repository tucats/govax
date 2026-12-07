package corevms

import "testing"

// TestStatusImage: the status line's image column, as the opr150 probe's
// C03 shows it: the file name in nine columns, cut to nine, and DCL's
// when no image runs.
func TestStatusImage(t *testing.T) {
	for spec, want := range map[string]string{
		"":                     "  (DCL)  ",
		"DUA1:[000000]S.EXE;1": "S        ",
		"_DUA1:[A.B.][C]SPINNINGFORAVERYLONGTIME.EXE;3": "SPINNINGF",
		"/home/me/prog.exe":                             "PROG     ",
		"SYS$SYSTEM:LOGINOUT.EXE":                       "LOGINOUT ",
	} {
		if got := statusImage(spec); got != want {
			t.Errorf("statusImage(%q) = %q, want %q", spec, got, want)
		}
	}
}

// TestStatusCPU: the status line's CPU time, hh:mm:ss.cc, from VMS time
// units of 100 ns.
func TestStatusCPU(t *testing.T) {
	for units, want := range map[uint64]string{
		0:                        "00:00:00.00",
		300_000:                  "00:00:00.03",
		(3600 + 61) * 10_000_000: "01:01:01.00",
	} {
		if got := statusCPU(units); got != want {
			t.Errorf("statusCPU(%d) = %q, want %q", units, got, want)
		}
	}
}

package multitest_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// dateMasks applies an oracle's masks, in order.
func dateMasks(masks []struct {
	re   *regexp.Regexp
	with string
}) func(string) string {
	return func(s string) string {
		for _, m := range masks {
			s = m.re.ReplaceAllString(s, m.with)
		}

		return s
	}
}

// TestDateMasks: an oracle's mask of a date reads a one-digit day, which
// VMS pads with a blank (" 1-JAN-2027"), as it reads a day of two digits,
// in any month and year, so that the oracle passes whatever day it runs.
// A day left without its blank still shows, since VMS never writes one
// so in these displays.
func TestDateMasks(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		line string // VMS's line, with %s for the date
		mask func(string) string
	}{
		{"edt166 DUMP", "Dump of file DUA1:[EDT]A.TXT;1 on %s 17:30:11.50", edt166Normalize},
		{"edt166 DATE", "\n %s 21:12:13 Alpha line one", edt166Normalize},
		{"xch178", "Dump of file DUA1:[XCH]TYPEME.TXT;1 on %s 17:30:11.50", xch178Normalize},
		{"fil211", "Dump of file DUA1:[FIL211C]F211CD.DIR;1 on %s 10:17:00.12", func(s string) string {
			return fil211Normalize("D11", []string{s})[0]
		}},
		{"dcl211", "  CDT >%s 10:17:00.12<", func(s string) string {
			return dcl211Time.ReplaceAllLiteralString(s, "<time>")
		}},
		{"dcl211b", "Directory of OBJECT library DUA1:[DCL211B]D211B.OLB;1 on %s 10:17:00", func(s string) string {
			return dcl211bMinute.ReplaceAllLiteralString(s, "<time>")
		}},
		{"pwd211", "Pwdlifetime:           (none)    Pwdchange:  %s 14:14", func(s string) string {
			return pwd211Date.ReplaceAllString(s, "DATE")
		}},
		{"opa185", "  H185         logged out at %s 10:17:00.12", func(s string) string {
			return opa185Normalize(s, "SIMVAX")
		}},
		{"bck196", "Date:              %s 10:17:00.12", dateMasks(bck196Masks)},
		{"bck201", "[BCK201]TP197T.TXT;1                                        1  %s 21:12", dateMasks(bck201Masks)},
		{"dev192", "%%%%%%%%%%%%%%%%%%%%%%  OPCOM  %s 10:17:00.12  %%%%%%%%%%%%%%%%%%%%%%", dateMasks(dev192Masks)},
		{"drv198", "  %s 10:17:00", dateMasks(drv198Masks)},
		{"mnt191", "%%%%%%%%%%%%%%%%%%%%%%  OPCOM  %s 10:17:00.12  %%%%%%%%%%%%%%%%%%%%%%", dateMasks(mnt191Masks)},
		{"quo212", "%s 10:17:00.12   User: SYSTEM", dateMasks(quo212Rules)},
		{"vol194", "  %s 10:17:00", dateMasks(vol194Masks)},
		{"what159", "         Submitted %s 15:27:46.91 /KEEP /NOLOG /NOPRINT /PRIORITY=100", func(s string) string {
			return strings.Join(round3Lines(t, "\n$ PROCESSES:\n"+s+"\n$ PUT_BACK:\n"), "\n")
		}},
	} {
		want := c.mask(fmt.Sprintf(c.line, "22-DEC-2026"))
		if strings.Contains(want, "DEC") {
			t.Errorf("%s: the date isn't masked: %q", c.name, want)
		}

		for _, date := range []string{" 1-JAN-2027", " 9-DEC-2026", "10-FEB-2027", "31-MAR-2031"} {
			if got := c.mask(fmt.Sprintf(c.line, date)); got != want {
				t.Errorf("%s: %q reads as %q, want %q", c.name, date, got, want)
			}
		}

		if got := c.mask(fmt.Sprintf(c.line, "1-JAN-2027")); got == want {
			t.Errorf("%s: a one-digit day without its blank reads as VMS's: %q", c.name, got)
		}
	}
}

package dclcmd_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
)

// TestIntrusionLayout holds SHOW INTRUSION's lines to every record VMS
// 7.1 showed in the probes' captures (testdata/fit184's I01 and I03,
// testdata/web180's and web180b's), each made again from its fields:
// the class, the type, the count, the expiration, and the source. The
// /OLD records, padded with NULs, are left out.
func TestIntrusionLayout(t *testing.T) {
	t.Parallel()

	record := regexp.MustCompile(`(?m)^\| (   (TERMINAL|TERM_USER|NETWORK|USERNAME) +(SUSPECT|INTRUDER) +(\d+)   ([ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d)  (\S+))$`)
	heading := "| <CR>Intrusion       Type       Count        Expiration         Source\n" +
		"| --------------  ---------  -----  -----------------------  --------------------\n"

	seen := 0

	for _, name := range []string{
		"../../testdata/fit184/vax/fit184.capture",
		"../../testdata/web180/vax/web180.capture",
		"../../testdata/web180b/vax/web180b.capture",
	} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		text := string(data)

		if !strings.Contains(text, heading) {
			t.Errorf("%s: no heading as govax writes it", name)
		}

		for _, m := range record.FindAllStringSubmatch(text, -1) {
			expires, err := time.ParseInLocation("_2-Jan-2006 15:04:05.00", m[5], time.Local)
			if err != nil {
				t.Fatal(err)
			}

			count, _ := strconv.Atoi(m[4])
			r := corevms.Intrusion{Class: m[2], Intruder: m[3] == "INTRUDER", Count: count, Expires: expires, Source: m[6]}

			if got := dclcmd.IntrusionLine(r); got != m[1] {
				t.Errorf("%s:\n got %q\nwant %q", name, got, m[1])
			}

			seen++
		}
	}

	if seen < 10 {
		t.Errorf("%d records in the captures, want 10 or more", seen)
	}
}

package anldisk

import (
	"fmt"
	"strings"

	"github.com/tucats/ods2/vmstime"
)

// listNameWidth is how wide /LIST's name column is: the owner starts in
// column 111, after the FID's 20 characters, two spaces, and the name
// padded to this width (VMS 7.1's listing, testdata/vms88/vax/disk.lis).
const listNameWidth = 88

// Listing is /LIST's text: the index file's headers in use, one line each,
// under a title naming where the listing goes (on, VMS 7.1 named the list
// file as the command gave it: "Listing of index file on DISK.LIS", and
// left it empty for /LIST with no file, the terminal; the Phase 163
// probe, V0D) and the time it was made:
//
//	Listing of index file on DISK.LIS
//	 4-NOV-2026 14:07:24.81
//
//	(00000001,00001,001)  INDEXF.SYS;1                ...         [1,4]
//
// Each line is the header's FID in decimal (number, sequence, RVN), its
// name, and its owner's UIC; an extension header's line ends with
// "extension" and its place in the chain. Every line ends with a new line.
func (r *Report) Listing(on string, at vmstime.VMSTime) string {
	return ListingTitle(on, at) + r.ListingRows()
}

// ListingTitle is the start of /LIST's text: its title, the time, and a
// blank line. At the terminal VMS 7.1 wrote it before the run's messages,
// and the rows after them (the Phase 163 probe, V0D).
func ListingTitle(on string, at vmstime.VMSTime) string {
	return fmt.Sprintf("Listing of index file on %s\n%s\n\n", on, ascTime(at))
}

// ListingRows is /LIST's rows, a header's line each (see Listing).
func (r *Report) ListingRows() string {
	var b strings.Builder

	for _, f := range r.Files {
		rvn := f.Fid.Rvn
		if rvn == 0 {
			rvn = 1
		}

		fmt.Fprintf(&b, "(%08d,%05d,%03d)  %-*s%s", f.Fid.Number(), f.Fid.Seq, rvn,
			listNameWidth, f.Name, uicText(f.Owner.Group, f.Owner.Member))

		if f.Segment != 0 {
			fmt.Fprintf(&b, "  extension %d", f.Segment)
		}

		b.WriteString("\n")
	}

	return b.String()
}

// uicText is a UIC as VMS writes one in numbers: "[1,4]", group and member
// in octal.
func uicText(group, member uint16) string {
	return fmt.Sprintf("[%o,%o]", group, member)
}

// Started is the line a run's messages begin with, and the blank line
// after it, as VMS 7.1 wrote them (testdata/backup69/vax/round2/run2.log):
//
//	Analyze/Disk_Structure for _SIMVAX$DUA1: started on 20-OCT-2026 19:22:28.00
//
// device is the device's full name, with its node. A run with /LIST has
// no such line, nor one with /NOOUTPUT (Phase 88's run; the Phase 163
// probe, V0C and V0D). A repair names itself: "Analyze/Disk_Structure/Repair
// for" (the probe, V0F).
func Started(device string, at vmstime.VMSTime, repair bool) string {
	what := "Analyze/Disk_Structure"
	if repair {
		what += "/Repair"
	}

	return fmt.Sprintf("%s for %s started on %s\n\n", what, device, ascTime(at))
}

// ascTime is a time as $ASCTIM writes it: a day before the 10th has a
// space, not a zero (" 4-NOV-2026 14:07:24.81").
func ascTime(at vmstime.VMSTime) string {
	when := at.String()
	if strings.HasPrefix(when, "0") {
		when = " " + when[1:]
	}

	return when
}

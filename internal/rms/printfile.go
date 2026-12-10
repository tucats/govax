package rms

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tucats/govax/internal/isam"
	"github.com/tucats/govax/internal/security"

	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// A file a print job prints (docs/planning/PHASE-161 - print queues.md,
// Decision 8 and subtask 11), read as VMS's print symbiont reads it: by
// its file ID, which the job has held since PRINT, so a file renamed or
// given a newer version since still prints as it was queued; as the job's
// owner, who must still be able to read it; each record with its
// carriage control, for the symbiont to lay out.

// PrintControl is how a file's records say how the paper moves: the
// file's record attributes' carriage control.
type PrintControl int

const (
	// PrintImplied is RAT=CR: each record a line.
	PrintImplied PrintControl = iota
	// PrintFortran is RAT=FTN: each record's first byte its control.
	PrintFortran
	// PrintPRN is RAT=PRN: a VFC file's two control bytes.
	PrintPRN
	// PrintNone is no carriage control at all.
	PrintNone
)

// PrintRecord is one record of a file to print: its data and, in a VFC
// file, its fixed control area's first two bytes (a print file's prefix
// and postfix).
type PrintRecord struct {
	Data         []byte
	Prefix, Post byte
	HasControl   bool
}

// PrintFile is a file to print: its records and what the symbiont's pages
// say of it.
type PrintFile struct {
	Control PrintControl
	Records []PrintRecord

	// Revised is its revision date; Blocks its blocks in use; Owner its
	// owner's UIC; Longest its longest record (FAT$W_RSIZE).
	Revised time.Time
	Blocks  int
	Owner   security.UIC
	Longest int

	// Organization is "sequential", "relative", or "indexed"; Format its
	// records' description, as a flag page says "The records are ...".
	Organization string
	Format       string
}

// ReadPrintFile reads the file with ID fid on the volume mounted on
// device, as the process with credentials creds, which the file must give
// R. A file that isn't there (deleted since it was queued) is
// ErrACPNoSuchFile, one it doesn't give R ErrNoPrivilege, a volume not
// mounted ErrACPNotMounted.
func (t *MountTable) ReadPrintFile(creds security.Credentials, device string, fid FileID) (*PrintFile, error) {
	vol, ok := t.Lookup(device)
	if !ok {
		return nil, ErrACPNotMounted
	}

	f, err := vol.OpenFID(fid.toOds2())
	if err != nil {
		return nil, ErrACPNoSuchFile
	}

	if !unchecked(creds) && !may(creds, vol, &f.Header, security.Read) {
		return nil, ErrNoPrivilege
	}

	ra := f.Header.RecordAttributes
	p := &PrintFile{
		Control:      printControl(ra.Attributes),
		Blocks:       int(f.UsedBlocks()),
		Owner:        security.NewUIC(uint32(f.Header.Owner.Group), uint32(f.Header.Owner.Member)),
		Longest:      int(ra.RecordSize),
		Organization: printOrganization(ra.Format.Organization()),
		Format:       recordsText(ra),
	}

	if id, err := f.Header.Ident(); err == nil {
		p.Revised = id.RevisionDate.Time()
	}

	records, err := printRecords(f)
	if err != nil {
		return nil, err
	}

	vfc := 0
	if ra.Format.Record() == ondisk.RecordFormatVFC {
		vfc = int(ra.VfcSize)
	}

	for _, rec := range records {
		r := PrintRecord{Data: rec}

		if vfc > 0 && len(rec) >= vfc {
			r.Data = rec[vfc:]
			r.HasControl = true

			if vfc >= 2 {
				r.Prefix, r.Post = rec[0], rec[1]
			}
		}

		p.Records = append(p.Records, r)
	}

	return p, nil
}

// printRecords are a file's records, whole: an indexed file's by its
// primary key, as TYPE gives them.
func printRecords(f *volume.File) ([][]byte, error) {
	if f.Header.RecordAttributes.Format.Organization() == ondisk.OrganizationIndexed {
		file, err := openIndexed(f, false)
		if err != nil {
			return nil, err
		}

		var (
			out    [][]byte
			failed error
		)

		err = file.Walk(0, func(e isam.Entry) bool {
			record, err := file.Record(e.RFA)
			if err == nil {
				out = append(out, record)
			}

			failed = err

			return err == nil
		})
		if err == nil {
			err = failed
		}

		return out, err
	}

	r, err := odsrms.NewReader(f)
	if err != nil {
		return nil, err
	}

	var out [][]byte

	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		out = append(out, rec)
	}
}

// printControl is the carriage control the record attributes give.
func printControl(attributes uint8) PrintControl {
	switch {
	case attributes&ondisk.AttrPrintCC != 0:
		return PrintPRN
	case attributes&ondisk.AttrFortranCC != 0:
		return PrintFortran
	case attributes&ondisk.AttrImpliedCC != 0:
		return PrintImplied
	}

	return PrintNone
}

// printOrganization is an organization as a flag page names it.
func printOrganization(o ondisk.Organization) string {
	switch o {
	case ondisk.OrganizationRelative:
		return "relative"
	case ondisk.OrganizationIndexed:
		return "indexed"
	}

	return "sequential"
}

// recordsText describes a file's records as a flag page does: VMS 7.1's
// words for a VFC print file, "variable length with a fixed control size
// of 2 bytes and print file (PRN) carriage control" (testdata/prt161);
// the rest in the same words, govax's (unconfirmed).
func recordsText(ra ondisk.RecAttr) string {
	var b strings.Builder

	switch ra.Format.Record() {
	case ondisk.RecordFormatFixed:
		b.WriteString("fixed length")
	case ondisk.RecordFormatVariable:
		b.WriteString("variable length")
	case ondisk.RecordFormatVFC:
		fmt.Fprintf(&b, "variable length with a fixed control size of %d bytes", ra.VfcSize)
	case ondisk.RecordFormatStreamCRLF:
		b.WriteString("stream")
	case ondisk.RecordFormatStreamLF:
		b.WriteString("stream_LF")
	case ondisk.RecordFormatStreamCR:
		b.WriteString("stream_CR")
	default:
		b.WriteString("undefined")
	}

	join := " with "
	if ra.Format.Record() == ondisk.RecordFormatVFC {
		join = " and "
	}

	switch printControl(ra.Attributes) {
	case PrintPRN:
		b.WriteString(join + "print file (PRN) carriage control")
	case PrintFortran:
		b.WriteString(join + "FORTRAN carriage control")
	case PrintImplied:
		b.WriteString(join + "implied (CR) carriage control")
	default:
		b.WriteString(join + "no carriage control")
	}

	return b.String()
}

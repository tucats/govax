package dclcmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// DUMP (Phase 51): a file's contents in hexadecimal, as VMS's DUMP
// shows them, a virtual block at a time (/BLOCK, the default) or a record
// at a time (/RECORD), laid out as VMS 7.3's DUMP laid them out
// (testdata/dcl50's rounds 4 and 6), after a line holding a form feed:
//
//	Dump of file DUA1:[000000]PROBE50AV.DAT;1 on 12-OCT-2026 04:36:20.27
//	File ID (36,1,0)   End of file block 1 / Allocated 3
//
//	Virtual block number 1 (00000001), 512 (0200) bytes
//
//	 00000000 00000000 FFFF0068 67666564 8D010007 8D010002 00636261 8D010005 ....abc.........defgh........... 000000
//
// Each line is 32 bytes: as longwords in hexadecimal, the highest first
// (so each reads as a number), then the bytes as text, lowest first, a
// "." for one that isn't printable (printable are ASCII's graphic characters
// and the DEC Multinational set's, %XA1 to %XFE, as VMS 7.1's DUMP shows
// them: Phase 117's F03D), then the line's offset. A record's
// last line has only its bytes, the hexadecimal right-aligned and the
// text padded with ".":
//
//	Record number 1 (00000001), 15 (000F) bytes, RFA(0001,0000,0000)
//
//	                                       313220 646E6120 37203A74 73726966 first: 7 and 21................. 000000
//
// A file on the host has no blocks or records to show, and a device
// isn't dumped (unconfirmed against VMS: the default range, every block
// up to the end-of-file block, and the blank line between blocks).

// dumpLineBytes is how many bytes each line shows.
const dumpLineBytes = 32

// DumpRange is /BLOCK's or /RECORD's (START=n, END=n, COUNT=n): the
// first block or record to show (from 1), and the last, 0 for the end.
type DumpRange struct {
	Start, End uint32
}

// ParseDumpRange reads /BLOCK's or /RECORD's value: "", or keywords
// START=n, END=n, and COUNT=n, separated by commas, in parentheses or
// not. COUNT=n ends the range n after its start. A keyword it doesn't
// have is CLI_IVKEYW, a value that isn't a number CLI_IVVALU.
func ParseDumpRange(value string) (DumpRange, error) {
	r := DumpRange{Start: 1}

	var count uint32

	for _, item := range strings.Split(strings.Trim(strings.TrimSpace(value), "()"), ",") {
		item = strings.ToUpper(strings.TrimSpace(item))
		if item == "" || item == "ALL" {
			continue
		}

		// VMS's form is START:n; "=" is taken too.
		key, text, found := strings.Cut(item, ":")
		if !found {
			key, text, _ = strings.Cut(item, "=")
		}

		n, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32)
		if err != nil {
			return r, vmserrors.NewSegment(vmserrors.CLI_IVVALU, text)
		}

		switch strings.TrimSpace(key) {
		case "START":
			r.Start = max(uint32(n), 1)
		case "END":
			r.End = uint32(n)
		case "COUNT":
			count = uint32(n)
		default:
			return r, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
		}
	}

	if count > 0 {
		r.End = r.Start + count - 1
	}

	return r, nil
}

// dumpOpenIn is the status VMS 7.1's DUMP left after its OPENIN, for a
// file, a directory, and a device that weren't there alike: a message
// of DUMP's own facility (205), not the shared OPENIN (testdata/
// msg157's F08). That a protection failure leaves it too is govax's
// reading (unconfirmed).
const dumpOpenIn = 0x00CD810A

// dumpOpenFailure is DUMP's OPENIN for fe, a file it couldn't open.
func dumpOpenFailure(fe *rms.DCLFileError) error {
	text := "DUMP-E-OPENIN, error opening " + fe.Name + " as input\n" + StatusLines(fe.Status, fe.STV)

	return vmserrors.ConditionError{Status: dumpOpenIn | stsInhibitMsg, Text: text}
}

// dumpOpenOut is DUMP's OPENOUT, as VMS 7.1 left it (%X10CD8112:
// testdata/msg157, O19), its own message, not the shared one.
const dumpOpenOut = 0x00CD8112

// Dump shows the file spec names, a block at a time, or a record at a
// time with records, over the range span (see this file's opening
// comment). output, when not nil, is /OUTPUT's file: the dump goes there,
// its name by default the file's with the type .DMP (the DCL Dictionary),
// "" for /OUTPUT with no file.
func (c *Context) Dump(spec string, records bool, span DumpRange, output *string) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A device with no volume is DUMP's OPENIN over RMS$_DEV (RMS$_DNR),
	// as a file not found is (testdata/msg157's F08).
	loc, err := c.ContainerSession.Side(spec, false) // only a volume file is dumped
	if notMounted := (*rms.NotMountedError)(nil); errors.As(err, &notMounted) {
		return dumpOpenFailure(c.ContainerSession.NotFound(spec))
	}

	if err != nil {
		return FileFailure(err, spec)
	}

	// DUMP shows a volume's file alone: a host name is OPENIN over
	// RMS$_FNF (RMS$_DNF) for a file that isn't there, SS$_UNSUPPORTED
	// for one that is (govax's choice, as DIRECTORY's), the path in
	// quotes.
	if loc.Host {
		cond := rms.FileCondition{Name: rms.QuoteHost(loc.Name), Status: ssUnsupported}
		if _, serr := c.ContainerSession.HostStat(loc.Name); serr != nil {
			cond = c.hostFileCondition(serr, loc.Name, false)
		}

		return dumpOpenFailure(&rms.DCLFileError{Name: cond.Name, Status: cond.Status, STV: cond.STV})
	}

	file, err := c.ContainerSession.OpenDump(spec)
	if err != nil {
		var fe *rms.DCLFileError
		if errors.As(err, &fe) {
			return dumpOpenFailure(fe)
		}

		return FileFailure(err, spec)
	}

	// /OUTPUT's file is made once the file to dump is open; one that
	// can't be is DUMP-E-OPENOUT (testdata/msg157, O19). The dump is
	// written to it at the end.
	if output != nil {
		var dump strings.Builder

		saved := c.Out
		c.Out = &dump

		err := c.dumpFile(file, records, span)

		c.Out = saved

		if err != nil {
			return err
		}

		return c.writeDump(*output, file.Name, dump.String())
	}

	return c.dumpFile(file, records, span)
}

// dumpFile writes file's dump: its heading, then its blocks or records
// in span.
func (c *Context) dumpFile(file *rms.DumpFile, records bool, span DumpRange) error {
	now, _ := corevms.FormatTime(c.now(), false)

	c.Printf("\f\nDump of file %s on %s\n", file.Name, now)
	c.Printf("File ID %s   End of file block %d / Allocated %d\n", file.FID, file.EndBlock, file.Allocated)

	if records {
		return c.dumpRecords(file, span)
	}

	return c.dumpBlocks(file, span)
}

// writeDump writes text, a dump of the file dumped, to /OUTPUT's file,
// name, its name and type by default the dumped file's name and .DMP. A
// file that can't be made is DUMP-E-OPENOUT over RMS's condition, the
// name expanded (testdata/msg157, O19):
//
//	%DUMP-E-OPENOUT, error opening DUA1:[MSG157.NOSUCHDIR]Y.DMP; as output
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
func (c *Context) writeDump(name, dumped, text string) error {
	s := c.ContainerSession

	dna := rms.NameType(dumped)
	if i := strings.LastIndexByte(dna, '.'); i >= 0 {
		dna = dna[:i]
	}

	dna += ".DMP"

	spec := name
	if parsed, _, err := s.Parse(name, dna, "", true, false); err == nil {
		spec = parsed.String()
	}

	failure := func(err error) error {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return lnmErr
		}

		cond := s.Condition(err, name, dna, true)

		return vmserrors.ConditionError{
			Status: dumpOpenOut | stsInhibitMsg,
			Text:   "DUMP-E-OPENOUT, error opening " + cond.Name + " as output\n" + conditionLines(cond),
		}
	}

	out, err := s.LocateOutput(spec, false)
	if err != nil {
		return failure(err)
	}

	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")

	records := make([][]byte, len(lines))
	for i, l := range lines {
		records[i] = []byte(l)
	}

	if _, err := s.CreateRecordFile(out, rms.TextRecords, records); err != nil {
		return failure(err)
	}

	return nil
}

// now is the system time, in VMS's format.
func (c *Context) now() uint64 {
	if c.RTL != nil && c.RTL.Clock != nil {
		return c.RTL.Clock()
	}

	return 0
}

// dumpBlocks shows the file's virtual blocks in span, up to its
// end-of-file block when span has no end, each after a blank line.
func (c *Context) dumpBlocks(file *rms.DumpFile, span DumpRange) error {
	last := span.End
	if last == 0 {
		last = file.EndBlock
	}

	for vbn := span.Start; vbn <= last && vbn <= file.Allocated; vbn++ {
		c.recordYield(int(vbn - span.Start))

		block, err := file.Block(vbn)
		if err != nil {
			return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, file.Name)
		}

		c.Printf("\nVirtual block number %d (%08X), %d (%04X) bytes\n\n", vbn, vbn, len(block), len(block))
		c.dumpBytes(block)
	}

	return nil
}

// dumpRecords shows the file's records in span, each after a blank line.
func (c *Context) dumpRecords(file *rms.DumpFile, span DumpRange) error {
	records, err := file.Records()
	if err != nil {
		return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, file.Name)
	}

	for i, rec := range records {
		n := uint32(i + 1)
		if n < span.Start || (span.End != 0 && n > span.End) {
			continue
		}

		c.recordYield(i)

		bytesWord := "bytes"
		if len(rec.Data) == 1 {
			bytesWord = "byte" // VMS 7.1's (testdata/idx88's round 3, C83C)
		}

		c.Printf("\nRecord number %d (%08X), %d (%04X) %s, RFA(%04X,%04X,%04X)\n\n",
			n, n, len(rec.Data), len(rec.Data), bytesWord, rec.VBN&0xFFFF, rec.VBN>>16, rec.Offset)
		c.dumpBytes(rec.Data)
	}

	return nil
}

// dumpBytes shows data, dumpLineBytes to a line (see this file's opening
// comment).
func (c *Context) dumpBytes(data []byte) {
	for off := 0; off < len(data); off += dumpLineBytes {
		c.Printf("%s\n", dumpLine(data[off:min(off+dumpLineBytes, len(data))], off))
	}
}

// dumpLine is one line of a dump: line's bytes, at offset off.
func dumpLine(line []byte, off int) string {
	var hex strings.Builder

	for start := (len(line) - 1) / 4 * 4; start >= 0; start -= 4 {
		hex.WriteString(" ")

		for i := min(start+4, len(line)) - 1; i >= start; i-- {
			fmt.Fprintf(&hex, "%02X", line[i])
		}
	}

	text := make([]byte, dumpLineBytes)
	for i := range text {
		text[i] = '.'

		if i < len(line) && dumpPrintable(line[i]) {
			text[i] = line[i]
		}
	}

	return fmt.Sprintf("%*s %s %06X", dumpLineBytes/4*9, hex.String(), text, off)
}

// dumpPrintable says whether DUMP shows a byte as itself: an ASCII graphic
// character or blank, or a DEC Multinational graphic character (%XA1 to
// %XFE); control characters, DEL, %X80 to %XA0, and %XFF are ".".
func dumpPrintable(b byte) bool {
	return (b >= ' ' && b < 0x7F) || (b >= 0xA1 && b <= 0xFE)
}

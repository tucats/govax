package dclcmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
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
// Each line is 32 bytes (16 in the 80-column form, below): as longwords
// in hexadecimal, the highest first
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
// The 80-column form (/WIDTH=80, and the default when SYS$OUTPUT is a
// terminal narrower than 132 columns) shows 16 bytes a line, as VMS 7.1's
// DUMP did at an 80-column terminal (testdata/xch178's X01, edt166's N01):
//
//	 48435820 2D205458 542E454D 45505954 TYPEME.TXT - XCH 000000
//
// A dump is laid out in pages of 60 lines, each starting with the form
// feed and the two heading lines, the time the same on each. A record's
// lines (a blank line, its line, a blank line, and its bytes) that don't
// fit in what is left of a page start the next one, as VMS 7.1's did at
// a terminal of 24 lines and of 0 (xch178's X01, 58 lines on the first
// page; testdata/ana163's DUMP/RECORD, 60 and 58). A record too long for
// a page of its own goes on over the next ones (govax's choice: no probe
// dumped one).
//
// A block has a page of its own, whatever would fit. At 132 columns a
// block is 19 lines, three of which a page of 60 would hold, and VMS
// 7.1 began a page for each (testdata/fil211b's D cases, a directory
// file of four and six blocks).
//
// A file on the host has no blocks or records to show, and a device
// isn't dumped (unconfirmed against VMS: the default range, every block
// up to the end-of-file block, and the blank line between blocks).

// dumpWideBytes and dumpNarrowBytes are how many bytes each line shows in
// the 132-column and the 80-column forms.
const (
	dumpWideBytes   = 32
	dumpNarrowBytes = 16
)

// dumpPageLines is how many lines a page of a dump holds, its two heading
// lines among them (the form feed's line not counted).
const dumpPageLines = 60

// DumpOptions are DUMP's qualifiers.
type DumpOptions struct {
	// Records is /RECORD: the file's records, not its blocks.
	Records bool

	// Span is /BLOCKS's or /RECORD's range.
	Span DumpRange

	// Output, when not nil, is /OUTPUT's file: the dump goes there, its
	// name by default the file's with the type .DMP (the DCL Dictionary),
	// "" for /OUTPUT with no file.
	Output *string

	// Width is /WIDTH, 80 or 132, 0 when not given: then 80 when
	// SYS$OUTPUT is a terminal narrower than 132 columns, else 132.
	Width int

	// Header is /HEADER: the file's header first, interpreted
	// (dumpheader.go), or with NoFormatted (/NOFORMATTED) in
	// hexadecimal. FileHeader is /FILE_HEADER: each block that is a
	// valid file header shown interpreted.
	Header, NoFormatted, FileHeader bool
}

// dumpPager writes a dump's lines in pages (this file's opening
// comment): bytes is how many bytes a line shows, heading the two heading
// lines, and lines how many lines the page holds so far.
type dumpPager struct {
	c       *Context
	bytes   int
	heading string
	lines   int
}

// page starts a new page: the form feed, then the heading.
func (p *dumpPager) page() {
	p.c.Printf("\f\n%s", p.heading)
	p.lines = 2
}

// fit starts a new page if n more lines won't fit on this one, unless it
// holds only its heading.
func (p *dumpPager) fit(n int) {
	if p.lines > 2 && p.lines+n > dumpPageLines {
		p.page()
	}
}

// line writes one line, on a new page if this one is full.
func (p *dumpPager) line(text string) {
	if p.lines >= dumpPageLines {
		p.page()
	}

	p.c.Printf("%s\n", text)
	p.lines++
}

// block writes a block's lines on a page of its own (this file's opening
// comment): the first block shares the page that the dump began.
func (p *dumpPager) block(title string, data []byte) {
	if p.lines > 2 {
		p.page()
	}

	p.item(title, data)
}

// item writes a record's or block's lines: a blank line, its title, a
// blank line, and data's bytes.
func (p *dumpPager) item(title string, data []byte) {
	rows := (len(data) + p.bytes - 1) / p.bytes
	p.fit(3 + rows)

	p.line("")
	p.line(title)
	p.line("")

	for off := 0; off < len(data); off += p.bytes {
		p.line(dumpLine(data[off:min(off+p.bytes, len(data))], off, p.bytes))
	}
}

// DumpRange is /BLOCK's or /RECORD's (START=n, END=n, COUNT=n): the
// first block or record to show (from 1), and the last, 0 for the end.
type DumpRange struct {
	Start, End uint32

	// None is COUNT:0, no blocks at all: DUMP/HEADER/BLOCKS=COUNT:0
	// shows the header alone.
	None bool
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
			r.None = n == 0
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

// DumpList is DUMP of a list of file specifications: each element's
// files in turn, an element taking the device, directory, name, and type
// that the one before it leaves out, as VMS's commands read a list. An
// element that can't be dumped is told of and the list goes on; the
// command's status is the last failure's.
func (c *Context) DumpList(specs []string, opts DumpOptions) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	if opts.Width != 0 && opts.Width != 80 && opts.Width != 132 {
		return vmserrors.NewSegment(vmserrors.CLI_IVVALU, strconv.Itoa(opts.Width))
	}

	if len(specs) > 1 {
		specs = c.ContainerSession.ListElements(specs)
	}

	// /OUTPUT's file takes every file's dump, and is made once the first
	// file to dump is open; one that can't be is DUMP-E-OPENOUT
	// (testdata/msg157, O19). The dump is written to it at the end, its
	// name by default the first file's with the type DMP.
	var (
		dump  strings.Builder
		first string
		shown error
	)

	width := c.dumpOutputWidth()
	messages := c.Out

	if opts.Output != nil {
		c.Out = &dump
		width = 132

		defer func() { c.Out = messages }()
	}

	for i, spec := range specs {
		err := c.dumpSpec(spec, opts, width, &first)
		if err == nil {
			continue
		}

		if i == len(specs)-1 {
			shown = err

			break
		}

		// The message goes where DUMP's messages go, not into /OUTPUT's
		// file.
		if !vmserrors.MessageInhibited(err) {
			fmt.Fprintf(messages, "%%%s\n", err.Error())
		}

		shown = vmserrors.InhibitMessage(err)
	}

	if opts.Output != nil && first != "" {
		if err := c.writeDump(*opts.Output, first, dump.String()); err != nil {
			return err
		}
	}

	return shown
}

// Dump shows the files spec names, as opts say (see this file's opening
// comment).
func (c *Context) Dump(spec string, opts DumpOptions) error {
	return c.DumpList([]string{spec}, opts)
}

// dumpSpec dumps the files that one specification names, in the form for
// width, and leaves the first file's name in first when it is empty.
func (c *Context) dumpSpec(spec string, opts DumpOptions, width int, first *string) error {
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

	err = c.ContainerSession.EachDump(spec, func(file *rms.DumpFile) error {
		if *first == "" {
			*first = file.Name
		}

		return c.dumpFile(file, opts, width)
	})

	var fe *rms.DCLFileError
	if errors.As(err, &fe) {
		return dumpOpenFailure(fe)
	}

	if err != nil {
		return FileFailure(err, spec)
	}

	return nil
}

// dumpOutputWidth is the width DUMP's output goes to by default: 80 when
// SYS$OUTPUT is a terminal narrower than 132 columns, otherwise 132 (a
// file, a batch job's log; testdata/dcl50's logs show the 132-column
// form).
func (c *Context) dumpOutputWidth() int {
	if c.RTL == nil {
		return 132
	}

	if s, st := c.RTL.TerminalSettings("SYS$OUTPUT"); st == 0 && s.Width < 132 {
		return 80
	}

	return 132
}

// dumpFile writes file's dump: its heading, then its blocks or records
// in opts' span, in the form for opts' width, or for width when opts
// gives none.
func (c *Context) dumpFile(file *rms.DumpFile, opts DumpOptions, width int) error {
	now, _ := corevms.FormatTime(c.now(), false)

	if opts.Width != 0 {
		width = opts.Width
	}

	p := &dumpPager{c: c, bytes: dumpWideBytes}
	if width < 132 {
		p.bytes = dumpNarrowBytes
	}

	p.heading = fmt.Sprintf("Dump of file %s on %s\nFile ID %s   End of file block %d / Allocated %d\n",
		file.Name, now, file.FID, file.EndBlock, file.Allocated)
	p.page()

	if opts.Header {
		c.dumpHeader(file.HeaderBlock(), opts.NoFormatted, p)
	}

	if opts.Records {
		return c.dumpRecords(file, opts.Span, p)
	}

	if opts.Span.None {
		return nil
	}

	return c.dumpBlocks(file, opts.Span, opts.FileHeader, p)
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

// now is the system time, in VMS's format, or 0 with no process to ask.
func (c *Context) now() uint64 {
	if c.RTL != nil && c.RTL.Clock != nil {
		return c.RTL.Clock()
	}

	return 0
}

// systemNow is the system time, in VMS's format: the date VMS gives what a
// command writes (a revision, a save set's, a library's), which a SET TIME
// or a test's clock sets apart from the host's. With no process to ask,
// it is the host's time.
func (c *Context) systemNow() uint64 {
	if now := c.now(); now != 0 {
		return now
	}

	return vmsdef.Time(time.Now())
}

// dumpBlocks shows the file's virtual blocks in span, up to its
// end-of-file block when span has no end, each after a blank line.
func (c *Context) dumpBlocks(file *rms.DumpFile, span DumpRange, headers bool, p *dumpPager) error {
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

		title := fmt.Sprintf("Virtual block number %d (%08X), %d (%04X) bytes", vbn, vbn, len(block), len(block))

		if headers && validHeader(block) {
			p.line("")
			p.line(title)
			c.dumpHeader(block, false, p)

			continue
		}

		p.block(title, block)
	}

	return nil
}

// dumpRecords shows the file's records in span, each after a blank line.
func (c *Context) dumpRecords(file *rms.DumpFile, span DumpRange, p *dumpPager) error {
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

		p.item(fmt.Sprintf("Record number %d (%08X), %d (%04X) %s, RFA(%04X,%04X,%04X)",
			n, n, len(rec.Data), len(rec.Data), bytesWord, rec.VBN&0xFFFF, rec.VBN>>16, rec.Offset), rec.Data)
	}

	return nil
}

// dumpLine is one line of a dump showing perLine bytes: line's bytes, at
// offset off.
func dumpLine(line []byte, off, perLine int) string {
	var hex strings.Builder

	for start := (len(line) - 1) / 4 * 4; start >= 0; start -= 4 {
		hex.WriteString(" ")

		for i := min(start+4, len(line)) - 1; i >= start; i-- {
			fmt.Fprintf(&hex, "%02X", line[i])
		}
	}

	text := make([]byte, perLine)
	for i := range text {
		text[i] = '.'

		if i < len(line) && dumpPrintable(line[i]) {
			text[i] = line[i]
		}
	}

	return fmt.Sprintf("%*s %s %06X", perLine/4*9, hex.String(), text, off)
}

// dumpPrintable says whether DUMP shows a byte as itself: an ASCII graphic
// character or blank, or a DEC Multinational graphic character (%XA1 to
// %XFE); control characters, DEL, %X80 to %XA0, and %XFF are ".".
func dumpPrintable(b byte) bool {
	return (b >= ' ' && b < 0x7F) || (b >= 0xA1 && b <= 0xFE)
}

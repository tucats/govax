package asm

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file lays out a MACRO listing's closing pages, which follow the
// source pages (listpage.go), as real VAX MACRO lays them out
// (docs/planning/PHASE-29 - MACRO 32 listings.md, subtask 4):
//
//   - the symbol table, on a page of its own: each symbol the module
//     defined or referred to, in name order, with its value and
//     attributes;
//   - the psect synopsis: each psect's size, number, and attributes;
//   - the cross reference, if one was asked for (xref.go);
//   - the performance indicators: the time each phase of the assembly
//     took, and how many source lines and object records there were;
//   - the macro library statistics: how many macros each library
//     defined;
//   - the summary of errors and warnings, and the command line.
//
// The closing pages go on from page to page as the source pages do. A
// page's second heading line names the section the page starts in:
// "Symbol table", "Psect synopsis", or, from the performance indicators
// on, "VAX-11 Macro Run Statistics".
//
// Real MACRO's statistics also measure its own memory use: the page
// faults in each phase, its working set limit, the virtual memory its
// intermediate code, symbol table, and macros took. govax has no such
// figures, and leaves them out rather than showing a made-up value
// (the phase's Decision 2).

// The second heading line's name for each part of the closing pages.
const (
	labelSymbols    = "Symbol table"
	labelSynopsis   = "Psect synopsis"
	labelStatistics = "VAX-11 Macro Run Statistics"
)

// PhaseTime is how long a phase of an assembly took: the process's CPU
// time and the elapsed (wall clock) time.
type PhaseTime struct {
	CPU, Elapsed time.Duration
}

// add returns the sum of t and u.
func (t PhaseTime) add(u PhaseTime) PhaseTime {
	return PhaseTime{CPU: t.CPU + u.CPU, Elapsed: t.Elapsed + u.Elapsed}
}

// PhaseStart is the moment a phase began, for measuring it.
type PhaseStart struct {
	cpu  time.Duration
	wall time.Time
}

// StartPhase marks the start of a phase.
func StartPhase() PhaseStart {
	return PhaseStart{cpu: processCPU(), wall: time.Now()}
}

// Elapsed returns the time since s.
func (s PhaseStart) Elapsed() PhaseTime {
	return PhaseTime{CPU: processCPU() - s.cpu, Elapsed: time.Since(s.wall)}
}

// The phases of an assembly the performance indicators list, in their
// order. The assembler measures all but the first two, which happen
// before it's called (see ListingOptions).
const (
	phaseInitialization = iota
	phaseCommand
	phasePass1
	phaseSymbolSort
	phasePass2
	phaseSymbolOutput
	phaseSynopsisOutput
	phaseCrossReference
	phaseCount
)

// phaseNames are the phases' names in the performance indicators.
var phaseNames = [phaseCount]string{
	"Initialization",
	"Command processing",
	"Pass 1",
	"Symbol table sort",
	"Pass 2",
	"Symbol table output",
	"Psect synopsis output",
	"Cross-reference output",
}

// closingPages appends the closing pages to p.
func (a *Assembler) closingPages(p *listPager, opts ListingOptions) {
	a.phases[phaseInitialization] = opts.Initialization
	a.phases[phaseCommand] = opts.CommandProcessing

	// The symbol table always starts a page of its own.
	p.label = labelSymbols
	p.breakPage()

	phase := StartPhase()
	symbols, width := a.listedSymbols()
	a.phases[phaseSymbolSort] = phase.Elapsed()

	phase = StartPhase()

	entries := make([]string, len(symbols))
	for i, s := range symbols {
		entries[i] = symbolTableLine(s, width)
	}

	for _, line := range symbolTableColumns(entries) {
		p.add(line)
	}

	a.phases[phaseSymbolOutput] = phase.Elapsed()

	p.label = labelSynopsis
	phase = StartPhase()

	a.psectSynopsis(p)
	a.phases[phaseSynopsisOutput] = phase.Elapsed()

	phase = StartPhase()

	a.crossReference(p)
	a.phases[phaseCrossReference] = phase.Elapsed()

	p.label = labelStatistics
	a.performance(p)
	a.libraryStatistics(p)
	a.summary(p)

	p.add("")
	p.add(opts.Command)
}

// listedSymbols returns the symbols the symbol table lists, in name
// order (ASCII order, so "$" and "." sort before letters), and the width
// of the table's name column.
//
// Every symbol the module defined or referred to is listed but a local
// label ("10$") and a symbol defined under .ENABLE SUPPRESSION that
// nothing referred to, which is how real MACRO leaves most of a $xxxDEF
// macro's symbols out of its table. The name column is 15 wide, or 31
// (the longest a symbol can be) if any symbol's name is longer than 15,
// listed or not: real MACRO's tables for programs that use $FABDEF are
// 31 wide though no symbol they list is that long.
func (a *Assembler) listedSymbols() ([]*symbol, int) {
	width := 15

	out := make([]*symbol, 0)

	for name, s := range a.symbols.byName {
		if s.flags&(SymBuiltin|SymLocalLabel) != 0 {
			continue
		}

		if len(name) > width {
			width = 31
		}

		if s.suppressed && !s.referenced {
			continue
		}

		out = append(out, s)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })

	return out, width
}

// listLineWidth is the width of a listing's line: what the symbol table's
// columns must fit in.
const listLineWidth = 132

// symbolTableColumns lays the symbol table's entries (symbolTableLine's,
// all the same width) out in columns, as real MACRO does: a page takes as
// many columns as fit in a line, filled down the page's 57 lines, the
// leftmost first; a page with fewer entries than its first column holds
// has just that column. The symbol table starts a page (Listing), so its
// pages line up with these.
//
// Seen in real MACRO's listing of testdata/mar/forth.mar (VMS 7.3): 31
// column names, two columns of 58-character entries, 57 lines a page, and
// the last page's 40 entries in one column. Unconfirmed: that a table
// of 15-column names takes three columns (its 40-character entries fit
// three to a line); no real listing has had enough symbols to show it.
func symbolTableColumns(entries []string) []string {
	if len(entries) == 0 {
		return nil
	}

	columns := max(1, listLineWidth/len(entries[0]))
	rowsPerPage := listPageLines - listHeadLines
	perPage := rowsPerPage * columns

	var lines []string

	for start := 0; start < len(entries); start += perPage {
		page := entries[start:min(start+perPage, len(entries))]
		rows := min(rowsPerPage, len(page))

		for r := range rows {
			var b strings.Builder

			for c := r; c < len(page); c += rows {
				b.WriteString(page[c])
			}

			lines = append(lines, b.String())
		}
	}

	return lines
}

// symbolTableLine returns s's line in the symbol table, its name in a column
// width wide:
//
//	NAME             00000000 RG    02
//	LIMIT          = 00000064  G
//	MAYBE            ********W GX   00
//	COUNT            00000021 R  D  01
//
// After the name comes "=" for a symbol given its value by a direct
// assignment, then the value ("********" if it's undefined, which in a
// finished assembly means external), then five flags: W (weak), R
// (relocatable), G (global), X (external, or undefined), and D (in the
// debugger's symbol records: defined while they were on). Last is
// the psect number, in hex: the psect a relocatable symbol is in, or for
// an external one, the psect that was current where the module first
// named it. An absolute symbol has none, even a label in an absolute
// psect.
func symbolTableLine(s *symbol, width int) string {
	defined := s.defined()

	assign := ' '
	if defined && s.flags&(SymLabel|SymEntry) == 0 {
		assign = '='
	}

	value := "********"
	if defined {
		value = fmt.Sprintf("%08X", s.value)
	}

	flags := []byte("    ")

	if s.flags&SymWeak != 0 {
		flags[0] = 'W'
	}

	if s.sect != nil && defined {
		flags[1] = 'R'
	}

	// .EXTERNAL makes a symbol global in the object, as .GLOBAL does,
	// but real MACRO's table shows G for an external symbol only if
	// .GLOBAL (or .WEAK) named it.
	if s.flags&SymGlobal != 0 && (defined || s.flags&SymExtern == 0) {
		flags[2] = 'G'
	}

	psect := "  "

	switch {
	case !defined:
		flags[3] = 'X'

		if s.firstSect != nil {
			psect = fmt.Sprintf("%02X", s.firstSect.index)
		} else {
			psect = "00"
		}

	case s.sect != nil:
		psect = fmt.Sprintf("%02X", s.sect.index)
	}

	// The line ends in blanks: six after a 15-column name, eight after a
	// 31-column one, as real MACRO's do.
	trail := 6
	if width > 15 {
		trail = 8
	}

	debug := ' '
	if s.debug && defined {
		debug = 'D'
	}

	return fmt.Sprintf("%-*s%c %s%s%c  %s%s", width, s.name, assign, value, flags, debug, psect, strings.Repeat(" ", trail))
}

// boxed returns a section's boxed title, indented by indent columns:
//
//	+----------------+
//	! Psect synopsis !
//	+----------------+
func boxed(title string, indent int) []string {
	pad := strings.Repeat(" ", indent)
	rule := pad + "+" + strings.Repeat("-", len(title)+2) + "+"

	return []string{rule, pad + "! " + title + " !", rule}
}

// addSection appends a closing section's opening to p: a blank line, its
// boxed title, and another blank line.
func addSection(p *listPager, title string, indent int) {
	p.add("")

	for _, line := range boxed(title, indent) {
		p.add(line)
	}

	p.add("")
}

// psectSynopsis appends the psect synopsis: each psect, in psect number
// order, with its allocation (its size, in hex and decimal), its number
// (in hex and decimal), and its attributes.
func (a *Assembler) psectSynopsis(p *listPager) {
	addSection(p, "Psect synopsis", 48)
	p.add("PSECT name                      Allocation          PSECT No.  Attributes     ")
	p.add("----------                      ----------          ---------  ----------     ")

	for _, s := range a.sections {
		p.add(fmt.Sprintf("%-32s%08X  (%5d.)  %02X (%3d.)  %s",
			s.name, s.hi, s.hi, s.index, s.index, psectAttributeText(s)))
	}
}

// psectAttributeText returns a psect's attributes as the synopsis shows
// them, each in a column five wide and followed by a blank:
//
//	NOPIC   USR   CON   REL   LCL NOSHR   EXE   RD  NOWRT NOVEC LONG
func psectAttributeText(s *section) string {
	columns := []struct {
		flag     uint32
		set, not string
	}{
		{gpsPIC, "PIC", "NOPIC"},
		{gpsLIB, "LIB", "USR"},
		{gpsOVR, "OVR", "CON"},
		{gpsREL, "REL", "ABS"},
		{gpsGBL, "GBL", "LCL"},
		{gpsSHR, "SHR", "NOSHR"},
		{gpsEXE, "EXE", "NOEXE"},
		{gpsRD, "RD ", "NORD "},
		{gpsWRT, "WRT", "NOWRT"},
		{gpsVEC, "VEC", "NOVEC"},
	}

	var b strings.Builder

	for _, c := range columns {
		text := c.not
		if s.flags&c.flag != 0 {
			text = c.set
		}

		fmt.Fprintf(&b, "%5s ", text)
	}

	fmt.Fprintf(&b, "%-5s ", alignmentName(s.align))

	return b.String()
}

// alignmentName returns the name of an alignment, a power of two, as the
// synopsis shows it. No real listing yet shows an alignment without a
// keyword (.PSECT's numeric form); govax shows its number.
func alignmentName(align uint32) string {
	for name, n := range alignKeywords {
		if n == align {
			return name
		}
	}

	return fmt.Sprint(align)
}

// performance appends the performance indicators: the time each phase of
// the assembly took, and the counts of source lines and object records.
// Real MACRO's page-fault column, and its lines about its own memory
// (its working set limit, and the memory its intermediate code, symbol
// table, and macros used) are left out.
func (a *Assembler) performance(p *listPager) {
	addSection(p, "Performance indicators", 45)
	p.add("Phase                    CPU Time       Elapsed Time   ")
	p.add("-----                    --------       ------------   ")

	var total PhaseTime

	for i, name := range phaseNames {
		p.add(phaseLine(name, a.phases[i]))
		total = total.add(a.phases[i])
	}

	p.add(phaseLine("Assembler run totals", total))
	p.add("")

	lines := 0

	for _, l := range a.listLines {
		if l.depth == 0 {
			lines++
		}
	}

	p.add(fmt.Sprintf("%d source lines were read in Pass 1, producing %d object records in Pass 2.", lines, a.objectRecords))
}

// phaseLine returns a phase's line in the performance indicators.
func phaseLine(name string, t PhaseTime) string {
	return fmt.Sprintf("%-25s%s    %s", name, durationText(t.CPU), durationText(t.Elapsed))
}

// durationText returns d as hh:mm:ss.cc, as VMS shows a time interval.
func durationText(d time.Duration) string {
	cs := d.Milliseconds() / 10

	return fmt.Sprintf("%02d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

// libraryStatistics appends the macro library statistics: each library
// searched, in search order, with the number of macros the assembly
// defined from it (and their total, with more than one library), and the
// number of records (GETs) read to define them.
func (a *Assembler) libraryStatistics(p *listPager) {
	addSection(p, "Macro library statistics", 44)
	p.add("Macro library name                           Macros defined      ")
	p.add("------------------                           --------------      ")

	libs := a.searchOrder()
	macros, gets := 0, 0

	for _, use := range libs {
		p.add(libraryLine(use.name(), use.macros))
		macros += use.macros
		gets += use.gets
	}

	if len(libs) > 1 {
		p.add(libraryLine("TOTALS (all libraries)", macros))
	}

	p.add("")

	// No real listing yet shows one macro defined; govax writes it
	// singular, as real MACRO's "1 page of virtual memory was used to
	// define 1 macro." is.
	noun := macrosString
	if macros == 1 {
		noun = "macro"
	}

	p.add(fmt.Sprintf("%d GETS were required to define %d %s.", gets, macros, noun))
}

// libraryLine returns a line of the macro library statistics.
func libraryLine(name string, macros int) string {
	return fmt.Sprintf("%-45s%12d        ", name, macros)
}

// summary appends the count of errors and warnings, with the lines they
// were on, five to a row, each with its file number (summaryLines).
func (a *Assembler) summary(p *listPager) {
	p.add("")

	for _, line := range a.summaryLines() {
		p.add(line)
	}
}

// summaryLines are the count of errors and warnings, and the lines they
// were on, five to a row, each with its file number.
func (a *Assembler) summaryLines() []string {
	var out []string

	errs, warnings := len(a.errs), len(a.warnings)+a.updateWarnings()
	if errs == 0 && warnings == 0 {
		return []string{"There were no errors, warnings or information messages."}
	}

	// One error is "1 error" (testdata/mar/dst/vax/dstsym.lis); one
	// warning's "1 warning" is assumed to follow it.
	out = append(out, fmt.Sprintf("There were %s, %s and 0 information messages, on lines:",
		countOf(errs, "error"), countOf(warnings, "warning")))

	var (
		row    strings.Builder
		count  int
		last   string
		line   int
		insert string
	)

	// entry is a line in the list: its number in 5 columns, an inserted
	// line's ".n" after it (VMS's "    6.1 (1)   "), and the file number.
	entry := func(line int, insert string) string {
		return fmt.Sprintf("%5d%s (1)%s", line, insert, strings.Repeat(" ", max(1, 5-len(insert))))
	}

	// add lists a line the summary counts a message on, once.
	add := func(line int, insert string) {
		label := strconv.Itoa(line) + insert
		if label == last {
			return
		}

		last = label

		row.WriteString(entry(line, insert))

		if count++; count%5 == 0 {
			out = append(out, row.String())
			row.Reset()
		}
	}

	for _, l := range a.listLines {
		// A message from a macro expansion or repeat block is counted
		// on the program's line that called it. A line of a file
		// MACRO/UPDATE updated is counted by SUMSLP's numbers, "6.1" for
		// an inserted one, and a SUMSLP warning on the input's last line
		// (testdata/sum117's M06 and M13; update.go).
		if l.depth == 0 {
			line, insert = l.line, ""

			if l.update != nil {
				for range l.update.Before {
					add(a.updates[l.file].Inputs, "")
				}

				line, insert = l.update.Line, l.update.Insert
			}
		}

		if len(l.notes) > 0 {
			add(line, insert)
		}

		if l.updateLast && len(a.updates[l.file].After) > 0 {
			add(a.updates[l.file].Inputs, "")
		}
	}

	// The errors found at the end of the source are counted on its last
	// line (an empty source's is line 1, as VMS 7.1's MACRO counted the
	// .END it supplied: testdata/msg157's K06).
	if len(a.endNotes()) > 0 && line == 0 {
		line = 1
	}

	if len(a.endNotes()) > 0 && strconv.Itoa(line)+insert != last {
		row.WriteString(entry(line, insert))
	}

	if row.Len() > 0 {
		out = append(out, row.String())
	}

	return out
}

// countOf is n and noun, plural unless n is 1: "1 error", "2 errors".
func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// PsectSummary is one program section of an assembly: its name, its
// allocation in bytes, and its attributes as the psect synopsis shows
// them (PLI's listing shows them for the object it writes).
type PsectSummary struct {
	Name       string
	Size       uint32
	Attributes string
}

// Psects are the assembly's program sections, in psect number order, but
// for the empty absolute ones every assembly has (. ABS . and $ABS$).
func (a *Assembler) Psects() []PsectSummary {
	var out []PsectSummary

	for _, s := range a.sections {
		if !s.relocatable && s.hi == 0 {
			continue
		}

		out = append(out, PsectSummary{Name: s.name, Size: s.hi, Attributes: strings.TrimRight(psectAttributeText(s), " ")})
	}

	return out
}

// LineCode is what one line of the program assembled to: where in its
// psect (the offset when the line began) and the bytes it stored there.
type LineCode struct {
	Offset uint32
	Bytes  []byte
}

// LineCode is each of the program's own lines' code, by line number (from
// 1), for the lines that stored any; lines of macro expansions aren't
// counted. It needs SetListing(true) before the assembly. PLI's
// /MACHINE_CODE listing shows it beside each PL/I line.
func (a *Assembler) LineCode() map[int]LineCode {
	code := map[int]LineCode{}

	for _, l := range a.listLines {
		if l.depth != 0 || l.stmt == 0 || l.sect == nil || l.endSect != l.sect || l.endLoc <= l.loc {
			continue
		}

		bytes := make([]byte, 0, l.endLoc-l.loc)
		for p := l.loc; p < l.endLoc; p++ {
			bytes = append(bytes, l.sect.byteStoredBy(p, l.stmt))
		}

		code[l.line] = LineCode{Offset: l.loc, Bytes: bytes}
	}

	return code
}

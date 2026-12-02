package listing

import (
	"fmt"
	"strings"
)

// The storage map (/SHOW=MAP) and the cross reference (/CROSS_REFERENCE),
// after the source. The User's Guide's Figure A-2 shows, of the map, what
// survives of its scan: each block's table of names (Identifier Name,
// Storage, Size, Line, Attributes), the Psect Synopsis, the Procedure
// Definition Map, and the command line, in that order. govax follows it:
//
//	Procedure SQUARES, on line 2
//
//	  Identifier Name                  Storage      Size   Line  Attributes
//	  ---------------                  -------      ----   ----  ----------
//	  I                                automatic    4 by      4  fixed binary(31)
//	  POINT                            static       8 by      5  structure
//	    X                                           4 by      6  offset 0 by, fixed binary(31)
//
// A member is indented under its structure, by its depth, its attributes
// starting with its offset in the major structure. The cross reference
// follows each block's map, a name a line, each line it is mentioned on
// after it, D where it is declared and A where it is assigned (the layout
// FORTRAN's listing uses; VAX-11 PL/I's isn't to hand).

// Map is a block's part of the storage map.
type Map struct {
	// Title says which block: "Procedure SQUARES, on line 2".
	Title string

	// Rows are its names, in the order declared, each structure's members
	// under it.
	Rows []MapRow
}

// MapRow is one name of a block's map.
type MapRow struct {
	// Name is the name, and Depth how deep a member is in its structure
	// (0 for anything else), which indents it.
	Name  string
	Depth int

	// Storage is the storage class, in lower case ("automatic"); Size the
	// size ("4 by", "3 bi", or "" if it isn't known when compiling);
	// Line the line it's declared on (0 if none); Attributes the rest.
	Storage, Size string
	Line          int
	Attributes    string
}

// Psect is one program section of the object, for the synopsis.
type Psect struct {
	Name       string
	Size       uint32
	Attributes string
}

// Definition is one block of the Procedure Definition Map: the line its
// PROCEDURE or BEGIN statement is on, its name, and its depth (0 for an
// external procedure).
type Definition struct {
	Line  int
	Name  string
	Depth int
}

// CrossRef is a block's cross reference.
type CrossRef struct {
	Title string
	Rows  []CrossRow
}

// CrossRow is one name of a cross reference: what it is ("variable",
// "member of POINT", "label", ...) and where it is mentioned, each place as
// the listing shows it (6D, 9A, 12).
type CrossRow struct {
	Name, What string
	Refs       []string
}

// The map's columns.
const (
	mapIndent    = 2
	mapNameWidth = 32
	mapStorage   = 12
	mapSize      = 8
	mapLine      = 6
	memberIndent = 2
)

// crossLegend explains the cross reference's letters.
const crossLegend = "(D declared, A assigned, a blank is used)"

// maps writes the storage map and the cross reference, each block's map
// followed by its cross reference, then the psects, the definition map,
// and the command line. Without MAP only the cross reference is written.
func (p *pager) maps() {
	in := p.in
	showMap := in.Show.Map && len(in.Maps) > 0

	if !showMap && len(in.CrossRefs) == 0 {
		return
	}

	p.needPage = true

	cross := map[string]CrossRef{}
	for _, x := range in.CrossRefs {
		cross[x.Title] = x
	}

	if showMap {
		for _, m := range in.Maps {
			p.section(mapLines(m))

			if x, ok := cross[m.Title]; ok {
				p.section(crossLines(x))
				delete(cross, m.Title)
			}
		}
	}

	for _, x := range in.CrossRefs {
		if _, ok := cross[x.Title]; ok {
			p.section(crossLines(x))
		}
	}

	if !showMap {
		return
	}

	if len(in.Psects) > 0 {
		p.section(psectLines(in.Psects))
	}

	if len(in.Definitions) > 0 {
		p.section(definitionLines(in.Definitions))
	}

	if in.CommandLine != "" {
		p.section([]string{"COMMAND LINE", "", "  " + in.CommandLine})
	}
}

// section writes lines set off by a blank line from what comes before.
func (p *pager) section(lines []string) {
	p.blank(1)
	p.keep(lines)
}

// mapLines is a block's map as lines.
func mapLines(m Map) []string {
	pad := strings.Repeat(" ", mapIndent)
	out := []string{
		m.Title,
		"",
		pad + mapRow("Identifier Name", "Storage", "Size", "Line", "Attributes"),
		pad + mapRow("---------------", "-------", "----", "----", "----------"),
	}

	if len(m.Rows) == 0 {
		return append(out, pad+"(no names)")
	}

	for _, r := range m.Rows {
		line := ""
		if r.Line > 0 {
			line = fmt.Sprint(r.Line)
		}

		name := strings.Repeat(" ", r.Depth*memberIndent) + r.Name
		out = append(out, strings.TrimRight(pad+mapRow(name, r.Storage, r.Size, line, r.Attributes), " "))
	}

	return out
}

// mapRow lays out one row of the map's columns; a name too long for its
// column pushes the rest along.
func mapRow(name, storage, size, line, attributes string) string {
	return fmt.Sprintf("%-*s %-*s%*s%*s  %s", mapNameWidth, name, mapStorage, storage, mapSize, size, mapLine, line, attributes)
}

// psectLines is the psect synopsis.
func psectLines(psects []Psect) []string {
	out := []string{
		"PSECT SYNOPSIS",
		"",
		fmt.Sprintf("  %-32s%-20s%s", "Name", "Allocation", "Attributes"),
		fmt.Sprintf("  %-32s%-20s%s", "----", "----------", "----------"),
	}

	for _, ps := range psects {
		alloc := fmt.Sprintf("%d bytes", ps.Size)
		out = append(out, strings.TrimRight(fmt.Sprintf("  %-32s%-20s%s", ps.Name, alloc, ps.Attributes), " "))
	}

	return out
}

// definitionLines is the Procedure Definition Map.
func definitionLines(defs []Definition) []string {
	out := []string{
		"PROCEDURE DEFINITION MAP",
		"",
		"   Line  Name",
		"   ----  ----",
	}

	for _, d := range defs {
		out = append(out, fmt.Sprintf("  %5d  %s%s", d.Line, strings.Repeat(" ", d.Depth*memberIndent), d.Name))
	}

	return out
}

// The cross reference's layout: a row's columns line up across its table,
// and a row too long for the page goes on under its first reference.
const (
	crossIndent  = 2
	crossNameGap = 3
	crossWhatGap = 2
	crossRefGap  = 2
	pageWidth    = 132
)

// crossLines is a block's cross reference as lines.
func crossLines(x CrossRef) []string {
	out := []string{"Cross reference for " + x.Title + "  " + crossLegend, ""}

	if len(x.Rows) == 0 {
		return append(out, strings.Repeat(" ", crossIndent)+"(no names)")
	}

	nameWidth, whatWidth, refWidth := 0, 0, 1

	for _, row := range x.Rows {
		nameWidth = max(nameWidth, len(row.Name))
		whatWidth = max(whatWidth, len(row.What))

		for _, ref := range row.Refs {
			refWidth = max(refWidth, len(ref))
		}
	}

	start := crossIndent + nameWidth + crossNameGap + whatWidth + crossWhatGap
	perLine := max(1, (pageWidth-start+crossRefGap)/(refWidth+crossRefGap))

	for _, row := range x.Rows {
		line := fmt.Sprintf("%*s%-*s%*s%-*s%*s", crossIndent, "", nameWidth, row.Name, crossNameGap, "",
			whatWidth, row.What, crossWhatGap, "")

		for i, ref := range row.Refs {
			if i > 0 && i%perLine == 0 {
				out = append(out, strings.TrimRight(line, " "))
				line = strings.Repeat(" ", start)
			}

			line += fmt.Sprintf("%-*s%*s", refWidth, ref, crossRefGap, "")
		}

		out = append(out, strings.TrimRight(line, " "))
	}

	return out
}

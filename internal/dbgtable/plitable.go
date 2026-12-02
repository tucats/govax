package dbgtable

import (
	"fmt"
	"strconv"
	"strings"
)

// PL/I's table (docs/planning/PHASE-132 - PLI compiler usability.md,
// subtask 9): what a PL/I program compiled /DEBUG tells the debugger about
// its blocks and variables, as comments in the MACRO file the debugger reads
// for its lines anyway. Each line is the shared Prefix, then PLI, so that
// FORTRAN's reader passes over them, then a letter:
//
//	;DBG$ PLI R SHAPES.SHOW SHOW SHAPES -4 14
//	;DBG$ PLI V SHAPES I FB2 2 F:-42 - -
//	;DBG$ PLI V SHAPES NAMES CV10 12 F:-40 1:3 12
//	;DBG$ PLI V SHAPES POINT S 9 S:SHAPES.POINT - -
//	;DBG$ PLI M SHAPES POINT POINT.X 0 FB4 4 - -
//
// An R line is a block's routine: its MACRO name, its PL/I name (BEGIN%n for
// a begin block or an ON-unit), the routine of the block around it (- for an
// external procedure), the displacement from FP of the slot holding the
// static link, the parent's FP (- if it has none), and the line its
// PROCEDURE or BEGIN statement is on. The declarations outside every
// procedure (11.1.4) are a block of their own, PLIFileBlock, with no
// routine, frame, or line ("R $FILE. $FILE. - - 0"): each external
// procedure names it as the block around it, so a procedure's own names
// hide the file's as an internal procedure's hide its parent's.
//
// A V line is a variable the block declares: its routine, its name, its
// type (below), the size in bytes of one element (a string's maximum, a
// structure's every member), where it is (Place; - for storage the table
// can't reach, CONTROLLED or DEFINED), its bounds or -, and each dimension's
// stride or - (in bytes; in bits for a packed array of bit strings, type
// B). The elements are in row-major order: element (i, j) is the first
// plus (i - lower1) times stride1 plus (j - lower2) times stride2.
//
// An M line is a member of a structure: its routine, its major structure's
// name, its path from the major (POINT.X, A.B.C), its offset in bits from
// the major's start (in its first element), its type, its size, and its
// bounds and strides, those it inherits from structures around it first.
// A member of a structure whose members' sizes are found when its block
// starts may end with one more field, a place its offset is counted from
// instead of the major's start:
//
//	;DBG$ PLI M WORK S S.NAME 0 C* 0 - - P:-24
//	;DBG$ PLI M WORK S S.TOTAL 32 FLF 4 - - P:-20
//
// P:n or I:n, a longword in the frame or a register holding an address
// (a sized member's "past" address, the name's offset counted from it; or
// a sized string's own address, its length in the longword after it, the
// offset 0), or G:n, a sized array's class A descriptor in the frame,
// which has its bounds and its first element's address.
//
// A type is one word:
//
//	FB1 FB2 FB4          FIXED BINARY in a byte, word, or longword
//	FDp,q                FIXED DECIMAL(p,q), packed
//	FLF FLD FLG FLH      FLOAT in F_, D_, G_, or H_floating
//	Xpart                COMPLEX (IBM's, a govax extension): two values
//	                     of the part's type, the real part first, XFLG
//	Cn CVn C* CV*        CHARACTER(n), VARYING, of a parameter's length
//	Bn BAn               BIT(n), unaligned or ALIGNED
//	PIC:picture          PICTURE, its characters as the picture shows them
//	P O An               POINTER, OFFSET, AREA(n)
//	L E F                LABEL, ENTRY, FILE: no value to show
//	S                    a structure, its members on M lines
//
// A string parameter's place is its argument's address; for C* and CV* the
// longword after that address in the frame holds the length (C*) or the
// maximum length (CV*), as the parameter's copy of its descriptor has them.
// A string whose length is computed at its block's entry is C* too, its
// place the frame's longwords of its address and length. An array of C*
// or CV* elements has its descriptor's DSC$W_LENGTH for their size (a
// VARYING one's maximum).

// PLIBlock is a block's routine and its variables.
type PLIBlock struct {
	// Name is its MACRO name, PLIName its PL/I name, and Parent the routine
	// of the block around it ("" for an external procedure).
	Name, PLIName, Parent string

	// Link is the static link's slot's displacement from FP, when HasLink.
	Link    int
	HasLink bool

	// Line is the line its PROCEDURE or BEGIN statement is on.
	Line int

	// Vars are its variables by name, and Order the same in the order the
	// lines give them.
	Vars  map[string]*PLIVar
	Order []*PLIVar
}

// PLIVar is a variable, or a structure's member (whose Path is set).
type PLIVar struct {
	Routine, Name, Type string
	Size                int
	Place               Place
	Reachable           bool // Place is good: the table can say where it is
	Bounds              []Bound
	Strides             []int

	// Members are a structure's members, in the order declared, each at
	// any depth; nil for anything else.
	Members []*PLIVar

	// Path and Offset are a member's: its names from the major structure,
	// dotted (POINT.X), and its offset in bits from the major's start, or
	// from Base when HasBase.
	Path   string
	Offset int

	// Base is where a member of a sized structure is counted from, when
	// HasBase (an M line's last field).
	Base    Place
	HasBase bool
}

// PLITable is the routines a MACRO file describes, by MACRO name.
type PLITable struct {
	Routines map[string]*PLIBlock
}

// PLIFileBlock is the name, as a routine's and as PL/I's, of the block of
// declarations outside every procedure. No routine has it: a MACRO name
// of the compiler's never ends with a period.
const PLIFileBlock = "$FILE."

// IsFile reports whether b is the file's block, PLIFileBlock.
func (b *PLIBlock) IsFile() bool { return b.Name == PLIFileBlock }

// pliTag follows Prefix on every PL/I line.
const pliTag = "PLI "

// PLIBlockLine is a block's R line.
func PLIBlockLine(r *PLIBlock) string {
	parent, link := "-", "-"
	if r.Parent != "" {
		parent = r.Parent
	}

	if r.HasLink {
		link = strconv.Itoa(r.Link)
	}

	return fmt.Sprintf("%s%sR %s %s %s %s %d", Prefix, pliTag, r.Name, r.PLIName, parent, link, r.Line)
}

// place is a variable's place as a line has it.
func (v *PLIVar) place() string {
	if !v.Reachable {
		return "-"
	}

	return v.Place.String()
}

// stridesText is a line's strides, or - for none.
func stridesText(strides []int) string {
	if len(strides) == 0 {
		return "-"
	}

	parts := make([]string, len(strides))
	for i, s := range strides {
		parts[i] = strconv.Itoa(s)
	}

	return strings.Join(parts, ",")
}

// parseStrides reads a line's strides.
func parseStrides(text string) ([]int, bool) {
	if text == "-" {
		return nil, true
	}

	var strides []int

	for _, part := range strings.Split(text, ",") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}

		strides = append(strides, n)
	}

	return strides, true
}

// PLIVarLine is a variable's V line.
func PLIVarLine(v *PLIVar) string {
	return fmt.Sprintf("%s%sV %s %s %s %d %s %s %s", Prefix, pliTag, v.Routine, v.Name, v.Type, v.Size, v.place(),
		BoundsText(v.Bounds), stridesText(v.Strides))
}

// PLIMemberLine is a member's M line; major is its major structure's name.
func PLIMemberLine(routine, major string, m *PLIVar) string {
	line := fmt.Sprintf("%s%sM %s %s %s %d %s %d %s %s", Prefix, pliTag, routine, major, m.Path, m.Offset, m.Type, m.Size,
		BoundsText(m.Bounds), stridesText(m.Strides))

	if m.HasBase {
		line += " " + m.Base.String()
	}

	return line
}

// ParsePLI reads PL/I's table from a MACRO file's lines: nil if it has none,
// which is every file but one the PL/I compiler wrote under /DEBUG. A line
// that can't be read is left out: these are comments, in a file someone may
// have edited.
func ParsePLI(lines []string) *PLITable {
	var t *PLITable

	for _, line := range lines {
		rest, ok := strings.CutPrefix(line, Prefix+pliTag)
		if !ok {
			continue
		}

		if t == nil {
			t = &PLITable{Routines: map[string]*PLIBlock{}}
		}

		f := strings.Fields(rest)

		switch {
		case len(f) == 6 && f[0] == "R":
			t.parseRoutine(f)
		case len(f) == 8 && f[0] == "V":
			t.parseVar(f)
		case (len(f) == 9 || len(f) == 10) && f[0] == "M":
			t.parseMember(f)
		}
	}

	return t
}

// routine is the table's routine of that name, made at its first mention.
func (t *PLITable) routine(name string) *PLIBlock {
	r := t.Routines[name]
	if r == nil {
		r = &PLIBlock{Name: name, PLIName: name, Vars: map[string]*PLIVar{}}
		t.Routines[name] = r
	}

	return r
}

func (t *PLITable) parseRoutine(f []string) {
	line, err := strconv.Atoi(f[5])
	if err != nil {
		return
	}

	r := t.routine(f[1])
	r.PLIName, r.Line = f[2], line

	if f[3] != "-" {
		r.Parent = f[3]
	}

	if n, err := strconv.Atoi(f[4]); err == nil {
		r.Link, r.HasLink = n, true
	}
}

// parsePlaceField reads a V or M line's place, - for none.
func parsePlaceField(text string) (Place, bool, bool) {
	if text == "-" {
		return Place{}, false, true
	}

	p, ok := ParsePlace(text)

	return p, true, ok
}

func (t *PLITable) parseVar(f []string) {
	size, err := strconv.Atoi(f[4])
	if err != nil {
		return
	}

	place, reachable, ok := parsePlaceField(f[5])
	if !ok {
		return
	}

	bounds, ok := ParseBounds(f[6])
	if !ok {
		return
	}

	strides, ok := parseStrides(f[7])
	if !ok {
		return
	}

	r := t.routine(f[1])
	v := &PLIVar{Routine: f[1], Name: f[2], Type: f[3], Size: size, Place: place, Reachable: reachable, Bounds: bounds, Strides: strides}
	r.Vars[v.Name] = v
	r.Order = append(r.Order, v)
}

func (t *PLITable) parseMember(f []string) {
	offset, err := strconv.Atoi(f[4])
	if err != nil {
		return
	}

	size, err := strconv.Atoi(f[6])
	if err != nil {
		return
	}

	bounds, ok := ParseBounds(f[7])
	if !ok {
		return
	}

	strides, ok := parseStrides(f[8])
	if !ok {
		return
	}

	major := t.routine(f[1]).Vars[f[2]]
	if major == nil {
		return
	}

	name := f[3]
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}

	m := &PLIVar{
		Routine: f[1], Name: name, Path: f[3], Offset: offset, Type: f[5], Size: size, Bounds: bounds, Strides: strides,
	}

	if len(f) == 10 {
		if m.Base, ok = ParsePlace(f[9]); !ok {
			return
		}

		m.HasBase = true
	}

	major.Members = append(major.Members, m)
}

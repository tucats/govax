package dbgtable

import (
	"reflect"
	"testing"
)

// TestPLITable checks that PL/I's table reads back what its lines write: a
// block with a parent and a static link, a variable of each kind of place,
// an array with strides, a structure's members, and a variable the table
// can't place; and that FORTRAN's lines and other comments are passed over.
func TestPLITable(t *testing.T) {
	t.Parallel()

	outer := &PLIBlock{Name: "M", PLIName: "M", Line: 1}
	inner := &PLIBlock{Name: "M.BEGIN$5", PLIName: "BEGIN%5", Parent: "M", Link: -4, HasLink: true, Line: 5}
	names := &PLIVar{Routine: "M", Name: "NAMES", Type: "CV10", Size: 12, Place: Place{Kind: Frame, N: -40}, Reachable: true,
		Bounds: []Bound{{Lower: 1, Upper: 3, Known: true}}, Strides: []int{12}}
	point := &PLIVar{Routine: "M", Name: "POINT", Type: "S", Size: 9, Place: Place{Kind: Static, Symbol: "M.POINT"}, Reachable: true}
	x := &PLIVar{Routine: "M", Name: "X", Path: "POINT.X", Offset: 0, Type: "FB4", Size: 4}
	flags := &PLIVar{Routine: "M", Name: "FLAGS", Path: "POINT.FLAGS", Offset: 64, Type: "B3", Size: 1}
	based := &PLIVar{Routine: "M", Name: "B", Type: "FB4", Size: 4, Place: Place{Kind: Based, Symbol: "P"}, Reachable: true}
	ctl := &PLIVar{Routine: "M", Name: "C", Type: "FB4", Size: 4}
	param := &PLIVar{Routine: "M.BEGIN$5", Name: "S", Type: "C*", Place: Place{Kind: ThroughFrame, N: -12}, Reachable: true}
	reg := &PLIVar{Routine: "M.BEGIN$5", Name: "K", Type: "FB4", Size: 4, Place: Place{Kind: ThroughRegister, N: 7}, Reachable: true}

	lines := []string{
		";DBG$ V M X I 4 S:M.X - -", // FORTRAN's: not PL/I's
		"; a comment",
		PLIBlockLine(outer), PLIVarLine(names), PLIVarLine(point),
		PLIMemberLine("M", "POINT", x), PLIMemberLine("M", "POINT", flags),
		PLIVarLine(based), PLIVarLine(ctl),
		PLIBlockLine(inner), PLIVarLine(param), PLIVarLine(reg),
	}

	table := ParsePLI(lines)
	if table == nil || len(table.Routines) != 2 {
		t.Fatalf("ParsePLI(%q) = %+v", lines, table)
	}

	m, b := table.Routines["M"], table.Routines["M.BEGIN$5"]
	if m.PLIName != "M" || m.HasLink || m.Line != 1 || b.Parent != "M" || !b.HasLink || b.Link != -4 || b.PLIName != "BEGIN%5" {
		t.Errorf("blocks %+v and %+v", m, b)
	}

	point.Members = []*PLIVar{x, flags}

	for _, want := range []*PLIVar{names, point, based, ctl} {
		if got := m.Vars[want.Name]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", want.Name, got, want)
		}
	}

	for _, want := range []*PLIVar{param, reg} {
		if got := b.Vars[want.Name]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", want.Name, got, want)
		}
	}

	if ParsePLI([]string{";DBG$ E SUB SUB"}) != nil {
		t.Error("a FORTRAN table read as PL/I's")
	}
}

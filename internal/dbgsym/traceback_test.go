package dbgsym

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/symtab"
	"github.com/tucats/govax/internal/vmsimage"
)

// tb70VAX holds Phase 70's probe's VMS images (testdata/tb70).
const tb70VAX = "../../testdata/tb70/vax"

func readTB70Image(t *testing.T, name string) *Program {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(tb70VAX, name+".exe"))
	if err != nil {
		t.Fatal(err)
	}

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	p, err := Read(img, data, 0)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

// TestTraceName names the PCs VMS's traceback named in testdata/tb70's
// logs, by each of TraceName's rules: a routine within 400 of the PC
// (compared signed, so a PC in S0 is the last routine's), a psect, or
// nothing; and with /DEBUG's line numbers and its unnamed routine.
func TestTraceName(t *testing.T) {
	long := "TB70_LONG_MODULE_NAME_IS_31_CHR"

	cases := []struct {
		image string
		pc    uint32
		exact bool
		want  TraceName
	}{
		{"tb70", 0x515, false, TraceName{Module: "TB70", Routine: "PART_S", Rel: 0x88, Line: 0}},
		{"tb70", 0xF46, false, TraceName{Module: long, Routine: "TB70_LONG_ROUTINE_NAME_31_CHRSX", Rel: 0x2D, Line: 0}},
		{"tb70", 0x8192B447, false, TraceName{Module: long, Routine: "TB70_LONG_ROUTINE_NAME_31_CHRSX", Rel: 0x8192A52E, Line: 0}},
		{"tb70", 0x898, false, TraceName{Module: "TB70", Routine: "CODE", Rel: 0x498, Line: 0}},
		{"tb70", 0x2A5, true, TraceName{Module: "TB70", Routine: "DATA", Rel: 0xA5, Line: 0}},
		{"tb70", 0x3FFF0000, true, TraceName{Module: "", Routine: "", Rel: 0x3FFF0000, Line: 0}},
		{"tb70b", 0x9C0, false, TraceName{Module: "TB70B", Routine: "R3FF", Rel: 0x3FF, Line: 0}},
		{"tb70b", 0xDC1, false, TraceName{Module: "TB70B", Routine: "CODE", Rel: 0x9C1, Line: 0}},
		{"tb70d", 0x515, false, TraceName{Module: "TB70", Routine: "PART_S", Rel: 0x88, Line: 172}},
		{"tb70d", 0xF46, false, TraceName{Module: "TB70", Routine: "", Rel: 0xE, Line: 494}},
		{"tb70d", 0x8192B447, false, TraceName{Module: "TB70", Routine: "", Rel: 0x8192A50F, Line: 0}},
		{"tb70d", 0xEBD, true, TraceName{Module: "TB70", Routine: "PART_C", Rel: 0x13, Line: 472}},
		{"tb70d", 0xEBD, false, TraceName{Module: "TB70", Routine: "PART_C", Rel: 0x13, Line: 471}},
	}

	programs := map[string]*Program{}

	for _, c := range cases {
		p := programs[c.image]
		if p == nil {
			p = readTB70Image(t, c.image)
			programs[c.image] = p
		}

		if got := p.TraceName(c.pc, c.exact); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: TraceName(%08X, %v) = %+v, want %+v", c.image, c.pc, c.exact, got, c.want)
		}
	}

	var none *Program
	if got := none.TraceName(0x400, false); !reflect.DeepEqual(got, TraceName{Rel: 0x400}) {
		t.Errorf("no program: %+v", got)
	}
}

// inlineProgram is a program of one module, M, with a routine OUTER at
// 1000 (hex) of 100 bytes, and in it code expanded in line: MIDDLE's from
// 1010 to 1050, for the call on line 20, and inside that INNER's from 1020
// to 1030, for the call on line 31; and a stretch with no code in it, at
// 1060. The marks are written as govax's MACRO writes them: routine begin
// records, entered without a call, in the order of their addresses.
func inlineProgram(t *testing.T) *Program {
	t.Helper()

	b := &builder{prog: &Program{Skipped: map[byte]int{}}}
	b.mod = &Module{Name: "M", Symbols: symtab.New()}
	b.mod.Psects = []Psect{{Name: "$CODE", Address: 0x1000, Size: 0x100}}
	b.mod.Routines = []*Routine{{Name: "OUTER", Address: 0x1000}}

	for _, mark := range []struct {
		addr uint32
		name string
	}{
		{0x1010, dbgtable.InlineRecordName("MIDDLE", 20)},
		{0x1020, dbgtable.InlineRecordName("INNER", 31)},
		{0x1030, dbgtable.InlineEndName},
		{0x1050, dbgtable.InlineEndName},
		{0x1060, dbgtable.InlineRecordName("EMPTY", 40)},
		{0x1060, dbgtable.InlineEndName},
	} {
		if !b.inlineRecord(0x80, mark.addr, mark.name) {
			t.Fatalf("%q isn't taken for a mark", mark.name)
		}
	}

	// A routine entered by JSB, and a called routine of a mark's name,
	// are routines.
	if b.inlineRecord(0x80, 0x1070, "SUBR") || b.inlineRecord(0, 0x1070, dbgtable.InlineEndName) {
		t.Fatal("a routine is taken for a mark")
	}

	// A row for each 16 bytes, its line 100 (hex) more than its address's
	// low byte.
	for pc := uint32(0x1000); pc < 0x1100; pc += 0x10 {
		b.mod.Lines = append(b.mod.Lines, Line{Line: 0x100 + int(pc&0xFF), Address: pc, Length: 0x10})
	}

	b.finishInlines()

	for _, r := range b.mod.Routines {
		r.Size = 0x100
	}

	b.prog.Modules = []*Module{b.mod}

	return b.prog
}

// TestInlines: the marks of code expanded in line become the module's
// stretches, nested, an empty one dropped (inline.go).
func TestInlines(t *testing.T) {
	m := inlineProgram(t).Modules[0]

	want := []Inline{
		{Start: 0x1020, End: 0x1030, Routine: "INNER", Line: 31, Depth: 1},
		{Start: 0x1010, End: 0x1050, Routine: "MIDDLE", Line: 20, Depth: 0},
	}
	if !reflect.DeepEqual(m.Inlines, want) {
		t.Errorf("the stretches are %+v, want %+v", m.Inlines, want)
	}
}

// TestTraceNameInlined: a PC in code expanded in line is named by the
// routine the code came from, with a row for each call that was expanded,
// each at its call's line, the last the routine the code is part of
// (traceback.go's inlined). A return address is named by the byte before
// it, as its line is: the call that ends a stretch is in it.
func TestTraceNameInlined(t *testing.T) {
	p := inlineProgram(t)

	outer := func(rel uint32, line int) TraceName {
		return TraceName{Module: "M", Routine: "OUTER", Rel: rel, Line: line}
	}

	cases := []struct {
		pc    uint32
		exact bool
		want  TraceName
	}{
		// OUTER's own code, before and after.
		{0x1008, true, outer(0x08, 0x100)},
		{0x1058, true, outer(0x58, 0x150)},

		// In MIDDLE's code only.
		{0x1014, true, TraceName{Module: "M", Routine: "MIDDLE", Rel: 0x04, Line: 0x110, Callers: []TraceName{outer(0x14, 20)}}},
		{0x1040, true, TraceName{Module: "M", Routine: "MIDDLE", Rel: 0x30, Line: 0x140, Callers: []TraceName{outer(0x40, 20)}}},

		// In INNER's, inside MIDDLE's.
		{0x1024, true, TraceName{Module: "M", Routine: "INNER", Rel: 0x04, Line: 0x120, Callers: []TraceName{
			{Module: "M", Routine: "MIDDLE", Rel: 0x14, Line: 31}, outer(0x24, 20),
		}}},

		// A stretch's first address, and the address after its last: as
		// a fault's PC, and as a return address.
		{0x1020, true, TraceName{Module: "M", Routine: "INNER", Rel: 0, Line: 0x120, Callers: []TraceName{
			{Module: "M", Routine: "MIDDLE", Rel: 0x10, Line: 31}, outer(0x20, 20),
		}}},
		{0x1020, false, TraceName{Module: "M", Routine: "MIDDLE", Rel: 0x10, Line: 0x110, Callers: []TraceName{outer(0x20, 20)}}},
		{0x1050, true, outer(0x50, 0x150)},
		{0x1050, false, TraceName{Module: "M", Routine: "MIDDLE", Rel: 0x40, Line: 0x140, Callers: []TraceName{outer(0x50, 20)}}},
	}

	for _, c := range cases {
		if got := p.TraceName(c.pc, c.exact); !reflect.DeepEqual(got, c.want) {
			t.Errorf("TraceName(%04X, %v) =\n%+v, want\n%+v", c.pc, c.exact, got, c.want)
		}
	}
}

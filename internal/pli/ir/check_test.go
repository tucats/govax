package ir

import (
	"strings"
	"testing"
)

// TestCheckRefuses breaks a good routine in each way Check looks for, and
// expects Check to say so: a pass that leaves one of these behind would
// have the code generator write wrong code.
func TestCheckRefuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		spoil func(r *Routine)
		want  string
	}{
		{"no terminator", func(r *Routine) { r.Blocks[0].End = nil }, "no terminator"},
		{"jump outside", func(r *Routine) { r.Blocks[0].End = &Jump{To: &Block{Name: "X"}} }, "not in the layout"},
		{"frame not longwords", func(r *Routine) { r.FrameSize = 6 }, "frame of 6"},
		{"slot outside", func(r *Routine) { r.Slots[0].Offset = -12 }, "outside the frame"},
		{"slots overlap", func(r *Routine) { r.Slots[1].Offset = -5 }, "overlap"},
		{"store into data", func(r *Routine) {
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Datum: r.Data[0]}, Value: &Const{Value: 1, W: Byte}})
		}, "constant data"},
		{"store past a slot", func(r *Routine) {
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: r.Slots[1]}, Value: &Const{Value: 1, W: Long}})
		}, "4 bytes at W"},
		{"operand width", func(r *Routine) {
			op := &Op{Kind: Add, Left: &Load{From: Mem{Slot: r.Slots[1]}, W: Word}, Right: &Const{Value: 1, W: Long}}
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: r.Slots[0]}, Value: op})
		}, "is .W where .L is needed"},
		{"constant too big", func(r *Routine) {
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: r.Slots[1]}, Value: &Const{Value: 40000, W: Word}})
		}, "doesn't fit"},
		{"empty conversion", func(r *Routine) {
			cvt := &Convert{To: Long, From: &Const{Value: 1, W: Long}}
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: r.Slots[0]}, Value: cvt})
		}, "same width"},
		{"neg of two", func(r *Routine) {
			op := &Op{Kind: Neg, Left: &Const{Value: 1, W: Long}, Right: &Const{Value: 1, W: Long}}
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: r.Slots[0]}, Value: op})
		}, "wrong number of operands"},
		{"foreign slot", func(r *Routine) {
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Assign{To: Mem{Slot: &Slot{Name: "Z", Size: 4}}, Value: &Const{Value: 1, W: Long}})
		}, "isn't the routine's"},
		{"move past a datum", func(r *Routine) {
			r.Blocks[0].Stmts = append(r.Blocks[0].Stmts, &Move{To: Text{At: Mem{Slot: r.Slots[0]}, Length: 4}, From: Text{At: Mem{Datum: r.Data[0]}, Length: 5}})
		}, "5 bytes at $K1"},
	}

	if err := Check(goodRoutine()); err != nil {
		t.Fatalf("the good routine fails: %v", err)
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			r := goodRoutine()
			c.spoil(r)

			err := Check(r)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Check = %v, want an error saying %q", err, c.want)
			}
		})
	}
}

// goodRoutine is a small routine Check accepts: a longword and a word in
// an 8-byte frame, a text datum, and one block assigning and returning.
func goodRoutine() *Routine {
	l := &Slot{Name: "L", Kind: Variable, Offset: -4, Size: 4}
	w := &Slot{Name: "W", Kind: Variable, Offset: -8, Size: 2}
	k := &Datum{Name: "$K1", Kind: TextDatum, Text: "ABCD"}
	b := &Block{
		Name: "B1",
		Stmts: []Stmt{
			&Assign{To: Mem{Slot: w}, Value: &Convert{To: Word, From: &Load{From: Mem{Slot: l}, W: Long}}},
			&Move{To: Text{At: Mem{Slot: l}, Length: 4}, From: Text{At: Mem{Datum: k}, Length: 4}},
		},
		End: &Return{Status: &Const{Value: Normal, W: Long}},
	}

	return &Routine{Name: "R", Main: true, FrameSize: 8, Slots: []*Slot{l, w}, Data: []*Datum{k}, Blocks: []*Block{b}}
}

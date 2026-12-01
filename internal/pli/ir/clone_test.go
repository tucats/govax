package ir

import (
	"reflect"
	"testing"
)

// TestCloneValue: a copy is equal to what it copies, and shares no node.
func TestCloneValue(t *testing.T) {
	t.Parallel()

	slot := &Slot{Name: "I", Offset: -4, Size: 4}
	index := &Load{From: Mem{Slot: slot}, W: Long}
	values := []Value{
		&Register{N: 3}, &Arg{N: 1}, &Const{Value: 7, W: Word},
		&Load{From: Mem{Slot: slot, Index: index, Scale: 4}, W: Long},
		&Addr{Of: Mem{Slot: slot}}, &CodeAddr{}, &GlobalAddr{Name: "X"},
		&Op{Kind: Add, Left: index, Right: &Const{Value: 1, W: Long}},
		&Wide{Kind: WideMul, Left: index, Right: index, Shift: 2},
		&Field{At: Mem{Slot: slot, Bit: index}, Size: &Const{Value: 1, W: Long}},
		&BitOrder{Left: index, Right: index}, &Convert{To: Word, From: index},
		&Symbolic{Name: "SS$_NORMAL", W: Long},
	}

	for _, v := range values {
		c := CloneValue(v)
		if !reflect.DeepEqual(c, v) {
			t.Errorf("CloneValue(%#v) = %#v", v, c)
		}

		if c == v {
			t.Errorf("CloneValue(%#v) is the same node", v)
		}
	}

	op := CloneValue(values[7]).(*Op)
	if op.Left == index {
		t.Error("the copy of an operation shares its operand")
	}
}

// TestCloneCond: a longword comparison, or And, Or, and Not of them, is
// copied; one with statements of its own isn't.
func TestCloneCond(t *testing.T) {
	t.Parallel()

	cmp := &Cmp{Rel: Lt, Left: &Const{Value: 1, W: Long}, Right: &Const{Value: 2, W: Long}}

	if c, ok := CloneCond(&Not{Of: &And{Left: cmp, Right: &Or{Left: cmp, Right: cmp}}}); !ok || c == nil {
		t.Error("And, Or, and Not of comparisons weren't copied")
	}

	if _, ok := CloneCond(&Cmp{Rel: Lt, Left: cmp.Left, Right: cmp.Right, Before: []Stmt{&Line{}}}); ok {
		t.Error("a comparison with statements of its own was copied")
	}

	if _, ok := CloneCond(&TextCmp{}); ok {
		t.Error("a character comparison was copied")
	}
}

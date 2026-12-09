package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
)

// TestCharacteristicServices: $SNDJBC's DEFINE_CHARACTERISTIC and
// DELETE_CHARACTERISTIC, a queue's characteristic items, and $GETQUI's
// DISPLAY_CHARACTERISTIC and QUI$_CHARACTERISTICS (Phase 158, subtask 4).
func TestCharacteristicServices(t *testing.T) {
	env, a, _ := jobServiceFixture(t)

	for _, step := range []struct {
		function string
		itmlst   uint32
		want     uint32
	}{
		{"DEFINE_CHARACTERISTIC", a.items(sjcItem(a, "CHARACTERISTIC_NAME", "L158_C1"), sjcItem(a, "CHARACTERISTIC_NUMBER", 23)), jbcNormal},
		{"DEFINE_CHARACTERISTIC", a.items(sjcItem(a, "CHARACTERISTIC_NAME", "L158_C2"), sjcItem(a, "CHARACTERISTIC_NUMBER", 42)), jbcNormal},
		{"DEFINE_CHARACTERISTIC", a.items(sjcItem(a, "CHARACTERISTIC_NAME", "L158_C3")), jbcMisReqPar},
		{"CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "L158$BATCH"), sjcItem(a, "BATCH", nil),
			sjcItem(a, "CHARACTERISTIC_NAME", "L158_C2"), sjcItem(a, "CHARACTERISTIC_NUMBER", 23)), jbcNormal},
		{"DELETE_CHARACTERISTIC", a.items(sjcItem(a, "CHARACTERISTIC_NAME", "L158_C1")), vmsdef.Symbols["JBC$_REFERENCED"]},
		{"DELETE_CHARACTERISTIC", a.items(sjcItem(a, "CHARACTERISTIC_NAME", "NONE")), jbcNoSuchChar},
		{"ALTER_QUEUE", a.items(sjcItem(a, "QUEUE", "L158$BATCH"), sjcItem(a, "CHARACTERISTIC_NAME", "NONE")), jbcNoSuchChar},
	} {
		if _, st := sndjbc(t, env, a, step.function, step.itmlst, true); st != step.want {
			t.Errorf("%s: %#x, want %#x", step.function, st, step.want)
		}
	}

	ask := func(q QueueQuery) (QueueInfo, uint32) {
		t.Helper()

		return env.QueueInformation(q)
	}

	info, st := ask(QueueQuery{Function: quiCode("DISPLAY_QUEUE"), Name: "L158$BATCH", HasName: true})
	if mask, _ := info.Item(quiCode("CHARACTERISTICS")); st != jbcNormal || characteristicList([]byte(mask)) != "23,42" || len(mask) != 16 {
		t.Errorf("CHARACTERISTICS: %#x %q", st, mask)
	}

	if got := env.ItemText(FormCharacteristics, string(characteristicMask([]int{23, 42})), StyleLIB); got != "23,42" {
		t.Errorf("text %q", got)
	}

	// By name (the name wins over a number), by number, a wildcard walk.
	info, st = ask(QueueQuery{Function: quiCode("DISPLAY_CHARACTERISTIC"), Name: "l158_c1", HasName: true, HasNumber: true})
	if st != jbcNormal || quiLong(info, "CHARACTERISTIC_NUMBER") != 23 {
		t.Errorf("by name: %#x %d", st, quiLong(info, "CHARACTERISTIC_NUMBER"))
	}

	info, st = ask(QueueQuery{Function: quiCode("DISPLAY_CHARACTERISTIC"), Number: 42, HasNumber: true})
	if st != jbcNormal || quiText(info, "CHARACTERISTIC_NAME") != "L158_C2" {
		t.Errorf("by number: %#x %q", st, quiText(info, "CHARACTERISTIC_NAME"))
	}

	if _, st := ask(QueueQuery{Function: quiCode("DISPLAY_CHARACTERISTIC"), Number: 7, HasNumber: true}); st != jbcNoSuchChar {
		t.Errorf("number 7: %#x", st)
	}

	for i, want := range []string{"L158_C1", "L158_C1", "L158_C2", "", "L158_C1"} {
		flags := uint32(0)
		if i == 1 {
			flags = quiFreeze
		}

		info, st := ask(QueueQuery{Function: quiCode("DISPLAY_CHARACTERISTIC"), Name: "L158*", HasName: true, Flags: flags})
		if got := quiText(info, "CHARACTERISTIC_NAME"); want == "" && st != jbcNoMoreChar || want != "" && got != want {
			t.Errorf("walk %d: %#x %q, want %q", i, st, got, want)
		}
	}

	// The items VMS 7.1 refused.
	for _, c := range []struct {
		q       QueueQuery
		outputs []uint16
		refused bool
	}{
		{QueueQuery{Function: quiCode("DISPLAY_QUEUE"), HasNumber: true}, nil, true},
		{QueueQuery{Function: quiCode("DISPLAY_QUEUE"), HasFlags: true}, nil, false},
		{QueueQuery{Function: quiCode("TRANSLATE_QUEUE"), HasFlags: true}, nil, true},
		{QueueQuery{Function: quiCode("TRANSLATE_QUEUE")}, []uint16{quiCode("QUEUE_NAME")}, false},
		{QueueQuery{Function: quiCode("TRANSLATE_QUEUE")}, []uint16{quiCode("JOB_LIMIT")}, true},
		{QueueQuery{Function: quiCode("DISPLAY_CHARACTERISTIC"), HasNumber: true}, nil, false},
	} {
		if got := quiItemsRefused(c.q, c.outputs); got != c.refused {
			t.Errorf("%+v %v: refused %v", c.q, c.outputs, got)
		}
	}
}

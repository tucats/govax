package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// The bits of a record statement's control longword, which PLIG$READ,
// PLIG$WRITE, PLIG$REWRITE, and PLIG$DELETE take (PLIRTL_RECORD.MAR's
// RC_ bits; PHASE-129's A.14).
const (
	rcData    = 1 << 0  // INTO or FROM: the data argument is its descriptor
	rcSet     = 1 << 1  // SET: the data argument is the pointer's address
	rcKey     = 1 << 2  // KEY or KEYFROM: the key argument is its value's descriptor
	rcKeyTo   = 1 << 3  // KEYTO: the keyto argument is its variable's descriptor
	rcOptions = 4       // OPTIONS' bits (sema's Rec...) from here
	rcIndex   = 1 << 16 // OPTIONS(INDEX_NUMBER): in the options block
	rcFixCtl  = 1 << 17 // FIXED_CONTROL_FROM or _TO: its descriptor there
	rcRecID   = 1 << 18 // RECORD_ID: its array's address there
	rcRecIDTo = 1 << 19 // RECORD_ID_TO: its array's address there
)

// The options block, in the frame, which a record statement's options
// argument addresses when it has an OPTIONS value (PLIRTL_RECORD.MAR's
// OB_ fields).
const (
	obIndex   = 0  // INDEX_NUMBER's value
	obFixCtl  = 4  // FIXED_CONTROL_FROM's or _TO's descriptor's address
	obRecID   = 8  // RECORD_ID's array's address
	obRecIDTo = 12 // RECORD_ID_TO's
	obSize    = 16
)

// record lowers READ, WRITE, REWRITE, or DELETE (PHASE-129's A.14): one
// call, (file, control, data, key, keyto, options), the arguments a
// statement doesn't have 0. The data is INTO's or FROM's variable by
// descriptor: a scalar CHARACTER VARYING one's class VS, whose current
// length GOVAX$PLIRTL reads (FROM) or sets (INTO); any other's storage as
// a fixed string of its bytes, class S, copied whole. SET's is the
// pointer variable's address, which GOVAX$PLIRTL stores the buffer's
// address in. KEY's or KEYFROM's value and KEYTO's variable are given by
// their descriptors, as a PUT's and a GET's items are, since what they
// convert to or from is the file's key type, which only the open file
// knows (A.4).
func (l *lowerer) record(s *sema.Record) {
	zero := func() Value { return &Const{Value: 0, W: Long} }

	control := 0
	data := zero()

	switch {
	case s.Data != nil && s.Varying:
		control |= rcData
		t := s.Data.Type()
		data = &Addr{Of: l.described(Descriptor{Class: ClassVS, Dtype: DtypeVT, Length: t.Length},
			l.placeOf(s.Data), "a record statement's VARYING variable's descriptor")}
	case s.Data != nil:
		control |= rcData
		data = &Addr{Of: l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: s.Size},
			l.placeOf(s.Data), "a record statement's variable's storage, described")}
	case s.Set != nil:
		control |= rcSet
		data = &Addr{Of: l.placeOf(s.Set)}
	}

	control |= s.Options << rcOptions

	key, keyto := zero(), zero()

	if s.Key != nil {
		control |= rcKey
		key = &Addr{Of: l.item(s.Key)}
	}

	if s.KeyTo != nil {
		control |= rcKeyTo
		t := s.KeyTo.Type()

		if t.Kind == sema.Character && t.Varying {
			keyto = &Addr{Of: l.described(Descriptor{Class: ClassVS, Dtype: DtypeVT, Length: t.Length},
				l.placeOf(s.KeyTo), "KEYTO's VARYING variable's descriptor")}
		} else {
			keyto = &Addr{Of: l.itemAt(t, l.placeOf(s.KeyTo))}
		}
	}

	options := zero()

	if s.Index != nil || s.FixedControl != nil || s.RecordID != nil || s.RecordIDTo != nil {
		block := l.temporary(Temporary, obSize, "a record statement's options block")
		options = &Addr{Of: Mem{Slot: block}}

		if s.Index != nil {
			control |= rcIndex
			l.add(&Assign{To: Mem{Slot: block, Offset: obIndex}, Value: l.long(s.Index)})
		}

		if s.FixedControl != nil {
			control |= rcFixCtl
			d := l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: s.FixedSize},
				l.placeOf(s.FixedControl), "a record's fixed control's storage, described")
			l.add(&Assign{To: Mem{Slot: block, Offset: obFixCtl}, Value: &Addr{Of: d}})
		}

		if s.RecordID != nil {
			control |= rcRecID
			l.add(&Assign{To: Mem{Slot: block, Offset: obRecID}, Value: &Addr{Of: l.placeOf(s.RecordID)}})
		}

		if s.RecordIDTo != nil {
			control |= rcRecIDTo
			l.add(&Assign{To: Mem{Slot: block, Offset: obRecIDTo}, Value: &Addr{Of: l.placeOf(s.RecordIDTo)}})
		}
	}

	routine := map[sema.RecordKind]string{
		sema.RecordRead: ReadRtn, sema.RecordWrite: WriteRtn,
		sema.RecordRewrite: RewriteRtn, sema.RecordDelete: DeleteRtn,
	}[s.Kind]

	l.add(&Call{Routine: routine, Args: []Value{
		l.long(s.File), &Const{Value: int64(control), W: Long}, data, key, keyto, options,
	}})
}

// fileBuiltin lowers CALL of a file-handling built-in subroutine
// (PHASE-129's A.11): PLIG$ and its name, with the file's block, then
// EXTEND's or SPACEBLOCK's count, or DISPLAY's structure's storage as a
// fixed string, class S, which GOVAX$PLIRTL fills as far as it reaches.
func (l *lowerer) fileBuiltin(s *sema.FileBuiltin) {
	args := []Value{l.long(s.File)}

	switch {
	case s.Value != nil:
		args = append(args, l.long(s.Value))
	case s.Target != nil:
		args = append(args, &Addr{Of: l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: s.Size},
			l.placeOf(s.Target), "DISPLAY's structure's storage, described")})
	}

	l.add(&Call{Routine: "PLIG$" + s.Name, Args: args})
}

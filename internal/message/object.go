package message

import (
	"time"

	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/obj"
)

// This file writes a compilation's object module, record for record as VMS
// 7.1's Message utility writes one (docs/planning/MESSAGE-FORMAT.md,
// section 5). The linker needs nothing special to link it: the message
// section is data in program sections with the VEC attribute, and the
// symbols are absolute global symbols.

// ObjectOptions says what an object module is to hold.
type ObjectOptions struct {
	// Module is the module's name. The command chooses it: .TITLE's
	// name, the source file's, or the object file's.
	Module string

	// Language names the program that wrote the module, in the module's
	// language processor record.
	Language string

	// Created is the module's creation time.
	Created time.Time

	// NoSymbols leaves the global symbols out (/NOSYMBOLS).
	NoSymbols bool

	// NoText leaves the message section out (/NOTEXT). The module then
	// defines the symbols and holds nothing else.
	NoText bool

	// Pointer, when not empty, is a message file's specification
	// (/FILE_NAME). The module then holds a pointer to that file in
	// place of the messages' text, whatever NoText says.
	Pointer string
}

// objectRecordLimit is the longest record of a message object module, and
// the size that its header declares: the object language's own limit.
const objectRecordLimit = 2048

// The program sections of a message module, by number. Section 0 is $ABS$,
// which holds the absolute symbols.
const (
	psectAbsolute = iota // $ABS$
	psectSection         // the message section, or the pointer
	psectHead            // the 16 bytes that begin an image's message vector
	psectOffset          // this module's longword: the distance to its section
	psectEnd             // the zero longword that ends the vector's list
)

// Program section attributes, as the object language's flag bits.
const (
	psectFlagsAbsolute = 0x01C0 // EXE,RD,WRT: $ABS$ as every language writes it
	psectFlagsVector   = 0x0289 // PIC,REL,RD,VEC
	psectOverlaid      = 0x0004 // OVR: every module's copy is the same bytes
	psectWritable      = 0x0100 // WRT: a pointer module's sections
)

// alignLongword is longword alignment, as a power of two.
const alignLongword = 2

// Object makes the object module of a compilation that succeeded.
func (r *Result) Object(opts ObjectOptions) (*obj.Module, error) {
	version := r.Ident
	if version == "" {
		version = "0"
	}

	created := obj.FormatTime(opts.Created)

	m := &obj.Module{Records: []obj.Record{
		&obj.MainHeader{
			MaxRecordSize: objectRecordLimit,
			Name:          opts.Module,
			Version:       version,
			Created:       created,
			Patched:       created,
		},
		&obj.TextHeader{Type: obj.HdrLNM, Text: opts.Language},
	}}

	// The data that the module stores: a pointer, the messages, or
	// nothing.
	var (
		data  []byte
		names = [...]string{"MSG$SECTION", "MSG$AAAAAAAAAAA", "MSG$AAAAAAAAAAB", "MSG$AAAAAAAAAAC"}
		flags = uint16(psectFlagsVector)
		err   error
	)

	switch {
	case opts.Pointer != "":
		data, err = section.Pointer{File: opts.Pointer}.Bytes()
		names = [...]string{"MSGPTR$SECTION", "MSGPTR$AAAAAAAA", "MSGPTR$AAAAAAAB", "MSGPTR$AAAAAAAC"}
		flags |= psectWritable
	case !opts.NoText:
		data, err = r.Section.Bytes()
	}

	if err != nil {
		return nil, err
	}

	// One record defines all the program sections.
	psects := []obj.Subrecord{
		&obj.Psect{Name: "$ABS$", Flags: psectFlagsAbsolute},
	}

	if data != nil {
		psects = append(psects,
			&obj.Psect{Name: names[0], Flags: flags, Alloc: uint32(len(data))},
			&obj.Psect{Name: names[1], Align: alignLongword, Flags: flags | psectOverlaid, Alloc: uint32(len(section.VectorHeader))},
			&obj.Psect{Name: names[2], Align: alignLongword, Flags: flags, Alloc: 4},
			&obj.Psect{Name: names[3], Align: alignLongword, Flags: flags | psectOverlaid, Alloc: 4},
		)
	}

	m.Records = append(m.Records, &obj.GSD{Subrecords: psects})

	if !opts.NoSymbols {
		m.Records = append(m.Records, r.symbolRecords()...)
	}

	if data != nil {
		m.Records = append(m.Records, textRecords(data)...)
	}

	m.Records = append(m.Records, &obj.EOM{})

	return m, nil
}

// symbolRecords are the records that define the global symbols: the symbol
// last defined first, and a record ended when one more symbol would make it
// longer than a record may be.
func (r *Result) symbolRecords() []obj.Record {
	var (
		records []obj.Record
		current *obj.GSD
		size    int
	)

	for i := len(r.Symbols) - 1; i >= 0; i-- {
		s := r.Symbols[i]

		// A definition is its type, data type, flags, section, value,
		// and counted name.
		entry := 10 + len(s.Name)

		if current == nil || size+entry > objectRecordLimit {
			current = &obj.GSD{}
			records = append(records, current)
			size = 1 // the record's type
		}

		current.Subrecords = append(current.Subrecords, &obj.Symbol{
			Type:  obj.GSDSymbol,
			Flags: obj.SymDEF,
			Psect: psectAbsolute,
			Value: s.Value,
			Name:  s.Name,
		})
		size += entry
	}

	return records
}

// textRecords are the records that store a module's data: the head of the
// message vector, the longword that leads to this module's section, the
// zero that ends the list, and the section itself.
func textRecords(data []byte) []obj.Record {
	var (
		setBase   = obj.OpSetRelocBase
		stackBase = mustOp("STA_PB")
		stackByte = mustOp("STA_SB")
	)

	// at is the two commands that move the linker to the start of a
	// program section.
	at := func(psect uint16) []obj.Command {
		return []obj.Command{{Op: stackBase, Psect: psect}, {Op: setBase}}
	}

	var commands []obj.Command

	commands = append(commands, at(psectHead)...)
	commands = append(commands, obj.Command{Op: obj.OpStoreImmediate, Data: section.VectorHeader[:]})

	// The longword's value is the distance from itself to the section:
	// the linker stores the section's address relative to the longword
	// (store position-independent relocatable reference, after the -1
	// that asks for that form).
	commands = append(commands, at(psectOffset)...)
	commands = append(commands,
		obj.Command{Op: stackByte, Value: 0xFF},
		obj.Command{Op: stackBase, Psect: psectSection},
		obj.Command{Op: mustOp("STO_PIRR")},
	)

	// Four bytes of zero: store the byte 0 four times.
	commands = append(commands, at(psectEnd)...)
	commands = append(commands,
		obj.Command{Op: stackByte, Value: 0},
		obj.Command{Op: stackByte, Value: 4},
		obj.Command{Op: obj.OpStoreRepeatByte},
	)

	commands = append(commands, at(psectSection)...)

	// The size of what is in the record so far: the record's type and
	// the commands above, of 21, 10, 9, and 4 bytes.
	const preamble = 1 + 21 + 10 + 9 + 4

	var (
		records []obj.Record
		size    = preamble
	)

	// The data goes in pieces of 128 bytes, the most that one store
	// immediate command holds. A record ends when the next piece would
	// make it too long, and the next record goes straight on.
	for len(data) > 0 {
		n := min(len(data), obj.MaxImmediate)

		if size+1+n > objectRecordLimit {
			records = append(records, &obj.TIR{Type: obj.RecTIR, Commands: commands})
			commands, size = nil, 1
		}

		commands = append(commands, obj.Command{Op: obj.OpStoreImmediate, Data: data[:n]})
		size += 1 + n
		data = data[n:]
	}

	return append(records, &obj.TIR{Type: obj.RecTIR, Commands: commands})
}

// mustOp finds an object language command by name. The names are constants
// of this file, so a name that is not found is a mistake in it.
func mustOp(name string) obj.Op {
	op, ok := obj.OpByName(name)
	if !ok {
		panic("message: no object language command " + name)
	}

	return op
}

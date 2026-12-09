package librtl

import (
	"encoding/binary"
	"strings"

	"github.com/tucats/govax/internal/corevms"
)

// LIB$PARSE_NCB (docs/planning/PHASE-158, V.36, V.42, D.13): a DECnet
// network connect block, the text a program names a remote task by,
// turned into an item list. No manual at hand describes the routine;
// VMS 7.1's answers to testdata/lib158's LIB158A and LIB158Y settled
// what govax does.
//
// A connect block is a node, an optional access control string in
// quotation marks, two colons, and the task in quotation marks:
//
//	NODE"USER PASSWORD ACCOUNT"::"TASK=FOO"
//
// The item list has an item for the node and one for the task, each a
// word length (the 4 bytes of the length and code words included), a
// word code, and the name's characters, with nothing between items:
//
//	08 00 0B 00 'NODE'  07 00 0D 00 'FOO'

// The item codes.
const (
	ncbNode = 0x0B // the node's name or address
	ncbTask = 0x0D // the task's name
)

// ncbItemHeader is the bytes before an item's name: its length and code
// words.
const ncbItemHeader = 4

// parseNCB returns the node and task names in the connect block s, and
// whether s is one LIB$PARSE_NCB takes. The task part must be "TASK=name"
// or "0=name" (object 0 is a task named by its name); an object number
// or name, optional data (anything after a slash), or no node is a
// syntax error (V.36, V.42). The access control string, account
// included, is dropped. Whether TASK is read in either case, and what a
// node name may hold, weren't tried: govax takes TASK in either case and
// any characters but a quotation mark or colon in the node
// (unconfirmed).
func parseNCB(s string) (node, task string, ok bool) {
	i := strings.IndexAny(s, "\":")
	if i <= 0 {
		return "", "", false
	}

	node, rest := s[:i], s[i:]

	// The access control string, between quotation marks.
	if rest[0] == '"' {
		end := strings.IndexByte(rest[1:], '"')
		if end < 0 {
			return "", "", false
		}

		rest = rest[end+2:]
	}

	// Two colons, then the task in quotation marks, ending the block.
	rest, found := strings.CutPrefix(rest, "::")
	if !found || len(rest) < 2 || rest[0] != '"' || rest[len(rest)-1] != '"' {
		return "", "", false
	}

	inner := rest[1 : len(rest)-1]
	if strings.ContainsAny(inner, "\"/") {
		return "", "", false
	}

	object, name, found := strings.Cut(inner, "=")
	if !found || name == "" || object != "0" && !strings.EqualFold(object, "TASK") {
		return "", "", false
	}

	return node, name, true
}

// ncbItem returns one item of the list: its length and code words, then
// the name.
func ncbItem(code uint16, name string) []byte {
	item := make([]byte, ncbItemHeader, ncbItemHeader+len(name))
	binary.LittleEndian.PutUint16(item[0:2], uint16(ncbItemHeader+len(name)))
	binary.LittleEndian.PutUint16(item[2:4], code)

	return append(item, name...)
}

// libParseNCB is LIB$PARSE_NCB:
//
//	status = LIB$PARSE_NCB(ncb, item-list, length)
//
// It reads the connect block ncb (by descriptor) and writes its item
// list into the string item-list, then the list's length into the word
// at length. A block it doesn't take is LIB$_SYNTAXERR, with nothing
// written. Arguments past the third aren't touched (Y03).
//
// VMS 7.1 writes item-list as a fixed string whatever its class: it
// reads the descriptor's pointer (an access violation at address 4 when
// the argument is missing, A01), then its length, and doesn't allocate
// a dynamic string. An item that doesn't fit what is left of the string
// isn't written (Y04), nor is any after it, and the length is of what
// was; govax then returns LIB$_STRTRU (unconfirmed: VMS's status was
// hidden by the access violation the probe's missing length caused).
// The length is required: without it the write to address 0 is
// SS$_ACCVIO, signaled, as on VMS 7.1 (Y01).
func libParseNCB(env *corevms.Environment, argv []uint32) (uint32, error) {
	text, err := readString(env, arg(argv, 0))
	if err != nil {
		return stringFailure(env, err)
	}

	node, task, ok := parseNCB(text)
	if !ok {
		return libSyntaxErr, nil
	}

	mem, c := env.Memory(), env.CPU()
	out := arg(argv, 1)

	ptr, err := mem.LoadLongword(c, out+4)
	if err != nil {
		return memoryFault(env, err)
	}

	size, err := mem.LoadWord(c, out)
	if err != nil {
		return memoryFault(env, err)
	}

	status, written := ssNormal, uint32(0)

	for _, item := range [][]byte{ncbItem(ncbNode, node), ncbItem(ncbTask, task)} {
		if written+uint32(len(item)) > uint32(size) {
			status = libStrTru

			break
		}

		if err := mem.Store(c, ptr+written, item); err != nil {
			return memoryFault(env, writing(err))
		}

		written += uint32(len(item))
	}

	if err := mem.StoreWord(c, arg(argv, 2), uint16(written)); err != nil {
		return memoryFault(env, writing(err))
	}

	return status, nil
}

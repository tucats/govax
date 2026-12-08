package hfsrtl

import (
	"encoding/binary"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/vmstime"
)

// The conditions the routines return beyond hfs's.
var (
	// statusESS is RMS$_ESS, "expanded string area too short": a name
	// result longer than the caller's string, which holds as much as fits.
	statusESS = uint32(vmsdef.Symbols["RMS$_ESS"])

	// statusBadParam is SS$_BADPARAM: an item code HFS$GET_ATTRIBUTES
	// doesn't know.
	statusBadParam = uint32(vmsdef.Symbols["SS$_BADPARAM"])
)

// writeName returns s in the string argument i describes, and its length
// in the word argument lengthArg points to (if given; -1 for none): a
// result that doesn't fit is truncated, RMS$_ESS.
func writeName(env *corevms.Environment, argv []uint32, i, lengthArg int, s string) (uint32, error) {
	addr := arg(argv, i)
	if addr == 0 {
		return hfs.StatusNormal, nil
	}

	stored, truncated, err := librtl.WriteString(env, addr, s)
	if err != nil {
		return fault(env, err)
	}

	if lengthArg >= 0 {
		if err := storeWord(env, argv, lengthArg, stored); err != nil {
			return fault(env, err)
		}
	}

	if truncated {
		return statusESS, nil
	}

	return hfs.StatusNormal, nil
}

// isHostFile is HFS$IS_HOST_FILE(name, [flags]): HFS$_HOSTFILE (a
// success) when RMS places name on the host, HFS$_NOTHOSTFILE (a warning)
// when on a volume; HFS$M_HOST makes any name a host file. It opens
// nothing, so it asks no privilege.
func isHostFile(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	_, st, err := hostName(env, argv, 0, flags&vmsdef.HFSMHost != 0)
	if err != nil {
		return fault(env, err)
	}

	if st == hfs.StatusNormal {
		return vmsdef.HFSHostFile, nil
	}

	return st, nil
}

// parse is HFS$PARSE(name, result, [result length], [default type],
// [flags]): the host path a host name opens, with the default type (".LIS"
// or "LIS") added as RMS's commands add one, and with HFS$M_FOLD the
// host's spelling of a name not found as given. A volume's name is
// HFS$_NOTHOSTFILE. Whether the file is there isn't asked.
func parse(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 4)
	if err != nil {
		return fault(env, err)
	}

	path, st, err := hostName(env, argv, 0, flags&vmsdef.HFSMHost != 0)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	def, err := stringArg(env, argv, 3)
	if err != nil {
		return fault(env, err)
	}

	path = withDefaultType(path, def)

	if flags&vmsdef.HFSMFold != 0 {
		path = folded(path)
	}

	return writeName(env, argv, 1, 2, path)
}

// getAttributes is HFS$GET_ATTRIBUTES(name, handle, item list): the
// attributes of the host file a name names, or (name 0) of the file a
// handle has open, written to the items an item list 3 asks for (HFI$_
// codes). An open file's size is what it holds now (a file being written
// whole: what has been written); its date and the rest are the host
// file's of its name, if there is one.
func getAttributes(env *corevms.Environment, argv []uint32) (uint32, error) {
	ctx := hostContext(env)

	var (
		attrs hfs.Attributes
		f     *openFile
	)

	if arg(argv, 0) != 0 {
		path, st, err := hostName(env, argv, 0, false)
		if err != nil {
			return fault(env, err)
		}

		if st != hfs.StatusNormal {
			return st, nil
		}

		if attrs, err = ctx.Stat(path); err != nil {
			return failed(env, nil, err), nil
		}
	} else {
		var err error
		if f, err = fileArg(env, argv, 1); err != nil {
			return fault(env, err)
		}

		if f == nil {
			return hfs.StatusIFI, nil
		}

		path := f.file.Path()
		if a, statErr := ctx.Stat(path); statErr == nil {
			attrs = a
		}

		attrs.Path = path

		if attrs.Size, err = f.file.Size(); err != nil {
			return failed(env, f, err), nil
		}
	}

	return writeItems(env, arg(argv, 2), attrs)
}

// itemEntrySize is an item list 3 entry's size: a word of buffer length,
// a word of item code, the buffer's address, and the address of a word
// for the length returned.
const itemEntrySize = 12

// writeItems writes each item the item list at addr asks for from attrs:
// as much of the value as the item's buffer holds, and its length if the
// item asks. The list ends at a longword of 0. An unknown code is
// SS$_BADPARAM, the items before it written.
func writeItems(env *corevms.Environment, addr uint32, attrs hfs.Attributes) (uint32, error) {
	mem, cpu := env.Memory(), env.CPU()

	for ; addr != 0; addr += itemEntrySize {
		head, err := mem.LoadLongword(cpu, addr)
		if err != nil {
			return fault(env, err)
		}

		if head == 0 {
			break
		}

		size, code := head&0xFFFF, head>>16

		buf, err := mem.LoadLongword(cpu, addr+4)
		if err != nil {
			return fault(env, err)
		}

		retlen, err := mem.LoadLongword(cpu, addr+8)
		if err != nil {
			return fault(env, err)
		}

		value, ok := itemValue(code, attrs)
		if !ok {
			return statusBadParam, nil
		}

		n := min(int(size), len(value))
		if err := mem.Store(cpu, buf, value[:n]); err != nil {
			return fault(env, err)
		}

		if retlen != 0 {
			if err := mem.StoreWord(cpu, retlen, uint16(n)); err != nil {
				return fault(env, err)
			}
		}
	}

	return hfs.StatusNormal, nil
}

// itemValue is item code's value from attrs, as bytes in memory's order;
// false for a code HFS$GET_ATTRIBUTES doesn't know.
func itemValue(code uint32, attrs hfs.Attributes) ([]byte, bool) {
	long := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	quad := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

	switch code {
	case vmsdef.HFIName:
		return []byte(attrs.Path), true
	case vmsdef.HFISize:
		return quad(uint64(attrs.Size)), true
	case vmsdef.HFIBlocks:
		return long(uint32(attrs.Blocks())), true
	case vmsdef.HFIRevised:
		if attrs.Revised.IsZero() {
			return quad(0), true
		}

		return quad(uint64(vmstime.FromTime(attrs.Revised))), true
	case vmsdef.HFIDirectory:
		if attrs.Directory {
			return long(1), true
		}

		return long(0), true
	case vmsdef.HFIProtect:
		return long(uint32(attrs.Perm)), true
	}

	return nil, false
}

// deleteFile is HFS$DELETE(name, [flags]): the host file deleted, or with
// HFS$M_DIRECTORY the empty host directory. A file another opener writes
// is RMS$_FLK, and stays.
func deleteFile(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	path, st, err := hostName(env, argv, 0, flags&vmsdef.HFSMHost != 0)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	ctx := hostContext(env)

	if flags&vmsdef.HFSMDirectory != 0 {
		err = ctx.DeleteDirectory(path)
	} else {
		err = ctx.Delete(path)
	}

	if err != nil {
		return failed(env, nil, err), nil
	}

	return hfs.StatusNormal, nil
}

// rename is HFS$RENAME(old, new, [flags]): the host file or directory old
// renamed new, replacing a file of that name only with HFS$M_REPLACE
// (RMS$_FEX otherwise).
func rename(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 2)
	if err != nil {
		return fault(env, err)
	}

	host := flags&vmsdef.HFSMHost != 0

	old, st, err := hostName(env, argv, 0, host)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	newName, st, err := hostName(env, argv, 1, host)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	if err := hostContext(env).Rename(old, newName, flags&vmsdef.HFSMReplace != 0); err != nil {
		return failed(env, nil, err), nil
	}

	return hfs.StatusNormal, nil
}

// createDirectory is HFS$CREATE_DIRECTORY(name, [flags]): the host
// directory made, and any above it that isn't there: SS$_CREATED, or
// SS$_NORMAL when it was there already, as LIB$CREATE_DIR says.
func createDirectory(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	path, st, err := hostName(env, argv, 0, flags&vmsdef.HFSMHost != 0)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	created, err := hostContext(env).CreateDirectory(path)
	if err != nil {
		return failed(env, nil, err), nil
	}

	if created {
		return hfs.StatusCreated, nil
	}

	return uint32(vmsdef.Symbols["SS$_NORMAL"]), nil
}

// search is HFS$SEARCH(context, name, result, [result length], [flags]),
// as LIB$FIND_FILE is called: with context 0, the host files name (a
// wildcard) matches are found, and context is set to a handle for the
// rest; each call returns the next file's path in result; after the last,
// RMS$_NMF, and context is 0 again. Nothing matching is RMS$_FNF, context
// left 0.
func search(env *corevms.Environment, argv []uint32) (uint32, error) {
	s := state(env)

	h, err := longArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if h == 0 {
		flags, err := longArg(env, argv, 4)
		if err != nil {
			return fault(env, err)
		}

		path, st, err := hostName(env, argv, 1, flags&vmsdef.HFSMHost != 0)
		if err != nil {
			return fault(env, err)
		}

		if st != hfs.StatusNormal {
			return st, nil
		}

		found, err := hostContext(env).Search(path)
		if err != nil {
			return failed(env, nil, err), nil
		}

		h = s.handle()
		s.searches[h] = found

		if err := storeLong(env, argv, 0, h); err != nil {
			delete(s.searches, h)

			return fault(env, err)
		}
	}

	rest, ok := s.searches[h]
	if !ok {
		return hfs.StatusIFI, nil
	}

	if len(rest) == 0 {
		delete(s.searches, h)

		if err := storeLong(env, argv, 0, 0); err != nil {
			return fault(env, err)
		}

		return hfs.StatusNMF, nil
	}

	s.searches[h] = rest[1:]

	return writeName(env, argv, 2, 3, rest[0])
}

// searchEnd is HFS$SEARCH_END(context): the search context names ended,
// and context set to 0. A context of 0 is nothing to end.
func searchEnd(env *corevms.Environment, argv []uint32) (uint32, error) {
	h, err := longArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	delete(state(env).searches, h)

	if err := storeLong(env, argv, 0, 0); err != nil {
		return fault(env, err)
	}

	return hfs.StatusNormal, nil
}

// getError is HFS$GET_ERROR(text, [length], [handle]): the host's own
// message for the image's last failure, or with a handle the last failure
// of that file; "" for none. A text longer than the string is cut short.
func getError(env *corevms.Environment, argv []uint32) (uint32, error) {
	text := state(env).lastError

	if arg(argv, 2) != 0 {
		f, err := fileArg(env, argv, 2)
		if err != nil {
			return fault(env, err)
		}

		if f == nil {
			return hfs.StatusIFI, nil
		}

		text = f.lastError
	}

	if _, err := writeName(env, argv, 0, 1, text); err != nil {
		return fault(env, err)
	}

	return hfs.StatusNormal, nil
}

package hfsrtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/vmsdef"
)

// modes are HFS$OPEN's modes, by HFS$K_ value.
var modes = map[uint32]hfs.Mode{
	vmsdef.HFSKRead: hfs.ModeRead, vmsdef.HFSKWrite: hfs.ModeWrite,
	vmsdef.HFSKAppend: hfs.ModeAppend, vmsdef.HFSKUpdate: hfs.ModeUpdate,
}

// open is HFS$OPEN(handle, name, mode, [flags], [default type], [result],
// [result length]): the host file opened in mode (HFS$K_READ, _WRITE,
// _APPEND, _UPDATE), its handle written. The name is placed and given its
// default type as HFS$PARSE does, and the path opened returned in result.
// Flags: HFS$M_HOST, HFS$M_FOLD (as HFS$PARSE's); HFS$M_NEW and
// HFS$M_DIRECT for a write; HFS$M_SHRGET and HFS$M_SHRPUT, what others may
// do while it is open (neither: a reader shares reading, a writer
// nothing); HFS$M_VARIABLE, counted records rather than text lines. A mode
// that isn't one of these is RMS$_IOP.
func open(env *corevms.Environment, argv []uint32) (uint32, error) {
	modeValue, err := longArg(env, argv, 2)
	if err != nil {
		return fault(env, err)
	}

	flags, err := longArg(env, argv, 3)
	if err != nil {
		return fault(env, err)
	}

	mode, ok := modes[modeValue]
	if !ok {
		return hfs.StatusIOP, nil
	}

	path, st, err := hostName(env, argv, 1, flags&vmsdef.HFSMHost != 0)
	if err != nil {
		return fault(env, err)
	}

	if st != hfs.StatusNormal {
		return st, nil
	}

	def, err := stringArg(env, argv, 4)
	if err != nil {
		return fault(env, err)
	}

	path = withDefaultType(path, def)

	if flags&vmsdef.HFSMFold != 0 {
		path = folded(path)
	}

	opts := hfs.Options{
		New:     flags&vmsdef.HFSMNew != 0,
		Direct:  flags&vmsdef.HFSMDirect != 0,
		Counted: flags&vmsdef.HFSMVariable != 0,
	}

	if flags&(vmsdef.HFSMShrGet|vmsdef.HFSMShrPut) != 0 {
		opts.ShareGiven = true

		if flags&vmsdef.HFSMShrGet != 0 {
			opts.Share |= hfs.OpGet
		}

		if flags&vmsdef.HFSMShrPut != 0 {
			opts.Share |= hfs.OpPut | hfs.OpUpd
		}
	}

	// The result is the name tried, whether or not the open works, so a
	// program can say which file it couldn't open.
	if st, err := writeName(env, argv, 5, 6, path); err != nil || st&1 == 0 {
		return st, err
	}

	f, err := hostContext(env).Open(path, mode, opts)
	if err != nil {
		return failed(env, nil, err), nil
	}

	s := state(env)
	h := s.handle()
	s.files[h] = &openFile{file: f}

	if err := storeLong(env, argv, 0, h); err != nil {
		delete(s.files, h)
		_ = f.Close()

		return fault(env, err)
	}

	return hfs.StatusNormal, nil
}

// closeFile is HFS$CLOSE(handle, [flags]): the file closed, a file
// written whole taking its name's place now, and the handle set to 0.
// HFS$M_DELETE deletes the file instead (a file written whole: the new
// one is dropped and the old one kept). The handle is let go even when
// the close fails.
func closeFile(env *corevms.Environment, argv []uint32) (uint32, error) {
	flags, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	h, err := longArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	s := state(env)

	f, ok := s.files[h]
	if !ok {
		return hfs.StatusIFI, nil
	}

	delete(s.files, h)

	if err := storeLong(env, argv, 0, 0); err != nil {
		return fault(env, err)
	}

	if flags&vmsdef.HFSMDelete != 0 {
		err = f.file.Discard(hostContext(env))
	} else {
		err = f.file.Close()
	}

	if err != nil {
		return failed(env, nil, err), nil
	}

	return hfs.StatusNormal, nil
}

// getRecord is HFS$GET_RECORD(handle, buffer, [length]): the next record
// (a text line, or a counted record with HFS$M_VARIABLE) in buffer, and
// its length. One longer than the buffer is cut short, RMS$_RTB, with its
// whole length returned, as RMS's RSZ gives it; the next call reads the
// next record. At the end, RMS$_EOF.
func getRecord(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	rec, err := f.file.GetRecord()
	if err != nil {
		return failed(env, f, err), nil
	}

	_, truncated, err := librtl.WriteString(env, arg(argv, 1), string(rec))
	if err != nil {
		return fault(env, err)
	}

	if err := storeWord(env, argv, 2, len(rec)); err != nil {
		return fault(env, err)
	}

	if truncated {
		return hfs.StatusRTB, nil
	}

	return hfs.StatusNormal, nil
}

// putRecord is HFS$PUT_RECORD(handle, record): the record written at the
// position, a text line and its line end, or a counted record.
func putRecord(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	rec, err := librtl.ReadString(env, arg(argv, 1))
	if err != nil {
		return fault(env, err)
	}

	if err := f.file.PutRecord([]byte(rec)); err != nil {
		return failed(env, f, err), nil
	}

	return hfs.StatusNormal, nil
}

// readInto reads into the buffer argument i describes what get gives for
// a count (count argument countArg, or the buffer's size; at most the
// buffer's size), and stores how many bytes came in the longword argument
// returnedArg points to.
func readInto(env *corevms.Environment, argv []uint32, f *openFile, i, countArg, returnedArg int,
	get func(n int) ([]byte, error),
) (uint32, error) {
	text, size, err := librtl.Buffer(env, arg(argv, i))
	if err != nil {
		return fault(env, err)
	}

	n := size

	count, err := longArg(env, argv, countArg)
	if err != nil {
		return fault(env, err)
	}

	if count != 0 && count < n {
		n = count
	}

	data, err := get(int(n))
	if err != nil {
		_ = storeLong(env, argv, returnedArg, 0)

		return failed(env, f, err), nil
	}

	if err := env.Memory().Store(env.CPU(), text, data); err != nil {
		return fault(env, err)
	}

	if err := storeLong(env, argv, returnedArg, uint32(len(data))); err != nil {
		return fault(env, err)
	}

	return hfs.StatusNormal, nil
}

// bytesArg is the bytes the string argument i describes, at most count
// (count argument countArg; 0 or omitted for all of them).
func bytesArg(env *corevms.Environment, argv []uint32, i, countArg int) ([]byte, error) {
	s, err := librtl.ReadString(env, arg(argv, i))
	if err != nil {
		return nil, err
	}

	count, err := longArg(env, argv, countArg)
	if err != nil {
		return nil, err
	}

	if count != 0 && int(count) < len(s) {
		s = s[:count]
	}

	return []byte(s), nil
}

// read is HFS$READ(handle, buffer, [count], [returned]): up to count bytes
// (the buffer's size by default) from the position. None left is
// RMS$_EOF.
func read(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	return readInto(env, argv, f, 1, 2, 3, f.file.Read)
}

// write is HFS$WRITE(handle, buffer, [count]): the buffer's bytes (count
// of them, if given) written at the position.
func write(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	data, err := bytesArg(env, argv, 1, 2)
	if err != nil {
		return fault(env, err)
	}

	if err := f.file.Write(data); err != nil {
		return failed(env, f, err), nil
	}

	return hfs.StatusNormal, nil
}

// readBlock is HFS$READ_BLOCK(handle, vbn, buffer, [count], [returned]):
// up to count bytes (the buffer's size by default) from virtual block vbn
// (1 the first; 0, on from the position), as $READ reads them. Fewer come
// only at the end; past it is RMS$_EOF.
func readBlock(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	vbn, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	return readInto(env, argv, f, 2, 3, 4, func(n int) ([]byte, error) { return f.file.ReadBlocks(vbn, n) })
}

// writeBlock is HFS$WRITE_BLOCK(handle, vbn, buffer, [count]): the
// buffer's bytes written at virtual block vbn (0: at the position),
// extending the file.
func writeBlock(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	vbn, err := longArg(env, argv, 1)
	if err != nil {
		return fault(env, err)
	}

	data, err := bytesArg(env, argv, 2, 3)
	if err != nil {
		return fault(env, err)
	}

	if err := f.file.WriteBlocks(vbn, data); err != nil {
		return failed(env, f, err), nil
	}

	return hfs.StatusNormal, nil
}

// getPosition is HFS$GET_POSITION(handle, position): the byte offset the
// next read or write starts at, a quadword.
func getPosition(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	if err := env.Memory().StoreQuadword(env.CPU(), arg(argv, 1), uint64(f.file.Position())); err != nil {
		return fault(env, err)
	}

	return hfs.StatusNormal, nil
}

// setPosition is HFS$SET_POSITION(handle, position): the next read or
// write starts at the byte offset a quadword gives; 0 rewinds.
func setPosition(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	pos, err := env.Memory().LoadQuadword(env.CPU(), arg(argv, 1))
	if err != nil {
		return fault(env, err)
	}

	if err := f.file.SetPosition(int64(pos)); err != nil {
		return failed(env, f, err), nil
	}

	return hfs.StatusNormal, nil
}

// flush is HFS$FLUSH(handle): what the host holds for the file written to
// its disk.
func flush(env *corevms.Environment, argv []uint32) (uint32, error) {
	f, err := fileArg(env, argv, 0)
	if err != nil {
		return fault(env, err)
	}

	if f == nil {
		return hfs.StatusIFI, nil
	}

	if err := f.file.Flush(); err != nil {
		return failed(env, f, err), nil
	}

	return hfs.StatusNormal, nil
}

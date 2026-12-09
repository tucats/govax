package librtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$GETQUI (docs/planning/PHASE-158 - rounding out LIB.md, S.3 and
// D.8): one $GETQUI item a call, as LIB$GETJPI is one $GETJPI item.

// maxQUIArgs is how many arguments LIB$GETQUI takes.
const maxQUIArgs = 8

// ssBadParam is $GETQUI's status for a function or item code it doesn't
// have.
var ssBadParam = vmsdef.Symbols["SS$_BADPARAM"]

// libGetqui is LIB$GETQUI:
//
//	LIB$GETQUI function-code.rl.r [,item-code.rl.r] [,search-number.rl.r]
//	           [,search-name.rt.dx] [,search-flags.rlu.r]
//	           [,resultant-value.wz.r] [,resultant-string.wt.dx]
//	           [,resultant-length.wwu.r]
//
// It asks $GETQUI the function with one output item, sending
// QUI$_SEARCH_NUMBER, SEARCH_NAME, and SEARCH_FLAGS only for the
// arguments given: VMS 7.1 sent each whenever its argument was there,
// even as 0, and $GETQUI refused the search-number to DISPLAY_QUEUE and
// the search-flags to TRANSLATE_QUEUE with JBC$_INVITMCOD (round 3's
// V.34, round 4's V.41). The context is the caller's access mode's
// $GETQUI context, kept between calls, so a wildcard DISPLAY_QUEUE and
// the DISPLAY_JOB calls after it walk as $GETQUI's do.
//
// A numeric item's value is written to resultant-value zero-extended to
// a longword, or whole when it is longer (a time's quadword,
// CHARACTERISTICS's 16 bytes), and its text to resultant-string: a number
// in decimal ("4096"), a time as $ASCTIM writes it, a UIC by identifier
// ("[SYSTEM]"), the characteristics as their numbers ("23,42"). A string
// item has only its text, and LIB$_INVARG without resultant-string.
// CANCEL_OPERATION, and item code 0, write 0 and "0" (V.14). Returns
// SS$_NORMAL, LIB$_STRTRU, LIB$_INVARG, LIB$_WRONUMARG, or $GETQUI's
// refusal (JBC$_NOSUCHQUE, JBC$_NOMOREQUE, JBC$_INVITMCOD, ...), with
// nothing written.
func libGetqui(env *corevms.Environment, argv []uint32) (uint32, error) {
	if tooFewArgs(argv, 1) || len(argv) > maxQUIArgs {
		return libWroNumArg, nil
	}

	mem, cpu := env.Memory(), env.CPU()

	// readLong reads the longword argument i points to, 0 when omitted.
	readLong := func(i int) (uint32, bool, error) {
		addr := arg(argv, i)
		if addr == 0 {
			return 0, false, nil
		}

		v, err := mem.LoadLongword(cpu, addr)

		return v, true, err
	}

	function, given, err := readLong(0)
	if err != nil {
		return memoryFault(env, err)
	}

	if !given {
		return libInvArg, nil
	}

	code, _, err := readLong(1)
	if err != nil {
		return memoryFault(env, err)
	}

	q := corevms.QueueQuery{Function: uint16(function)}

	number, hasNumber, err := readLong(2)
	if err != nil {
		return memoryFault(env, err)
	}

	q.Number, q.HasNumber = int(int32(number)), hasNumber

	if q.Name, q.HasName, err = optionalName(env, arg(argv, 3)); err != nil {
		return stringFailure(env, err)
	}

	if q.Flags, q.HasFlags, err = readLong(4); err != nil {
		return memoryFault(env, err)
	}

	if function > 0xFFFF || code > 0xFFFF {
		return ssBadParam, nil
	}

	item, status := env.QueueItem(q, uint16(code))
	if status != 0 {
		return status, nil
	}

	if value := arg(argv, 5); value != 0 && item.Form != corevms.FormString {
		if err := storeItemValue(env, value, item.Data); err != nil {
			return memoryFault(env, writing(err))
		}
	}

	return itemResult(env, item, false, 0, arg(argv, 6), arg(argv, 7))
}

// storeItemValue writes an item's bytes to addr, zero-extended to a
// longword.
func storeItemValue(env *corevms.Environment, addr uint32, data string) error {
	for len(data) < 4 {
		data += "\x00"
	}

	for i := range len(data) {
		if err := env.Memory().StoreByte(env.CPU(), addr+uint32(i), data[i]); err != nil {
			return err
		}
	}

	return nil
}

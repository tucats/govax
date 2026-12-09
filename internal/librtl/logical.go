package librtl

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/lnm"
)

// The logical-name routines of the 5.0 manual's section 2.2.4
// (docs/planning/PHASE-57, "Logical names"): DCL's DEFINE and DEASSIGN for a
// program. Each works at supervisor mode whatever the caller's mode, so
// the names outlive the image, and defaults the table to LNM$PROCESS.
// The work is $CRELNM's and $DELLNM's (corevms.Environment's
// SetSupervisorLogical and DeleteSupervisorLogical); DCL is only checked
// for, since without one these routines return LIB$_NOCLI. A third,
// LIB$GET_LOGICAL, translates a name as $TRNLNM does; later OpenVMS has
// it and 7.3 hasn't, so it is govax's own entry (libGetLogical).
//
// Names and values are taken as they are: logical names are case
// sensitive, so nothing is uppercased or trimmed (unconfirmed for VMS
// 7.x, a probe case; the VSI manual says so).

// defaultLogicalTable is the table both routines use when none is given.
const defaultLogicalTable = "LNM$PROCESS"

// logicalString reads a string argument of the logical-name routines.
// Both manual entries list SS$_ACCVIO among the statuses returned ("The
// logical name could not be read"), so, unlike most LIB$ routines, these
// return it rather than signal it (unconfirmed, a probe case). A bad
// descriptor is LIB$_INVSTRDES. status is 0 when s was read.
func logicalString(env *corevms.Environment, addr uint32) (s string, status uint32, err error) {
	s, err = readString(env, addr)

	switch {
	case err == nil:
		return s, 0, nil
	case errors.Is(err, errInvStrDes):
		return "", libInvStrDes, nil
	case errors.Is(err, errInsVirMem):
		return "", libInsVirMem, nil
	}

	if isMemoryError(err) {
		return "", ssAccVio, nil
	}

	return "", 0, err
}

// logicalTable reads the optional table-name argument at addr:
// LNM$PROCESS when it's omitted.
func logicalTable(env *corevms.Environment, addr uint32) (string, uint32, error) {
	if addr == 0 {
		return defaultLogicalTable, 0, nil
	}

	return logicalString(env, addr)
}

// libSetLogical is LIB$SET_LOGICAL (LIB-339):
//
//	LIB$SET_LOGICAL logical-name [,value-string] [,table] [,attributes] [,item-list]
//
// logical-name.rt.dx, value-string.rt.dx, table.rt.dx,
// attributes.rlu.r, item-list.rz.ra. It defines or redefines the
// supervisor-mode logical name in table (LNM$PROCESS by default), as
// DCL's DEFINE does. Its value is value-string, or, when item-list is
// given, the equivalence strings of that list ($CRELNM's, read as
// $CRELNM reads it; unconfirmed which form VMS 7.x takes), value-string
// then being ignored. attributes may hold LNM$M_CONFINE and
// LNM$M_NO_ALIAS for the name, and, without an item list, LNM$M_CONCEALED
// and LNM$M_TERMINAL for the value.
//
// It returns SS$_NORMAL for a new name and SS$_SUPERSEDE when it replaced
// a definition, as $CRELNM does, in any table (VMS V7.1 in a fresh
// process, testdata/for114's F5; testdata/lib57's log, where every
// LNM$PROCESS name came back SUPERSEDE, was a second run in one login,
// its names the first run's); LIB$_WRONUMARG
// for a call with the name alone (VMS V7.1); LIB$_INVARG when neither
// value-string nor item-list is given otherwise (unconfirmed);
// LIB$_NOCLI; LIB$_INVSTRDES; SS$_ACCVIO for an argument it can't read;
// or $CRELNM's failures (SS$_IVLOGNAM, SS$_IVLOGTAB, SS$_NOPRIV,
// SS$_BADPARAM, ...).
func libSetLogical(env *corevms.Environment, argv []uint32) (uint32, error) {
	if env.CLI == nil {
		return libNoCLI, nil
	}

	if len(argv) < 2 {
		return libWroNumArg, nil
	}

	name, status, err := logicalString(env, arg(argv, 0))
	if err != nil || status != 0 {
		return status, err
	}

	valueAddr, itemList := arg(argv, 1), arg(argv, 4)
	if valueAddr == 0 && itemList == 0 {
		return libInvArg, nil
	}

	var value string

	if itemList == 0 {
		if value, status, err = logicalString(env, valueAddr); err != nil || status != 0 {
			return status, err
		}
	}

	table, status, err := logicalTable(env, arg(argv, 2))
	if err != nil || status != 0 {
		return status, err
	}

	var attributes uint32

	if a := arg(argv, 3); a != 0 {
		if attributes, err = env.Memory().LoadLongword(env.CPU(), a); err != nil {
			if isMemoryError(err) {
				return ssAccVio, nil
			}

			return 0, err
		}
	}

	return env.SetSupervisorLogical(table, name, attributes, value, itemList)
}

// libDeleteLogical is LIB$DELETE_LOGICAL (LIB-113):
//
//	LIB$DELETE_LOGICAL logical-name [,table-name]
//
// logical-name.rt.dx, table-name.rt.dx. It deletes the supervisor-mode
// logical name from table-name (LNM$PROCESS by default), and only it: a
// name defined only at user mode is SS$_NOLOGNAM (VMS V7.1,
// testdata/lib57), though DCL's DEASSIGN deletes the user-mode name too.
//
// It returns SS$_NORMAL; SS$_NOLOGNAM when there's no such name;
// LIB$_NOCLI; LIB$_INVSTRDES; SS$_ACCVIO for an argument it can't read;
// or $DELLNM's failures (SS$_IVLOGNAM, SS$_IVLOGTAB, SS$_NOPRIV, ...).
func libDeleteLogical(env *corevms.Environment, argv []uint32) (uint32, error) {
	if env.CLI == nil {
		return libNoCLI, nil
	}

	name, status, err := logicalString(env, arg(argv, 0))
	if err != nil || status != 0 {
		return status, err
	}

	table, status, err := logicalTable(env, arg(argv, 1))
	if err != nil || status != 0 {
		return status, err
	}

	return env.DeleteSupervisorLogical(table, name)
}

// libGetLogical is LIB$GET_LOGICAL (the VSI LIB$ manual), which VMS 7.3
// hasn't: govax's own entry, appended to LIBRTL's transfer vector at
// 0xC08 (vmsdef.GovaxImageSymbols; docs/planning/PHASE-158, D.5 and D.10):
//
//	LIB$GET_LOGICAL logical-name [,resultant-string] [,resultant-length]
//	                [,table-name] [,max-index] [,index] [,acmode] [,flags]
//
// logical-name.rt.dx, resultant-string.wt.dx, resultant-length.wwu.r,
// table-name.rt.dx, max-index.wl.r, index.rl.r, acmode.rbu.r,
// flags.rlu.r. It translates logical-name one level, as $TRNLNM does, in
// table-name's tables (LNM$FILE_DEV by default), and writes the
// equivalence string at index (0 by default) to resultant-string, any
// class of string, its length to resultant-length, and the name's highest
// index to max-index (-1 when it has no equivalence strings). acmode, the
// address of an access mode byte, ignores names at outer modes; without it
// every mode is considered, the outermost winning. Bit 0 of flags is
// LNM$M_CASE_BLIND; the manual says the others aren't used, and govax
// ignores them. Names and values are taken as they are, as the other
// logical-name routines take them; it doesn't need DCL.
//
// It returns SS$_NORMAL, or LIB$_STRTRU when the string was cut to fit
// resultant-string; $TRNLNM's failures (SS$_NOLOGNAM, SS$_IVLOGNAM,
// SS$_IVLOGTAB, SS$_NOPRIV); SS$_BADPARAM for an index of 128 or more;
// LIB$_INVARG for no logical-name; LIB$_WRONUMARG for no arguments or
// more than eight; LIB$_INVSTRDES; and SS$_ACCVIO for an argument it
// can't read or write, as the manual lists it. That a translation with no
// equivalence string at index gives an empty string, as $TRNLNM's, is
// unconfirmed: no VMS at hand has the routine.
func libGetLogical(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) < 1 || len(argv) > 8 {
		return libWroNumArg, nil
	}

	if argv[0] == 0 {
		return libInvArg, nil
	}

	name, status, err := logicalString(env, argv[0])
	if err != nil || status != 0 {
		return status, err
	}

	table := "LNM$FILE_DEV"

	if a := arg(argv, 3); a != 0 {
		if table, status, err = logicalString(env, a); err != nil || status != 0 {
			return status, err
		}
	}

	mem, c := env.Memory(), env.CPU()

	var index, flags uint32

	for _, in := range []struct {
		addr uint32
		v    *uint32
	}{{arg(argv, 5), &index}, {arg(argv, 7), &flags}} {
		if in.addr == 0 {
			continue
		}

		if *in.v, err = mem.LoadLongword(c, in.addr); err != nil {
			return logicalFault(err)
		}
	}

	var attr uint32
	if flags&1 != 0 {
		attr = lnm.AttrCaseBlind
	}

	e, status, err := env.TranslateLogical(table, name, arg(argv, 6), attr)
	if err != nil || status != 0 {
		return status, err
	}

	if index >= lnm.MaxEquivalences {
		return ssBadParam, nil
	}

	var value string
	if int(index) < len(e.Equivalences) {
		value = e.Equivalences[index].Value
	}

	if a := arg(argv, 4); a != 0 {
		if err := mem.StoreLongword(c, a, uint32(len(e.Equivalences)-1)); err != nil {
			return logicalFault(err)
		}
	}

	stored, truncated := len(value), false

	if a := arg(argv, 1); a != 0 {
		if stored, truncated, err = writeString(env, a, value); err != nil {
			if isMemoryError(err) {
				return ssAccVio, nil
			}

			return stringFailure(env, err)
		}
	}

	if err := storeOptionalWord(env, arg(argv, 2), uint16(stored)); err != nil {
		return logicalFault(err)
	}

	if truncated {
		return libStrTru, nil
	}

	return ssNormal, nil
}

// logicalFault is the status a logical-name routine returns for a memory
// error, SS$_ACCVIO, as its manual entry lists it; any other error is
// govax's own.
func logicalFault(err error) (uint32, error) {
	if isMemoryError(err) {
		return ssAccVio, nil
	}

	return 0, err
}

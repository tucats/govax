package sysdef

// The HFS$ routines' modules (docs/planning/PHASE-156 - host file system
// library.md, D.5 and D.12): govax's own library, HFSRTL, which reads and
// writes host files, so no manual gives its routines' arguments. They are
// written here, each argument's descriptor given outright, and made into
// modules as the LIB$ routines' are (routines.go):
//
//	%INCLUDE HFS$OPEN;
//
// declares HFS$OPEN. The constants a call passes (HFS$K_READ, HFS$M_HOST,
// ...) and the conditions it returns are the module $HFSDEF's, a family
// of DefinitionFamilies.
//
// Every argument is passed by reference, a string by descriptor: a name,
// a buffer, a record are CHARACTER(*), a handle, a mode, flags, and a
// count FIXED BINARY(31), a returned length FIXED BINARY(15) where HFSRTL
// writes a word and (31) where a longword. A byte position is a quadword,
// which VAX-11 PL/I has no integer for: it is two FIXED BINARY(31), the
// low longword first. An item list is ANY, the program passing a
// structure of its own. Every routine returns a condition value, and
// every one with an optional argument is OPTIONS(VARIABLE), so that an
// optional argument may be left out (HFS$GET_ATTRIBUTES(, H, ITEMS)
// names an open file by its handle).

// hfsRoutines are HFSRTL's routines, in its vector's order
// (internal/hfsrtl's entries).
var hfsRoutines = []Routine{
	hfsRoutine("HFS$IS_HOST_FILE", hfsString("name"), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$PARSE", hfsString("name"), hfsString("result"), hfsOptional(hfsWord("result-length")),
		hfsOptional(hfsString("default-type")), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$OPEN", hfsLong("handle"), hfsString("name"), hfsLong("mode"), hfsOptional(hfsLong("flags")),
		hfsOptional(hfsString("default-type")), hfsOptional(hfsString("result")),
		hfsOptional(hfsWord("result-length"))),
	hfsRoutine("HFS$CLOSE", hfsLong("handle"), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$GET_RECORD", hfsLong("handle"), hfsString("buffer"), hfsOptional(hfsWord("length"))),
	hfsRoutine("HFS$PUT_RECORD", hfsLong("handle"), hfsString("record")),
	hfsRoutine("HFS$READ", hfsLong("handle"), hfsString("buffer"), hfsOptional(hfsLong("count")),
		hfsOptional(hfsLong("returned"))),
	hfsRoutine("HFS$WRITE", hfsLong("handle"), hfsString("buffer"), hfsOptional(hfsLong("count"))),
	hfsRoutine("HFS$READ_BLOCK", hfsLong("handle"), hfsLong("vbn"), hfsString("buffer"),
		hfsOptional(hfsLong("count")), hfsOptional(hfsLong("returned"))),
	hfsRoutine("HFS$WRITE_BLOCK", hfsLong("handle"), hfsLong("vbn"), hfsString("buffer"),
		hfsOptional(hfsLong("count"))),
	hfsRoutine("HFS$GET_POSITION", hfsLong("handle"), hfsQuad("position")),
	hfsRoutine("HFS$SET_POSITION", hfsLong("handle"), hfsQuad("position")),
	hfsRoutine("HFS$FLUSH", hfsLong("handle")),
	hfsRoutine("HFS$GET_ATTRIBUTES", hfsOptional(hfsString("name")), hfsOptional(hfsLong("handle")),
		hfsArg("item-list", "any")),
	hfsRoutine("HFS$DELETE", hfsString("name"), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$RENAME", hfsString("old-name"), hfsString("new-name"), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$CREATE_DIRECTORY", hfsString("name"), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$SEARCH", hfsLong("context"), hfsString("name"), hfsString("result"),
		hfsOptional(hfsWord("result-length")), hfsOptional(hfsLong("flags"))),
	hfsRoutine("HFS$SEARCH_END", hfsLong("context")),
	hfsRoutine("HFS$GET_ERROR", hfsString("text"), hfsOptional(hfsWord("length")), hfsOptional(hfsLong("handle"))),
}

// hfsRoutine is an HFS$ routine returning a condition value.
func hfsRoutine(routine string, args ...ServiceArg) Routine {
	return Routine{Name: routine, Returns: ServiceArg{Usage: "cond_value"}, Args: args}
}

// hfsArg is an argument with its descriptor; hfsString, hfsLong, hfsWord,
// and hfsQuad are the descriptors the HFS$ routines use.
func hfsArg(n, descriptor string) ServiceArg { return ServiceArg{Name: n, Descriptor: descriptor} }
func hfsString(n string) ServiceArg          { return hfsArg(n, "char(*)") }
func hfsLong(n string) ServiceArg            { return hfsArg(n, "fixed bin(31)") }
func hfsWord(n string) ServiceArg            { return hfsArg(n, "fixed bin(15)") }
func hfsQuad(n string) ServiceArg            { return hfsArg(n, "(2) fixed bin(31)") }

// hfsOptional is an argument that may be left out.
func hfsOptional(a ServiceArg) ServiceArg {
	a.Optional = true

	return a
}

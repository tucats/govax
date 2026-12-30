package sysdef

// The JSON$ routines' modules: govax's own library, JSONRTL, which parses
// a JSON text and reads the parsed items (docs/JSON-LIBRARY.md). They
// are written here as the HFS$ routines are (hfs.go), each argument's
// descriptor given outright, and made into modules as the LIB$ routines'
// are (routines.go):
//
//	%INCLUDE JSON$PARSE;
//
// declares JSON$PARSE. The type codes (JSON$K_STRING, ...) and the
// conditions (JSON$_NOMEMBER, ...) are the module $JSONDEF's, a family of
// DefinitionFamilies.
//
// Every argument is passed by reference, a string by descriptor.
//
//   - A string that a routine reads (a text, a key, a file's name) is
//     CHARACTER(*): a constant or a fixed-length string is passed with a
//     descriptor of class S. A VARYING variable is not a CHARACTER(*)
//     argument, so the compiler passes a copy of its value and warns
//     (DUMMYARG); in parentheses, "(NAME)", it is an expression, and the
//     copy is made with no warning.
//   - A string that a routine writes (JSON$STRING's value, JSON$KEY's
//     key) is CHARACTER(*) VARYING: the program passes a VARYING
//     variable, with a descriptor of class VS, and the routine sets its
//     length, which is how a PL/I program wants a string of a length not
//     known beforehand. A fixed-length variable there would be a copy,
//     and the compiler's warning says so.
//   - An item, a type code, an index, a count, a length, and a boolean's
//     value are FIXED BINARY(31), and a real number is FLOAT BINARY(53),
//     which is D_floating.
//
// Every routine returns a condition value, and every one with an optional
// argument is OPTIONS(VARIABLE), so that the argument may be left out.

// jsonRoutines are JSONRTL's routines, in its vector's order
// (vmsdef.JSONRoutines).
var jsonRoutines = []Routine{
	hfsRoutine("JSON$PARSE", hfsString("text"), hfsLong("item"), hfsOptional(hfsLong("position"))),
	hfsRoutine("JSON$FREE", hfsLong("item")),
	hfsRoutine("JSON$TYPE", hfsLong("item"), hfsLong("type")),
	hfsRoutine("JSON$INTEGER", hfsLong("item"), hfsLong("value")),
	hfsRoutine("JSON$STRING", hfsLong("item"), jsonResult("value"), hfsOptional(hfsLong("length"))),
	hfsRoutine("JSON$BOOLEAN", hfsLong("item"), hfsLong("value")),
	hfsRoutine("JSON$ELEMENT", hfsLong("item"), hfsLong("index"), hfsLong("element")),
	hfsRoutine("JSON$MEMBER", hfsLong("item"), hfsString("key"), hfsLong("element")),
	hfsRoutine("JSON$COUNT", hfsLong("item"), hfsLong("count")),
	hfsRoutine("JSON$KEY", hfsLong("item"), hfsLong("index"), jsonResult("key"), hfsOptional(hfsLong("length"))),
	hfsRoutine("JSON$REAL", hfsLong("item"), hfsArg("value", "float bin(53)")),
	hfsRoutine("JSON$PARSE_FILE", hfsString("file-name"), hfsLong("item"), hfsOptional(hfsLong("line")),
		hfsOptional(hfsLong("column"))),
}

// jsonResult is a string that a routine writes.
func jsonResult(n string) ServiceArg { return hfsArg(n, "char(*) varying") }

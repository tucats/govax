// Package picture implements the PICTURE attribute of PL/I: the rules for a
// picture, the conversion of a number to characters, and the conversion back.
//
// The package depends on no other part of the compiler. Semantic analysis
// (internal/pli/sema) checks the picture in a declaration and computes
// constants with it, internal/pli/ir and internal/pli/codegen write the
// description of a picture for the run-time library, and internal/debugger
// displays and changes picture variables.
//
// # Pictures
//
// A picture describes how a number looks when it is printed. For example:
//
//	DECLARE PRICE PICTURE '$ZZ,ZZ9V.99';
//	PRICE = 1234.5;                    /* stores '$ 1,234.50' */
//
// The variable holds characters, but it can be used in arithmetic. A picture
// has these characters (section 8.2.4 of the 1983 manual, Table 8-4):
//
//	9         a digit, always shown
//	Z         a digit; a leading zero is shown as a blank
//	*         a digit; a leading zero is shown as an asterisk
//	Y         a digit; every zero is shown as a blank
//	T I R     a digit combined with a sign (Table 8-5): T shows either
//	          sign, I only +, R only -
//	V         the position of the decimal point; not a character
//	. , / B   inserted characters (B is a blank), shown only if a digit to
//	          the left is significant
//	$ + - S   one alone is a symbol before or after the digits: a dollar
//	          sign, a + for zero or more, a - for a negative value, or
//	          either sign
//	CR DB     two characters for a negative value, two blanks otherwise
//
// Two or more of $, +, -, or S form a drifting string. The symbol appears
// directly before the first significant digit, and the other positions are
// digits. A number in parentheses repeats the next character: (5)9 is 99999.
//
// The value has the type FIXED DECIMAL(p,q). The precision p is the number of
// digit positions, where the first character of a drifting string does not
// count. The scale q is the number of those positions after V.
//
// # Editing
//
// To edit a number is to convert it to the characters of a picture. The VAX
// has an instruction for this, EDITPC, which follows a pattern of small
// operations such as "move two digits" and "insert a comma". [Parse] checks a
// picture and builds its pattern (Picture.Pattern).
//
// The run-time library, PLIGRTL, executes the pattern with EDITPC.
// [Picture.Edit] interprets the same pattern in Go, so a constant that is
// edited during compilation has the same characters as a value that is edited
// when the program runs.
//
// EDITPC cannot do two things. It cannot replace every zero with a blank, for
// Y, and it cannot combine a digit with a sign, for T, I, and R. Both are done
// afterward. Picture.Roles marks the characters that need it, and
// [Overpunch] combines a digit with a sign.
//
// # Extraction
//
// [Picture.Extract] converts characters back to a number. It reads each digit
// position and then edits the result. If the edited characters differ from the
// original ones, the characters are not valid for the picture. The built-in
// function VALID uses the same definition (section 19.2).
//
// # Maintenance
//
// The assembly code of PLIGRTL depends on the pattern and the roles. If you
// change either one, change internal/plirtl too. A rule that a picture
// violates is returned as an [Error], whose Ident is an identifier in
// internal/pli/diag.
//
// # Testing
//
// TestManualExamples checks the examples of the manual, TestRules the pictures
// that are not allowed, and TestValid the extraction.
package picture

// Package format parses a FORTRAN format specification, which is the text of
// a FORMAT statement or of a format in a character constant, such as (I5, 2X,
// F8.2).
//
// # Purpose and callers
//
// A FORTRAN program describes the layout of formatted input and output in a
// small language of its own. The run-time library, FTNRTL, interprets it when
// the program runs. The compiler checks it earlier, so that the programmer
// learns of an error at compile time.
//
// Package sema calls [Parse] for that check, and for the expressions that a
// format can contain. The package is a leaf that uses nothing else of govax.
// The same grammar is written a second time, in MACRO-32, in FTNRTL
// (internal/ftnrtl). Both must accept and refuse the same formats. The
// reference for both is the behavior of the FORTRAN run-time library of VMS,
// as the probe in testdata/for80 recorded it.
//
// # Contents of a format
//
// A format is a list of edit descriptors in parentheses (chapter 8 of the
// 1988 VAX FORTRAN Language Reference Manual). The data descriptors transfer
// a value from the I/O list and convert it:
//
//	Iw[.m] Ow[.m] Zw[.m]         integers in decimal, octal, hexadecimal
//	Fw.d Ew.d[Ee] Dw.d Gw.d[Ee]  reals
//	Lw                           logicals
//	Aw                           characters
//
// Here w is the width of the field in characters, m the least number of
// digits, d the number of digits after the decimal point, and e the number of
// digits in the exponent. I5 therefore writes an integer in five columns. A
// repeat count can precede a descriptor, so 3I5 is the same as I5,I5,I5. VAX
// FORTRAN also permits a descriptor without its numbers. I alone uses the
// default width for the item (table 8-4 of the manual).
//
// The other descriptors put text or blanks in the record, move the position,
// or change how the data descriptors work. They are 'text' and nH text, nX,
// Tn, TLn, TRn, kP, Q, S, SP, SS, BN, BZ, /, :, and $. A list in parentheses
// can itself be an item, with a repeat count, as in 2(I3,F6.1). It is called
// a group.
//
// With Options.F90, the descriptors of Fortran 90 are also accepted: Bw[.m]
// for binary, ENw.d[Ee] and ESw.d[Ee] for engineering and scientific
// notation, and r/ for a repeated slash. Their numbers are required, as
// section 10.2.1 of the standard specifies. The run-time library of VMS
// refuses them, so they are errors without the option.
//
// Blanks have no meaning in a format, except inside a character constant and
// the text of an H descriptor. ( 1 X , I 3 ) is the same as (1X,I3).
// Lowercase letters are treated as uppercase.
//
// # Separators
//
// The manual states that commas "generally" separate the items. VMS follows a
// more exact rule, and so does this package:
//
//   - A comma is optional before and after /, :, $, a character constant, and
//     an H descriptor.
//   - A comma is optional after kP, as in 2PF8.2.
//   - A comma is required between any other two items, so (1X I3) is an
//     error.
//   - Extra commas have no effect, so (1X,,I3) and (,) are accepted.
//
// # Limits of the numbers
//
//   - A repeat count and a width can be at most 32767. A width of 0, as in
//     I0, is accepted here and fails when the format is used, as on VMS.
//   - m, d, and e can be at most 255, and e must be at least 1.
//   - The k of kP is from -128 to 127. It is the only number that can have a
//     sign.
//   - nX, Tn, TLn, and TRn accept 0 to 32767. X alone is 1X.
//   - The n of nH must be at least 1.
//
// In a FORMAT statement, any number except the count of an H descriptor can
// be a variable format expression, <expr> (section 8.3.2 of the manual). The
// program computes it each time the format is used. The expression is kept as
// text in Format.VFEs, for the compiler to parse. A format can have at most
// 255 of them. A format that is supplied when the program runs cannot have
// any, which Options.RunTime specifies.
//
// # Results
//
// Parse returns a [Format], whose items form a tree: an [Item] that is a
// group contains the items inside it. Each item has the offset in the text at
// which it starts. If the format is wrong, Parse returns an [*Error] with the
// offset of the incorrect character, so that the message of the compiler can
// point at it. Inside the package, a parsing function reports an error by a
// panic with a private type, which Parse recovers.
//
// # Adding a descriptor
//
// Add a [Code] and its name, recognize its letters in the method code, and
// read its numbers in the method fields (format.go). Then add the same
// descriptor to the parser of FTNRTL. A descriptor that VMS does not accept
// must depend on an option.
//
// # Testing
//
// TestVMSSyntax compares Parse with VMS. It takes each format in the record
// of testdata/for80, and Parse must accept or refuse it as VMS did. The other
// tests check the items and the error offsets for single formats.
//
// # Further reading
//
// docs/planning/PHASE-80 - FORTRAN formatted IO.md describes the design and
// the probe. docs/planning/PHASE-109 - Fortran 90 IO.md describes the
// additions of Fortran 90.
package format

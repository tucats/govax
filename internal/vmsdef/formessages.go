package vmsdef

// The FOR facility's messages, the FORTRAN run-time library's, are not a
// table here. They are FTNMSG.MSG (internal/ftnrtl/mar), a message
// source file that the Message utility compiles and the build links
// into FTNRTL.EXE (docs/planning/PHASE-214 - message utility.md,
// Decision 19). A program that uses the library finds them in the
// image. They are also among the system's messages, as VMS's FOR
// messages are: VMS 7.1's F$MESSAGE found a FOR value's text with no
// image running (testdata/msg214b, R01 to R03). systemLookup reads them
// for that out of the same compiled section (imagemessages.go), so the
// source file is the one definition.
//
// What the source holds, and where it came from:
//
//   - FOR numbers 1 to 255 are as VMS 7.1's $GETMSG returned them
//     (testdata/for80, round 2's message table). The texts were taken by
//     the author's leave (docs/planning/PHASE-80, the answers to Part
//     A's questions). A message's "!+!+" skips the unit and file
//     arguments that a condition about no unit still passes.
//   - The two past 255, INVTEX and INVTEXREC, are as VMS 7.1 showed them
//     as secondary messages in round 1's run 3, their $FAO directives
//     unconfirmed.
//   - Numbers 300 to 312 are govax's own, in govax's words, for
//     Fortran 90's statements: NOTCONFOR, ALREADYALLOC, NOTALLOC,
//     BADARRDESC, BADDEALLOC, BADREPEAT, REAWRIFIL, EORDURREA,
//     BADADVANCE, NONADVUNIT, RECTOOSHO, NOTASSOC, and UNALLOCATED
//     (docs/planning/PHASE-109 - Fortran 90 IO.md, finding 8;
//     PHASE-110, finding 7). VMS 7.3 has other conditions at 300 and
//     301 (FOR$_FLOUNDEXC and FOR$_VECALIGNEXC in LibrarySymbols).
//
// FORFacility is the FOR facility's number (bits 16-27 of its condition
// values).
const FORFacility = 24

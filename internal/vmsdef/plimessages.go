package vmsdef

// PLIFacility is the PLI facility's number (bits 16-27 of its condition
// values): VMS 7.1's PLIMSG.EXE (testdata/pli127, Phase 127's probe).
const PLIFacility = 30

// The PLI facility's own messages, VAX-11 PL/I's run-time conditions,
// are not a table here. They are PLIGMSG.MSG (internal/plirtl/mar), a
// message source file that the Message utility compiles and the build
// links into PLIGRTL.EXE (docs/planning/PHASE-214 - message utility.md,
// Decision 19). A program that uses the library finds them in the
// image. They are also among the system's messages, as VMS's PLI
// messages are (testdata/msg214b, R01 to R03): systemLookup reads them
// out of the same compiled section (imagemessages.go), so the source
// file is the one definition.
//
// What the source holds, and where it came from: each message's number,
// identification, and $FAO argument count are VMS 7.1's
// (testdata/pli127/vax/pli127-vax.txt, the probe's stage 1), and the
// PLI$_ values with their severities are LibrarySymbols' (from
// testdata/pli127/plimsg.txt). The texts are govax's own: the probe asked
// for none (PHASE-119's Decision 16). Where the manuals don't describe a
// message, its text is govax's reading of its identification (RMSF, RMSR,
// FXCSIZ, INVRTVPTR, AUTOINIT, BASECTLINIT, RECLOCOPT, and the full-PL/I
// conditions VAX-11 PL/I's manuals don't have, such as CONVERSION), and
// the kind of each $FAO argument (a value !XL, a count !UL) is govax's
// choice, unconfirmed, but for a file's name or a string's text, which is
// !AD, a length and an address, as VMS's own texts' are: VMS 7.1 showed
// its UNDFILE, FILENAME, and ONSOURCE messages so, given those arguments
// (testdata/pli137's round; the rest of the !AD messages, ENDPAGE,
// ENDFILE, KEY, IOERROR, CONDITION, CONVFILE, and RECLOCOPT, are taken
// to be the same, unconfirmed). The probe's $FAO count of 1 for each of
// them is kept as VMS's $GETMSG reports it.

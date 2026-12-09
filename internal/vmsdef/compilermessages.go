package vmsdef

// FORTFacility and PLIGFacility are the facility numbers govax gives the
// FORTRAN and PLI compilers' conditions (bits 16-27 of a condition
// value): the status a compilation leaves in $STATUS, ENDDIAGS or
// ENDNOOBJ in the compiler's facility, and the shared messages
// (OPENIN, OPENOUT) it shows for a file. VAX FORTRAN's FORT and VAX
// PL/I's PLIG have numbers of their own, but the VAX govax's probes run
// on has neither compiler to show them, so govax takes two of the
// numbers DIGITAL left for other software, below its own
// (GovaxFacility, HFSFacility): govax's choice, unconfirmed
// (docs/planning/PHASE-157 - normalized messages.md).
const (
	FORTFacility = 0xFFD
	PLIGFacility = 0xFFC
)

package vmsdef

// cvtMessages are the CVT facility's messages, LIBRTL's CVT$CONVERT_FLOAT's
// conditions, keyed as Messages is, without the severity bits. Each text is
// the one VMS 7.1's $GETMSG gave for the condition value its LINK resolved
// from STARLET.OLB (testdata/for114/vax/for114.log, FOR114M's lines; the
// values are LibrarySymbols' CVT$_ names, testdata/for114/messages.txt).
var cvtMessages = map[uint32]Message{
	0x05FA8008: {Facility: "CVT", Ident: "NORMAL", Text: "normal successful completion"},
	0x05FA8010: {Facility: "CVT", Ident: "INPCONERR", Text: "input conversion error"},
	0x05FA8018: {Facility: "CVT", Ident: "INVINPTYP", Text: "invalid input type"},
	0x05FA8020: {Facility: "CVT", Ident: "INVOPT", Text: "invalid option"},
	0x05FA8028: {Facility: "CVT", Ident: "INVOUTTYP", Text: "invalid output type"},
	0x05FA8030: {Facility: "CVT", Ident: "INVVAL", Text: "invalid number or NAN"},
	0x05FA8038: {Facility: "CVT", Ident: "NEGINF", Text: "input number is negative infinity"},
	0x05FA8040: {Facility: "CVT", Ident: "OUTCONERR", Text: "output conversion error"},
	0x05FA8048: {Facility: "CVT", Ident: "OVERFLOW", Text: "overflow detected during conversion"},
	0x05FA8050: {Facility: "CVT", Ident: "POSINF", Text: "input number is positive infinity"},
	0x05FA8058: {Facility: "CVT", Ident: "UNDERFLOW", Text: "underflow detected during conversion"},
}

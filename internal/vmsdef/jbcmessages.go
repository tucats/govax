package vmsdef

// JBCFacility is the job controller's facility number, the JBC facility's
// (JBC$_FACILITY, testdata/bat98/defined.txt): the queue services' and the
// queue commands' conditions.
const JBCFacility = 4

// jbcMessages are the JBC facility's own messages (those whose
// STS$V_FAC_SP bit is set), keyed as Messages is, without the severity
// bits. Each text is one VMS 7.1 printed for the condition in Phase 98's
// probe (testdata/bat98/vax: the queue commands' messages, and BAT98Q's
// IOSBs shown by $GETMSG), and the values are $JBCMSGDEF's
// (defined.txt). The probe's $GETMSG dump reached only message numbers 0
// to 1,023, the facility's shared part, where VMS gives the system
// messages under JBC's name (sharedMessage); the rest of $JBCMSGDEF's
// conditions have no text here until a run shows one.
var jbcMessages = map[uint32]Message{
	0x00048018: {Facility: "JBC", Ident: "INVQUENAM", Text: "invalid queue name"},
	0x00048020: {Facility: "JBC", Ident: "NOPRIV", Text: "insufficient privilege or queue protection violation"},
	0x00048038: {Facility: "JBC", Ident: "NOSUCHQUE", Text: "no such queue"},
	0x00048040: {Facility: "JBC", Ident: "NOSUCHJOB", Text: "no such job"},
	0x00048058: {Facility: "JBC", Ident: "STARTED", Text: "queue already started"},
	0x00048080: {Facility: "JBC", Ident: "JOBABORT", Text: "job aborted during execution"},
	0x00048090: {Facility: "JBC", Ident: "INVPARLEN", Text: "invalid parameter length"},
	0x000480C0: {Facility: "JBC", Ident: "NODSTQUE", Text: "no such destination queue"},
	0x000480D0: {Facility: "JBC", Ident: "JOBDELETE", Text: "job deleted before execution"},
	0x000480E8: {Facility: "JBC", Ident: "QUERESET", Text: "job aborted during execution because queue was reset"},
	0x000480F8: {Facility: "JBC", Ident: "EXECUTING", Text: "job executing on queue prevents requested operation"},
	0x00048108: {Facility: "JBC", Ident: "MISREQPAR", Text: "missing required parameter"},
	0x00048170: {Facility: "JBC", Ident: "NOSUCHFILE", Text: "no such file"},
	0x00048180: {Facility: "JBC", Ident: "QUENOTSTOP", Text: "queue must be stopped to perform operation"},
	0x000481A0: {Facility: "JBC", Ident: "NOMOREJOB", Text: "no more jobs found"},
	0x000481A8: {Facility: "JBC", Ident: "NOMOREQUE", Text: "no more queues found"},
	0x000481B0: {Facility: "JBC", Ident: "NOJOBCTX", Text: "no job context"},
	0x000481C0: {Facility: "JBC", Ident: "NOSUCHNODE", Text: "remote node is unknown"},
	0x000481D8: {Facility: "JBC", Ident: "NOSUCHENT", Text: "no such entry"},
	0x00048220: {Facility: "JBC", Ident: "QUENOTMOD", Text: "modifications not made to running queue"},
	0x00048248: {Facility: "JBC", Ident: "JOBNOTEXEC", Text: "specified job is not executing"},
	0x00048278: {Facility: "JBC", Ident: "PRIOSMALL", Text: "scheduling priority has smaller value than requested"},

	// Phase 158's probe (testdata/lib158/vax/lib158c.raw): DELETE/
	// CHARACTERISTIC of one not defined.
	0x00048150: {Facility: "JBC", Ident: "NOSUCHCHAR", Text: "no such characteristic"},

	// No run showed these; their texts are worded from the System
	// Services manual's descriptions (VSI's $SNDJBC page), unconfirmed
	// (Phase 98, subtask 6).
	0x00048078: {Facility: "JBC", Ident: "JOBQUEDIS", Text: "system job queue manager is not running"},
	0x00048110: {Facility: "JBC", Ident: "INVPARVAL", Text: "invalid parameter value"},
	0x000481F0: {Facility: "JBC", Ident: "NOTSUPPORTED", Text: "item code or function code is not supported"},
	0x000482B8: {Facility: "JBC", Ident: "QMANNOTSTARTED", Text: "queue manager could not be started"},

	// The characteristics' and $GETQUI's refusals Phase 158 added (the
	// probe saw INVITMCOD and NOQUECTX only as status values), worded
	// the same way, unconfirmed (INVITMCOD's, below, Phase 161 saw).
	0x00048050: {Facility: "JBC", Ident: "REFERENCED", Text: "existing references prevent deletion"},
	0x00048140: {Facility: "JBC", Ident: "INVCHANAM", Text: "invalid characteristic name"},
	0x00048188: {Facility: "JBC", Ident: "NOMORECHAR", Text: "no more characteristics found"},
	0x000481B8: {Facility: "JBC", Ident: "NOQUECTX", Text: "no queue context"},
	0x00048250: {Facility: "JBC", Ident: "DUPCHARNAME", Text: "duplicate characteristic name"},
	0x00048258: {Facility: "JBC", Ident: "DUPCHARNUM", Text: "duplicate characteristic number"},

	// Phase 161's probe of printing (testdata/prt161/vax's prt161.raw and
	// prt161b.raw, and the printer's bytes in prt161b.lpt for
	// JOBREQUEUE): the forms', printer queues', and print jobs'
	// conditions, and INVITMCOD's whole text, which Phase 158 had worded
	// "invalid item code". It showed INVPARVAL's and REFERENCED's texts as
	// worded above, too. REQUEST's three parameters, the queue, the job,
	// and the user, are taken to be strings (unconfirmed).
	0x00048060: {Facility: "JBC", Ident: "INVITMCOD", Text: "invalid item code or option code"},
	0x000480E0: {Facility: "JBC", Ident: "JOBREQUEUE", Text: "job aborted during execution and then requeued"},
	0x00048118: {Facility: "JBC", Ident: "INCQUETYP", Text: "inconsistent queue type"},
	0x00048120: {Facility: "JBC", Ident: "INCDSTQUE", Text: "inconsistent destination queue type"},
	0x00048158: {Facility: "JBC", Ident: "NOSUCHFORM", Text: "no such form"},
	0x00048160: {Facility: "JBC", Ident: "DUPFORM", Text: "duplicate form number"},
	0x00048168: {Facility: "JBC", Ident: "INCFORMPAR", Text: "inconsistent form parameters"},
	0x00048190: {Facility: "JBC", Ident: "NOMOREFILE", Text: "no more files found"},
	0x000481E0: {Facility: "JBC", Ident: "NOMOREENT", Text: "no more entries found"},
	0x00048260: {Facility: "JBC", Ident: "DUPFORMNAME", Text: "duplicate form name"},
	0x00048270: {Facility: "JBC", Ident: "ITMREMOVED", Text: "meaningless items were removed from request"},
	0x00048450: {Facility: "JBC", Ident: "REQUEST", Text: "service required on queue !AS for job !AS user !AS", FAOCount: 3},
}

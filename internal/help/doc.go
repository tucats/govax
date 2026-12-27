// Package help implements the VMS HELP facility: it reads help modules, finds
// the topics that a request names, and lays them out as HELP does in VMS 7.1.
//
// It is plain Go and knows nothing of RMS, DCL, or terminals. Its callers
// supply a library and functions that read and write lines:
//
//   - the HELP command of DCL (internal/dclcmd/help.go)
//   - the help of AUTHORIZE, SYSMAN, and DISKQUOTA
//     (internal/dclshell/authorize.go and sysman.go)
//   - the debugger (internal/debugger/help.go)
//   - the EDT editor (internal/edt/help.go and keypadhelp.go)
//   - VAX programs, through the run-time routine LBR$OUTPUT_HELP
//     (internal/lbrrtl/help.go)
//
// # Help modules
//
// A help library is an .HLB file, which internal/lbr reads. It holds modules,
// and each module is one topic at level 1. The records of a module are lines of
// text. Some are key lines, which have a level number, a blank or a tab, and
// the name of a topic:
//
//	1 COPY
//	   Text of COPY.
//	2 Parameters
//	   Text about the parameters of COPY.
//	2 Qualifiers
//	/LOG
//	   Text about the qualifier /LOG of COPY.
//
// Topics nest by level, so the keys form a tree. [ParseModule] builds it, with
// one [Topic] per key.
//
// A line that starts with "/" in column 1 is a qualifier line. It starts a
// small topic inside the topic that contains it. HELP finds the qualifier in
// two places: under its own topic ("HELP COPY Qualifiers /LOG") and one level
// up ("HELP COPY /LOG"). It also lists the qualifier among the subtopics of the
// topic one level up.
//
// # Requests and displays
//
// One request passes through three steps:
//
//	"COPY PARAM"  -> Split  -> words
//	words         -> Lookup -> displays, one per topic found
//	displays      -> Render -> lines of text
//
// [Split] divides a request into words (request.go). [Lookup] finds the topics
// that the words name in a [Library] (lookup.go). A word can be an abbreviation
// or have wildcards, so a request can find several topics. If it finds none,
// the only [Display] is the "Sorry, no documentation" message. [Render] lays
// out the displays for a given width (render.go). [Lines] does the same but
// keeps the kind of each line, which LBR$OUTPUT_HELP passes to its caller.
//
// A [Library] is an interface. [LBRLibrary] reads an .HLB file, and
// [MemoryLibrary] holds help text that a caller or a test supplies.
//
// The order of topics is the order in the library. HELP never sorts them, so
// the help files themselves must be in order.
//
// # Prompting
//
// A [Session] is interactive HELP (session.go). It answers the first request
// and then prompts, with "Topic?" at the top and, for example, "COPY Subtopic?"
// inside a topic. A response can name a topic, go up one level (an empty line),
// show the list again ("?"), or open another library ("@library"). The end of
// input ends the session. The comment on Session has the exact rules.
//
// The caller connects a Session to the world through its function fields.
// Read shows a prompt and returns a response, Write writes a line, and Open
// opens another library. The debugger uses this freedom to look up each
// request under the DEBUG module of its library.
//
// # Testing
//
// The rules come from a probe, a set of requests that VMS 7.1 answered about
// modules written for the purpose. The modules and the VMS logs are in
// testdata/help90. TestHelp90Oracle compares the output of this package with
// the logs, and TestHelp90Prompting and TestHelp90Terminal compare whole
// sessions. Where the probe did not settle a rule, the comment in the code has
// the word "unconfirmed".
//
// The help text of govax is in internal/bootdata/files/help, and the package
// comment of bootdata explains how to change it. The design is in
// docs/planning/PHASE-90 - VMS help.md.
package help

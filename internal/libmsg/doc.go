// Package libmsg gives govax's Go code the messages of the libraries
// that the code stands linked with.
//
// # Why it is here
//
// On VMS a library brings its own messages. The Message utility compiles
// a source file of messages into an object module, the linker puts the
// module's message section in the library's image, and a program that
// uses the library finds the text there while it runs
// (docs/planning/PHASE-214 - message utility.md). No table of the
// system's has them.
//
// govax's libraries do the same: HFSRTL.EXE holds the messages of the
// HFS facility, compiled from HFSMSG.MSG. A VAX program that calls an
// HFS$ routine finds them as it does on VMS, through the image
// activator and $GETMSG (internal/corevms's findMessage).
//
// But some of govax's commands are Go code, not images, and they report
// the library's conditions too: the Go TYPE reports HFS$_ISDIR for a
// host directory, and RMS's host branches report what package hfs
// returns. On VMS such a command would be an image linked with HFSRTL,
// so it would have the messages. This package gives the Go code the
// same thing: it reads the message section out of the HFSRTL.EXE that
// is embedded in govax and offers its messages to vmsdef.LookupMessage,
// the lookup that Go commands use for their own lines.
//
// So there is one definition of each message, the .MSG file. Nothing
// here is a table written by hand.
//
// # What it does not do
//
// It adds nothing to the system's messages. vmsdef.SystemMessage, the
// last place that the message services look, does not ask it. A status
// of the HFS facility that a program leaves in $STATUS has no text for
// F$MESSAGE once the program's image is gone, as on VMS, unless SET
// MESSAGE has named SYS$MESSAGE:HFSMSG.
//
// # Using it
//
// A package that raises a library's conditions from Go imports this
// package, for its init function. Package hfs does, so whatever shows
// one of its errors has the text.
package libmsg

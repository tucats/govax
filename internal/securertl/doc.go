// Package securertl implements the routines of SECURESHR.EXE, the shareable
// image that holds some of the VMS security services.
//
// Most system services are reached through the system service vector and are
// in internal/corevms. VMS keeps the services here in a shareable image
// instead. A program calls SYS$PARSE_ACL as it calls any other service, but
// LINK finds the name in SECURESHR, so the program's image refers to
// SECURESHR and an offset in its transfer vector. A transfer vector is a
// table at the start of an image with one fixed entry for each routine.
//
// The SECURESHR.EXE that govax supplies in SYS$SHARE has the 38 entries of
// VMS 7.1. internal/rtlimage builds it from its MACRO-32 sources
// (src/sec_*.mar). Behind each entry is a stub whose XFC instruction runs a
// Go routine from this package. [Register] installs those routines.
//
// # Services
//
// Four of the services are implemented. The other 34 signal the NOTIMPL
// message.
//
//   - $PARSE_ACL converts the text of an access control entry to its binary
//     form, and $FORMAT_ACL does the reverse (text.go). The grammar is in
//     internal/security (acetext.go). The DCL commands SET SECURITY and SHOW
//     SECURITY use the same one.
//   - $CHANGE_ACL reads and changes the access control list of a file
//     (change.go). The caller names the file or passes the channel it is open
//     on. An item list describes the changes at one position in the list.
//   - $CHECK_ACCESS reports whether a named user may access a file or a device
//     (checkaccess.go). It uses the user's account and the item list of
//     $CHKPRO.
//
// SECURESHRP is a second, protected image that SECURESHR uses on VMS. An image
// linked on VMS may name both, so govax supplies SECURESHRP.EXE as well. All
// 19 of its entries signal NOTIMPL.
//
// # Adding a service
//
// The entries table in routines.go lists every entry. Write the routine as a
// corevms.ShimFunc and set it in the row for its name. Then change the count
// of missing services above. TestTables and TestImageServices check the table
// against internal/vmsdef.
//
// # Testing
//
// TestSec93ACLOracle, TestSec93CheckOracle, and TestSec93SecurityOracle in
// internal/console compare the services with output recorded on VMS. See also
// "docs/planning/PHASE-93 - file protection.md" and
// "docs/planning/PHASE-175 - RTL images.md".
package securertl

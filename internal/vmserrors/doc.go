// Package vmserrors defines the errors that govax reports in the form of VMS
// messages.
//
// Every VMS message has the same form, which names the component that reports
// it, its severity, and a short identifier:
//
//	%SYSTEM-F-ACCVIO, access violation
//
// A [VMSError] is a Go error with that form. It holds a 32-bit status and the
// arguments of its message. Its Error method returns the formatted text.
// Almost every part of govax that can fail for a user returns one, from the
// assembler to RMS and the DCL commands. This package imports no other package
// of govax.
//
// # Creating and testing errors
//
//	return vmserrors.New(vmserrors.LIB_HALT)
//	return vmserrors.Wrap(status, err, name)   // err is the Go cause
//
//	if errors.Is(err, vmserrors.New(vmserrors.LIB_HALT)) { ... }
//
// A wrapped cause stays available to errors.As. Its text is displayed under the
// message only when [ShowCause] is on (vax.messages.cause). The status decides
// whether a VMSError is a failure. [VMSError.OK] reports true for success and
// information, whose lowest bit is set.
//
// Three other types serve special cases. A [ConditionError] (status.go) carries
// a real VMS condition value, such as the exit status of an image. A [Reason]
// (error.go) is a plain explanation that is not itself a message.
// [InhibitMessage] (inhibit.go) marks an error whose message is already
// displayed, so that no caller displays it again.
//
// # Status values
//
// The constants are named by facility, such as SS_ACCVIO and LIB_HALT, and each
// facility has its own codes_*.go file. A status has this layout:
//
//	bits  0-2   severity (0 warning, 1 success, 2 error, 3 information, 4 severe)
//	bits  3-18  message number
//	bit  19     customer
//	bits 20-28  facility
//	bits 29-31  reserved
//
// This is not the layout of a real VMS condition value, whose facility is in
// bits 16 to 27. The SS_ codes equal their VMS values, because the system
// facility is 0. TestSysCodes_matchSSDEF checks them. The codes for EDT,
// INITIALIZE, and DISMOUNT also carry the real VMS facility number. Do not
// store any other status of this package where a VAX program can read it. The
// real values are in internal/vmsdef.
//
// # Adding a message
//
//  1. Add a private number at the end of the iota block in the codes file of
//     its facility. An insertion in the middle changes the codes after it.
//  2. Add the exported status, built from the facility, the number, and the
//     severity.
//  3. Register the text with [DefineMessage] in the init function of the file.
//     Follow "Message texts" in docs/planning/STYLE-GUIDE.md.
//
// A text contains a marker for each argument. The argFormatters table in
// error.go defines them:
//
//	!S  string            !Q  string in double quotes    !C  character
//	!D  signed decimal    !UL unsigned decimal
//	!X  hexadecimal       !XB, !XW, !XL  hexadecimal, 2, 4, or 8 digits
//
// If the message exists on VMS, use the identifier and text of VMS. A message
// that VMS does not have belongs to the GOVAX facility.
//
// See also "docs/planning/PHASE-157 - normalized messages.md".
package vmserrors

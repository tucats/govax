// Package vmsdef holds the constants, message texts, and data layouts that VMS
// defines, as Go tables.
//
// A VAX program and the system must agree on many numbers. Examples are the
// value of SS$_NORMAL, the offset of a field in a file access block, and the
// address of each system service. On VMS those numbers come from definition
// macros such as $SSDEF and $FABDEF. The assembler, the linker, the compilers,
// the system services, and the utilities of govax all read them from this
// package.
//
// The package is a leaf. It imports no other package of govax, and it holds
// data and lookups but no behavior.
//
// # Tables
//
//   - [Symbols] has the symbolic constants, such as SS$_ACCVIO and IO$_READVBLK
//     (symbols.go). [LibrarySymbols] has those that VMS defines only in its
//     object libraries.
//   - [Messages] has the message texts by condition value (messages.go). Some
//     facilities have a file of their own, such as mntmessages.go for $MOUNT and
//     uafmessages.go for AUTHORIZE.
//   - [ImageSymbols] has the entry points of the VMS shareable images and their
//     offsets (images.go). LINK and the run-time library packages use it.
//     [ImageServices] lists the system services that are in shareable images
//     (imageservices.go).
//   - [P1VectorTable] has the address of each system service in P1 space
//     (p1vector.go).
//   - [FABFields] and [RABFields] have the layouts of the two main RMS control
//     blocks (fab.go and rab.go).
//   - [DefinitionFamilies] groups the symbols by their VMS definition macro
//     (defmodules.go), for the compilers' definition libraries.
//   - [GovaxDefinitions] has the constants that belong to govax alone, such as
//     the $GETSYI item SYI$_MULTIUSER (govaxdefs.go).
//   - time.go converts between Go times and VMS times, which count units of 100
//     nanoseconds since 17-NOV-1858.
//
// # Condition values
//
// A status, an error, and a message are all identified by a 32-bit condition
// value:
//
//	bits  0-2   severity (0 warning, 1 success, 2 error, 3 information, 4 severe)
//	bits  3-15  message number, with bit 15 set if it belongs to one facility
//	bits 16-27  facility, the component that defined it (0 is the system)
//	bits 28-31  control bits (bit 28 set means already displayed)
//
// Bit 0 is set for success and information, so a program can test a status
// with one instruction. [LookupMessage] finds the text of a value in all of the
// message tables, and [FormatMessage] formats it.
//
// The messages that govax commands report as Go errors are a different
// catalog, in internal/vmserrors.
//
// # Adding a definition
//
// The files named *_generated.go are written by internal/vmsdef/gen from VMS
// definition files. They are committed, and must not be edited by hand. Choose
// the place by the source of the value:
//
//   - A value in a VMS definition file is merged by gen.
//   - A value known only from the output of a probe on real VMS belongs in
//     [ProbedDefinitions] (probeddefs.go), with the probe that shows it.
//   - A constant that only govax has belongs in GovaxDefinitions.
//     TestGovaxDefinitionsApart checks that it can't be mistaken for one of
//     VMS.
//   - A message seen on real VMS belongs in the message file of its facility.
//     A new message file must also be added to LookupMessage.
//
// The VMS definition files are licensed and are not in the repository. Never
// copy text from them into this package by hand.
//
// See also "docs/planning/PHASE-31 - clean room.md".
package vmsdef

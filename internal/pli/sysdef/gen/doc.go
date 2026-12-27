// Command gen writes the tables of arguments from which internal/pli/sysdef
// declares the VMS system services and the LIB$ routines for PL/I programs.
//
// The inputs are two VSI manuals, saved as text. They are local files and not
// part of this repository, so neither the build nor go generate runs gen. Run
// it by hand from the root of the repository when a table must change:
//
//	go run ./internal/pli/sysdef/gen -vsi ~/Documents/"Technical Doc"/VMS
//
// The options are:
//
//   - -vsi names the directory of the manuals. It is required.
//   - -macros names the source of the govax macro library. The default is
//     internal/bootdata/files/starlet.mar.
//   - -o names the output for the services. The default is
//     internal/pli/sysdef/services_generated.go.
//   - -lib-o names the output for the LIB$ routines. The default is
//     internal/pli/sysdef/routines_generated.go.
//
// # Input
//
// The descriptions of the services are in VSI-system-services-1.txt and
// VSI-system-services-2.txt. Each service has a line under the heading
// "Format", with the optional arguments in brackets:
//
//	SYS$ASSIGN devnam ,chan ,[acmode] ,[mbxnam] ,[flags]
//
// The heading "Arguments" is followed by a block for each argument. It has the
// name of the argument and then the entries "OpenVMS Usage:", "Type:",
// "Access:", and "Mechanism:". gen keeps the name and those four values, and
// none of the prose of the manual.
//
// "VSI OpenVMS RTL Library (LIB$) Manual.txt" describes the LIB$ routines in
// the same form. Each one also has the heading "Returns", for the value of the
// routine.
//
// # Selection of services and arguments
//
// The manuals describe a later system than VMS 7.3, so gen removes what VMS
// 7.3 did not have:
//
//   - A service is included only if it is in the system service vector of govax
//     (vmsdef.P1VectorTable) or in a VMS shareable image
//     (vmsdef.ImageServices).
//   - If the macro library of govax has a macro for the service, the list of
//     arguments is shortened to the length in the macro. The arguments that
//     VSI added are at the end of the list.
//   - A LIB$ routine is included only if govax supplies it (librtl.Routines).
//
// gen lists on the standard error the services in the vector that the manual
// does not describe. The tables of overrides in internal/pli/sysdef supply the
// ones that programs need, such as $TRNLOG.
//
// After gen runs, test internal/pli/sysdef. TestServicesMatchMacros compares
// the table with the names of the arguments in the macros. Then run
// "go generate ./internal/sysdeflib" to update the text library.
package main

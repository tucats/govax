// Package librtl implements the routines of LIBRTL.EXE and LIBRTL2.EXE, the
// general run-time library of VMS.
//
// Programs in every VAX language call these routines. The LIB$ routines
// allocate memory, read lines, find files, format dates, and call DCL. The
// STR$ routines work on strings, and the OTS$ and CVT$ routines convert
// numbers. The CLI$ routines, which report the parameters and qualifiers of
// the command that ran a program, are here too.
//
// This package has the documented interface of each routine. It reads and
// checks the arguments and returns the status. The process that the routine
// runs in belongs to internal/corevms, which also has the memory zones, the
// condition dispatcher, the call frames, and the RMS session. This package
// reaches them through the methods in corevms/export.go.
//
// # Path from a program to a routine
//
// A program's image refers to LIBRTL and an offset in its transfer vector, a
// table with one fixed entry for each routine. internal/rtlimage builds the
// two images in SYS$SHARE from MACRO-32 sources. Behind each entry is a stub
// whose XFC instruction leaves VAX code and runs the Go function that is
// registered for that library and offset:
//
//	CALLS #2, G^LIB$GET_VM  ->  vector entry  ->  stub: XFC  ->  Go function
//
// A program that the console runs without the images reaches the same
// function through a stub in system space, by the numeric code in the
// routine's row.
//
// The entries are of three kinds:
//
//   - A CALL entry has an argument list. Its function is a corevms.ShimFunc,
//     in the [Routines] table.
//   - A JSB entry, such as LIB$SCOPY_DXDX6, has its arguments in registers. Its
//     function is a corevms.JSBShimFunc, in the [JSBRoutines] table.
//   - A data entry, such as LIB$AB_UPCASE, is a table of bytes that a program
//     reads directly. These are in Tables (tables.go and tables2.go).
//
// LIB$CALLG only transfers control, so it is VAX code. The image's copy is in
// internal/rtlimage (src/lib_callg.mar), and the console's copy is in
// kernel.asm. Its row has code 0.
//
// An entry with no routine signals SS$_UNSUPPORTED with a NOTIMPL message that
// names it (missing.go). An image that refers to it can still run.
//
// # Adding a routine
//
//  1. Write the function in the file for its subject. Use arg for an argument
//     that the caller may omit, and the functions in descriptor.go for a
//     string.
//  2. Add a row to Routines or JSBRoutines with an unused code. The offset
//     comes from internal/vmsdef. TestRoutinesMatchLIBRTL checks the row.
//  3. If the routine calls a procedure of the program, add its name to
//     callsBack (routines.go). It then runs on a goroutine of its own and can
//     use corevms.Environment.Callback.
//  4. Keep any state that lasts between calls in
//     corevms.Environment.ImageData, never in a package variable. It then
//     belongs to one image of one process, and ends with it.
//
// # Rules
//
//   - A routine that can't read or write an argument signals SS$_ACCVIO
//     (fault.go). It does not return the status, because on VMS the
//     instruction inside the routine would fault.
//   - A routine that does the work of an instruction uses the CPU's own code,
//     exported from internal/cpu, such as cpu.ExtendedDivide and cpu.CRC. The
//     routine and the instruction then always agree.
//   - Every output string is written by its descriptor's class, with
//     writeString. A dynamic string (class D) owns heap storage, and only the
//     functions in dynstr.go allocate or free it.
//   - Times are the 64-bit times of VMS. They count units of 100 nanoseconds
//     since 17-NOV-1858, and an interval is stored as a negative number.
//
// # Files
//
//   - Instructions: bitfield.go, math.go, float.go, queue.go, chars.go, and
//     crc.go.
//   - Strings: descriptor.go, dynstr.go, copy.go, strfuncs.go, translate.go,
//     and lookupkey.go for LIB$, and str.go, strparts.go, strsearch.go, and
//     strmath.go for STR$.
//   - Number conversion: cvttb.go, cvtdxdx.go, otscvt.go, otsfloat.go,
//     otscvtfor.go, divpk.go, forcnvout.go, and cvtftof.go.
//   - System service jackets and items: jackets.go, items.go, and getqui.go.
//     Event flags and unit numbers are in resources.go, and timers in
//     timers.go.
//   - Conditions: condition.go, simtrap.go, and decodefault.go. The last
//     decodes a faulting instruction for a handler, with faultops.go.
//   - Dates: times.go, cvttime.go, and days.go for arithmetic. dtformat.go,
//     dtcontext.go, dtoutput.go, and dtinput.go format and parse them by a
//     pattern.
//   - Files: findfile.go, filescan.go, deletefile.go, renamefile.go,
//     filewalk.go, fidtoname.go, trimfilespec.go, and createdir.go.
//   - Memory: vm.go, vmpage.go, vmzone.go, vmuser.go, vmstat.go, vmshow.go,
//     and vmmalloc.go, over the zones of internal/corevms and the allocator of
//     internal/vmheap.
//   - Trees and parsing: tree.go for balanced binary trees, and tparse.go and
//     tparsematch.go for the LIB$TPARSE state machine.
//   - DCL and the terminal: cli.go, clirtn.go, clidclparse.go, logical.go,
//     spawn.go, chain.go, common.go, input.go, output.go, and foreign.go.
//   - Images: fis.go has LIB$FIND_IMAGE_SYMBOL, which activates a shareable
//     image while the program runs.
//   - Node names and identifiers: nodename.go and uid.go.
//
// export.go has the string functions that the other run-time library packages
// share. Those packages are internal/mthrtl, internal/lbrrtl,
// internal/securertl, internal/mountrtl, and internal/hfsrtl.
//
// # Testing
//
// Most subjects have a probe, a program that ran on VMS 7.1, and an oracle test
// that runs it on govax and compares the output. Examples are TestLib53Oracle
// (testdata/lib53), TestStr83Oracle, TestOTS72Oracle, and TestTPA80Oracle in
// internal/console, and TestLib158TreesOracle in this package. Where a manual
// and VMS disagree, the output of VMS decides. docs/DEVIATIONS.md lists the
// known differences.
//
// New routines are written from the DIGITAL and VSI manuals and from the
// output of real VMS, never from VMS source code. See also
// "docs/planning/PHASE-53 - RTL LIB support.md",
// "docs/planning/PHASE-158 - rounding out LIB.md", and
// "docs/planning/PHASE-175 - RTL images.md".
package librtl

// package corevms simulates the VMS runtime-library/system-service calling
// convention: RMS file I/O, CLI, and the LIB$/SYS$ library routines.
// See docs/planning/PHASE-10.md.
//
// Every dispatch-by-code-or-name subsystem here (SYS$ services, LIB$/CRTL
// shims) is a registry keyed by name or numeric code — the same shape as
// internal/cpu's instruction Table/Handler — rather than a switch statement,
// so later phases can register more entries without restructuring dispatch.
//
// A run-time library image's stub (internal/rtlimage) reaches its routine
// by a key, the library's number in the high word and the routine's
// vector offset in the low (rtlkey.go), through XFC$RTLSHIM or
// XFC$RTLJSB; the console's stubs reach theirs by a code. A condition a
// library routine raises is raised in its library, at the stub's XFC
// (signal.go).
package corevms

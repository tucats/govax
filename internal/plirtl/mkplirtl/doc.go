// Command mkplirtl builds PLIGRTL.EXE, the PL/I run-time library.
//
// "go generate ./internal/plirtl" runs it. It has no options. It reads the
// MACRO-32 sources and the LINK options file from the current directory, which
// go generate sets to internal/plirtl, and writes plirtl.exe there. It writes the
// image only if something that affects the image has changed. Package buildver
// explains the rule, and package plirtl/build does the work.
package main

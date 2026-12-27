// Command mkftnrtl builds FTNRTL.EXE, the FORTRAN run-time library.
//
// "go generate ./internal/ftnrtl" runs it. It has no options. It reads the
// MACRO-32 sources and the LINK options file from the current directory, which
// go generate sets to internal/ftnrtl, and writes ftnrtl.exe there. It writes the
// image only if something that affects the image has changed. Package buildver
// explains the rule, and package ftnrtl/build does the work.
package main

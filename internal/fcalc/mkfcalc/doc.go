// Command mkfcalc builds FCALC.EXE from its Fortran 90 sources.
//
// "go generate ./internal/fcalc" runs it. It has no options. It reads the
// sources from the current directory, which go generate sets to internal/fcalc,
// and writes fcalc.exe there. It writes the image only if something that affects
// the image has changed. Package buildver explains the rule, and package
// fcalc/build does the work.
package main

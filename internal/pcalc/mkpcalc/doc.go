// Command mkpcalc builds PCALC.EXE from its PL/I sources.
//
// "go generate ./internal/pcalc" runs it. It has no options. It reads the
// sources from the current directory, which go generate sets to internal/pcalc,
// and writes pcalc.exe there. It writes the image only if something that affects
// the image has changed. Package buildver explains the rule, and package
// pcalc/build does the work.
package main

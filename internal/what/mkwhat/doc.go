// Command mkwhat builds WHAT.EXE and writes it to what.exe in internal/what.
//
// Run it with "go generate ./internal/what" after changing the source there.
// It has no options. It reads the source from the current directory, which
// go generate sets to internal/what, and not from the copy embedded in the
// program.
//
// The image is written only when its source, or the compiler, assembler, or
// linker that builds it, would change its contents. A changed image is stamped
// with the version of govax in cmd/govax/tools/buildver.txt. An unchanged one
// keeps the version that it has. Package buildver applies this rule, and
// docs/planning/PHASE-195 - build versions.md explains it.
//
// The build itself is in internal/what/build.
package main

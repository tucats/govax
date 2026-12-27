// Command mkdclshr builds DCLSHR.EXE and TYPE.EXE and writes them to
// dclshr.exe and type.exe in internal/dclshr.
//
// Run it with "go generate ./internal/dclshr" after changing a source there.
// It has no options. It reads the sources from the current directory, which
// go generate sets to internal/dclshr, and not from the copies embedded in
// the program. DCLSHR is built first, because TYPE is linked against it.
//
// An image is written only when its sources, or the compiler, assembler, or
// linker that builds it, would change its contents. A changed image is stamped
// with the version of govax in cmd/govax/tools/buildver.txt. An unchanged one
// keeps the version that it has. Package buildver applies this rule, and
// docs/planning/PHASE-195 - build versions.md explains it.
//
// The build itself is in internal/dclshr/build.
package main

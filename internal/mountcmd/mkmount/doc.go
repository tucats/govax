// Command mkmount builds VMOUNT.EXE and DISMOUNT.EXE and writes them to
// vmount.exe and dismount.exe in internal/mountcmd.
//
// Run it with "go generate ./internal/mountcmd" after changing a source there.
// It has no options. It reads the sources from the current directory, which
// go generate sets to internal/mountcmd, and not from the copies embedded in
// the program.
//
// An image is written only when its source, or the compiler, assembler, or
// linker that builds it, would change its contents. A changed image is stamped
// with the version of govax in cmd/govax/tools/buildver.txt. An unchanged one
// keeps the version that it has. Package buildver applies this rule, and
// docs/planning/PHASE-195 - build versions.md explains it.
//
// The build itself is in internal/mountcmd/build.
package main

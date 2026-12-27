// Command mkstarlet builds files/starlet.mlb, the system macro library of
// govax, from its two sources.
//
// The MACRO assembler looks in this library for a macro that a program uses
// and does not define, such as $QIOW_S. The sources are starlet.mar, written by
// hand, and starletdef.mar, which mkdefs generates.
//
// Run it with "go generate ./internal/bootdata" after changing starlet.mar. It
// runs in the directory internal/bootdata, after mkdefs, and has no options.
//
// The library is written only when its contents would change. A changed library
// is stamped with the version of govax in cmd/govax/tools/buildver.txt. An
// unchanged one keeps the version that it has. Package buildver applies this
// rule, and docs/planning/PHASE-195 - build versions.md explains it.
//
// The build itself is bootdata.BuildStarlet.
package main

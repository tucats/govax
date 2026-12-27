// Command mkhelp builds the help libraries of govax from their help files.
//
// Run it with "go generate ./internal/bootdata" after changing a .hlp file. It
// runs in the directory internal/bootdata and has no options.
//
// It works in two steps:
//
//  1. It writes files/dbghelp/debug.hlp from files/dbghelp/sysdebug.hlp. The
//     first describes DEBUG, which debugs a program. The second describes
//     SYSDEBUG, which debugs the whole system and has more commands. Only
//     sysdebug.hlp is written by hand. bootdata.DebugHelpFromSysDebug copies
//     it and removes the topics that belong to SYSDEBUG alone.
//  2. It builds each library in bootdata.HelpLibraries, such as
//     files/helplib.hlb from the directory files/help.
//
// A library is written only when its contents would change. A changed library
// is stamped with the version of govax in cmd/govax/tools/buildver.txt. An
// unchanged one keeps the version that it has. Package buildver applies this
// rule, and docs/planning/PHASE-195 - build versions.md explains it.
//
// To add a library, add its name and source directory to
// bootdata.HelpLibraries.
package main

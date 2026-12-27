// Package authorize implements AUTHORIZE, the VMS utility that manages user
// accounts and rights identifiers.
//
// A system manager runs it to add an account, change a quota or privilege,
// set a password, or grant an identifier. Commands are typed at the "UAF>"
// prompt or given one at a time:
//
//	$ MCR AUTHORIZE ADD SMITH/UIC=[200,1]/PASSWORD=TEMP_PW
//
// internal/dclshell runs this package in place of a VMS image. The accounts
// and identifiers themselves are in the file that internal/uaf reads and
// writes.
//
// # Structure
//
// A [Utility] is one run of AUTHORIZE. Its fields hold the [Store] that finds
// the file (corevms.System in govax), the credentials of the process, the
// output, and the source of a session's commands. The commands are a grammar
// of their own, authorize.dcl in internal/bootdata/files, which internal/dcl
// parses. Each verb in the grammar is bound to a handler here.
//
//   - authorize.go has the Utility, the command loop, and the access check.
//   - accounts.go has ADD, COPY, DEFAULT, MODIFY, REMOVE, and RENAME for
//     accounts. fields.go has the qualifiers that they share.
//   - identifiers.go has the same work for identifiers, with GRANT and REVOKE.
//   - show.go has SHOW and LIST, and report.go lays out their reports. LIST
//     writes its file through the Utility's WriteListing function.
//   - messages.go formats the messages.
//
// # Messages and status
//
// A message has the form "%UAF-s-IDENT, text". The value that it concerns
// follows between backslashes. A system status may follow on a line of its
// own, such as "-SYSTEM-F-DUPIDENT". The texts are in internal/vmsdef.
//
// The status that a one-command run leaves in $STATUS follows no single rule
// on VMS. Some errors leave SS$_NORMAL, some leave a UAF condition, and some
// leave the condition of another facility. Each command therefore sets its
// own.
//
// # Access
//
// The authorization file is on the host, outside every volume, so it has no
// VMS protection of its own. This package applies the protection that
// SYSUAF.DAT has on VMS, which is owner [1,4] and (S:RWE,O:RWE,G,W). A
// command that reads the file needs read access, and one that changes it also
// needs write access. The rule is that of internal/security. A process
// without access receives the NAOFIL message. Every new command must pass
// through this check.
//
// # Adding a qualifier
//
//  1. Add it to authorize.dcl, for each verb that accepts it.
//  2. Handle it in fields.go, and store it in a field of uaf.Record.
//  3. Show it in report.go, in the column where VMS shows it.
//  4. Describe it in the AUTHORIZE help. TestEveryAuthorizeQualifierHasHelp
//     fails if the help is missing.
//
// # Testing
//
// TestUAF95Oracle, TestUAF95Round3Oracle, and TestUAF95FinalState compare the
// utility with sessions recorded on VMS 7.1 (testdata/uaf95). Password
// lifetimes and expiration follow testdata/pwd153, and the failure count
// follows testdata/fit184.
//
// See also "docs/planning/PHASE-95 - authentication.md" and
// "docs/planning/PHASE-153 - password expiration.md".
package authorize

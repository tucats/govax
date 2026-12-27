// Package uaf implements the authorization file, which holds the accounts
// that users log in to and the rights identifiers that those accounts hold.
//
// On VMS, each account is a record of SYS$SYSTEM:SYSUAF.DAT. The record holds
// the account's UIC, home directory, privileges, priority, quotas, and
// password hash. Rights identifiers are named 32-bit values that an access
// control list can grant access to. They are records of a second file,
// RIGHTSLIST.DAT, which also records the holders of each one. The AUTHORIZE
// utility edits both files, and LOGINOUT reads them at each login.
//
// # The file
//
// govax keeps both in one JSON file on the host, which a person can read and,
// with care, edit. It is sysuaf.json in the profile's root
// (~/.govax/default_root/sysuaf.json for the default profile), or the file
// that vax.authorization.file names. Privileges, flags, and attributes are
// written as names. A UIC is written "[group,member]" in octal, and an
// identifier's value is written "%X80010001".
//
// A [File] is the whole of it. It has a [Record] for each account and an
// [Identifier] for each rights identifier. Each identifier lists its holders
// ([Holder]). A holder is a UIC, not a username, so every account with that
// UIC holds the identifier ([File.HeldBy]).
//
// A Record also has the password's lifetime, minimum length, pre-expired
// state, and history, the account's expiration date, and the count of failed
// logins.
//
// # Reading and writing
//
//   - [Load] reads and checks the whole file. An error names the line. An
//     unknown key is an error, so that a misspelled setting is not ignored.
//   - [File.Save] writes a temporary file and renames it, so a reader never sees
//     half a file. The file is readable only by its owner.
//   - [Update] reads, changes, and writes the file while it holds a host lock
//     (internal/hostlock). Use it for every change, because two govax
//     sessions may share the file.
//   - [Ensure] creates the file with the two accounts of [Default] if there is
//     none.
//
// # Passwords
//
// Only a hash of a password is stored. [HashPassword] uses Argon2id, which is
// slow and needs much memory by design, so that guessing passwords from a
// stolen file is costly. The stored string includes its own parameters, so
// they can be raised without invalidating older hashes. An empty hash means
// that the account has no password, and [CheckPassword] never matches it.
//
// newpassword.go has the rules for a password that a user chooses. It checks
// the length and characters, then the present password and the history, and
// then the dictionary (dictionary.go). expiry.go has the lifetimes and the
// history list.
//
// # Adding a field
//
//  1. Add it to Record in record.go with a JSON name. Use a type with a
//     readable JSON form (names.go) if the value is a mask or a code.
//  2. Check its limits in validate.go.
//  3. Decide what an older file without the field means. If the zero value is
//     wrong, raise [Version] and convert the older file when it is read. A
//     version 1 file is read as version 2 in this way.
//  4. Add the AUTHORIZE qualifier in internal/authorize.
//
// # Callers
//
// This package knows nothing of processes, RMS, or DCL. internal/corevms
// reads the file when a user logs in and when a service asks about an
// account. internal/authorize changes it, and it also enforces who may do so.
//
// See also "docs/planning/PHASE-95 - authentication.md" and
// "docs/planning/PHASE-153 - password expiration.md".
package uaf

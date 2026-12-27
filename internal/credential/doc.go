// Package credential holds the passwords that a run of a terminal script
// logs in with. It asks the operator for each password once, when the run
// starts. It keeps the passwords encrypted in memory, opens one only for the
// moment when a login dialog types it, and never writes one anywhere.
//
// A terminal script (docs/SCRIPTING.md) types at a VMS system as a person
// does, and its LOGIN statement needs the password of an account. cmd/govax
// creates a [Store] for each run and fills it with [Ask]. The script engine,
// internal/termscript, uses the Store when a login dialog reaches its TYPE
// PASSWORD statement. The engine sees only an interface and does not import
// this package. The package itself is a leaf: it imports no other package of
// govax (TestLeaf).
//
// # The store
//
// [New] creates a Store with a key of 32 random bytes. The key exists only in
// the Store. The methods do the following:
//
//   - [Store.Put] seals the password of an account and then clears the plain
//     bytes that it was given.
//   - [Store.Use] opens a password into a buffer, calls a function with it,
//     and clears the buffer when the function returns or panics. The function
//     must not keep the bytes.
//   - [Store.Forget] drops every password and the cipher. A run calls it at
//     its end.
//
// The seal is AES-GCM. AES is a block cipher, and Galois/Counter Mode (GCM)
// both encrypts the data and authenticates it, so a sealed password that has
// been changed in any way does not open. GCM also accepts "additional data",
// which is authenticated but not encrypted. The Store passes the name of the
// account there, so the sealed password of one account cannot be opened as
// that of another.
//
// Account names are VMS usernames, which are not case-sensitive: "system"
// and "SYSTEM" are the same account. The methods of a Store may be called
// from several goroutines.
//
// # Limits of the protection
//
// The encryption protects against a password that lies in memory as plain
// text and later reaches a place where it can be read, such as a core dump, a
// swap file, or a crash report. It does not protect against someone who can
// read the memory of the running process, because that person can read the
// key as easily as the password.
//
// Go also cannot guarantee that no copy of a password remains. The garbage
// collector does not move objects on the heap, but a conversion to a string
// or a copy that the compiler makes on a stack cannot be ruled out. The
// cipher keeps its expanded key for as long as the Store holds it. The
// package makes few copies and clears each one. New code must do the same:
// keep a password in a []byte, never in a string, and clear it when done.
//
// # Asking the operator
//
// [Ask] prompts at the host terminal ([Operator]) for each account that the
// Store does not yet hold, and does not echo the answer:
//
//	Password for SYSTEM on simh:
//
// If standard input is not a terminal, Ask prompts for nothing and returns a
// [NoTerminalError], which refuses the run before it starts. No environment
// variable, file, or option of govax can supply a password instead. That is
// deliberate, because each of those leaves the password where others can read
// it.
//
// # Testing and further reading
//
// Tests supply their own [Terminal] in place of the operator's. The design is
// Decision 5 of docs/planning/PHASE-177 - connections.md, and section 12 of
// docs/SCRIPTING.md describes passwords for the author of a script.
package credential

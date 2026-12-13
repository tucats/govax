// Package credential holds the passwords a terminal script's run logs in
// with (docs/planning/PHASE-177 - connections.md, Decision 5): asked once
// when the run starts, kept encrypted in memory, opened only for the
// moment a login dialog types one, and never written anywhere.
//
// # The store
//
// A Store is made when a run starts (New), with a key of 32 random bytes
// from crypto/rand that exists nowhere else: no file, no setting, no
// environment variable. Put seals an account's password with AES-GCM
// (AES, the block cipher, in Galois/Counter Mode, which both encrypts and
// authenticates: a sealed password changed in any way fails to open), the
// account's name bound to it as GCM's "additional data", so one account's
// sealed password can't be opened as another's. Put then clears the plain
// bytes it was given. Use opens a password into a buffer of its own,
// calls a function with it, and clears the buffer when the function
// returns, even by a panic. Forget drops every password and the cipher
// with them; a run calls it at its end, and the passwords are gone when
// govax exits whether it does or not.
//
// Account names are VMS user names, which are not case-sensitive: "system"
// and "SYSTEM" are one account.
//
// # What the encryption is for
//
// It is against a password lying plain in memory that ends up somewhere
// it can be read later: a core dump, a swap file, a crash report. It is
// not against someone who can read the process's memory while it runs,
// who can read the key as easily as the password. Nor can Go promise that
// no copy of a password is ever left: its garbage collector doesn't move
// what is on the heap, but a conversion to a string, or a copy the
// compiler makes on a stack, can't be ruled out, and the cipher keeps its
// expanded key for as long as the Store lives. The package keeps the
// copies it makes itself few and clears each one; it does what it can,
// and says so.
//
// # Asking
//
// Ask asks the operator, at the host terminal govax runs at (Operator),
// for each account's password: "Password for SYSTEM on simh: ", the
// answer unechoed. With no terminal to ask at (standard input a file or a
// pipe), it asks nothing and refuses the run before it starts
// (NoTerminalError): no environment variable, file, or option carries a
// password instead.
//
// The package is a leaf: it imports nothing of govax's.
package credential

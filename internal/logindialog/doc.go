// Package logindialog implements the VMS login dialog as a state machine. Its
// input is the keys that a user types and the time. Its output is the bytes
// that the terminal displays, and the points at which a username and password
// must be checked.
//
// When no one is logged in at a VMS terminal, the system still listens to it.
// A Return there starts LOGINOUT, the VMS program that logs users in and out.
// LOGINOUT displays the announcement of the system (the logical name
// SYS$ANNOUNCE), prompts for a username and a password, and checks them
// against the authorization file. This package reproduces that conversation
// byte for byte as VMS 7.1 has it: the echo of each key, the text of each
// failure, and the moment at which the dialog ends.
//
// Two packages use it. internal/webline runs a [Dialog] for each browser that
// connects to the web terminal, and internal/consoledialog runs one at the
// console of a multiuser govax. An SSH login does not use it, because the SSH
// client asks for the password itself.
//
// The package is a leaf (TestLeaf). It knows nothing of networks, goroutines,
// or the authorization file.
//
// # Using a dialog
//
// The caller creates a Dialog with [New] and passes it each key ([Dialog.Key])
// together with the current time. Each call returns a [Step], which tells the
// caller what to do:
//
//   - Output is written to the terminal.
//   - Check is a username and password to check. The caller reports the result
//     with [Dialog.Verdict].
//   - LoggedIn reports that the login succeeded, and TypeAhead holds the keys
//     that were typed during the check. They belong to the new session.
//   - Ended reports that the dialog ended without a login, and why.
//
// The dialog never reads a clock. [Dialog.Deadline] returns the time of the
// next timeout. The caller waits for a key or for that time, whichever is
// first, and then calls Key or [Dialog.Tick]. The tests can therefore run
// through every timeout with invented times and no delay.
//
// A Dialog is used for one dialog only. After it ends, or after a session
// ends, the caller creates another. A Dialog is not safe for use by several
// goroutines at once.
//
// # The conversation
//
// A [State] records how far the dialog has come:
//
//   - Idle: no dialog has started. Return, Ctrl/C, Ctrl/Y, or Ctrl/Z starts
//     one, which sounds the bell, displays the announcement, and prompts for
//     the username. Any other key is ignored.
//   - AtUsername: the username is echoed and can be edited, with the
//     terminal driver's line editing keys (hardcopy.go). An empty one is
//     prompted for again. Blanks around the username are removed, and it is
//     converted to upper case. LOGINOUT accepts qualifiers after a "/", but
//     this package does not support them. Ctrl/Z ends the dialog. Ctrl/C and
//     Ctrl/Y have no effect.
//   - AtPassword: nothing is echoed. Return requests the check. Ctrl/C and
//     Ctrl/Y count as a failure. Ctrl/Z after letters also counts as one,
//     and ends the dialog. Ctrl/Z with nothing typed ends the dialog as the
//     end of the file, which is no failure.
//   - Checking: the dialog waits for the verdict. Keys that are typed
//     meanwhile are kept if the login succeeds and dropped if it fails.
//   - AtRetry: "User authorization failure" was displayed. A Return prompts
//     for the username again. After Config.RetryLimit failures the dialog ends
//     instead.
//   - LoggedIn and Ended: the dialog is over.
//
// The username is edited as on a hardcopy terminal, a terminal that prints on
// paper and cannot erase. LOGINOUT does this because it does not yet know what
// kind of terminal it has. DEL prints each erased character between
// backslashes, so that typing ABC, DEL, B prints "ABC\C\B". hardcopy.go
// implements this.
//
// Each prompt, and the wait after a failure, lasts at most
// Config.RetryTimeout. A prompt that times out displays "Timeout period
// expired". The wait after a failure ends silently. The VMS system parameter
// LGI_RETRY_TMO sets all of these times. LGI_PWD_TMO sets none of them,
// in spite of its name.
//
// # Additions for the console
//
// The console needs some things that a remote line does not:
//
//   - Config.NeedsPassword can report that an account has no password, and
//     then none is prompted for.
//   - [Dialog.Refuse] ends a login that the system does not allow, with a
//     text that the caller supplies.
//   - [Dialog.Message] displays a message that arrives during a dialog, and
//     then displays the prompt and the typed letters again.
//   - [Dialog.SetLineStart] tells a new dialog whether the cursor is at the
//     start of a row, and [Dialog.LineStart] reports that at its end. A dialog
//     that starts after text on a row begins with a carriage return.
//
// # Testing and further reading
//
// The expected results come from sessions that were recorded on a real VMS
// system: testdata/web180, testdata/web180b, and testdata/opa185. A change to
// an output must agree with them. TestWeb180Oracle in internal/webline and
// TestOPA185Oracle in internal/multitest replay the recordings. The design is
// in docs/planning/PHASE-180 - web login dialog.md and
// docs/planning/PHASE-185 - console logins.md.
package logindialog

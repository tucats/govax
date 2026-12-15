// Package logindialog is VMS's login dialog at a terminal, as plain Go: a
// state machine from the keys a user types to the bytes the terminal
// shows, with a clock for its timeouts (docs/planning/PHASE-180 - web
// login dialog.md, S.6 and Decisions 7 to 10). The web terminal's line
// (internal/webline) runs one for each browser that connects.
//
// When nobody is logged in at a VMS terminal, the terminal still
// listens: a Return there starts LOGINOUT, which shows the system's
// announcement (the logical name SYS$ANNOUNCE), asks "Username: " and
// "Password: ", and checks them against the authorization file. This
// package is that conversation, byte for byte as VMS 7.1 had it at a
// terminal (testdata/web180 and testdata/web180b, two probes run on a
// real VMS): what each key echoes, what each failure writes, when the
// dialog gives up. It knows nothing of networks, goroutines, or the
// authorization file: its caller gives it each key and the time, writes
// what it returns to the terminal, and checks each username and
// password itself (Step.Check), telling the dialog the verdict.
//
// # The conversation
//
//	(no dialog)  Return, Ctrl/C, Ctrl/Y, or Ctrl/Z starts one: a bell,
//	             the announcement between blank lines, "Username: ".
//	             Any other key is dropped.
//	Username:    echoed as typed, and edited as on a hardcopy terminal
//	             (hardcopy.go). Empty, it is asked again. Blanks around
//	             it are dropped, and it is uppercased. A "/" after it is
//	             a qualifier, which govax doesn't take. Ctrl/Z ends the
//	             dialog; Ctrl/C and Ctrl/Y do nothing.
//	Password:    not echoed. Return asks the caller to check the pair
//	             (Step.Check). Ctrl/C, Ctrl/Y, and Ctrl/Z fail it.
//	(failure)    "User authorization failure", then the line waits for
//	             Return, which asks "Username: " again. The RetryLimit'th
//	             failure in a row ends the dialog.
//
// Each prompt left unanswered RetryTimeout ends the dialog with "Timeout
// period expired"; a failure's wait for Return left that long ends it
// silently. VMS's LGI_RETRY_TMO times them all (web180b: the prompts
// timed out at LGI_RETRY_TMO, not LGI_PWD_TMO, which times neither).
//
// A dialog that ends without a login ends for good (Step.Ended): at a
// VMS console the terminal goes back to having no dialog, but a remote
// line hangs up, and a web line is a remote line (Decision 7).
//
// # At the console
//
// A multiuser govax's console runs a dialog too, between its sessions
// (docs/planning/PHASE-185 - console logins.md; testdata/opa185, a
// probe run at a VMS console). There:
//
//   - An open account is asked no password (Config.NeedsPassword).
//   - The caller may refuse a login with a text of its own (Refuse):
//     "Logins are currently disabled; try again later".
//   - Messages arrive while no one is logged in: a broadcast, an
//     operator's message. Message shows one on rows of its own, and
//     "Username: " and the letters typed again after it.
//   - The dialog notes where its output leaves the cursor
//     (LineStart), and is told where a session left it
//     (SetLineStart), since a dialog started after text on a row
//     begins with a carriage return.
//
// The caller makes a new Dialog for each one, after a session or a
// dialog that ended.
//
// # The clock
//
// The dialog never reads the time itself: every call takes now, and
// Deadline says when the next timeout falls, so that its caller can wait
// for the next key or that time, whichever comes first, and then call
// Key or Tick. A test drives it with made-up times.
package logindialog

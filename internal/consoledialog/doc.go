// Package consoledialog is the console's login dialog in a multiuser
// govax whose console is a terminal like the others
// (docs/planning/PHASE-185 - console logins.md, D.3 and D.4;
// corevms.System.ConsoleReturns). The console's line is OPA0:'s for
// govax's whole run. While a session is logged in there, its keys go to
// the session's terminal driver; between sessions they go to this
// dialog, VMS's login dialog (internal/logindialog), which runs on a
// goroutine of its own, as the web listener's does:
//
//   - A Return starts the dialog; each username and password is checked
//     (Config.Check), and a login is posted to the machine
//     (Config.Login), which starts the session on OPA0:. The keys typed
//     meanwhile go to the session.
//   - A dialog that ends without a login leaves the line waiting, as at
//     a VMS console, for the next Return.
//   - When the session ends (its LOGOUT, a STOP), corevms gives the line
//     back (corevms.ReturnableLine), with the keys typed ahead, and the
//     line tells the dialog (Released), which waits again.
//   - What the console is sent while no one is logged in there (OPCOM, a
//     broadcast, the shutdown's lines) comes to the dialog, the idle
//     console's writer (corevms.System.SetIdleConsole), and is shown on
//     rows of its own (logindialog's Message).
//   - The line's input ending while the dialog has it shuts the system
//     down (Config.ShutDown; D.9).
//
// Nothing is written while the console waits (D.14).
//
// The line is the caller's (Line): cmd/govax's host terminal, or
// internal/multitest's driven virtual line, where a terminal script asks
// whether the dialog waits for a key (Reading).
package consoledialog

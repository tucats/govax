// Package consoledialog runs the VMS login dialog at the console of a
// multiuser govax, so that users can log in and out there in turn while the
// system runs.
//
// The console is the terminal OPA0:, which in govax is the host terminal
// where the govax command was typed. It differs from every other terminal in
// one way. An SSH or web connection ends when its user logs out, but the
// console exists for as long as the system runs. Something must therefore
// read its keys between sessions, and that is the work of this package. If
// the configuration key vax.console.logout.shutdown is true, a LOGOUT at the
// console shuts the system down instead, and this package is not used.
//
// The conversation itself ("Username:", "Password:", and the rest) belongs to
// internal/logindialog. This package adds a goroutine, the ownership of the
// line, and the connection to the system in internal/corevms.
//
// # Ownership of the line
//
// The keys of the console go to one of two readers. While a session is logged
// in, they go to the VMS terminal driver in corevms. Between sessions they go
// to a [Dialog]. The line changes hands as follows:
//
//  1. No one is logged in, and the Dialog waits. A Return starts a login
//     dialog. SYS$ANNOUNCE, the logical name that holds the announcement, is
//     read at that moment, so a change to it appears at the next login.
//  2. When the user has typed a username and password, the Dialog calls
//     Config.Check.
//  3. If the check succeeds, the Dialog detaches from the line and returns to
//     it the keys that were typed after the password. It then calls
//     Config.Login, which starts the session on OPA0:. If the system refuses
//     the login, for example because logins are disabled, the Dialog
//     displays the reason ([RefusalText]) and takes the line back.
//  4. When the session ends, by LOGOUT or because the process was stopped,
//     corevms gives the line back through its ReturnableLine interface. The
//     line then calls [Dialog.Released], and the Dialog waits again.
//
// A login dialog that ends without a login returns to the first step. If the
// input of the line ends while the Dialog owns it, the Dialog calls
// Config.ShutDown, because no one can log in at the console again.
//
// # Messages at an idle console
//
// The system can write to the console while no one is logged in there. An
// operator message and a broadcast are examples. The Dialog is registered
// as the writer of the idle console (corevms.System.SetIdleConsole), and
// [Dialog.Write] displays such text on rows of its own. If a username was
// being typed, the prompt and the typed letters are displayed again below the
// message. Nothing else is written while the console waits.
//
// # Lines
//
// The [Line] interface is what the Dialog needs from a terminal. There are
// two implementations:
//
//   - hostKeyLine in cmd/govax is the real terminal of the host.
//   - corevms.DrivenVirtualLine is a terminal that a test types at.
//     [Dialog.Reading] tells a terminal script when the dialog is waiting for
//     a key.
//
// # Maintenance rules
//
// The dialog runs on one goroutine, the one that calls [Dialog.Run]. Other
// goroutines only leave work for it (keys, messages, a release) under the
// mutex and then wake it. None of the methods that they call may wait for the
// dialog, because the caller can be the system itself. Only [Dialog.Stop]
// waits, and for at most one second.
//
// # Testing and further reading
//
// Most tests are outside the package, because the subject is how the parts
// work together. TestConsoleDialogLogin and its neighbors in cmd/govax use a
// host line. TestOPA185Oracle in internal/multitest replays a session that
// was recorded at the console of a real VMS system (testdata/opa185). The
// design is in docs/planning/PHASE-185 - console logins.md.
package consoledialog

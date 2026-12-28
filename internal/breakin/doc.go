// Package breakin implements break-in detection and evasion for a multiuser
// govax. Every place that checks a password shares one [Checker]: the SSH
// listener (internal/sshline), the web terminal (internal/webline), and the
// login dialog at the console (internal/consoledialog). Because they share
// it, a guesser gets no additional tries by switching from one to another.
//
// cmd/govax creates the Checker when the system starts and supplies the
// function that checks a password against the authorization file. The package
// is a leaf: it knows nothing of the machine, the authorization file, or the
// protocol of a listener (TestLeaf).
//
// # Break-in evasion
//
// Someone who wants to use an account without knowing its password can guess
// repeatedly. VMS slows such a guesser with break-in evasion (section 5.7.9
// of the Guide to System Security). It counts failed logins by their source.
// When one source fails too often, VMS refuses every login from that source
// for a while, even one with the right password. A guesser who finds the
// password during that time therefore does not learn it.
//
// For a network login, the source is the address of the client together with
// the username that was tried. Three VMS system parameters, which SYSGEN
// sets, control the rules:
//
//   - LGI_BRK_TMO is the time for which a first failure is remembered. Each
//     further failure extends that time by the same amount. If the time ends
//     with no new failure, the source is forgiven. A successful login does
//     not reset the count.
//   - LGI_BRK_LIM is the number of failures that a source may have. A source
//     that exceeds it is an intruder, and evasion begins. Until then the
//     source is a suspect.
//   - LGI_HID_TIM is the length of the evasion. It is multiplied by a random
//     number from 1 to 1.5, so that a guesser cannot predict its end. The
//     source is forgotten when the evasion ends.
//
// [Rules] holds these values, and database.go applies them. The DCL commands
// SHOW INTRUSION and DELETE/INTRUSION_RECORD reach the database through
// [Checker.Records] and [Checker.Delete].
//
// # Sources counted together
//
// Some failures are counted under a source that is wider than one address
// and one username:
//
//   - Usernames that have no account are counted together, as one source per
//     address with an empty username. An evasion of that source refuses the
//     whole address. This stops a client that tries a list of usernames in
//     turn.
//   - An IPv6 address is counted as its /64 network ([SourceAddress]). One
//     IPv6 host usually controls a whole /64 network, so it could otherwise
//     use a new address for every few tries. The listeners apply the same
//     function to their limits on connections that have not logged in.
//   - If Rules.AccountLimit is set, the failures of an account from every
//     address are also counted together, under the address [AnyAddress].
//     This limit belongs to govax, not to VMS. It is off by default, because
//     it lets anyone who knows the name of an account block remote logins to
//     that account for a while.
//
// An account that may not log in, such as one with the DISUSER flag, counts
// as a failure in the same way as a wrong password does. VMS counts it so
// (testdata/web180).
//
// # A login attempt
//
// A listener calls [Checker.Check] for each attempt, which does the
// following:
//
//  1. It replaces unprintable bytes and spaces in the username and
//     truncates a long one ([SafeUsername]). An SSH client can send any
//     bytes at all, and an escape sequence must not reach the operator's
//     terminal or a log. A username is one word in every event.
//  2. If the source is in evasion, it refuses the attempt without looking at
//     the password.
//  3. Otherwise it calls Config.Authenticate. Only one such call runs at a
//     time across every listener. Each check is an Argon2id hash, which
//     deliberately uses much memory and time, so a flood of simultaneous
//     checks could exhaust the host.
//  4. If the password is refused, it counts the failure and waits
//     Config.Delay before it returns.
//
// The listener must tell the client only that the login failed. The reason
// goes to Config.Event, and Config.Alarm receives the start of each evasion
// and each login refused under one. cmd/govax turns those into the security
// alarms of OPCOM, the VMS operator communication process.
//
// # The console
//
// The console uses [Checker.CheckConsole], which follows the different rules
// that VMS has there (testdata/opa185):
//
//   - An evasion refuses only the username that caused it. Failures with
//     unknown usernames do not block other accounts.
//   - The account that Config.ConsoleExempt names (SYSTEM) is never refused
//     under evasion, so a guesser cannot lock out the system manager.
//   - An attempt that is refused under evasion is itself counted.
//
// # Maintenance rules
//
// The methods of a Checker are safe to call from any goroutine. Config.Event
// and Config.Alarm are called on the goroutines of the listeners, so they
// must be safe for that too. A new way to log in must use the shared Checker
// and must not make one of its own. A new kind of refusal is a new [Result]
// with a case in the authenticate method.
//
// # Testing and further reading
//
// The tests drive the database with a clock and random numbers of their own,
// so they do not wait for real time. docs/SECURITY.md describes the threats
// (findings S1-6, S1-8, and S1-9). The design is in
// docs/planning/PHASE-147 - SSH.md, PHASE-180 - web login dialog.md, and
// PHASE-185 - console logins.md.
package breakin

// Package breakin is a multiuser govax's break-in detection and evasion,
// shared by every listener that checks passwords: SSH's (internal/sshline)
// and the web terminal's (internal/webline). It was sshline's own until
// the web terminal came (docs/planning/PHASE-180 - web login dialog.md,
// Decision 4, from Phase 147's Decision 5), and moved here so that a
// guesser gets no more tries by switching from one listener to the other.
//
// Someone who wants into an account they have no password for can guess,
// over and over. VMS slows them with *break-in evasion* (the Guide to
// System Security, section 5.7.9): it counts failed logins by their
// source, and when one source fails too often, it refuses every login
// from it for a while, even with the right password, so that guessing
// right does the guesser no good. The rules, with the SYSGEN parameters
// that set them:
//
//   - A failure's source, for a network login, is the remote node and the
//     remote username: here, the client's address and the username.
//   - A source's first failure is remembered for LGI_BRK_TMO; each further
//     failure extends that by LGI_BRK_TMO again. If the time runs out with
//     no new failure, the source is forgiven. A successful login doesn't
//     reset the count.
//   - A source whose failures exceed LGI_BRK_LIM is refused for
//     LGI_HID_TIM times a random number from 1 to 1.5: evasion. The random
//     part keeps the guesser from timing it exactly. The source is an
//     intruder now, and is forgotten when its evasion ends (the DCL
//     Dictionary's SHOW INTRUSION, and VMS 7.1's records).
//
// SHOW INTRUSION and DELETE/INTRUSION_RECORD reach the database through
// the Checker's Records and Delete (docs/planning/PHASE-184 - web
// terminal milestone.md, Decision 2).
//
// VMS counts the failures for usernames that don't exist together, per
// terminal (the guide says for alarms only, but VMS 7.1 made such a
// terminal an intruder past LGI_BRK_LIM: testdata/web180). A network
// listener meets lists of usernames tried in turn, so govax counts them
// toward evasion: one source per address, whose evasion refuses the
// whole address. An account that may not log in (DISUSER, say) is a
// failure of its pair as a wrong password is, as VMS counted it.
//
// # The Checker
//
// A listener asks a Checker about each try (Check): a source in evasion
// is refused at once, without its password being looked at; otherwise
// Config.Authenticate gives the verdict, one try at a time across every
// listener (each check is an Argon2id hash, which takes much memory and
// time, so that a flood of tries can't exhaust the host), and a failure
// is counted against its source. Every refusal, whatever its reason,
// waits Config.Delay before it is reported, and the listener tells the
// client only that it may not log in, so that the client learns nothing
// from the reply or its timing. The Checker tells Config.Event what
// happened, and Config.Alarm of an evasion's start and of each login
// refused under one (OPCOM's security alarms, Phase 150).
//
// The package is a leaf: it knows nothing of the machine, the
// authorization file, or a listener's protocol (TestLeaf).
package breakin

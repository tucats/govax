# Phase 179 — The web terminal: the plan, the survey, and the server

**Status:** planned and done 2026-12-14. The program's plan is
this doc's Parts A to C. The author reviewed it the same day and
answered every question: the answers are in "The review (2026-12-14)"
and written into Part B. The program continued in Phases 180 to 184, each
with its own doc, and was done 2026-12-15 with Phase 184, whose
"Where things stand" is the program's follow-up list.

The author's request (2026-12-14): a web-based multiuser interface to
govax, started by a new command-line option `--webserver <port>`. It
can be used with `--multiuser`, on a different port. While it runs, a
web browser can connect; govax gives it a JavaScript program, a VT100
terminal emulator in a window, at which the user presses Return to log
in, as a VMS login feels:

```text
Username: SMITH
Password:            (not echoed)
```

The Username prompt is repeated if the answer is empty; a non-empty
answer is always followed by the Password prompt. govax authenticates
the user and creates a terminal device (`TTcu:`) between the browser's
emulator and a new process for the user. The emulator follows the
browser window's size as it is resized, and supports the full VT100
code set, so that EDIT/EDT works in it. The work includes:

- the JavaScript VT100 emulator, **written from scratch**: no node
  modules and no open-source terminal project, so that nothing the
  program depends on can be corrupted or go away;
- the web server's terminal lines, which work as govax's other
  terminals do;
- a way to test it, including whether Claude Code can operate a
  browser.

The author added the same day: Chrome may be installed if it helps
testing (it does: Decision 16).

## Goal

`govax --multiuser 2222 --webserver 8080` (or `--webserver 8080`
alone) starts a multiuser system that also listens for browsers. A
browser opened at the server's address shows an empty terminal screen,
filling the window. Return writes SYS$ANNOUNCE's text, if any, and
`Username: `; an empty answer asks again; a name is followed by
`Password: `, not echoed. A good password logs the user in as an SSH
login does (the welcome, the last-login lines, LOGIN.COM, DCL's
prompt), at a terminal unit of its own, with the window's size as its
width and page. A wrong one gets VMS's `User authorization failure`.
From then on the browser is a VT100: DCL's line editing, Ctrl/C,
Ctrl/Y, Ctrl/T, and full-screen programs (EDT in keypad mode, with the
real keypad or an on-screen one) work as at an SSH session. Resizing
the window changes the terminal's size, as an SSH client's window
change does. LOGOUT leaves the screen as VMS leaves a terminal, and
Return starts a new login. Closing the tab hangs up the line.

### The milestone (when the program is done)

1. In headless Chrome driven by a test (Decision 16), a login, a wrong
   password, an empty username, and LOGOUT give the bytes and screens
   of VMS's login dialog (`testdata/conn177` and Phase 180's probe).
2. The EDT milestone session (`testdata/edt172`) typed into the browser
   as key events, the keypad's keys by their `Numpad` codes, gives
   VMS's screens at 24 × 80, read from the emulator's own screen model,
   and the hand-worked screens at 132 × 50 and 100 × 30, sizes set by
   resizing the browser's window.
3. The emulator's core and govax's `vtscreen` give the same picture,
   cursor, and renditions for every step of every capture in
   `testdata` (the EDT probes, the scripts' corpus) and for a corpus of
   VT100 test streams (Phase 181).
4. A console user, an SSH user, and two browser users work at once;
   SHOW USERS and SHOW TERMINAL show each terminal; a browser closed
   mid-command deletes its process as a dropped SSH connection does.
5. The security review (Phase 184) finds no way in that SSH doesn't
   have: break-in evasion counts browser and SSH failures together,
   cross-site WebSocket connections are refused, and passwords never
   cross a network in the clear.
6. The author logs in from Safari and Chrome, edits a file in EDT with
   a Mac's keypad and with the on-screen keypad, resizes the window,
   copies and pastes, and finds it comfortable.

## Sources

- **DEC's *VT100 User Guide*** (EK-VT100-UG-003), chapter 3,
  "Programmer Information", in the VMS documents folder
  (`VT100_User_Guide_EK-VT100-UG-003_vt100net.txt`, and the reference
  card). The emulator's specification, as it is `vtscreen`'s.
- **`internal/vtscreen`** (Phase 165): govax's model of a VT100's
  screen from the same guide, the emulator's oracle (Decision 15).
- **RFC 6455** (The WebSocket Protocol) and **RFC 9110/9112** (HTTP
  semantics, HTTP/1.1): the transport. RFC 6455's section 10
  (security considerations) for the origin check.
- **The *OpenVMS System Manager's Manual*** and the *Guide to System
  Security* (already used by Phases 147 and 153): the login dialog,
  LGI_PWD_TMO, LGI_RETRY_LIM, LGI_RETRY_TMO, break-in rules.
- **VMS 7.1 on the simh VAX**: the login dialog's bytes, recorded by
  Phase 177's `testdata/conn177`, and Phase 180's probe for the cases
  conn177 didn't cover (empty usernames, timeouts, retries).
- **The browsers' documentation** (MDN): `KeyboardEvent.code` and
  `key`, the Clipboard API, `ResizeObserver`, the Keyboard Lock API,
  the Chrome DevTools Protocol's `Input`, `Runtime`, `Page`, and
  `Browser` domains, and W3C WebDriver for `safaridriver`.
- **Not used**: any existing JavaScript terminal emulator's code
  (xterm.js, hterm, and the rest), npm packages, or a JavaScript
  build step. The emulator is written from the guide.

# Part A — The survey (first pass, 2026-12-14)

Subtask 1 surveys again in detail. This first pass is what the plan
rests on.

## A.1 What a terminal line is in govax

A remote session's terminal is a `corevms.Line` (`corevms/line.go`):
`io.Reader`, `io.Writer`, `Size`, `Type`, `HangUp`, `SetWakeUp`. A line
whose keys arrive on its own goroutine is a `KeyLine`
(`corevms/driven.go`): `SetKeys(keys, hangUp)` gives it the terminal
driver's functions, and govax's own driver echoes and edits
(`ttline`). Optional methods add what a line can do: `Echo` (an SSH
session without a pty echoes nothing), `TakeResize` (a window change),
`CanRunHostProgram`/`RunHostProgram` (EDIT's host editor on a
pseudo-terminal).

`sshline.Line` (`internal/sshline/line.go`) is the model: a
connection's goroutine pumps the channel's data into `keys`, writes go
to the channel, a `window-change` request sets the size and raises the
wake-up, and a lost connection hangs up. A web line is the same with a
WebSocket for the channel.

## A.2 How a remote login is made

`System.PostLogin(line, username)` (`corevms/postlogin.go`) is safe
from any goroutine: it queues a request and wakes the system loop,
which serves it with `BeginLogin` (the account checked again) and
`StartInteractive(line, login, JobRemote)`. That takes the lowest free
unit of `TTA0`, `TTA1`, ... (the console's excepted), checks MAXJOBS,
MAXACCTJOBS, and `vax.multiuser.maxusers`, makes the Terminal, and
creates the process. A refusal comes back as an error whose text is
written to the line before it closes.

An expired password is changed in the session, by DCL
(`dclshell/loginpassword.go`, Phase 153's D.4), so a web login needs
nothing more than authentication before `PostLogin`.

## A.3 Authentication today

SSH authenticates **inside the protocol**: `sshline` asks for the
password through SSH's password and keyboard-interactive methods,
calls `Config.Authenticate` (cmd/govax's `authenticator`: `uaf.Load`
afresh, `corevms.CheckRemoteLogin`), and only after `shell` posts the
login. Break-in detection and evasion (`sshline/breakin.go`, Phase 147
D.5) lives inside `sshline`: the source is the address and the
username, LGI_BRK_LIM, LGI_BRK_TMO, LGI_HID_TIM, one Argon2id check at
a time, a 2-second delay and the same reply for every refusal, a decoy
hash for unknown users.

**govax has no in-band login dialog.** Nothing in govax writes
`Username:` at an unattended terminal and reads the answer; the
console logs in by other means (Phase 152) and SSH by the protocol.
The web terminal needs one, since the author wants VMS's feel and the
browser's emulator should be a plain VT100 (Decision 4).

VMS's dialog is recorded: `testdata/conn177` (C04) logged out and in
on VMS 7.1, and `termscript/library/vms.inc`'s LOGIN_DIALOG is built
on it: a Return; the welcome (SYS$ANNOUNCE) and `<CR>Username: `; the
name echoed; `<CR>Password: `, not echoed; then LOGIN's messages, or
`User authorization failure`. VMS's login also sends the terminal
inquiries (DA) that a VT100 answers, which the emulator must answer
(Decision 14).

## A.4 The command line and the configuration

`--multiuser [address:]port` (`cmd/govax/multiuser.go`;
`parseListenAddress`) makes a multiuser system; port 0 means no SSH
listener. `vax.multiuser.port`, `.address` (default 127.0.0.1),
`.hostkey`, `.idle`, `.maxusers`, `.headless` are its keys, each in
`audit.go`'s `configKeys` and HELP CONFIGURATION KEYS.
`startListener` (`cmd/govax/listener.go`) starts SSH once the system
is up; shutdown closes it first. `--headless` runs with no console.
The web server is a second listener of the same kind.

## A.5 The binary's size (an obstacle)

Phase 160 removed `net/http`, `crypto/tls`, `encoding/xml`, and
`golang.org/x/net` from govax's binary (by removing gopackages' REST
client), saving 2.37 MB of 33.5 MB. A web server built on `net/http`
brings `net/http` back, and HTTPS brings `crypto/tls` and
`crypto/x509`. `x/crypto/ssh` already links most of the primitives
(AES-GCM, ChaCha20, X25519, Ed25519), so the cost is mostly HTTP
itself, TLS's handshake, and X.509. Subtask 1 measures it: a stripped
build with a stub server importing `net/http` and `crypto/tls`,
against today's. The estimate is 2 to 3 MB. Writing HTTP/1.1 by hand
to avoid it is possible (the server needs only GET of a few files and
one upgrade), but a hand-written HTTP parser facing a network is a
larger risk than the bytes; the plan uses `net/http` (Decision 2;
question 1).

## A.6 Testing in a browser (the author's question)

**Can Claude Code operate a browser?** Yes, several ways, of which one
fits govax's rules:

- **Headless Chrome over the DevTools protocol (CDP)**, chosen
  (Decision 16). Chrome started with `--headless=new
  --remote-debugging-port=0` is driven over a WebSocket with JSON
  messages: load the page, send key events with exact `code` values
  (`Numpad7`, `NumLock`, `ArrowUp`), resize the window, evaluate
  JavaScript (to read the emulator's screen model), and take
  screenshots as PNG files. The client is a few hundred lines of Go
  over the WebSocket code Phase 179 writes anyway: no chromedriver,
  no npm, no Playwright. Claude runs it with Bash and looks at the
  screenshots with its file reader, so Claude can see what a person
  would. Tests skip when Chrome isn't installed. Chrome isn't
  installed today; the author offered to install it.
- **W3C WebDriver with Safari**: `safaridriver` is part of macOS. It
  needs a one-time `safaridriver --enable` (an administrator's
  password) and Safari's Develop ▸ Allow Remote Automation, and it
  opens a visible window. A second browser for the milestone, through
  a small WebDriver client in the same harness (Phase 182).
- **Claude in Chrome** (a browser extension whose tools Claude Code
  can use) drives the author's own Chrome, signed in. Useful for an
  exploratory look with the author watching; not reproducible, so not
  a test. Optional.
- **Playwright or Puppeteer** need npm; not used.

Below the browser, most of the emulator is tested without one: its
core is DOM-free JavaScript run by **node** (v26 is installed, at
`/opt/homebrew/bin/node`), whose built-in test runner (`node --test`)
needs no packages; and the server side is tested by a Go WebSocket
client. Decision 15 has the layers.

## A.7 What "the full VT100 code set" asks

`vtscreen`'s doc.go lists it, and the emulator does the same: the C0
controls of table 3-10 (with BEL, BS, HT, LF/VT/FF, CR, SO/SI, CAN/SUB,
ENQ's answerback, XON/XOFF), ESC sequences (IND, NEL, RI, HTS, DECSC
and DECRC, DECKPAM and DECKPNM, RIS, SCS for G0 and G1 with the UK,
ASCII, and special graphics sets, DECALN, DECDHL and DECDWL, DECSWL,
DECID), control sequences (CUU, CUD, CUF, CUB, CUP, HVP, ED, EL, SGR
with bold, underline, blink, and reverse, DECSTBM, TBC, SM and RM for
LNM, DECCKM, DECANM, DECCOLM, DECSCLM, DECSCNM, DECOM, DECAWM, DECARM,
DECINLM, DA, DSR and CPR, DECREQTPARM, DECLL, DECTST), the VT52 mode
and its sequences, autowrap's last-column rule, origin mode within the
scrolling region. EDT uses a subset (A.8), but the author asked for
the whole set, and vtscreen has it, so the oracle exists for all of
it.

Points the browser makes hard: **DECCOLM** (80 or 132 columns) against
a window whose size the user chooses (question 6); **DECSCLM**'s smooth
scroll (a jump scroll is shown); **DECARM** (auto-repeat off: key
repeats ignored); **DECLL** (the LEDs, drawn in the status bar);
**DECTST** and **DECALN** (the latter is easy, the former a no-op).

## A.8 EDT's needs, from Phases 169 and 170

EDT on a VT100 uses the scrolling region and index/reverse index to
scroll, absolute cursor addressing, erase in line and display,
reverse video for the select range, bold and underline in some
messages, DECKPAM/DECKPNM, DECCKM, and DECCOLM for `SET SCREEN 132`.
Its keys are the application keypad (PF1 to PF4, 0 to 9, minus,
comma, period, ENTER), the arrows, and control keys (Ctrl/W, Ctrl/K,
Ctrl/Z, Ctrl/U, Ctrl/R). USERS-GUIDE.md's "The keypad on a Mac" shows
how a Mac's keypad lacks PF1 to PF4 in terminal programs; a browser
does better, because `KeyboardEvent.code` tells the keypad's Clear,
`=`, `/`, and `*` from the main keyboard's, so the top row can be PF1
to PF4 with no mapping (Decision 13).

## A.9 What the browser takes from the keyboard

On Windows and Linux, Chrome and Edge keep Ctrl+T, Ctrl+W, Ctrl+N,
and Ctrl+Shift+T for themselves; a page can't receive them outside
full screen with the Keyboard Lock API (Chrome and Edge only). Those
are VMS's Ctrl/T (status) and EDT's Ctrl/W (refresh). On a Mac, Ctrl
is not Cmd, and every Ctrl+letter reaches the page; Cmd+C, Cmd+V, and
Cmd+W stay the browser's. Remedies: a full-screen mode with Keyboard
Lock where it exists, and on-screen buttons for the control keys a
browser keeps (Decision 13). Safari has no Keyboard Lock.

## A.10 A dropped tab

A browser tab is fragile: a reload, a closed tab, a laptop's sleep, or
a network change ends the WebSocket. Today a lost SSH connection hangs
up the line and deletes the process tree (SS$_HANGUP). The web
terminal does the same (Decision 8). VMS's own answer is the
**virtual terminal**: with TTY_DEFCHAR2's DISCONNECT, a dropped line's
process waits, disconnected, on a `VTAn:` device, and the user's next
login is offered a reconnection. That would serve SSH and the web
alike, and is proposed as a later program, not part of this one
(question 7).

## A.11 The detailed survey (subtask 1, 2026-12-14)

**The size, measured.** A stripped build (`-trimpath -ldflags "-s
-w"`, without the `govax_zip` tag) of today's govax is 36,415,458
bytes. The same build with a stub that uses what the server will (an
`http.Server` with a `ServeMux`, `ResponseController.Hijack`,
`ServeTLS`, `tls.LoadX509KeyPair`, and an ECDSA self-signed
certificate made with `x509.CreateCertificate`) is 38,507,026: **+2,091,568
bytes, 5.7%**, at the low end of A.5's estimate. Phase 160's 2.37 MB
saving is mostly given back. Accepted (the review, question 1).

**The units: TTBn: is taken.** `SetTerminalUnits`
(`corevms/interactive.go`) makes `vax.multiuser.maxusers` units at
eight to a controller, as a DZ11 has eight lines: TTA0 to TTA7, then
**TTB0**. So the ninth SSH user is on TTB0: already, and the review's
answer to question 3, "web lines are TTBn:", would collide with it. The
review's intent (a controller of the web's own, so a terminal's name
says how it was reached) is kept by Decision 6 as revised below.

**A latent bug.** `maxMaxUsers` (`cmd/govax/multiuser.go`) is 254, but
the unit names are `TT` and one letter, `'A' + i/8`: past 208 units the
letter runs beyond Z (`TT[0`, `TT\0`, ...), names no device parser
reads. Nothing records why 254 was chosen. Fixed in subtask 4 with
Decision 6.

**What reads unit names.** Only `SetTerminalUnits` makes them,
`freeUnit` chooses one, and `InteractiveLimit` counts them (IJOBLIM's
default is the units plus the console). `Units()` has no caller outside
tests. Other code reads a terminal's name through its device record
(`iodev.splitDeviceName` takes any letters and a unit number of any
size), and DCL's `dbginput.go` recognises a terminal by its `TT`
prefix, which TTW keeps. `machine`'s and `rms`'s `TTA0` are the
console's. So a second pool is local to `interactive.go`.

**How a line reaches a unit.** `StartInteractive(line, login, class)`
calls `freeUnit` and `startSession`; nothing tells it what kind of line
it has, beyond the optional `echoLine`. A web line will say which
controller it wants through another optional method, `Controller()
string`, so corevms knows nothing of the web (Decision 6).

**sshline, the model.** `Server` (`New`, `Serve`, `Addr`, `Close`,
`Wait`; `admit` and `release` for the pending limits; `serve` per
connection under `LoginGrace`; `keepAlive`; `session`) and `Line`
(`SetKeys` with held keys, `deliver`, `pump`, `lost` for the far end's
going, `HangUp` for govax's, `close` once, `refuse` writing a refusal
then hanging up, `TakeResize`, `SetWakeUp`). The web line follows it
nearly line for line, a WebSocket for the channel. What it leaves out:
`RunHostProgram` (a browser has no pseudo-terminal to relay, so EDIT's
host editor and SPAWN/HOST are refused at a web terminal with
`NOTREMOTE`, as at an SSH session with no pty), the no-pty translation,
and the exit status.

**cmd/govax.** `multiuserOptions` (`set`, `host`, `port`, `headless`,
`fromConfig`), `multiuserFromConfig` (a profile's port makes a
multiuser system), `checkMultiuser` (`--headless` needs a port),
`runMultiuser` (units, idle limit, capacity, the job controller, the
listener, the operator's session, the loop, `ls.close()` and
`CloseLogins` and `ls.wait` at shutdown) and `runHeadless` are where
the web listener joins in. `listenAddress` and `parseListenAddress`
serve both options.

**net/http in Go 1.26.** `http.Server`'s `ReadHeaderTimeout`,
`IdleTimeout`, and `MaxHeaderBytes` bound a request before the
upgrade; `http.NewResponseController(w).Hijack()` gives the connection
and its buffered reader (which may already hold the client's first
frame). `http.CrossOriginProtection` (Go 1.25) **always allows GET**,
and a WebSocket upgrade is a GET, so it gives no protection here:
webline checks `Origin` itself (Decision 9). A request with no
`Origin` is not from a browser (browsers always send it with a
WebSocket), so it can't be a cross-site hijacking, and is allowed: it
still has to log in through the dialog, as an SSH client does.

**Embedded files.** A package's files go in `embed_files.go`
(`!govax_zip`, `//go:embed`) and `embed_zip.go` (`govax_zip`,
`embedzip.Open(archive)`), with an entry in `embedzip/gen`'s
`targets`. webline's `static/` follows it.

**What Phase 179 can't do yet.** Without Phase 180's dialog a
connection has no username, and without TLS a server off the loopback
would carry passwords in the clear. So in this phase a connection is
logged in only by a `Config.Dialog` that a test supplies (the real one
is Phase 180's; with none, the connection is refused with
`%GOVAX-E-NOTYET`), and the web server listens only at a loopback
address (another refused with a message naming Phase 180's HTTPS).

# Part B — Decisions (proposed)

1. **The package `internal/webline`**, the web listener, as `sshline`
   is the SSH listener: it knows nothing of the machine. A `Server` is
   given a `Config`: `Authenticate`, `Login`, `Banner`, the pre-login
   limits, `Event`, `Alarm`, the break-in database (Decision 5), and the
   TLS certificate if any. cmd/govax supplies them (`weblistener.go`,
   beside `listener.go`). It serves the emulator's files, embedded
   (`webline/static/`, with Phase 160's `embed_files.go`,
   `embed_zip.go`, and an entry in `embedzip/gen`'s targets), and the
   WebSocket endpoint. It is the only package that imports `net/http`
   (`TestOnlyImporter`, as sshline's), so the size cost stays in one
   place.
2. **HTTP is `net/http`; WebSocket is govax's own** (A.5; the review,
   question 1: the size cost accepted, subtask 1 still measuring it for
   the record). The standard
   library has no WebSocket server, and `golang.org/x/net/websocket`
   would bring back the module Phase 160 dropped; `gorilla/websocket`
   is a dependency of the kind the author wants to avoid. RFC 6455's
   server side (the upgrade handshake, framing, masking, fragmentation,
   ping, pong, close, UTF-8 checks of text frames), with no extensions
   and no compression, is a leaf `internal/websocket`, a few hundred
   lines, fuzzed (`go test -fuzz`), with the client side too, for tests
   and the CDP harness (Decision 16). Frames have a size limit.
3. **The wire protocol** (one WebSocket per terminal). Binary messages
   carry the terminal's bytes, both ways, unchanged: keys up, output
   down. Text messages carry control, as small JSON objects:
   client to server, `{"size":[columns,rows]}` (first, and at each
   resize) and `{"type":"vt100"}`; server to client,
   `{"state":"loggedout"}` and the like, for the page's status bar. The
   server pings every 30 seconds and hangs up after 3 unanswered
   (sshline's numbers). Close codes say why (1000 a logout, 1008 a
   refusal, 1001 a shutdown).
4. **The login dialog is govax's, in the line, as VMS's** (A.3; the
   author's description). The browser is only a VT100: it knows nothing
   of logins, and sends the user's keys as any terminal does. govax
   runs the dialog on the connection's goroutine before posting the
   login: it waits for Return (which other keys start a login is the
   probe's: Phase 180), writes SYS$ANNOUNCE and `<CR>Username: `,
   echoes and edits the answer (DEL, Ctrl/U, Ctrl/R, through `ttline`),
   asks again for an empty answer, writes `<CR>Password: ` and reads
   with no echo, then authenticates. A failure writes `User
   authorization failure`; after LGI_RETRY_LIM tries, or a prompt
   unanswered for LGI_PWD_TMO, the dialog ends as VMS's does at a
   terminal (the probe says how: back to waiting for Return, or the
   line hung up). The dialog is a leaf package, `internal/logindialog`,
   over keys in and bytes out, so any future line (a host serial port,
   TELNET) can use it; its bytes are held to `conn177` and Phase 180's
   probe.
5. **One break-in database for every listener** (A.3). `sshline`'s
   `breakin.go` moves to a leaf, `internal/breakin`, which both
   listeners share: a guesser gets no more tries by switching from SSH
   to the browser, since VMS counts by source. The source for the web
   is the client's address and the username. **Behind a proxy** (the
   review, question 4: in scope, since it fits Phase 180's HTTPS
   subtask and adds no phase), the client's address is the last entry
   of `X-Forwarded-For` that a proxy named in `vax.web.proxy` (an
   address or a CIDR range) added; with no proxy named, the header is
   ignored, so no client can choose its own address.
6. **The terminal unit: a controller of its own, TTW** (the review,
   question 3, revised by subtask 1's survey, A.11). TTBn: is where
   the ninth SSH user already goes, so web lines take the controller
   **TTW** ("W" for web): `TTW0:`, `TTW1:`, ..., `TTW12:`, numbered past
   7, as VMS numbers its network pseudo-terminals (TNA, RTA, VTA)
   rather than as a DZ11's eight lines. A terminal's name says how it
   was reached: TTA to TTV the console's and SSH's, TTW the browsers'.
   SSH's units keep eight to a controller over the letters A to V, so
   they can never reach W: `vax.multiuser.maxusers`' largest value
   becomes **176** (22 controllers of 8), from 254, which past 208 made
   names beyond Z (A.11's latent bug). The web pool has as many units as
   the SSH pool, made with it when a web listener runs, with idle
   units' device records, so SHOW DEVICE lists them. A web line says it
   wants TTW through an optional `Controller()` method on the line;
   `StartInteractive` takes the lowest free unit of that controller.
   A web line is a `JobRemote` login like SSH's, and IJOBLIM, MAXJOBS,
   SHOW USERS, and WHAT count it as any remote terminal:
   `vax.multiuser.maxusers` stays one limit on the users of both
   (IJOBLIM's default, the SSH pool's size plus the console, is
   unchanged). govax's choice, unconfirmed: VMS has no such parameter.
   *(Confirmed by the author, 2026-12-14, at the phase's end.)*
7. **The command line** (A.4). `--webserver [address:]port`, parsed as
   `--multiuser` is, with keys `vax.web.port` and `vax.web.address`
   (default `127.0.0.1`, as SSH's). With `--multiuser n`, the two
   ports must differ (`%GOVAX-F-SAMEPORT`, govax's message) unless
   their addresses do. **Either option makes a multiuser system** (the
   review, question 2): `--webserver` alone runs one with no SSH
   listener (unless `vax.multiuser.port` names one), as `--multiuser 0
   --webserver port` would, and `vax.web.port` in a profile does the
   same as `vax.multiuser.port` does. `--headless` works with either. The listening line is
   `%GOVAX-I-LISTENING, listening for web logins at
   http://127.0.0.1:8080/`, a URL the operator can open.
   *(Superseded in Phase 187: `--multiuser` is a switch, `--web` the web
   listener's option, which needs it, and `vax.multiuser.web` its key;
   `vax.web.port` and `vax.web.address` are retired.)*
8. **Closing**, as SSH (Phase 147 D.8). LOGOUT: the server writes the
   logout's output, sends `{"state":"loggedout"}`, and closes with
   1000; the page keeps the screen, and Return opens a new connection
   and a new dialog, so to the user it is a VMS terminal waiting for
   Return. A closed tab or a lost connection hangs up the line and
   deletes the process tree (the review, question 7; VMS's virtual
   terminals, which would let a dropped session be reconnected, are a
   candidate program in PLAN.md). `vax.multiuser.idle` applies as to SSH.
   Shutdown closes the web listener with the SSH one.
9. **Security** (A.6; Phase 184's review).
   - **Passwords in the clear** (the review, question 5, as proposed): on a loopback address,
     plain HTTP (the bytes never leave the host, and browsers treat
     `localhost` as a secure context). On any other address, HTTPS is
     required: `vax.web.certificate` and `vax.web.key` name a
     certificate's files, or, if neither is set, govax makes a
     self-signed one on first use in the profile's root, as it makes
     the SSH host key, and shows its fingerprint at start (browsers
     warn about it once). `vax.web.insecure`, off by default, allows
     plain HTTP off the loopback, for a server behind a proxy that
     does TLS, with a warning at start.
   - **Cross-site WebSocket hijacking**: the upgrade is refused unless
     its `Origin` is the server's own (scheme, host, and port the
     request came to), plus any `vax.web.origins` names.
   - **No cookies, no sessions, no tokens**: each WebSocket is one
     terminal and authenticates itself in its dialog, so there is
     nothing in the browser to steal.
   - **Headers**: a `Content-Security-Policy` of `default-src 'self'`
     (no inline script, no other origin), `frame-ancestors 'none'` and
     `X-Frame-Options: DENY` (no page can frame the terminal and take
     its keys), `X-Content-Type-Options: nosniff`,
     `Referrer-Policy: no-referrer`, `Strict-Transport-Security` under
     TLS; a `Server` header with no version.
   - **Limits before login**, as sshline's: the dialog's grace, at most
     so many connections not logged in, and per address; HTTP's
     header and read timeouts; only GET of the emulator's files and
     the upgrade, everything else 404 or 405.
10. **The emulator is plain JavaScript**, written from the guide (the
    author): ES2020 modules served as they are written, with no npm, no
    framework, no transpiler, and no build step. It is commented for a
    reader new to JavaScript and to the VT100 (the project's comment
    style), with JSDoc types. The core, DOM-free: `parser.js` (the
    state machine), `screen.js` (the grid, cursor, modes, scrolling
    region, tabs, renditions, line attributes), `charsets.js`,
    `reports.js` (DA, DSR, CPR, DECREQTPARM, answerback), `keys.js`
    (a key to its bytes in the present modes, as vtscreen's
    `KeyCode`). The page: `render.js`, `keyboard.js`, `keypad.js`
    (the on-screen keypad), `connection.js` (the WebSocket and its
    reconnection on Return), `main.js`, `index.html`, `terminal.css`.
    The core mirrors vtscreen's structure, so that a sequence added to
    one is easy to add to the other.
11. **Rendering** (Phase 183's survey confirms). The DOM: a row element
    per line, holding a span per run of one rendition; only changed
    rows are rebuilt, once per animation frame. Renditions are CSS
    classes; double-width and double-height lines are CSS transforms;
    blink is a CSS animation; reverse screen (DECSCNM) swaps the
    colors. The font is the system's monospace (Menlo, Consolas,
    DejaVu Sans Mono), no web font; the special graphics set is drawn
    with Unicode's box-drawing characters. The DOM gives text selection
    and copy for nothing; a `<canvas>` is the fallback if the DOM is
    too slow for EDT's scrolling at 132 × 50.
12. **The size follows the window** (the author). The cell's size is
    measured from the font; columns and rows are the window's size
    divided by it, at least 20 × 5 (a guard, govax's choice) and at
    most vtscreen's and the terminal driver's limits, sent to govax
    at the start and after each resize (debounced), where it becomes
    the terminal's width and page as SSH's window change does. A font
    size control (Ctrl/+ and Ctrl/− are the browser's zoom, which
    works too) changes columns and rows for the same window.
    **DECCOLM** (the review, question 6): the grid becomes 80 or 132
    columns, clearing the screen as a VT100 does, and the font scales
    to fit the window's width; the next resize of the window returns to
    the window's size. The window's size is otherwise always the
    terminal's.
13. **The keyboard** (A.8, A.9). Keys are decoded by
    `KeyboardEvent.code` and `key`:
    - the main keys as a VT100's: Return CR (or CR LF in LNM), Tab,
      Escape, Backspace DEL (as govax's console treats it; Phase 183's
      survey checks), Ctrl+letter its control code, Ctrl+Space NUL;
    - the arrows by DECCKM; the keypad by DECKPAM, with the top row
      (NumLock or Clear, `=`, `/`, `*`) PF1 to PF4, `-` minus, `+`
      the VT100's comma, Enter ENTER; F1 to F4 also PF1 to PF4;
    - an **on-screen VT100 keypad**, shown by a button, for a keyboard
      without one (a laptop's), and buttons for the control keys a
      browser keeps (A.9), Ctrl/Y and Ctrl/C among them;
    - **paste** (Cmd+V, Ctrl+Shift+V) types the text as keys, a
      newline as CR, paced so as not to overrun the type-ahead buffer
      (4,096); **copy** is the browser's selection;
    - auto-repeat as the browser gives it, unless DECARM is reset;
    - a full-screen button that, where the Keyboard Lock API exists,
      takes the keys the browser otherwise keeps.
14. **Reports and the answerback.** DA (`ESC [?1;2c`, a VT100 with AVO),
    DSR, CPR, DECREQTPARM, and ENQ are answered by the emulator with
    vtscreen's values, so VMS's inquiries at login and SET
    TERMINAL/INQUIRE see a VT100. The answerback is empty unless set
    in the page's settings.
15. **Testing, in layers** (A.6):
    - **Go, no browser**: `internal/websocket` (table tests, fuzzing,
      the RFC's examples), `internal/webline` over the loopback with a
      Go WebSocket client (the handshake, the origin check, limits,
      the protocol, hang-ups), `internal/logindialog` with a fake line,
      held to conn177's bytes; multitest logs in over a WebSocket and
      runs DCL and EDT, reading the bytes through vtscreen.
    - **node, no browser**: the core's tests (`node --test`, no
      packages), each screen worked by hand from the guide; and the
      **cross-check**: a Go test (skipped without node) feeds the same
      byte streams to vtscreen and, through a small node script, to the
      core, step by step, and compares pictures, cursors, renditions,
      and modes. The streams: every capture in `testdata` (EDT's
      probes, the scripts' corpus, conn177) and a corpus of streams
      written for the sequences no capture uses.
    - **A browser**: headless Chrome over CDP (Decision 16): login,
      keys by code, resizing, DECCOLM, paste, screenshots, and the
      emulator's screen read through a test hook
      (`window.govaxTerminal.picture()`, in vtscreen's picture form).
      Skipped without Chrome. Safari through `safaridriver` for the
      milestone.
    - **The author's hands**: what no driven browser can tell: the
      feel of the keys, a real Mac keypad, the look of the font,
      copy and paste, sleep and wake.
16. **The browser harness is govax's own**, a test-only package
    `internal/browsertest` (or a `tools/` module, if its imports
    should stay out of govax's `go.mod`; the survey decides): it finds
    Chrome (`GOVAX_CHROME`, or the usual install paths), starts it
    headless with a scratch profile and a debugging port, and speaks
    CDP over `internal/websocket`'s client: navigate, `Input.
    dispatchKeyEvent` with `code` and `key`, `Browser.
    setWindowBounds` or `Emulation.setDeviceMetricsOverride` for
    sizes, `Runtime.evaluate`, `Page.captureScreenshot` to a PNG. The
    same harness behind a small interface drives Safari through W3C
    WebDriver (the author ran `safaridriver --enable` on 2026-12-14;
    Chrome is to be installed before Phase 182). A command, `go run ./internal/browsertest/cmd/look`
    (name to be settled), runs a scripted session and leaves
    screenshots in a directory, for Claude or the author to look at.
17. **Terminal scripts run through the browser** (the review,
    question 9: wanted). A connection (Phase 177) whose transport is a
    browser driven by the harness, so the existing scripts (the EDT
    probes, `testdata/edt172`, the corpus) run through the browser
    unchanged: their keys typed as key events by code, their output
    read from the emulator's screen model and the bytes the page
    received. The termscript side is a `Terminal` over the harness
    (`internal/termscript`'s `Session` already runs over one); the
    harness is designed for it from Phase 182 (a key named as
    termscript names it, and the page's received bytes collected for
    the capture). Built in Phase 184, which runs the milestone's EDT
    session that way.

# Part C — The phases

| Phase | Topic | What it delivers |
|---|---|---|
| 179 | The plan; the server | This plan; the survey and the size measurement; `internal/websocket`; `internal/webline` with its files and its Line; `--webserver` and its keys; a Go client logging in by a test-only path |
| 180 | The login dialog | Phase 180's probe; `internal/breakin` shared with SSH; `internal/logindialog`, held to VMS's bytes; the web line's logins; HTTPS and the certificate; the security review of the server |
| 181 | The emulator's core | The DOM-free JavaScript VT100: parser, screen, character sets, reports, keys; node tests; the cross-check with vtscreen over every capture |
| 182 | The browser under test | `internal/browsertest`: Chrome over CDP, Safari over WebDriver; a first page (the core rendered plainly, keys typed); the look command; the first browser tests |
| 183 | The terminal in the browser | Rendering, the keyboard and keypad, the on-screen keypad, resizing and DECCOLM, paste and copy, the bell, the status bar, reconnection on Return |
| 184 | The milestone and close-out | The milestone; scripts through the browser; the security review of the whole; USERS-GUIDE.md's chapter; VAX-VMS-INTERNALS.md; the author's hands-on check |

Each later phase has its own doc, planned 2026-12-14, which refines its
entry below and begins with a survey of the code as it then is:
[180](PHASE-180%20-%20web%20login%20dialog.md),
[181](PHASE-181%20-%20web%20emulator%20core.md),
[182](PHASE-182%20-%20web%20browser%20under%20test.md),
[183](PHASE-183%20-%20web%20terminal%20in%20the%20browser.md),
[184](PHASE-184%20-%20web%20terminal%20milestone.md). The order is by
need: the server and the dialog are Go, testable with a Go client and
held to VMS's bytes before any JavaScript exists; the core is the
emulator's hard part and has an oracle (vtscreen) without a browser;
the harness comes before the page it tests, so the page is built
under test.

## Rules for every commit

- Nothing an existing test or oracle sees moves; SSH and the console
  are unchanged except where a decision says (Decision 5's move of
  `breakin.go`). A subtask that must change other behavior says so in
  its log.
- Each subtask is complete and tested, is one commit, and is marked
  "(done DATE)" in its phase's doc.
- No JavaScript from elsewhere: no npm package, no copied emulator
  code, no CDN. Every file the browser loads is govax's, embedded and
  served by govax.
- Tests of the JavaScript run under node or a browser and skip, with a
  message, where those are missing; the Go suite passes on a machine
  with neither.
- A rule chosen without the guide or a probe is logged as unconfirmed
  in the phase's doc and listed in DEVIATIONS.md.
- What no automated test can confirm goes to the author with a short
  checklist; the results are logged in the phase doc.

## Phase 179 — subtasks (this phase)

1. **The survey.** Read RFC 6455 and the parts of net/http the server
   uses (`Server`'s timeouts, `Hijacker`, `http.ResponseController`);
   survey sshline, `corevms`'s lines, PostLogin, the multiuser options
   and keys, embedzip's targets; measure the binary's growth with
   `net/http` and `crypto/tls` (A.5) in a stripped build; settle the
   review's answers into Part B; rewrite subtasks 2 to 7. (done
   2026-12-14: A.11; Decision 6 revised, TTW in place of TTB)
2. **`internal/websocket`**, a leaf (imports only the standard
   library, not `net/http`). The server's side: `Accept(conn, rw,
   request headers)` checking an upgrade request (GET, `Upgrade:
   websocket`, `Connection: Upgrade`, `Sec-WebSocket-Version: 13`, a
   16-byte base64 key) and writing the 101 reply with
   `Sec-WebSocket-Accept`; webline does the HTTP part and hands it the
   hijacked connection and its buffered reader. A `Conn`: `ReadMessage`
   (fragments joined, control frames between them answered or reported,
   clients' frames required to be masked, reserved bits and opcodes
   refused, a message limit, text's UTF-8 checked), `WriteMessage`
   (one frame, unmasked from a server, masked from a client; safe from
   several goroutines), `Ping`, `Close(code, reason)` with the closing
   handshake, deadlines. The client's side: `Dial` over a `net.Conn`
   (for tests and Phase 182's CDP), the key and the accept checked.
   Tests: the RFC's examples (section 5.7's frames, the key's accept
   value), a table of malformed frames each with the close code it
   gets (1002, 1007, 1009), fragmentation, a ping between fragments,
   the closing handshake both ways, and a fuzz target on the frame
   reader. (done 2026-12-14)
3. **`internal/webline`, the server.** `Server`, `Config` (`Dialog`,
   `Login`, `Event`, the limits), `New`, `Serve`, `Addr`, `Close`,
   `Wait`, on an `http.Server` with `ReadHeaderTimeout`,
   `IdleTimeout`, and `MaxHeaderBytes`. Routes: `GET /` and the
   page's files (embedded from `static/`, a placeholder `index.html`
   now, with Phase 160's `embed_files.go` and `embed_zip.go` and gen's
   target), `GET /terminal` the upgrade; anything else 404, any other
   method 405. Every reply's security headers (Decision 9). The origin
   check (A.11: the request's own scheme and host, or none). The
   pending limits (`MaxPending`, `MaxPendingPerAddress`, `LoginGrace`)
   counted from the upgrade. `TestOnlyImporter` (only webline imports
   `net/http`, tests aside). Tests over the loopback with
   `internal/websocket`'s client. (done 2026-12-14)
4. **The web Line and its units.** `webline.Line`, a `KeyLine` over a
   `websocket.Conn`: the pump (binary messages are keys, text messages
   control: `size`, `type`), writes as binary messages, `Size`,
   `TakeResize`, `Type` ("vt100" unless the page says), `SetWakeUp`,
   `SetKeys` with held keys, `HangUp` and `lost`, `refuse`, the
   keep-alive pings, the close codes and the `state` message
   (Decision 3), and `Controller()` returning "TTW". After the
   upgrade, `Config.Dialog` gives the username (Phase 180's dialog; a
   test's), then `Config.Login`; with no Dialog, `%GOVAX-E-NOTYET`.
   In corevms (Decision 6): a unit pool per controller, `TTW`'s made
   by `SetWebUnits(n)`, numbered past 7; `StartInteractive` taking the
   line's `Controller()`; the SSH pool's letters A to V;
   `maxMaxUsers` 176 (the audit entry, HELP's text, USERS-GUIDE.md).
   Tests with fakes in webline; corevms's unit tests for the pools.
   (done 2026-12-14)
5. **`--webserver` and its keys.** The option (`[address:]port`) and
   `vax.web.port` and `vax.web.address`, their audit entries and HELP
   CONFIGURATION KEYS text. Either option, or either port key, makes a
   multiuser system; `--headless` is allowed when either listener has a
   port; the two ports must differ at the same address
   (`%GOVAX-F-SAMEPORT`); an address that isn't a loopback is refused
   until Phase 180 (`%GOVAX-F-WEBLOOPBACK`, naming HTTPS). The web
   listener started and closed with the SSH one, in `runMultiuser` and
   `runHeadless`, its listening line a URL, its events in the headless
   log, the TTW units made. cmd/govax's tests of each refusal and of
   the options' combinations. (done 2026-12-14)
6. **An end-to-end test.** multitest: a system with a web listener and
   a test's Dialog, a `websocket` client logged in, DCL's prompt read
   through vtscreen, SHOW TERMINAL naming `TTW0:` with the client's
   size, a resize seen by SHOW TERMINAL, Ctrl/Y, LOGOUT closing with
   1000 and the `loggedout` state, a second client on `TTW1:`, and a
   dropped connection deleting its process. Under `-race`. (done
   2026-12-14)
7. **Documents.** `internal/websocket`'s and `internal/webline`'s
   doc.go, CLAUDE.md's map, PLAN.md's index and summary, DEVIATIONS.md
   for what is unconfirmed (TTW and its numbering, maxusers' one
   limit, a missing Origin allowed), USERS-GUIDE.md's `--webserver`
   (a short entry, marked as unfinished until Phase 180), HELP's
   configuration keys. (done 2026-12-14)

## Later phases — the subtasks as now seen

Each list is refined by its phase's subtask 1; each phase's doc has
the detail.

**Phase 180 — the login dialog.** (1) The survey and the probe. (2)
`internal/breakin`. (3) `internal/logindialog`. (4) The web line's
logins. (5) HTTPS and the certificate. (6) The oracle. (7) The
security review of the server. (8) Documents.

**Phase 181 — the emulator's core.** (1) The survey. (2) The parser.
(3) The screen: grid, cursor, wrap, erase, scrolling region. (4)
Modes, tabs, renditions, line attributes. (5) Character sets and VT52
mode. (6) Reports and keys. (7) node tests. (8) The cross-check with
vtscreen. (9) Documents.

**Phase 182 — the browser under test.** (1) The survey (and Chrome
installed). (2) CDP over `internal/websocket`. (3) The harness's
browser interface, Chrome. (4) A first page. (5) The look command.
(6) Safari over WebDriver. (7) The first browser tests. (8) Documents.

**Phase 183 — the terminal in the browser.** (1) The survey. (2)
Rendering. (3) The keyboard. (4) The on-screen keypad and control
keys. (5) Size, resizing, DECCOLM. (6) Paste, copy, bell, status bar.
(7) Connection states and Return to log in again. (8) Browser tests
of each. (9) The author's first hands-on check. (10) Documents.

**Phase 184 — the milestone.** (1) The survey of what remains. (2)
Scripts through the browser (Decision 17). (3) The milestone. (4) The
multiuser mix. (5) The security review. (6) USERS-GUIDE.md and
VAX-VMS-INTERNALS.md. (7) The author's hands-on check. (8) The
close-out.

## Probes

Phase 180's probe (`testdata/web180`, run by `govax probe` through the
author's simh connection) records what conn177 didn't: an empty
Username answered again and again, a wrong password, three wrong
passwords in a row and what the terminal does after them, Ctrl/C,
Ctrl/Y, and Ctrl/Z at each prompt, which keys besides Return start a
login, a prompt left unanswered past LGI_PWD_TMO, DEL and Ctrl/U
editing the username, a username longer than 12 characters, and the
inquiry VMS sends after the password. The emulator needs no probe of
VMS: its oracle is vtscreen and the VT100 guide; the EDT captures
already recorded are its streams.

## Questions for the review

1. **The size cost** (A.5, Decision 2): `net/http` and `crypto/tls`
   back in the binary (estimated 2 to 3 MB; subtask 1 measures it), or
   a hand-written HTTP/1.1 server to stay small?
2. **`--webserver` alone** (Decision 7): does it make a multiuser
   system with no SSH listener, or must `--multiuser` be given too?
3. **The unit** (Decision 6): web terminals from the same `TTAn:` pool
   as SSH's, or a controller of their own (`TTBn:`)?
4. **A proxy** (Decision 5): should govax trust a named proxy's
   `X-Forwarded-For` for the break-in source, or is a server behind a
   proxy out of scope for now?
5. **Passwords and TLS** (Decision 9): plain HTTP on the loopback,
   HTTPS required elsewhere with a self-signed certificate made on
   first use, and `vax.web.insecure` as the escape hatch for a TLS
   proxy. Acceptable?
6. **The size and DECCOLM** (Decision 12): is the window's size always
   the terminal's size, with DECCOLM switching to 80 or 132 columns
   and scaling the font to fit, until the next resize? And is there a
   minimum (proposed 20 × 5) or a maximum (vtscreen's limits)?
7. **A dropped tab** (A.10, Decision 8): hang up and delete the
   process, as SSH does, for this program; VMS's virtual terminals
   (disconnect and reconnect, for SSH and the web alike) as a candidate
   program afterwards?
8. **Testing** (Decision 16): headless Chrome over govax's own CDP
   client as the main browser, Safari through `safaridriver` as the
   second. Will you install Chrome, and run `safaridriver --enable`
   once (it asks for an administrator's password) and turn on Safari's
   Develop ▸ Allow Remote Automation?
9. **Scripts through the browser** (Decision 17): worth the work in
   Phase 184, or is the milestone's EDT session through the harness
   enough?

## The review (2026-12-14)

The author's answers, written into Part B:

- **Question 2**: yes, `--webserver` and `--multiuser` each make a
  multiuser system (Decision 7).
- **Question 3**: a controller of its own for web lines, `TTBn:`
  (Decision 6).
- **Question 6**: yes, the window's size is the terminal's, and
  DECCOLM scales the font to fit 80 or 132 columns until the next
  resize (Decision 12). The minimum and maximum were not asked
  separately; they stay as proposed.
- **Question 4**: a server behind a proxy is in scope, unless it adds
  a phase. It doesn't: `vax.web.proxy` and `X-Forwarded-For` are part
  of Phase 180's HTTPS subtask (Decision 5).
- **Question 9**: existing terminal scripts should run through the
  browser (Decision 17, no longer a stretch; Phase 182's harness is
  designed for it).

Answered afterwards, the same day, each as proposed:

- **Question 1**: `net/http` and `crypto/tls` may come back into the
  binary (Decision 2). Subtask 1 still measures the cost, for PLAN.md's
  record of the binary's size.
- **Question 5**: plain HTTP on the loopback, HTTPS elsewhere with a
  self-signed certificate made on first use, `vax.web.insecure` for a
  TLS proxy (Decision 9).
- **Question 7**: a dropped tab hangs up and deletes the process, as
  SSH's does (Decision 8). VMS's virtual terminals are a candidate
  program (PLAN.md's "Candidate phases").
- **Question 8**: the author ran `safaridriver --enable`, and will
  install Chrome (Decision 16). Chrome isn't installed yet; Phase 182's
  survey checks for both browsers, and Safari's Develop ▸ Allow Remote
  Automation if a WebDriver session is refused.

## Where things stand

Done 2026-12-14: every subtask. A multiuser govax given `--webserver`
(or `vax.web.port`) serves the page's placeholder and upgrades
`/terminal` to a WebSocket; with no login dialog, each login is
refused with NOTYET. Through a test's dialog, a browser's session is a
whole VMS session on TTW (`internal/webline/system_test.go`). The
follow-ups:

- **For the author**: TTW (Decision 6) confirmed 2026-12-14, and
  Chrome installed the same day (Decision 16). *(Resolved 2026-12-14.)*
- **Phase 180**: the login dialog (`Config.Dialog`), HTTPS, a
  non-loopback address, `vax.web.origins` and the Host list's key, the
  server's security review. The page is still a placeholder.
  *(Resolved in Phases 180 to 183.)*
- **The refusals' form**: the plan named `%GOVAX-F-SAMEPORT` and
  `WEBLOOPBACK`; the multiuser options' refusals are plain sentences,
  and so are these (subtask 5).
- **Server.Close**: a connection not yet logged in is closed without a
  close frame (1001) to the page; Phase 183's page treats that as a
  lost connection. Worth a close frame when the page exists. *(Resolved in Phase 183.)*

## Progress log

### 2026-12-14

- Planned from the author's request: the first survey (Part A), the
  proposed decisions, the phases, and their docs. Found: govax has no
  in-band login dialog (SSH authenticates in its protocol), so the web
  terminal gets one (Decisions 4 and 5); Phase 160 took `net/http` out
  of the binary (A.5); node 26 is installed for the core's tests, and
  Chrome isn't (the author offered to install it: Decision 16).
- The author's review: questions 2, 3, 4, 6, and 9 answered and
  written into Decisions 5, 6, 7, 12, and 17; Phases 180, 182, and 184
  updated to match.
- The rest of the review: questions 1, 5, 7, and 8 answered as
  proposed; virtual terminals added to PLAN.md's candidate phases;
  `safaridriver --enable` run by the author.
- Subtask 1, the survey (A.11): the size measured, +2,091,568 bytes
  (5.7%) for `net/http`, TLS, and X.509 in a stripped build; TTBn:
  found taken (the ninth SSH unit), so Decision 6 now gives web lines
  TTW, numbered past 7, and lowers `maxusers`' largest value to 176,
  fixing names beyond Z past 208 units; `CrossOriginProtection` found
  to allow every GET, so the origin check is webline's own; subtasks 2
  to 7 rewritten.
- Subtask 2, `internal/websocket`: `CheckUpgrade` and `Upgrade` (the
  server's side, the HTTP part left to the caller's server), `Dial`
  (the client's), and `Conn` (`ReadMessage` putting fragments
  together, answering pings, reporting pongs, echoing a close;
  `WriteMessage`, `Ping`, `WriteClose`). Tests: RFC 6455's examples
  (1.3's accept value, 5.7's frames), 18 malformed frames each with
  its close code, control frames between fragments, the closing
  handshake over the loopback, and `FuzzReadMessage` (15.7 million
  inputs in 30 seconds, none failing). The test of a ping between
  fragments found a bug at once: a control frame's FIN ended the
  message it came within.
- Subtask 3, `internal/webline`'s server: `New`, `Serve`, `Addr`,
  `Close`, `Wait` on an `http.Server` (header timeout, idle timeout,
  16 KiB of headers, its error log discarded so that a client's broken
  request never reaches the operator's terminal); the page's files from
  `static/` (a placeholder) by a fixed table of content types, with
  `Cache-Control: no-cache`; every reply's security headers (the
  policy names `ws://host` as well as `'self'`, which not every
  browser takes to cover a WebSocket); the origin check; the pending
  limits; the upgrade hijacked and served on the server's own
  goroutines, which `Wait` counts; with no dialog, `NOTYET` and close
  code 1008. Added beyond the plan: **the Host check**. A page on a
  domain whose owner points it at 127.0.0.1 (DNS rebinding) is, to
  the browser, of the same origin as the server, so the origin check
  alone wouldn't stop it opening a terminal from the user's browser;
  a request's Host must be an IP address, `localhost`, or a name in
  `Config.Hosts` (its key, with `vax.web.origins`, is Phase 180's: while
  the server listens only at the loopback, `localhost` and the
  addresses are enough). `TestOnlyImporter` holds
  `net/http` and `crypto/tls` to webline, skipping modules of their
  own (`tools/odscheck`). `embedzip/gen` has webline's target.
- Subtask 4, the web Line and its units. `webline.Line`, a `KeyLine`
  modelled on sshline's: binary messages are keys, text messages
  control (`size` clamped to VMS's 511 by 255, `type` up to 32
  printable characters); output as binary messages; `SendState`;
  `HangUp` telling the page `loggedout` and closing with 1000; `refuse`
  writing its text, `refused`, and 1008; the browser's loss hanging up
  and telling the driver. For the dialog, `ReadKeys` (with a timeout,
  failing once hung up) and `UnreadKeys`, so keys typed after the
  username's Return stay, type-ahead for DCL, as VMS keeps them. The
  server's `session`: the dialog, the username uppercased, the pending
  place given up, `Login`, the keep-alive (a ping each interval, lost
  after 3 unanswered). In corevms: `WebController` ("TTW"),
  `SetWebUnits`, `WebUnits`, `controllerLine`, `freeUnit` by
  controller; `SetTerminalUnits` held to 176 units (TTA0 to TTV7);
  multitest's `Options.WebUnits` and `LoginWeb`; `maxMaxUsers` 176
  (its key's validator, HELP CONFIGURATION KEYS, USERS-GUIDE.md).
  Tests: webline's session, the browser going, both refusals, the
  pending limit and the grace, the keep-alive, Close; multitest's
  `TestWebUnits` and `TestUnitLetters`. Repeating webline's tests
  under `-race` found a race of my own: `wg.Go` for a connection could
  begin as `Wait` did; a connection is now counted in `admit`, under
  the lock `Close` takes, and served by one goroutine that waits for
  its reader.
- Subtask 5, `--webserver` and its keys (`cmd/govax/weblistener.go`).
  The option takes `[address:]port`, the port 1 to 65535; `vax.web.port`
  and `vax.web.address` are in `configKeys` and HELP CONFIGURATION KEYS.
  Either option or either port key makes a multiuser system
  (`multiuserFromConfig`): the web listener alone makes one with no SSH
  listener (`webOnly`), and a profile's `vax.multiuser.port` still
  applies when only `--webserver` is given. `checkMultiuser` names the
  option that made the system (`--webserver can't be used with a
  command or a subcommand`) and accepts `--headless` with the web's
  port alone. The refusals are plain sentences, as the multiuser
  options' are, rather than the `%GOVAX-F-SAMEPORT` and
  `WEBLOOPBACK` the plan named: "--webserver and --multiuser are both
  at port 18179: give each a port of its own", and "the web server
  listens only at a loopback address (127.0.0.1, ::1, localhost) until
  HTTPS is available, not 0.0.0.0". Two listeners collide unless both
  are IP addresses, different, and neither unspecified. The web
  listener starts with the SSH one in `runMultiuser` and `runHeadless`
  (which now starts SSH's only for a port other than 0), makes the TTW
  units, writes `%GOVAX-I-LISTENING, listening for web logins at
  http://127.0.0.1:8080/`, logs its events in a headless log, and
  closes first at shutdown. `listener` holds either server. Run by
  hand from a scratch home: `--webserver 18179 --headless` booted,
  served the page with its headers, answered curl's upgrade with 101,
  NOTYET, `refused`, and close 1008, refused an evil origin (403),
  logged both, and shut down on SIGTERM; the three refusals read as
  above.
- Subtask 6, the end-to-end test (`internal/webline/system_test.go`):
  a multitest system in system mode, alice and bob, two TTW units, and
  webline's server with a test's dialog (the username to the first
  Return, no password: Phase 180's dialog is to come), as cmd/govax
  sets them up; clients are `internal/websocket`'s. `TestWebLogin`:
  SHOW TIME typed ahead of the login runs; vtscreen, at the window's
  100 by 30, shows the cursor after DCL's prompt; F$GETJPI gives
  `ALICE TTW0: INTERACTIVE`, F$GETDVI the window's 100 by 30; a resize
  to 132 by 40 reaches TTW0; Ctrl/Y interrupts a WAIT; LOGOUT's report,
  then `loggedout` and close 1000. `TestWebTwoUsersAndDrop`: bob on
  TTW1, his WebSocket closed mid-WAIT, his session deleted, alice's
  going on. `TestWebLoginRefused`: an account that doesn't exist,
  `refused`, close 1008, no session. Under `-race`, repeated. The
  trace of a test's own mistake showed a window in the hand-over of
  type-ahead, in sshline's line as in webline's: `SetKeys` made the
  driver's function visible before giving it the held keys, so keys
  the pump delivered in between could reach the driver first. Each
  line now holds `pushing` while keys go to the driver.
- Subtask 7, the documents: webline's doc.go (the line, the messages
  each way, how a session ends and the close code the page sees;
  websocket's already said what it does), CLAUDE.md's map and phase
  notes, PLAN.md's index and summary, DEVIATIONS.md's "[Phase 179]"
  (TTW, the one limit, a missing Origin), USERS-GUIDE.md's
  `--webserver` row and "The web server" (marked as not finished, its
  example run from a scratch home), HELP GOVAX MULTIUSER's paragraph,
  and Phase 180's unit, TTW. Writing webline's doc.go found its own
  claim wrong: `Close` closes a pending connection outright, with no
  1001 (Where things stand). The phase is done.
- The author confirmed TTW (Decision 6) and installed Chrome; Phase
  180 begun.

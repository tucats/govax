# Phase 182 — The web terminal: the browser under test

**Status:** planned and done 2026-12-14, with its run in Safari once the author had re-enabled automation.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 182. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and the browsers'
documentation, and rewrites the subtasks before any other work starts.

## Goal

Tests, and Claude, can drive a real browser at govax's web terminal
(Decision 16): start headless Chrome, load the page, log in, type keys
by their `code` (so the keypad's keys are the keypad's), resize the
window, read the emulator's screen model, and save screenshots to look
at. The harness is govax's own Go, over its own WebSocket client: no
chromedriver, npm, or Playwright. Safari is driven the same way through
macOS's `safaridriver`. A first page puts Phase 181's core in the
browser plainly, so the harness has something real to test, and Phase
183 builds the terminal under test from the start.

## What the harness has

- **Finding and starting Chrome**: `GOVAX_CHROME` or the usual install
  paths; a scratch profile directory; `--headless=new`,
  `--remote-debugging-port=0`, and reading the port it chose; ending
  it cleanly, and killing it if a test fails.
- **CDP**: the JSON messages over `internal/websocket`'s client:
  `Target`, `Page.navigate` and load events, `Input.dispatchKeyEvent`
  (`code`, `key`, modifiers, `windowsVirtualKeyCode`) and
  `Input.insertText` for paste, `Browser.setWindowBounds` or
  `Emulation.setDeviceMetricsOverride`, `Runtime.evaluate`,
  `Page.captureScreenshot`, console messages and exceptions
  collected (a page error fails the test).
- **A browser interface** both drivers meet: open, key, type, resize,
  evaluate, screenshot, close. It is shaped for Phase 184's terminal
  scripts through the browser (Decision 17, which the review wants):
  keys named as termscript names them (`KEY PF1`, `KEY CTRL/Z`), and
  the bytes the page received collected, so a capture can be written.
- **Safari through W3C WebDriver** (`safaridriver --port`): sessions,
  navigation, the Actions API's key events, window size, Execute
  Script, Take Screenshot. A visible window; skipped unless
  `GOVAX_BROWSER=safari`.
- **The look command**: a scripted session (keys and waits) run
  against a govax started for it with a fresh profile, leaving
  numbered screenshots and pictures in a directory, for Claude's or
  the author's eyes.

## The survey (subtask 1, 2026-12-14)

**The browsers.** Chrome 159.0.8154.59 is installed at
`/Applications/Google Chrome.app` (the author). `safaridriver` is
macOS's, at `/System/Cryptexes/App/usr/bin/safaridriver`, with Safari
27.2; the author ran `safaridriver --enable` on 2026-12-14 (Phase 179's
Decision 16).

**Starting Chrome, tried.** `Google Chrome --headless=new
--remote-debugging-port=0 --user-data-dir=DIR --no-first-run
--no-default-browser-check about:blank` starts at once, writes
`DevTools listening on ws://127.0.0.1:PORT/devtools/browser/ID` to its
standard error among a few lines of noise (display-link errors from a
headless process), and writes the same port and path, a line each, to
`DIR/DevToolsActivePort`. The harness reads the file (the stderr text is
kept for a failure's report). Since Chrome 136, a debugging port needs
a profile directory other than the default, which a scratch one is.

**CDP without HTTP.** The DevTools server's HTTP endpoints (`/json`,
`/json/version`) aren't needed: the browser's own WebSocket path is in
`DevToolsActivePort`, and from it `Target.createTarget` makes a page and
`Target.attachToTarget` with `flatten: true` gives a session id that
every later command and event carries (`sessionId`), so one WebSocket
carries the browser's and the page's messages. Chrome refuses a
WebSocket whose `Origin` it doesn't allow (`--remote-allow-origins`);
`internal/websocket`'s `Dial` sends none when `DialOptions.Origin` is
empty, so nothing need be allowed. A screenshot comes back as base64 in
one message, several megabytes at a large size: the CDP connection's
`MaxMessage` is 64 MiB.

**The domains used.** `Target` (`createTarget`, `attachToTarget`),
`Page` (`enable`, `navigate`, the `loadEventFired` event,
`captureScreenshot`), `Runtime` (`enable`, `evaluate` with
`returnByValue` and `awaitPromise`, the `exceptionThrown` and
`consoleAPICalled` events), `Log` (`enable`, `entryAdded`: a
Content-Security-Policy violation and a failed load are reported here,
not through `Runtime`), `Input` (`dispatchKeyEvent`: `type`
`keyDown`/`rawKeyDown`/`keyUp`, `key`, `code`, `text`,
`windowsVirtualKeyCode`, `modifiers` Alt 1, Ctrl 2, Meta 4, Shift 8,
`location` 3 for the keypad; `insertText`), `Browser`
(`getWindowForTarget`, `setWindowBounds`, `close`), and `Emulation`
(`setDeviceMetricsOverride`). Which of the last two resizes a headless
page as a person's window resize does (a `resize` event,
`innerWidth` following) is checked in subtask 3.

**WebDriver.** W3C WebDriver over HTTP to `safaridriver --port N`:
`POST /session` (capabilities `browserName: safari`), `POST
/session/ID/url`, `POST /session/ID/actions` (key actions: a key is one
code point, the special keys WebDriver's private-use ones, U+E000 to
U+E05D, the keypad among them), `POST /session/ID/window/rect`, `POST
/session/ID/execute/sync`, `GET /session/ID/screenshot`, `DELETE
/session/ID`. Whether Safari gives the page the keypad's `code` values
for WebDriver's keypad keys is found in subtask 6.

**Where the harness lives: `internal/browsertest`, in govax's module.**
It needs nothing but the standard library and `internal/websocket`, so
it adds nothing to `go.mod`; webline's tests import it, which a module of
its own (`tools/odscheck`'s kind) would make awkward. No package of
govax imports it, so it is never in the binary. WebDriver is HTTP, and
writing an HTTP client by hand is the risk Decision 2 avoided, so the
Safari driver uses `net/http`'s client: `TestOnlyImporter` (webline)
allows `internal/browsertest`, a client testing govax from outside, as
it allows tests, and a test of browsertest's checks that `cmd/govax`'s
dependencies don't include it (subtask 6).

**The look command: `tools/look`**, a program in the module as
`tools/ttconvert` is (`go run ./tools/look`). A govax started for it
must have an account with a password, which a fresh profile hasn't: the
command starts the real govax (`go build` of `cmd/govax` into its work
directory, or `--govax PATH`) with `HOME` a scratch directory,
`--webserver 127.0.0.1:0`, and the console on a pipe, and gives SYSTEM a
password through the console (AUTHORIZE's `/PASSWORD/NOPWDEXPIRED`)
before the browser logs in. The listening line gives the port.

**Keys.** Phase 179's Decision 17 wants keys named as termscript names
them. The names are vtscreen's `KeyNames` (keys.js's the same). The
harness turns a name into a browser's key event (key, code, virtual
key code, location, modifiers, text) by one table (`keys.go`), and the
first page's keyboard (`keyboard.js`) turns the event back into the
name, then into bytes with the core's `Terminal.key`. A browser test
types every name and checks the page sent vtscreen's bytes, so the two
tables can't drift. Phase 183 owns the keyboard; the table here is its
first draft (Decision 13's choices, and govax's own for the LK201's
keys, logged as unconfirmed):

| Name | The browser's key |
|---|---|
| RETURN, TAB, ESCAPE, SPACE | Enter, Tab, Escape, Space |
| DELETE | Backspace (Decision 13: the key above Return sends DEL) |
| BACKSPACE, LINEFEED | Ctrl+H, Ctrl+J |
| UP, DOWN, LEFT, RIGHT | the arrows |
| PF1 to PF4 | the keypad's top row: NumLock (a Mac's Clear), `=`, `/`, `*` |
| KP0 to KP9, KPPERIOD, ENTER | the keypad's digits, `.`, Enter |
| KPMINUS, KPCOMMA | the keypad's `-` and `+` |
| FIND, INSERT, REMOVE, SELECT, PREV, NEXT | Home, Insert, Delete, End, Page Up, Page Down |
| F6 to F20, HELP (F15), DO (F16) | F6 to F20 |
| CTRL/x | Ctrl with the key that types x (Shift as needed: `CTRL/~` is Ctrl+Shift+`) |
| BREAK | none: refused |

The page also takes F1 to F4 as PF1 to PF4 (Decision 13); the harness
types PF1 to PF4 on the keypad, a Mac's.

**The page's events through CDP.** A key event dispatched with `text`
is a `keydown` the page can cancel, then a `keypress` and the text's
input if it didn't; `rawKeyDown` has no text. The page decides by
`code` first (the keypad's digits type digits otherwise), then Ctrl,
then a printable `key`.

**Errors on a page.** A page error fails a test: an exception, a
`console.error`, and Log's errors (a CSP violation, a 404). A browser
asks for `/favicon.ico` unless the page names an icon, and a `data:`
icon is a CSP violation, so the page names an icon file of its own.

## Subtasks (rewritten by the survey)

1. **The survey.** (done 2026-12-14)
2. **CDP over `internal/websocket`** (`internal/browsertest/cdp.go`): a
   `CDP` connection over a dialled WebSocket; `Call` with a session id
   (empty for the browser's), message ids matched to replies, CDP's
   error objects as Go errors, a timeout per call, events by method to
   handlers, a lost connection failing every pending call. Tests
   against a fake CDP server (a `websocket.Upgrade` on a loopback
   listener): replies out of order, errors, events between replies, a
   timeout, the connection lost mid-call. (done 2026-12-14)
3. **The browser interface and Chrome's driver.** `Browser`: `Open`,
   `Key` (termscript's names, `keys.go`), `Type`, `Paste`, `Resize`,
   `Evaluate`, `Screenshot`, `Errors`, `Close`. `chrome.go`: finding
   Chrome (`GOVAX_CHROME`, the usual paths on macOS, Linux, and
   Windows), starting it headless with a scratch profile, reading
   `DevToolsActivePort`, attaching, collecting the page's errors,
   ending it (`Browser.close`, then a kill) and removing the profile.
   `SkipUnless(t)` skips a test without the browser. Tests against a
   test page of the harness's own (key events seen by the page with
   their code and key, a resize seen as `innerWidth`, a screenshot a
   PNG of the window's size, an exception and a `console.error`
   collected), skipped without Chrome. (done 2026-12-14)
4. **A first page.** `static/index.html`, `main.js` (the core on a
   `<pre>`, the size measured from the font and sent, resizes),
   `keyboard.js` (an event to a key name, the table above),
   `connection.js` (the WebSocket: bytes both ways, the replies sent,
   the state), `terminal.css`, an icon. The test hook
   `window.govaxTerminal`: `picture()`, `state()`, `size()`,
   `received(from)` (the bytes the page was sent, for Decision 17's
   capture), `connection()`. node tests of `keyboard.js`'s decoding.
   (done 2026-12-14)
5. **The look command** (`tools/look`): a govax for it, a script of
   keys and waits, numbered screenshots and pictures in a directory.
   (done 2026-12-14)
6. **Safari's driver** over WebDriver (`safari.go`), behind the same
   interface, `GOVAX_BROWSER=safari`; `TestOnlyImporter`'s allowance
   and the test that govax doesn't import the harness. (done
   2026-12-14; run in Safari the same day, once the author had
   re-enabled automation)
7. **The first browser tests** (webline's `browser_test.go`): the page
   loads with no errors; every key name gives vtscreen's bytes; a
   login through the dialog; DCL's prompt in the picture; a resize
   reaching SHOW TERMINAL; LOGOUT's state. Skipped without the browser.
   (done 2026-12-14)
8. **Documents**: browsertest's doc.go (how to run the browser tests,
   how Claude looks at screenshots), tools/README.md, CLAUDE.md's
   "Testing support", PLAN.md, DEVIATIONS.md for the key table's
   unconfirmed choices. (done 2026-12-14)

## Where things stand

Done. For Phase 183:

- **Safari** passes every browser test (`GOVAX_BROWSER=safari go test
  -count=1 -p 1 ./internal/browsertest ./internal/webline -run
  Browser`, a window flashing for each). Through WebDriver it can't
  press F13 to F20 (HELP, DO), and its PF2 is pressed as F2; a real
  Mac keypad's = in Safari is the author's hands-on check (Phase 183).
- **The key table** (DEVIATIONS.md's "[Phase 182] The web terminal's
  keys") is a first draft for Phase 183's keyboard: the Mac's keypad,
  Safari's events, and what a browser keeps (Ctrl/T, Ctrl/W) are its
  survey's.
- **The page** is plain: no renditions, line sizes, reverse screen,
  bell, on-screen keypad, paste, status bar, DECCOLM's fit, or Return
  to log in again after LOGOUT; BREAK isn't sent. All Phase 183's. *(Resolved in Phase 183.)*
- **`received` keeps every byte** the page was sent, for the test hook
  and Phase 184's captures. A long session's copy grows without bound;
  Phase 183 may cap it, or keep it only when a test asks. *(Resolved in Phase 183.)*
- **tools/look** has its own small script language; Phase 184's
  scripts through the browser (Decision 17) may let it run terminal
  scripts instead. *(Resolved in Phase 184: `tools/look -script FILE` runs a
  terminal script.)*

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc). The author offered to
  install Chrome for the harness.
- Subtask 1, the survey: Chrome 159 and safaridriver found; Chrome
  started headless and its DevTools port read; CDP's domains and
  WebDriver's endpoints chosen; the harness `internal/browsertest` in
  the module, the look command `tools/look`; the key table's first
  draft; subtasks 2 to 8 rewritten.
- Subtask 2, CDP: `internal/browsertest`'s `CDP` (`DialCDP`, `NewCDP`,
  `Call`, `On`, `Done`, `Close`), one WebSocket for the browser's and
  every page's messages, a page's by its session id; answers matched
  by id, refusals as `*CDPError`, a timeout per call
  (`DefaultCallTimeout`, 30 seconds), and a lost connection failing
  every waiting call with `ErrCDPClosed`. Event handlers run on the
  reading goroutine, so they may not call `Call`. Seven tests against
  a fake DevTools server.
- Subtask 3, the browser interface and Chrome: `Browser` (`Name`,
  `Open`, `Key`, `Type`, `Paste`, `Resize`, `Evaluate`, `Screenshot`,
  `Errors`, `Close`), `Options`, `Start`, `Available`, `ForTest` (skips
  without the browser; `GOVAX_BROWSER=none` skips every browser test),
  `NoErrors`. `keys.go` is the survey's table (`namedKey`), with typed
  text's keys a US keyboard's (`charKey`). `chrome.go`: `FindChrome`
  (`GOVAX_CHROME`, the usual paths), `StartChrome` (a scratch profile,
  the flags that keep Chrome quiet and its keychain alone, one CSS
  pixel to a device pixel), the first page attached, the page's errors
  from `Runtime` and `Log`. Found: `Browser.setWindowBounds` resizes a
  headless page as a person's resize does (a `resize` event,
  `innerWidth` following), so `Emulation` isn't needed, but the new
  size reaches the page a little after the call, so `Resize` waits for
  it; a visible window's frame is measured and added. A key with text
  goes down as `keyDown` (the page may cancel it; if it doesn't, the
  text is typed), one without as `rawKeyDown`; modifiers are pressed
  around the key. Eight tests against a page of the harness's own,
  skipped without Chrome (2.6 seconds with it).
- Subtask 4, the first page: `static/index.html` (no script or style
  in the page, as the CSP requires), `main.js` (the core drawn on a
  `<pre>` once a frame, the cursor a block; the size measured from ten
  M's in the terminal's font, 15 pixels on 18-pixel lines, at least 20
  by 5 and at most 511 by 255, sent when the socket opens and 100 ms
  after the window stops changing; the core's answers sent back at
  once), `keyboard.js` (`decodeKey`: by code, then Ctrl, then a
  printable key; Cmd's combinations and compositions left to the
  browser; `textBytes`), `connection.js` (the WebSocket and its
  states: connecting, connected, loggedout, refused, closed),
  `terminal.css`, `icon.svg` (a browser asks for an icon, and a
  `data:` one breaks the CSP). The test hook `window.govaxTerminal`:
  `picture`, `state`, `size`, `connection`, `received(from)` and
  `sent(from)` (bytes as a string, a character a byte, with the end's
  offset), and `drawn()`, a promise kept after two frames, for a
  screenshot. `jstest/keyboard.test.js` (node); `TestVT100CoreASCII`
  now covers the page's files. webline's `browser_test.go` begins with
  `TestBrowserPage`, the page in Chrome before a fake host (a server
  whose dialog logs in at once and whose session is the test): no
  errors, the size reaching the line, the host's text in the picture,
  keys and the DA answer reaching the host, `received`, a resize.
  Looked at in a screenshot: the text, the special graphics' box, and
  the cursor as meant.
- Subtask 5, the look command: `go run ./tools/look [options]
  [SCRIPT]`. It builds govax (or takes `-govax`), makes a fresh system
  with `HOME` a scratch directory, and gives SYSTEM a random password
  with AUTHORIZE's `/PASSWORD/NOPWDEXPIRED`; the survey's plan, the
  console on a pipe, met two refusals, so the system is made by a
  single-user run over a pipe (the console takes its commands there),
  then started `--webserver 127.0.0.1:PORT --headless` (a multiuser
  console must be a terminal; `--webserver` takes no port 0, which for
  `--multiuser` means no listener, so the command finds a free port).
  SIGTERM shuts it down. The script: LOGIN, TYPE, KEY, DCL, WAIT,
  PAUSE, SIZE, SHOT, LOGOUT; each SHOT leaves `NN-name.png` and
  `NN-name.txt`, and `session.txt` has govax's log, the bytes the page
  received, and its errors. `-out`, `-width`, `-height`, `-visible`,
  `-keep`. A test of the script's parser. Run here with the default
  script and one with SIZE, Ctrl/U, and LOGOUT; the screenshots looked
  at, as a person would see them.
- Two of the harness's mistakes, found by the look command and fixed
  here, each with a test in `TestChromeKeys` or `TestChromeResize`:
  (1) the key events gave Windows' virtual key codes as
  `nativeVirtualKeyCode`, which on a Mac are other keys' codes: typing
  SYSTEM hid the page (some key was a browser command), and a hidden
  page draws no frames, so a screenshot waited for ever. The field is
  left out, and the test types every named key and character and
  checks the page is still in front. Chrome's flags that stop it
  backgrounding a page it takes to be covered are added too. (2) Even a
  headless Chrome's window bounds include 87 pixels of browser bar, so
  the first `Resize`, setting the bounds and then correcting, showed the
  page a size between, which the page sent govax (SHOW TERMINAL said
  page 17 on a 22-row screen). The frame is measured at the start and
  the window set in one step; `Resize` waits two frames, so the page's
  `resize` event has come; the test checks the page saw no other size.
- Subtask 6, Safari's driver (`safari.go`): W3C WebDriver over
  `net/http`'s client to `safaridriver --port`, at a free port:
  `/status` awaited, a session (`browserName: safari`), the window's
  frame measured as Chrome's is, `/url` (which waits for the load),
  key actions (WebDriver's private-use characters by the key's code,
  `webDriverKeys`; a character key as itself; Ctrl held around; then
  the keys released), `/window/rect`, `/execute/sync` (a promise
  awaited), `/screenshot` (in the screen's pixels), `DELETE` the
  session. WebDriver has no F13 to F20, so Safari's driver can't press
  HELP, DO, F13, F14, F17 to F20 (`TestWebDriverKeys`). It can't see a
  page's console either: a hook put in each page after its load keeps
  exceptions, unhandled rejections, and `console.error`'s messages,
  read back by `Errors`; an error during the load, or a resource's
  failure, isn't seen. `Paste` is `document.execCommand("insertText")`.
  Safari allows one automation session at a time, so `lockSafari`
  holds a mutex and an `flock` on a file in the temporary directory
  while a session lives. `Start` and `Available` know `safari`; the
  harness's tests (renamed `TestBrowser...`, in `browser_test.go`) run
  against either browser, allowing for Safari's limits; `TestChromeClose`
  and `TestKeyTable` stay Chrome's and the table's. webline's
  `TestOnlyImporter` allows `internal/browsertest`, and the harness's
  `TestNotInGovax` checks with `go list -deps` that cmd/govax doesn't
  depend on it. Not yet run in Safari: no session could be made (see
  "Where things stand").
- Subtask 7, the first browser tests (webline's `browser_test.go`):
  `TestBrowserPage` (subtask 4's); `TestBrowserKeys`, every key name
  pressed in the browser before the fake host, at power-up and with
  DECKPAM and DECCKM set by the host, the bytes the host received held
  to vtscreen's `KeyCode` for the same modes (so the harness's table,
  the page's, and the core's modes agree); `TestBrowserLogin`, a whole
  system (system_test.go's `webSystem`, its loop run on a goroutine of
  its own by `runInBackground` while the test drives the browser):
  Return, `Username:`, alice, `Password:`, the password (not on the
  screen), DCL's prompt, SHOW TERMINAL naming `_TTW0:` with the
  screen's columns and rows, a resize of the window and SHOW TERMINAL
  again at the new size, LOGOUT and the page's `loggedout` state, no
  page errors. Three seconds for the three with Chrome, under `-race`
  too; a wrong expectation tried once, to see the login test fail.
- Subtask 8, the documents: browsertest's doc.go (the interface, how
  to run the browser tests and with which variables, Safari's setup
  and limits, Chrome's two lessons, the test hook, and looking at the
  page with tools/look, a PNG read as Claude reads any image),
  tools/README.md's `look`, webline's doc.go ("The page"), jstest's
  README, CLAUDE.md (the overview, webline's page, browsertest),
  PLAN.md's row, DEVIATIONS.md's "[Phase 182] The web terminal's keys",
  USERS-GUIDE.md's "not finished" notes (the page is now a first,
  plain terminal). The phase is done; its run in Safari awaits the
  author.
- The whole suite, before the close: `TestNoUncheckedHostAccess`
  (corevms) named the harness's host calls (Chrome and safaridriver
  started, DevToolsActivePort read, Safari's lock file), given reasons
  as test support, and webline's `readCertificate`, which has made an
  unlisted host read since Phase 180's HTTPS subtask (the certificate
  and key, `vax.web.certificate` and `vax.web.key`): given its reason
  here. Two load flakes in the first full run, each passing alone and
  in the second full run: webline's `TestWeb180Oracle` (case P0C, the
  dialog's 2-second retry window passed under load, with this phase's
  Chrome tests now in the package) and sshline's `TestPendingLimits`.
  The second full run passed whole.
- Safari, the same day. The author's run of the Safari tests seemed to
  do nothing: each test waited 30 seconds for a session Safari didn't
  give, and `go test` prints a package's results only at its end. Safari's
  preferences had its Develop features on and showed a
  `DidMigrateWebDriverAllowRemoteAutomation` flag, which suggests an
  update moved the permission; the author ran `safaridriver --enable`
  again and quit Safari, and a session was made. The first full run in
  Safari then found what WebDriver and Safari do differently, each now
  allowed for or fixed: (1) WebDriver's keypad = reaches the page as the
  main keyboard's = (code `Equal`), so Safari's driver presses PF2 as F2,
  which the page takes as PF2 too; (2) Safari gives Insert the code
  `Unidentified` (a Mac has no Insert key), so `keyboard.js` falls back
  to the key's name for keys it can't place by code (`BY_KEY`, Insert
  alone; a node test); (3) WebDriver doesn't hold Shift for a shifted
  character, so the driver presses Shift around it; (4) Safari puts a
  Mac's arrows at location 3, the keypad's, which the page ignores (it
  goes by code; the harness's test expects it); (5) Safari's navigation
  to a server that refuses reports no error, so `Open` tries the
  server's port first. Every browser test passes in Safari and Chrome.
- Failing fast in Safari (the author's request): a session Safari
  refuses ("session not created", after its 30 seconds) is kept for the
  rest of the test process, and each later start there fails at once
  with it (`refusedBefore`), so a run with automation off takes 30
  seconds a package rather than 30 a test. The refusal's message now
  names the cure (`safaridriver --enable` again, Safari quit).
  `TestSafariRefusalKept`.

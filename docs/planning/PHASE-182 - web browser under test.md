# Phase 182 — The web terminal: the browser under test

**Status:** planned 2026-12-14; not started.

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

## Subtasks (as now seen)

1. **The survey.** Chrome installed (the author), its version and
   path; read CDP's domains above and WebDriver's endpoints; decide
   whether the harness is a test-only package in govax's module or a
   `tools/` module of its own; check `safaridriver --enable` with the
   author. Rewrite subtasks 2 to 8.
2. **CDP over `internal/websocket`**: the connection, the message ids,
   events, errors, timeouts; tests against a fake CDP server.
3. **The browser interface and Chrome's driver.**
4. **A first page**: the core on a `<pre>`, keys passed through
   plainly, the WebSocket connected; the test hook
   `window.govaxTerminal.picture()`.
5. **The look command.**
6. **Safari's driver** over WebDriver.
7. **The first browser tests**: the page loads with no console errors;
   a login through the dialog; DCL's prompt in the picture; a resize
   reaching SHOW TERMINAL; skipped without the browser.
8. **Documents**: the harness's doc.go (how to run the browser tests,
   how Claude looks at screenshots), CLAUDE.md's "Testing support".

## Where things stand

Not started.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc). The author offered to
  install Chrome for the harness.

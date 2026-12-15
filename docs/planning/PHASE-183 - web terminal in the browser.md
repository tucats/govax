# Phase 183 — The web terminal: the terminal in the browser

**Status:** planned 2026-12-14; done 2026-12-14.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 183. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and the browsers'
behavior, and rewrites the subtasks before any other work starts.

## Goal

The page becomes a terminal a person is glad to use: the screen drawn
with its renditions and line attributes, filling the window and
following its size (Decision 12); the keyboard a VT100's, with the
Mac's keypad as PF1 to PF4 and the rest, and an on-screen keypad for a
keyboard without one (Decision 13); paste, copy, the bell; a status bar
saying whether the terminal is connected; and LOGOUT leaving a
terminal that Return logs in again (Decision 8). Each behavior is
tested in the browser through Phase 182's harness.

## What the page has

- **Rendering** (Decision 11): rows of runs, redrawn when changed,
  once a frame; bold, underline, blink, reverse, and their
  combinations; double-width and double-height lines; reverse screen;
  the cursor (a block, blinking, hidden when the window loses focus);
  the special graphics set.
- **The keyboard** (Decision 13): the main keys, Ctrl+keys, the arrows
  by DECCKM, the keypad by DECKPAM and by `code`, F1 to F4, auto-repeat
  and DECARM; what the browser keeps (A.9) and full screen with
  Keyboard Lock.
- **The on-screen keypad** and control-key buttons, laid out as a
  VT100's keypad, usable by mouse or touch; EDT's functions named on
  the keys while DECKPAM is set (a choice; the survey decides).
- **Size**: the cell measured, columns and rows from the window, the
  `size` message debounced, a font-size control, DECCOLM's 80 or 132
  columns (question 6's answer).
- **Paste, copy, bell**: paste paced as keys; selection and copy as
  text in the special graphics' Unicode; the bell as a flash, a sound,
  or nothing (a setting).
- **The status bar**: connected, logged out, lost; the keyboard LEDs
  (DECLL); the size; the settings (font size, bell, answerback),
  kept in the browser's local storage.
- **Connection states**: Return after a logout or a lost connection
  opens a new one and a new dialog.

## The survey (subtask 1, 2026-12-14)

**The page as Phase 182 left it.** `main.js` draws the core on a
`<pre>` as plain text, the whole screen rebuilt each frame, the cursor a
span; keys go through `keyboard.js`'s `decodeKey` to the core's
`Terminal.key`; `connection.js` has the states connecting, connected,
loggedout, refused, and closed, and the document's title shows them. The
size is the window's over a cell measured from ten M's (15-pixel Menlo
on 18-pixel lines), at least 20 by 5 and at most 511 by 255, sent 100
ms after the window stops changing. There is no rendition, line size,
reverse screen, bell, status bar, keypad, paste, DECCOLM fit, or
reconnection; `received` keeps every byte for ever.

**DOM against canvas, measured.** A scratch page (not kept) replayed
EDT's kind of scrolling at 132 by 50 in headless Chrome 159: the
scrolling region lines 1 to 48, each step a cursor move to line 48, a
line feed, an erase, and a 132-column line in three renditions (plain,
reverse, bold). The core alone takes 2.7 µs a step. Every row rebuilt
as a `div` of `span`s, one per run of a rendition, with the layout
forced after each step: **0.44 ms** a step; the same drawn on a
`<canvas>` with `fillText`: 0.26 ms. With 48 steps (a screen's scroll)
a frame, through `requestAnimationFrame`, both kept 60 frames a second,
the worst frame's work 2.5 ms (DOM) and 1 ms (canvas). The DOM is fast
enough by a factor of thirty, and gives selection and copy for nothing:
**Decision 11 stands, the DOM**, with no canvas fallback.

**Which rows to draw.** Phase 181 proposed a dirty flag on each core
`Row`. The renderer instead keeps, for each row it drew, a key made of
the row's size, characters, renditions, and the cursor's column if the
cursor is on it, and rebuilds a row whose key changed. That is exact
(nothing that changes a row can miss setting a flag), costs a join of
each row's characters a frame (well under the 0.44 ms of a rebuild), and
leaves the core, and so the cross-check, untouched. A scroll changes
every row's key, and the measurement above is that worst case.

**The keyboard on a Mac.** No driven browser presses a physical key, so
what a real keyboard gives a page is taken from the UI Events
`KeyboardEvent.code` specification and MDN, and confirmed by the
author's hands in subtask 11 through the page's key display (`?keys`,
subtask 4):

| A Mac's key | `code` | `key` | The VT100's |
|---|---|---|---|
| keypad clear | NumLock | Clear | PF1 |
| keypad = / * | NumpadEqual, NumpadDivide, NumpadMultiply | = / * | PF2, PF3, PF4 |
| keypad 0 to 9, ., -, + | Numpad0 to 9, NumpadDecimal, NumpadSubtract, NumpadAdd | the character | KP0 to KP9, KPPERIOD, KPMINUS, KPCOMMA |
| keypad enter | NumpadEnter | Enter | ENTER |
| return, tab, esc | Enter, Tab, Escape | | RETURN, TAB, ESCAPE |
| delete | Backspace | Backspace | DELETE (DEL) |
| fn+delete | Delete | Delete | REMOVE |
| fn+arrows | Home, End, PageUp, PageDown | | FIND, SELECT, PREV, NEXT |
| F1 to F4 (fn on a laptop) | F1 to F4 | | PF1 to PF4 |
| control+letter | KeyA ... | a ... (ctrlKey) | CTRL/A ... |
| option+letter | KeyA ... | a composed character, or Dead | the character (Latin-1 only) |
| command+anything | | (metaKey) | the browser's |

What a Mac keeps from the page, whatever the page does: Ctrl+Tab and
Ctrl+Shift+Tab (both browsers' next and previous tab), Ctrl+Space (the
system's input source, by default), Ctrl+arrows (Mission Control's
spaces, by default), and the F keys' media functions on a laptop
without fn. On Windows and Linux, Chrome keeps Ctrl+T, Ctrl+W, Ctrl+N,
and Ctrl+Shift+T as well (A.9): the on-screen control keys (subtask 5)
and full screen with Keyboard Lock (Chrome and Edge only; subtask 4)
are the remedies. Safari has neither Keyboard Lock nor F13 to F20 on
most keyboards.

**Backspace.** govax's own console sends DEL (0x7F) for the Backspace
key, as a Unix terminal does, and 0x08 for Ctrl/H
(`cmd/govax/consolekeys.go`); govax's line editing takes DEL as
"erase a character" and Ctrl/H as "to the start of the line"
(`internal/ttline/keys.go`), as VMS does. So the page's Backspace stays
DELETE (DEL), and BACKSPACE is Ctrl/H (Decision 13, Phase 182's table).

**Question 6, DECCOLM.** The author answered it in Phase 179's review:
the window's size is the terminal's, and DECCOLM's 80 or 132 columns
scale the font to fit until the window is next resized. Two findings
settle the rest. govax sends DECCOLM in two places: SET TERMINAL/WIDTH
(`dclcmd/terminal.go`, 132 columns for a width over 80) and EDT, only at
a terminal exactly 80 or 132 wide (`edt/screen.go`'s `decColumns`), so
at a browser window of another width EDT never switches. And a VT100's
132 columns are narrower characters on the same 24 lines, so DECCOLM
changes the columns and never the rows. The page's rule: while the
core's size differs from the window's (DECCOLM, or a RIS after it), the
screen is scaled by one factor, the largest that fits both the window's
width and its height (govax's choice: a scale in width alone would
squeeze or stretch the characters, as a VT100 does, but make 80 columns
in a window sized for 132 hard to read; refined in subtask 6: the width
always fits, the height's scale the smaller). The page sends no size for
DECCOLM, since the host chose it; the window's next resize sends the
window's size, as any resize does.

**The page's other questions, decided.**

- **A hidden text area holds the focus.** Keys are read from
  `keydown` on the document as now; a hidden `<textarea>` has the focus,
  so that an input method's composed text, a phone's keyboard, the
  harness's `Paste` (an insertion), and a paste all arrive as its
  `input` or `paste` events, which the page sends as text and clears.
  A click on the screen that selects nothing gives it the focus back.
- **Layout.** The screen fills the window less a one-line status bar at
  the bottom and, when shown, the on-screen keypad docked at the right;
  the screen's size is that area's, followed by a `ResizeObserver` (so
  showing the keypad, or a font size, resizes the terminal as a window
  does).
- **The cursor** is a block, blinking while the page has the focus, an
  outline when it hasn't (Decision 11 said hidden; an outline still
  shows where typing will go, as most terminal programs do).
- **The bell**: a flash by default (no sound a user didn't ask for),
  a beep made by the Web Audio API (no sound file), or nothing; rings
  closer than 100 ms are one.
- **Paste** is sent 128 bytes each 30 ms, a newline (LF or CR LF) as
  CR; a key typed during a paste ends the paste's rest and is sent at
  once, so Ctrl/C stops a paste gone wrong.
- **Reconnecting** after a logout or a lost connection keeps the
  screen's text but resets the modes a new session expects (the keypad
  and cursor keys, the scrolling region, origin mode, the rendition, the
  character sets): a session lost in EDT would otherwise leave the
  keypad in application mode for the next login's username.
- **EDT's names on the on-screen keypad**: shown while DECKPAM is set,
  each key's function and its GOLD function (EDT's keypad diagram), as
  EDT is the keypad's one user in govax.
- **BREAK** stays unsent: govax's terminal lines have no break
  condition (neither SSH's nor the web's), and nothing in govax acts on
  one.
- **Shutdown.** Phase 179 found `Server.Close` closing a pending
  connection without a close frame. The page tells the cases apart by
  the close code (1000 a logout, 1008 a refusal, 1001 the server
  going away, anything else lost), so `Close` sends 1001 first
  (subtask 8).
- **`received`** (Phase 182's follow-up) keeps the last 8 MiB, its
  offsets still counted from the session's first byte (subtask 9).

## Subtasks (rewritten by the survey)

1. **The survey.** (done 2026-12-14)
2. **Rendering** (`render.js`): a row element per line, a span per run
   of one rendition, rebuilt when its key changes, once a frame; bold,
   underline, blink, reverse, and their mixtures as CSS classes;
   double-width and double-height lines as transforms; DECSCNM; the
   cursor (blinking block, outline without the focus). node tests of the
   runs and keys; a browser test of the renditions and line sizes as
   the page draws them; screenshots looked at. (done 2026-12-14)
3. **The frame: the status bar, the settings, the bell**
   (`status.js`, `settings.js`, `bell.js`): the page laid out as the
   screen's area and a status bar; the bar's state, LEDs (DECLL), and
   size; the settings (font size, bell, answerback) in a panel, kept in
   local storage; the bell as a flash, a beep, or nothing. node tests of
   the settings; browser tests. (done 2026-12-14)
4. **The keyboard**: the hidden text area (input and composition),
   DECARM (a repeat ignored), the browser's own combinations left to it
   (Ctrl+Shift+C and V for copy and paste off the Mac), full screen with
   Keyboard Lock where there is one, and the key display (`?keys`) for
   the author's check. node tests; browser tests. (done 2026-12-14)
5. **The on-screen keypad and control keys** (`keypad.js`): a VT100's
   keypad and arrows, and buttons for the control keys a browser keeps,
   by mouse or touch, held keys repeating (unless DECARM is reset),
   EDT's names while DECKPAM is set; shown by a button, remembered. node
   tests of the layout; browser tests (each button's bytes held to
   vtscreen's). (done 2026-12-14)
6. **Size, resizing, and DECCOLM**: the area followed by a
   ResizeObserver; the font size's effect; DECCOLM's scale; the size
   shown. Browser tests: a font size, the keypad shown, DECCOLM both
   ways, a resize after it. (done 2026-12-14)
7. **Paste and copy** (`paste.js`): paste paced, newlines as CR, a key
   ending it; copy as text, each line's trailing blanks dropped. node
   tests of the pacing; browser tests. (done 2026-12-14)
8. **Connection states** and Return: the close codes; the status bar's
   words for each; Return opening a new connection and starting its
   dialog; the modes reset; `Server.Close`'s 1001. Browser tests: LOGOUT
   and Return to log in again, a lost connection, a refusal, a shutdown. (done 2026-12-14)
9. **The whole in Safari, and loose ends**: every browser test run in
   Safari as well as Chrome; `received` capped; the look command's
   screenshots of each feature looked at. (done 2026-12-14)
10. **Documents**: webline's doc.go and the page's README, the
    jstest README, USERS-GUIDE.md's chapter begun (the web terminal as
    a user meets it), DEVIATIONS.md, CLAUDE.md, PLAN.md. (done 2026-12-14)
11. **The author's first hands-on check**: a checklist (Safari and
    Chrome, the Mac's keypad, a laptop's keyboard with the on-screen
    keypad, resizing during EDT, copy and paste, sleep and wake), its
    results logged here. (done 2026-12-14)

## Where things stand

Done 2026-12-14: every subtask, and the author's hands-on check passed
in Safari and Chrome on a Mac desktop and laptop. The Mac's keys in the
survey's table are confirmed by it (Decision 13's table and the
survey's, through `?keys`). For Phase 184: EDT's milestone through the
browser, the multiuser mix, the security review of the page, and
USERS-GUIDE.md's section finished with the program. *(Resolved in Phase 184.)*

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
- Subtask 1, the survey: the page as Phase 182 left it; DOM against
  canvas measured at 132 by 50 (0.44 ms against 0.26 ms a full redraw,
  both at 60 frames a second under EDT's kind of scrolling), so the DOM
  stays; rows drawn by a key rather than a dirty flag, leaving the core
  alone; the Mac's keys tabled from the specification, to be confirmed
  by the author through a key display; Backspace stays DEL, as govax's
  console sends it; DECCOLM's fit settled (one scale for width and
  height, no size sent); the page's other choices (a hidden text area,
  the layout, the cursor without the focus, the bell's default, paste's
  pace, the modes reset on reconnecting, EDT's keypad names, BREAK,
  `Server.Close`'s 1001, `received`'s cap); subtasks 2 to 11 rewritten
  (the frame before the keyboard, so its buttons have a place; browser
  tests with each subtask; documents before the hands-on check).
- Subtask 2, rendering: `static/render.js`, its `Renderer` keeping a
  `div.row` per line, each holding a `span.line` of runs (`rowRuns`: a
  span per run of one rendition, the cursor's cell a run of its own),
  a row built again only when its key (`rowKey`: size, cursor column,
  renditions, characters) differs from the one drawn; the renditions as
  classes (`b`, `u`, `k`, `r`; the cursor `c`), DECDWL as `scaleX(2)`,
  DECDHL's halves as `scale(2)` from the row's top or bottom with the
  other half clipped, DECSCNM as the screen's class `reverse` (the
  colors are custom properties, swapped). The cursor blinks while the
  page has the focus and is an outline without it. `terminal.css`
  rewritten; the page's screen a `div`. `jstest/render.test.js` (runs,
  the cursor's run, a doubled line's half, the special graphics, the
  key); `TestBrowserRendering` (every rendition's span and look, the
  line sizes' transforms, the box, the cursor, only the changed rows
  built again, DECSCNM). A screenshot looked at: the renditions, the
  double-height halves meeting as one line, the box, the cursor as
  meant. `TestVT100CoreASCII` caught a box character written as itself
  in the node test (an editor's save had turned the escapes into the
  characters).
- Subtask 3, the frame: the page laid out as `#frame` (the screen's
  `#area`, which the size is now fitted to, rather than the window) over
  a 24-pixel status bar. `status.js`: `StatusBar` (the state's words,
  coloured; the LEDs L1 to L4, amber when DECLL lights them; the size,
  `80×24`) and `SettingsPanel` (font size by `−` and `+`, 8 to 36
  pixels; the bell, flash, sound, or none; the answerback, printable
  ASCII up to 20 characters as SET-UP's; Escape, Return in the
  answerback, or Close shut it). `settings.js`: the settings kept as one
  JSON object under `govax.settings` in local storage, checked when read
  back (each field of the wrong kind or out of range the default's), a
  storage that refuses (a private window) no storage; the line's height
  the font's and a fifth, in whole pixels. `bell.js`: a flash (the
  screen inverted for 120 ms), a beep (a Web Audio square wave, 880 Hz,
  0.12 s, readied by the first key or click, as browsers require), or
  nothing; rings within 100 ms of the last dropped. The keys typed in
  the panel are its own. The font size set through custom properties
  (`--font-size`, `--line-height`), the screen refitted and redrawn. The
  test hook's `settings`, `bell`, `settingsOpen`.
  `jstest/settings.test.js`; `TestBrowserFrame` (the state and size
  shown, DECLL's LEDs, a burst of BELs one flash, the panel's font size
  making the screen smaller and the line hearing of it, the bell
  silenced, an answerback typed that the host never sees and ENQ then
  answers, Escape closing the panel, everything kept across a reload). A
  screenshot looked at.
- Subtask 4, the keyboard. A hidden `<textarea id="input">` in the
  screen's area holds the focus from the start, moved to the cursor's
  cell at each draw (so an input method's window opens beside it); a
  click on the screen that selects nothing, a status bar button, the
  settings panel's closing, and full screen's change give it back. Keys
  are still read from `keydown` on the document; the text area's
  `input` (an insertion, a phone's keyboard, a paste for now) and
  `compositionend` (an input method's, or a Mac's dead key's, character)
  are sent as text, a newline as CR, and the area emptied; text while
  composing waits. DECARM's reset ignores a key's repeats. `decodeKey`
  takes whether the browser is on a Mac (`isMac`): elsewhere
  Ctrl+Shift+C and Ctrl+Shift+V are left to the browser, its copy and
  paste. The full screen button asks for full screen with the browser's
  bar hidden, and on entering it locks the keyboard where the Keyboard
  Lock API exists (Chrome, Edge), so Ctrl+W, Ctrl+T, Ctrl+N, and Escape
  are the terminal's (Escape held leaves). The key display: `?keys` in
  the address shows each key's code, key, place, modifiers, repeat, and
  what the terminal made of it (`keyDescription`), for the author's
  check of a real keyboard. The harness's Chrome `Evaluate` now runs as
  a person's action (CDP's `userGesture`), for full screen and sound.
  Found: a headless Chrome refuses full screen ("not granted") whatever
  the page does, though Keyboard Lock is granted, so the browser test
  catches the button's request and full screen itself goes to the
  author's check. node tests (copy and paste off the Mac, `isMac`, the
  key display); `TestBrowserKeyboard` (the focus at the start and after
  a click, a held key's repeats sent and then ignored under DECARM's
  reset, a composed character as one Latin-1 byte, an insertion with a
  newline, the full screen request, the key display).
- Subtask 5, the on-screen keypad (`static/keypad.js`): the layout as
  data, `KEYPAD_KEYS` (a VT100's 18 keys on a 4 by 5 grid, the tall
  ENTER and the wide 0, each with EDT's function and GOLD function from
  `edthelp/keypad.hlp`'s diagram), `ARROW_KEYS` (the VT100's order),
  and `CONTROL_KEYS` (Ctrl/C, Y, T, Z, W, U, O, Escape, and the VT100's
  BACKSPACE, LINEFEED, Tab, and DELETE, which a laptop lacks or a
  browser keeps); `Keypad` builds them as buttons that never take the
  focus, act on `pointerdown` (as a key does), repeat when held (500 ms,
  then every 50 ms) unless DECARM is reset, and press once for a click
  with no pointer (a screen reader's). Docked at the right of the
  screen, 236 pixels, scrolling if the window is short; shown by the
  status bar's Keypad button, remembered in the settings; while DECKPAM
  is set the keys show EDT's names (the legend small, the function
  above a line, the GOLD function in amber below). The screen refits
  when it shows or hides. A key sends what the same key typed would
  (`typeKey`). `jstest/keypad.test.js` (every key a VT100 key, once;
  the grid filled without overlap; EDT's names; the arrows and the
  control keys); `TestBrowserKeypad` (the screen narrower and the line
  told, every key's bytes held to vtscreen's in numeric and
  application modes, EDT's names shown, the focus kept, a held key
  repeating and, under DECARM's reset, sending once, the keypad
  remembered across a reload). Screenshots looked at, both modes. The
  settings panel now changes only its own settings, so a font size
  chosen after the keypad was shown can't save the keypad's old state.
  Found writing it: a `\u` escape in any of the tools' input reaches the
  file as the character itself, a heredoc's too; the arrows' legends
  were caught by the ASCII check and written again.
- Subtask 6, size, resizing, and DECCOLM. The screen follows its area
  (the window less the status bar and the keypad) through a
  `ResizeObserver`, in CSS pixels, so the browser's zoom changes it too;
  a resize is sent once the area has held still 100 ms, and only a new
  size counts (the observer also calls once when it starts, and that
  call, a tenth of a second after the page loaded, undid a DECCOLM the
  test had made sooner). The screen first fits the area with the keypad
  shown if the settings show it (a check added to `TestBrowserKeypad`,
  which failed without the refit). DECCOLM: while the core's size
  differs from the area's (DECCOLM, or a RIS after one), the screen is
  scaled (`screenScale`) and the status bar says `132×24 (DECCOLM)`; no
  size is sent, since the host chose it; the area's next new size, or a
  font size, fits the window again and tells govax. The survey's one
  scale was refined: the width always fits (the author's answer to
  question 6), and the lines are scaled as much or less, so 132 columns
  in a narrow window are smaller characters, and 80 in a window sized
  for 132 are wider ones on the same lines, as a VT100's are, rather
  than 80 columns in the window's left part. The screen's element is as
  wide as its columns (`max-content`), or a row would clip 132 columns
  before the scale; the area takes the light background under DECSCNM.
  The text area's place follows the scale. `TestBrowserSize` (132
  columns and 80, each filling the area's width within a pixel, the
  host told no size, the status bar's note; RIS back to the window's
  size; DECCOLM then a window's resize, the window's size, and the host
  told). Screenshots looked at, both widths.
- Subtask 7, paste and copy (`static/paste.js`). `Paster` sends a
  paste's first 128 bytes at once and the rest 128 each 30 ms (about
  4,000 characters a second, well within the type-ahead buffer while a
  program is busy); a paste made during another goes after it; a key
  typed or a keypad key pressed during a paste ends it (`cancel`), and
  is sent at once. `pasteBytes`: a line's end (LF, CR LF, CR) is CR, Tab
  stays, and the other control characters, DEL, and C1 are dropped,
  since text copied from a web page can hide them and a hidden Ctrl/Y
  or ESC would act on the host as typed (govax's choice, unconfirmed:
  a VT100 has no paste). The page takes the `paste` event (the
  clipboard's text, the browser's own insertion cancelled), and the
  text area's insertions go the same way. Cmd+V (Ctrl+Shift+V off a
  Mac) gives the terminal the focus first if something else has it, so
  the paste comes to the terminal after text was selected. Copy is the
  browser's selection of the screen's rows, tidied by `copyText` (each
  line's trailing blanks, the screen's empty cells, dropped); the
  special graphics are copied as the Unicode the screen shows.
  `jstest/paste.test.js` (the bytes; the pace on a clock of the test's
  own; a second paste after the first; cancel; a copy's blanks);
  `TestBrowserPasteCopy` (1,000 bytes taking at least seven waits, the
  test hook's `pasting`; control characters dropped; Ctrl/C ending a
  20,000-byte paste; two rows selected and copied as two lines).
- Subtask 8, connection states. The server: `Server.Close` sets `down`
  and tells each connection in its dialog `{"state":"shutdown"}` with
  close code 1001 (`Line.goingAway`; the lines are found through
  `pendingLines`, kept from the upgrade to the dialog's end; a Close
  during an upgrade tells the line when it is attached); a session
  logged in is left alone, and its line, hung up by the system's
  shutdown after Close, tells its page the same (`Line.HangUp` reads the
  server's `down`), where before a shutdown looked like a logout and a
  waiting dialog was cut with no close frame (Phase 179's follow-up).
  `TestCloseServer` rewritten to hold both. The page: `connection.js`'s
  states gain `shutdown`, from the message or from close code 1001
  without one; anything else unannounced is `closed`, a connection lost
  (`isOver`). The status bar's words with what to do: "Logged out:
  press Return to log in", "Login refused: press Return to try again",
  "govax has shut down: press Return to connect again", "Connection
  lost: press Return to connect again". Then keys other than Return
  *(Phase 184: or Ctrl/C, Ctrl/Y, and Ctrl/Z, which begin VMS's dialog
  too; web180's K02 begins one with Ctrl/C)*,
  the keypad's, and pastes do nothing; Return (`reconnect`) ends any
  paste, resets the modes (`Terminal.softReset`: the core's, the page's
  alone, not a sequence: modes, scrolling region, rendition, character
  sets, saved cursor, LEDs, keeping the text, cursor, tab stops, and
  width), fits the window again if DECCOLM had changed the width, and
  opens a new connection, sending that Return once it is open so the
  login dialog begins. node tests of `softReset`; `TestBrowserReconnect`
  (a fake host given a recorded listener to cut connections, and a
  refusal to give: a logout in EDT's modes, its text kept and its modes
  reset; a lost connection; a refusal's text and words; a shutdown; and
  Return with the server gone, a connection lost); `TestBrowserLogin`
  logs in a second time after LOGOUT through VMS's dialog, on TTW.
  webline's doc.go: the states and close codes.
- Subtask 9, the whole in Safari, and loose ends. `static/bytelog.js`'s
  `ByteLog` keeps the test hook's bytes each way, dropping whole chunks
  from the front past 8 MiB; `received(from)` and `sent(from)` now give
  `{data, start, end}`, the offsets still counted from the session's
  first byte, so a test reading from an offset since dropped learns
  where its record begins (`jstest/bytelog.test.js`). `tools/look` has
  `CLICK "selector"` (the keypad's and settings' buttons in a session's
  screenshots); a session at a real govax with the keypad shown
  (`SHOW TERMINAL`'s width 85, the keypad's 236 pixels taken) and the
  settings open looked at. Every browser test run in Safari: browsertest's
  and webline's pass. Found: Safari's WebDriver takes only one
  expression, not statements, in `Evaluate` (a test's blur and mouseup
  written as a comma expression), and grants full screen to a script's
  click, which Chrome's headless browser refuses (the test's caught
  request now made out of full screen). One Safari run timed out in
  every test waiting for an animation frame, a window not being drawn,
  and passed whole when run again.
- Subtask 10, the documents. USERS-GUIDE.md's web server section: its
  "Not finished" note now "Still being tested"; the page (status bar,
  size and DECCOLM), the keyboard's table, the on-screen keypad, paste
  and copy, the settings, logging out and in again, and `?keys`, after
  the login dialog; `--webserver`'s row. webline's doc.go: the page's
  modules, each a line. The jstest README: the page's modules' node
  tests, and its example of a `\u` escape, which had reached it as the
  character itself. DEVIATIONS.md: Phase 182's keys entry (kept by the
  survey, with copy and paste off the Mac) and Phase 183's choices
  (DECCOLM's scale, paste's characters and pace, the cursor, the bell,
  the reset on reconnecting, the keypad's repeat and EDT's names,
  BREAK, the answerback). CLAUDE.md, PLAN.md, tools/README.md (look's
  CLICK), browsertest's doc (Evaluate in Chrome and Safari, the test
  hook's parts). Phase 179's `Server.Close` and Phase 182's `received`
  and plain page marked resolved where they were written.
- Subtask 11, the author's hands-on check, in Safari and Chrome on a
  Mac desktop (with a keypad) and a laptop: the keypad's keys through
  `?keys` (Clear and = as PF1 and PF2 included) and in EDT's keypad
  mode; the on-screen keypad on the laptop, its EDT names, a held key
  repeating, its control keys; resizing during EDT and SHOW TERMINAL
  after it; the font size; paste from another program (after a
  selection too), Ctrl/C ending a long one, and copy; real full screen
  (Keyboard Lock in Chrome); the bell's sound; sleep and wake, govax
  stopped, and Return to log in again; the look at several sizes.
  Everything behaved as expected, and the beep was liked. The phase is
  done.

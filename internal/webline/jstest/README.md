# The web terminal's VT100 core

govax's web server (`--multiuser --web`) gives a browser a page that is a
VT100 terminal. The heart of that page is the **core**: a model of a
VT100 with the advanced video option, written in plain JavaScript from
DEC's *VT100 User Guide* (EK-VT100-UG, chapter 3), in
`internal/webline/static/vt100/`. It takes the bytes the host sends and
keeps what a VT100 would show (characters, renditions, line sizes, the
cursor, the modes), answers the host's questions, and turns a key's name
into the bytes the key sends. It touches no web page, so node runs it in
tests. The page that draws it (`static/index.html`, `main.js`, and the
modules beside it, Phases 182 and 183) is tested in a real browser by
`browser_test.go`; the page's modules that touch no page are tested
here too: `keyboard.test.js` (a key event's decoding), `render.test.js`
(a line's runs and classes), `keypad.test.js` (the on-screen keypad's
table), `paste.test.js` (a paste's bytes and pace, a copy's text),
`settings.test.js` (the settings' checks), `scrollback.test.js` (the
lines kept when they scroll off the screen, the view's place, the
scroll bar's arithmetic), and `bytelog.test.js` (the test hook's
bounded record).

This directory holds its tests. (This README isn't beside the core
because everything under `static/` is served to browsers.)

The plan and the record are
`docs/planning/PHASE-179 - web terminal plan and server.md` (the
program) and `docs/planning/PHASE-181 - web emulator core.md` (the core).

## No build, no packages

The core is ES2020 modules, served to a browser exactly as written:
there is no npm, no `package.json`, no bundler, no transpiler, and no
code from any other terminal emulator. A browser loads `terminal.js`
with `<script type="module">`, and each file's `import ... from
"./name.js"` loads the next; node does the same with the same files.

For a reader new to JavaScript:

- **Modules.** `export` makes a name visible to files that import it;
  everything else in a file is private to it.
- **Classes.** `class Screen { ... }` defines a constructor
  (`constructor(...)`) and methods; `new Screen(80, 24)` makes one, and
  `this` inside a method is the object it was called on.
- **Types.** JavaScript checks no types itself. Each file starts with
  `// @ts-check`, and each function has a `/** ... */` JSDoc comment
  giving its parameters' and result's types (`@param {number} row`);
  an editor such as VS Code reads them and marks a mistake as you type,
  with no build step.
- **Strings as bytes.** The host's bytes arrive as a `Uint8Array` (a
  WebSocket's binary message). Tests write them as strings, one
  character per byte (`"\x1b[2J"` is ESC [ 2 J), and the keys' codes
  come back as such strings too.
- **ASCII only.** The files are plain ASCII: a character beyond it,
  such as table 3-9's line-drawing pieces, is written as a `\u` escape
  (`"\u2500"`, with its name in a comment). Go's `TestVT100CoreASCII`
  checks it.

## The files

| File | What it is |
|---|---|
| `parser.js` | The state machine that sorts bytes into characters, control characters, escape sequences, control sequences, and VT52 sequences, and hands each to a handler. It knows what a sequence looks like, not what it means. |
| `terminal.js` | `Terminal`: a Parser and a Screen, and the dispatch between them (the handler): what each control character and sequence does. Also the replies, the bells, the LEDs, the answerback, and `key`. |
| `screen.js` | `Screen`: the grid (a `Row` per line), the cursor and its pending wrap, the scrolling region, tab stops, modes, line sizes, and every operation on them. |
| `charsets.js` | The character sets SCS designates as G0 and G1, and table 3-9 as Unicode. |
| `reports.js` | The answers' texts: DA, DECID, DSR, CPR, DECREPTPARM, VT52's identify. |
| `keys.js` | `keyCode`: a key's name (RETURN, UP, PF1, KP7, CTRL/Z, FIND, ...) to its bytes in the present modes. |
| `picture.js` | `picture`: the screen drawn as text, in govax's `vtscreen` picture form; `state`: what the picture doesn't show. |

The core mirrors Go's `internal/vtscreen` (govax's own VT100 model, used
by terminal scripts) closely: `parser.js` and `terminal.js` are its
`parse.go`, `screen.js` its `screen.go`, and so on. Where the guide
leaves a point open, the two make the same choice; DEVIATIONS.md's
entry for Phase 181 lists them.

## Running the tests

With node 22 or later installed:

```sh
node --test internal/webline/jstest/*.test.js
```

or through Go, which runs the same tests and skips them, saying why,
where node is missing or too old (set `GOVAX_NODE` to a node elsewhere
than on `PATH`):

```sh
go test ./internal/webline -run 'TestVT100'
```

The tests use only node's own `node:test` and `node:assert`. Each file
tests one part: `parser.test.js`, `screen.test.js`, `modes.test.js`,
`charsets.test.js`, `reports.test.js`, `keys.test.js`,
`picture.test.js`, and `random.test.js` (seeded random input, checking
that the screen stays whole) for the core, and the page's modules'
tests named above. `helpers.js` is what they share. Every
expected screen is worked out by hand from the guide, never copied from
a run; most are the very cases of vtscreen's own tests, so both models
meet the same expectations.

## The cross-check

The two models check each other. Go's `TestVT100CrossCheck`
(`internal/webline/vt100_cross_test.go`) sends the same byte streams to
vtscreen and, through `crosscheck.js` here, to the core, and after each
step compares the picture, the hidden state, and the replies. The
streams are every terminal capture and ttprobe log in `testdata` (VMS's
and govax's real output, EDT's sessions among them),
`testdata/vt181`'s streams written for the sequences those sessions
never send, and 2,000 seeded random streams. `TestVT100CrossCheckKeys`
compares every key's code in every combination of the modes. A
difference is a bug in one model or the other: settle it from the
guide, and fix it where it lies.

## Adding a sequence

1. A case in `terminal.js`'s `esc`, `csi`, `lineDispatch`, or `vt52`,
   calling a `Screen` method that carries it out (adding the method if
   need be), with a comment naming the sequence.
2. A node test with a screen worked out by hand from the guide.
3. The same in vtscreen (`parse.go`, `screen.go`, a test in
   `screen_test.go`), so the cross-check still finds the two the same.
4. If no capture sends it, a stream in `testdata/vt181` that does, so
   the cross-check reaches it.
5. A point the guide leaves open logged as unconfirmed in the phase
   doc and DEVIATIONS.md.

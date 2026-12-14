# vt181: streams for the VT100 cross-check

Phase 181 (`docs/planning/PHASE-181 - web emulator core.md`, subtask 8)
holds the web terminal's JavaScript VT100 core
(`internal/webline/static/vt100/`) and govax's own model of a VT100
(`internal/vtscreen`) to each other: `internal/webline`'s
`TestVT100CrossCheck` sends the same bytes to both and compares their
screens, cursors, modes, hidden state, and replies after each step.

Most of its streams are the terminal captures and ttprobe logs elsewhere
in `testdata`, VMS's and govax's real output. These streams cover what
those sessions seldom or never send: ESC D and ESC E, SCS for G0, ESC #
(the line sizes and DECALN), ED 1 and EL 1, TBC and HTS, DECLL,
DECREQTPARM, DECTST and RIS, DECAWM reset, LNM, DECCOLM at the same
width, VT52 mode with every one of its sequences, CAN and SUB inside
sequences, the 8-bit controls, Latin-1, capped and empty parameters,
the forms a VT100 ignores, and windows resized in the middle of things.
They were written by hand, for coverage; nothing was run on VMS.

## The form

Each `NAME.stream` is in a terminal capture's form (`docs/SCRIPTING.md`,
"The capture"): a `:` line is output, written in the key notation
(`<ESC>`, `<CR>`, `<x9B>`, `<LT>` for "<", `<SP>` for a space at the
line's end), with no line end added; a `#` line ends a step, the two
models compared there, and says what the output before it did. A
`# SET SIZE columns rows` line resizes both screens, as a script's SET
SIZE does. Every stream starts on a screen of 80 by 24.

There are no expected screens: the two models check each other. Each
model's own tests (`internal/vtscreen/*_test.go`,
`internal/webline/jstest/*.test.js`) check screens worked by hand from
DEC's *VT100 User Guide*.

## The streams

- `erase.stream`: ED and EL with each parameter, at the corners, with
  renditions and doubled lines.
- `region.stream`: the scrolling region with IND, RI, NEL, LF, VT, FF;
  origin mode's positions and CPR; CUU and CUD at the margins; DECSTBM's
  refusals and defaults.
- `modes.stream`: DECAWM, DECSCNM, DECSCLM, DECARM, DECINLM, DECCKM,
  DECKPAM, LNM, unknown modes, DECCOLM.
- `lines.stream`: DECALN, DECDHL, DECDWL, DECSWL; writing, moving, and
  scrolling with doubled lines; 132 columns.
- `charsets.stream`: table 3-9 whole, the UK set, SO and SI, the
  alternate ROM sets, unknown sets, DECSC and DECRC with sets, RIS,
  Latin-1.
- `tabs.stream`: the power-up stops, HTS, TBC 0 and 3, tabs at 132
  columns, RIS's stops.
- `reports.stream`: DA, DECID, DSR, CPR, DECREQTPARM, DECLL, BEL, ENQ,
  DECTST, RIS.
- `vt52.stream`: VT52 mode's every sequence, ANSI sequences as text,
  ESC Y with a control inside, the 8-bit CSI, ESC < back to ANSI.
- `controls.stream`: controls inside sequences, ESC restarting, CAN and
  SUB, the C1 controls, the ignored forms, capped and empty parameters,
  BS at the margin.
- `resize.stream`: SET SIZE with a region, DECSC, a pending wrap, a
  doubled line, RIS after a resize, the smallest screens.

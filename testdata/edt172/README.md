# edt172 — EDT's milestone and the last probe

The scripts for `docs/planning/PHASE-172 - EDT milestone.md`: the EDT
program's milestone (that phase's Part A.5), and a probe of the rules
that the earlier probes left unconfirmed (its Part A.4).

| File | What it holds |
| ---- | ------------- |
| `edt172.script` | The milestone: S01 and S02 set up the terminal, the directory, and SORT.FOR, a FORTRAN source file of 44 lines with a form feed at line 26; K01 edits it in keypad mode at 24 × 80 with every keypad function, GOLD repeat counts, a select range cut and pasted, FIND and FNDNXT, SUBS, a key defined with Ctrl/K, a line mode command through GOLD COMMAND, and EXIT, taking a picture of the screen after each key or group of keys; L01 edits it again in line mode with every line mode command but HELP and CHANGE (whose text and screen the other probes hold) |
| `edt172s.script` | K01's keys at 132 × 50 and at 100 × 30, with `EXPECT SCREEN` and `EXPECT CURSOR` lines worked out by hand from Phase 169's scaling rules (its Decision 12). For govax only: the simh VAX's terminal is 80 × 24 |
| `edt172p.script` | The probe of the unconfirmed rules: one case for each group that Part A.4 lists |
| `edt172f.script` | F01, form feeds written to a /NOFORM terminal (at pages of 24 and 10, and under /FORM), which VMS's driver makes line feeds: added after the milestone's run showed it in L01's TYPE of PRINT's file. Not EDT's. `TestEDT172FormFeeds` runs it; its capture goes to `vax/edt172f.capture` |
| `vax/edt172p.capture`, `vax/edt172f.capture` | The probe's and the form feed probe's runs on the simh VAX, 2026-12-12. `edt172p.script` was started before its Ctrl/Z waits became `<LF>*`, so one wait (line 397) failed the same way |
| `vax/edt172.capture` | The milestone's run on the simh VAX (VMS 7.1, EDT V3.12), 2026-12-12. Its one failed wait, at line 367, is the script's: after Ctrl/Z VMS's `*` comes after a LF, not a CR; the script now waits for `<LF>*` |

The captures go in `vax/` once the author has run the scripts on the
simh VAX: `edt172.capture`, `edt172p.capture`, and `edt172f.capture`.

## Running it

From the repository root, with the simh VAX's `.ini`:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt172.out testdata/edt172/edt172.script
govax script --command "vax <your simh .ini>" \
    --output edt172p.out testdata/edt172/edt172p.script
```

At each INTERACT, boot VMS (or find it at DCL), log in as SYSTEM, and
press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt172/vax/` as `edt172.capture` and `edt172p.capture`. Git
ignores `*.out`. Each script makes its own files in
`SYS$SYSDEVICE:[EDT172]`, emptying the directory first, so either may
run first.

Keypad mode has no prompt to wait for, so each key or group of keys is
followed by `WAIT QUIET 1` and a `SCREEN`. No script types Ctrl/E,
simh's WRU character (it stopped `edt170c.script`).

## The oracles

- `internal/multitest`'s `TestEDT172Milestone` types `edt172.script`
  at govax's driven console, each key when the terminal reads, and
  checks the files the two sessions leave against their contents
  worked out by hand. With `vax/edt172.capture` present, it holds K01
  to VMS by its pictures (the HELP key's diagram masked, its text being
  govax's own) and S01, S02, and L01 by their text.
- `TestEDT172Sizes` runs `edt172s.script` at govax, the script's
  `EXPECT` lines being the oracle.
- `TestEDT172Probe` runs `edt172p.script` at govax; with
  `vax/edt172p.capture` present, it holds each case to VMS by its text,
  or by its pictures for the cases on the screen.

# The Phase 211 MACRO fixtures: encodings and messages no fixture had

These fixtures are subtask 10 of `docs/planning/PHASE-211 - deviations
round.md`. `docs/DEVIATIONS.md` lists a handful of choices that govax's
MACRO made by analogy, because no object or listing from VMS's MACRO
showed the rule. Each fixture here is a small MACRO-32 source that asks
one of them. VMS 7.1's MACRO assembles it on the author's simh VAX, and
its object, its listing, and the object's ANALYZE/OBJECT report come
back.

No fixture calls a system macro, so no listing shows text from VMS's
macro library. The one macro that is expanded, fixture H's `TEXT`, is
defined in the fixture.

| File | What it holds |
| ---- | ------------- |
| `mar211.probe` | The probe: its script, the files it sends (MAR211.COM and the ten sources), the files it brings back (`*.OBJ`, `*.LIS`, `*.ANL`), its capture |
| `mar211.script` | The cases: S00 sets up, then a case for each fixture, then Z99 |
| `mar211.com` | The VMS side. `@MAR211` sets the terminal's width and defines `ST`; `@MAR211 letter` assembles one fixture with a listing, shows MACRO's status, and writes the object's ANALYZE/OBJECT report |
| `ma211a.mar` to `ma211j.mar` | The fixtures |
| `vax/mar211.capture` | VMS's session, the capture `govax probe` writes |
| `vax/ma211*.obj`, `.lis`, `.anl` | VMS's objects, listings, and reports, brought back from the exchange volume |

## What the fixtures ask

Each row names the DEVIATIONS.md entry whose question it is.

| Fixture | Question | Entry |
| ------- | -------- | ----- |
| A | A displacement-mode operand whose displacement is an external symbol, in byte, word, and longword size. The word form is on record (`TIR$C_STO_SW`); is the byte form `TIR$C_STO_SB`? | [Phase 27] Object encoding choices |
| B | An expression that the linker finishes, with an operation on two constants inside it (`EXT1+<2*3>`). Does MACRO store 6, or leave 2, 3, and the multiplication to the linker? | [Phase 27] Object encoding choices |
| C | A constant in such an expression whose value is negative as a longword (`EXT1+^XFFFFFFFC`). Which stack command: a signed short form, or the longword? The values step over each form's range, positive and negative. | [Phase 27] Object encoding choices |
| D | The location counter set backward (`. = . - 8`, `. = label`). Forward is on record; is backward the same command with a negative count? | [Phase 27] Object encoding choices |
| E | A `.PSECT` with no name before anything else. Which program sections does the object declare, and in which order? | [Phase 27] Object encoding choices |
| F | A `.PSECT` with the ABS attribute first, used as a layout, and returned to later. How are its labels recorded, and does the location go on from where it was? | [Phase 27] Object encoding choices |
| G | Local labels that a block uses and never defines. On which line does MACRO list each error: the line that uses the label, or the line that ends the block? Is a label used twice reported twice? | [Phase 27] Smaller MACRO simplifications |
| H | A macro argument in angle brackets with a semicolon in it (`<E;F>`). Part of the argument, or the start of a comment? | [Phase 28] Macro facility and librarian |
| I | The messages of `.PRINT`, `.WARN`, and `.ERROR`, with and without an expression, at the terminal and in the listing, and MACRO's final status. | [Phase 28] Macro facility and librarian |
| J | Bytes stored twice, the location counter set back between the stores, a constant crossed with a value that the linker supplies. Does the object hold both stores, or only the last? | [Phase 28] Macro facility and librarian |

Fixtures G and I are meant to assemble with errors. Fixture H may: if
MACRO takes the semicolon as a comment, the bracket stays open.
Fixtures A, B, C, and J name an external symbol, `EXT1`, that nothing
defines; they are assembled and never linked.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[MAR211]`, gets the objects,
  the listings, and the reports.
- The process's symbol `ST` and its terminal's width, 132, until it
  logs out.

Nothing on the system disk changes, and no privileges are needed but
SYSTEM's, for the mount and the system logical name `PROBE_DIR`. No
program is run: the probe assembles and analyzes.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/mar211

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back the thirty files into `vax/`;
the session is `vax/mar211.capture`. `govax probe --check
testdata/mar211` loads it all without running anything. Through the
built-in `manual` connection, you start and leave VMS yourself, as
`testdata/exit175/README.md` describes.

The run takes about two minutes. It is one of three that Phase 211
asks for at one sitting, with `testdata/svc211` and `testdata/dcl211`.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax (build 1.3-1931) through a test in multitest:
every case passed, and all thirty files came back. What govax did, to
compare with VMS's answers:

- **A to F, H, and J** assembled with `%X10000001`. In H, govax took
  the semicolon as part of the argument: `<E;F>` expanded to `.ASCII
  /E;F/`. DEVIATIONS.md's entry says that it ends the statement, which
  is no longer so.
- **G**: four `%MACRO-E-UNDEFSYM` messages, each on the line that ends
  the block: two on `SECOND:` (for `10$` and `20$`, `10$` once), one on
  the `.PSECT`, one on `.END`. MACRO's status was `%X10000002`.
- **I**: `.PRINT` showed its expression's value and the comment's text;
  `.WARN` and `.ERROR` showed `%MACRO-W-GENWRN, Generated WARNING:` and
  `%MACRO-E-GENERR, Generated ERROR:` with the same. MACRO's status was
  `%X10000002`.
- **ANALYZE/OBJECT** reported 0 errors for every object.

## The oracle

To be written once VMS's files are here (subtask 13): a test in
`internal/asm` that assembles each fixture and compares govax's object
with `vax/ma211*.obj`, record for record, and its listing's error lines
with VMS's.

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

## What VMS answered (2026-12-28)

The author ran the probe on the simh VAX (VMS 7.1, VAX MACRO V5.4-3).
Every case passed and all thirty files are in `vax/`.

| Fixture | VMS's answer | govax before the run |
| ------- | ------------ | -------------------- |
| A | A byte displacement left to the linker is `STO_SB` | The same |
| B | Constants in an expression left to the linker aren't folded | The same |
| C | A negative constant is stacked by the signed short forms | The same |
| D | `. =` backward is a negative `CTL_AUGRB` | The same |
| E | After an unnamed `.PSECT` first, the location is set in `. BLANK .` twice and never in `.  ABS  .`. The listing shows the directive with the location alone, `0000`, where a later `.PSECT` shows the psect's location as a longword | The location was set in `.  ABS  .` and then once in `. BLANK .`; the listing showed `00000000` |
| F | A module whose last `.PSECT` names an absolute psect has no closing traceback record: no psect records, no module end | The record was written |
| G | `%MACRO-E-UNDEFSYM` on each line that uses the label, once for each use: five errors, `10$` at both its lines. The object stacks the label by `STA_GBL` under a six-byte name that isn't text (the block's number as a longword, the label's as a word) and stores a branch displacement. The listing shows the field as if the label's value were its number: `06'` for `BRB 10$` at location 2 | Four errors, each on the statement that ended the block |
| H | The semicolon inside `<...>` is part of the argument | The same |
| I | `Generated WARNING:` and `Generated ERROR:`, the expression's value in decimal when it isn't zero, a blank, and the comment's text. The blank follows the value even with no comment: `Generated WARNING: 5 ` | The same but for that blank |
| J | A field stored twice is written as each store left it | The same |

Two more answers came from the terminal. With a listing, VMS's MACRO
still ended what it showed there with the summary ("There were 5
errors, ...", the lines, and the command line), which govax showed only
without a listing. An earlier probe's log, written by
`@ERR113/OUTPUT=file`, has no summary after `MACRO/LIST`
(`testdata/err113`), so govax shows the summary at the terminal, and in
a file that takes the output only when no listing holds it. Whether
VMS sends it to SYS$ERROR alone isn't confirmed. VMS's ANALYZE/OBJECT
reported 0 errors for G's object, as govax's does for its own.

govax matches VMS in every one of these now.

## The oracle

- `internal/asm`'s `TestMar211Objects` assembles each fixture and holds
  govax's object to `vax/ma211*.obj`, record for record. G and I
  assemble with errors; their objects are compared all the same.
- `internal/asm`'s `TestMar211Listings` holds govax's listing of each
  fixture to `vax/ma211*.lis`, line for line, as `TestFixtureListings`
  does for the older fixtures.
- `internal/multitest`'s `TestMar211Oracle` runs the probe itself at
  govax and holds each fixture's case to `vax/mar211.capture`: the
  lines that MACRO shows at the terminal, their messages, the summary,
  and each status.

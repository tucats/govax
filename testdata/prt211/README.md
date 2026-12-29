# The Phase 211 printer probe

This probe is subtask 18a of `docs/planning/PHASE-211 - deviations
round.md`. It asks VMS 7.1, on the author's simh VAX, one question: how
does the print symbiont fill the Qualifiers lines of a trailer page?

`testdata/prt161` printed one trailer page on a form of 60 columns, its
case P63, and VMS's page differs from govax's there. The entry is in
`docs/DEVIATIONS.md`, [Phase 161], "The symbiont is Go". VMS wrote:

    QUALIFIERS: /FEED /FLAG /FORM=PRT161_F /LENGTH=20  /LIBRARY=
                SYS$LIBRARY:SYSDEVCTL.TLB /MARGIN=(TOP=1,BOTTOM=
                2,LEFT=3,RIGHT=4) /TRAILER /WIDTH=60 /WRAP

Two of its lines are the form's full 60 columns, two words are broken
after an equals sign, and two blanks stand before `/LIBRARY=`. On forms
of 132 columns the same symbiont broke its lines between words, and it
moved `/WIDTH=132` to a second line when the first would have been
exactly 132 columns. One page can't tell which rule makes both. This
probe prints seventy more, with the text a column longer from one to
the next.

| File | What it holds |
| ---- | ------------- |
| `prt211.probe` | The probe: its script, the procedure it sends, the printer's host file, its capture |
| `prt211.script` | The cases, in the script language: one line a case |
| `prt211.com` | The VMS side, in three sections: `SETUP`, `CASE`, and `END` |
| `vax/prt211.capture` | VMS's session, the capture `govax probe` writes |
| `vax/prt211.lpt` | Every byte that VMS sent the printer |

## How a case works

`@PRT211 CASE id name kind width job` defines a form, prints on it, and
deletes it:

1. `DEFINE/FORM name n/STOCK=DEFAULT/WIDTH=width`. Kind `M` adds
   `/LENGTH=20/MARGIN=(TOP=1,BOTTOM=2,LEFT=3,RIGHT=4)/WRAP`, which is
   P63's form; kind `D` adds nothing.
2. A marker job: one line, `#### CASE id`, with no flag page, trailer
   page, or form feed. The procedure waits until the queue is empty.
3. `PRINT/FORM=name` of `PRT211S.TXT`, three short lines. Job `T` is
   `/TRAILER`, `FT` is `/FLAG/TRAILER`, and `L` is
   `/BURST/FLAG/TRAILER/HEADER/SPACE`. The procedure waits again.
4. `DELETE/FORM name`.

So `vax/prt211.lpt` divides at each `#### CASE` line, and the bytes
between two markers are one case's pages. The terminal shows each
case's form and its PRINT's status.

Every form has the stock DEFAULT, so the queue prints the job with the
form DEFAULT mounted. SETUP checks that with one job, C00. If that job
waits instead, the procedure deletes it, and every case then stops the
queue, mounts its form, and starts the queue again.

## What the cases ask

A form's name is in the Qualifiers text, so a name one character longer
moves every break one column.

| Cases | Form | Job | Question |
| ----- | ---- | --- | -------- |
| S00 | | | The starting point: the printer, the queue, the file's attributes, and C00, the stock check, which is a trailer page at 80 columns too |
| N01 to N12 | 60 columns, kind M, names of 5 to 16 characters | FT | P63's form. N04's name has the length of P63's, so its page should be P63's. Where do the breaks go as the text grows? When does a word break, and when do two blanks appear? |
| M01 to M12 | 60 columns, kind D, names of 5 to 16 characters | T | The same with no left or right margin: do the margins matter? |
| E01 to E12 | 80 columns, kind M, names of 5 to 16 characters | FT | The same form at 80 columns |
| W01 to W24 | Kind D, at 40, 45, 50, 55, 59, 60, 61, 65, 70, 75, 80, 90, 100, 110, 120, 124 to 132 columns | T | One text of 126 or 127 columns at every width: is the limit the form's width, or one less? Where does breaking inside a word stop? |
| B01 to B05 | 132 columns, kind D, names of 5 to 9 characters | FT | The text at 130 to 134 columns. B03 is the case that the first probe saw: 132 columns, and `/WIDTH=132` moved |
| L01 to L05 | Kind M, at 40, 60, 80, 100, and 132 columns | L | A long list of qualifiers |
| Z99 | | | What is left: the queue's jobs and the forms |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[PRT211]`, gets the procedure,
  `PRT211S.TXT`, and the marker's file.
- **simh's line printer is attached to the run's own file.** The
  connection's PRINTER_LOAD types `ATTACH LPT file` at `sim>`, and
  PRINTER_UNLOAD types `DETACH LPT`. A file that your configuration
  attaches to LPT is detached. Nothing reaches a real printer.
- A printer queue, `PRT211_Q`, on LPA0:, from SETUP to END, which
  deletes it with any job left. SETUP makes it only if no other started
  queue is on LPA0:. Otherwise it says so, and no case prints.
- Seventy-one forms, numbers 2110 to 2180, each from its case's start
  to its end. Every name begins `P211`. END deletes any form of that
  beginning that a failed case left.
- 142 print jobs, two a case, each a page or two. They take entry
  numbers.
- Four global symbols, `PRT211_OK`, `PRT211_N`, `PRT211_REMOUNT`, and
  `PRT211_LATE`, until END deletes them.

Nothing on the system disk changes but the queue manager's database,
which is as it was afterwards. The queue manager must be running; S00
shows its state.

## Running it

**Before the run:**

- VMS must have a line printer, LPA0:. simh's VAX has one unless its
  configuration disables it; `SHOW DEVICE LP` at VMS shows it. If there
  is none, add `set lpt enabled` to simh's configuration file, before
  the boot.
- The connection must define PRINTER_LOAD and PRINTER_UNLOAD. The
  built-in `simh` connection does. Your own copy, in your profile
  root's `connections` directory, has them since this phase; the file
  it was is beside it as `simh.connection.pre211`.

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/prt211

govax asks SYSTEM's password, builds the exchange volume and the empty
printer file, boots, attaches the file to the printer, runs the cases,
detaches the file, shuts down, and brings back the session as
`vax/prt211.capture` and the pages as `vax/prt211.lpt`. `govax probe
--check testdata/prt211` loads it all without running anything.

The run takes about fifteen minutes: seventy-two cases, each two small
print jobs. It is one of four that Phase 211 asks for at its second
sitting, with `testdata/fil211`, `testdata/dcl211b`, and
`testdata/tty211`.

If `vax/prt211.lpt` comes back empty, the printer wasn't attached: look
in the capture for what simh said at `ATTACH LPT`.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax through `TestPrt211Oracle`: all seventy-two
cases passed, in two and a half minutes. C00's job printed, so no case
mounted a form. govax's printers print through a host command, so the
dry run has no printer file; the govax connection's PRINTER_LOAD only
notes that.

## The oracles

`internal/multitest`'s `TestPrt211Oracle` runs the probe at a
single-user govax with its queue manager started, for the terminal's
side: the forms as SHOW QUEUE/FORM shows them and each PRINT's status.
Until `vax/prt211.capture` is here it only checks that every case runs,
and skips.

The pages are `internal/symbiont`'s to hold: a test there prints each
case's job on its form and compares the trailer page with the case's
bytes in `vax/prt211.lpt`. It is written when the file is here, since
the rule it holds govax to is what the file shows (subtask 18b).

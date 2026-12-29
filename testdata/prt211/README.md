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

## The run at the VAX (2026-12-29)

All seventy-two cases passed at the simh VAX, VMS 7.1, and the printer
file came back with every job. C00's job printed, so no case mounted a
form.

**The fill rule.** The symbiont fills the Qualifiers lines, the file's
paragraph, and the job's paragraph alike. The text and the width
differ: a paragraph has the form's width, and the Qualifiers text the
columns after its label, twelve less.

1. Break the text at its blanks, with every line shorter than the
   width: one column less at most, the last line too. Where the next
   width columns hold no blank, the line is those columns.
2. Count the lines that the text's length needs at the full width. If
   step 1 made more, the text is cut every width columns in place of
   it, in the middle of a word or not.

The Qualifiers text has one more rule. The qualifiers that fit in the
first line's columns but two are followed by two blanks, and the rest
by one each. Those two blanks are P63's.

A model of the rule gave every one of the 272 paragraphs in the file.
It explains what the first probe saw: at 132 columns the text broke at
blanks, and `/WIDTH=132` moved because a line may not fill the width.
At 60 columns the same break made a fourth line where three hold the
text, so the text was cut every 48 columns.

**What else the pages showed.** The cases printed on forms of 40 to 132
columns and of 20 and 66 lines, and govax had seen pages only at 60 and
132 columns.

- **A page's length.** A page is the fewest of the form's pages that
  hold its fixed parts: the borders, the paragraphs, a flag page's user
  name, a trailer page's "END OF FILE". The block letters and the
  Qualifiers lines are added while there is room. A 20-line form has 17
  lines to a page, and each flag and trailer page is two of them. Its
  trailer page has the user's name and no Qualifiers lines at 80
  columns, and the Qualifiers lines and no name at 60. At 100 columns
  three lines are free under the user's name and the Qualifiers lines
  are two, and VMS left them out: they need a blank line above them and
  one below.
- **A short flag page.** Where the double-size name and type don't
  fit, the file's name is in letters of the ordinary size, as a trailer
  page has it, if nine lines are free. At 80 columns only the second
  flag page of a burst page has it, with its one more line, and the
  file's paragraph follows it with no blank line between.
- **The file's name on a trailer page.** `PRT211S.TXT;1` whole from 90
  columns, where it fits; `PRT211S` from 59 to 80; `PRT211` at 45, 50,
  and 55; `PRT2` at 40.
- **"END OF FILE".** Only at 132 columns. From 40 to 131 it is "EOF",
  though the long text fits from 105. The border's pieces beside it are
  cut to the columns left: eight and nine of the ten letters at 40.
- **The border's middle line.** The banner is written over the middle
  of the border's line, two blanks on either side. At 80 columns the
  ten letters stand beside the blanks, and at 60 the line is the banner
  and its blanks. At 59 the banner has no blanks. At 55 it has lost its
  last character. At 50 and less the line has a shorter banner, "DEC"
  for "Digital Equipment Corporation".
- **The burst page's bars.** Two, four, six, nine, and twelve
  "OpenVMS"s at 40, 60, 80, 100, and 132 columns.
- **The /HEADER line.** The time is the file's revision time. It has
  as many blanks before it as after it, between the name and the page's
  number, which is the line's last ten columns. At 53 columns the line
  has no time, and at 33 the name has lost its device.

**What the terminal showed.**

- **A job's form becomes the queue's mounted form.** Every case's
  DELETE/FORM was refused, `%DELETE-E-NOTDELETED` and
  `-JBC-E-REFERENCED`, and Z99's SHOW QUEUE/FULL said "mounted form
  P211L132 (stock=DEFAULT)". The queue had DEFAULT mounted, and each
  job's form had DEFAULT's stock. So all seventy-one forms were still
  there at Z99, and END deleted them with the queue.
- **The queue displays wrap at the terminal's width.** This run's
  terminal had 80 columns, and `testdata/prt161`'s had 132. SHOW
  QUEUE/FORM/FULL put `/WRAP` on a second line, indented four. A first
  line of 80 columns ended at its last character, and one of 79 kept
  the blank after it. A form's title of 32 characters had a line of its
  own. SHOW QUEUE/FULL's first line broke before " (stock=DEFAULT)".

govax does all of this now. What the run leaves unconfirmed is in
`docs/DEVIATIONS.md`, [Phase 161]: the count that a longer file name is
cut to, the double-size name on a flag page of less than 132 columns,
where the shorter banner begins, and a page's length on forms of other
lengths.

## The oracles

`internal/multitest`'s `TestPrt211Oracle` runs the probe at a
single-user govax with its queue manager started, for the terminal's
side: the forms as SHOW QUEUE/FORM shows them, each PRINT's status, and
each DELETE/FORM's refusal. It leaves out the node's name and
"Lowercase" among the queue's attributes, which govax's LPA0: has and
the simulator's printer has not. No case is listed as differing.

The pages are `internal/symbiont`'s to hold. `TestSymbiontPrt211`
prints each case's job on its form and compares every byte with the
case's bytes in `vax/prt211.lpt`, the digits of the jobs' times masked.
`GOVAX_PRT211_PAGES=DIR` leaves each case's two streams in a directory,
`ID.vms` and `ID.govax`, to read side by side.

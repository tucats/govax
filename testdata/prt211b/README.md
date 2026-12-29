# The second Phase 211 printer probe

This probe belongs to the third sitting of `docs/planning/PHASE-211 -
deviations round.md`. `testdata/prt211` printed pages on forms of 40 to
132 columns, and govax's symbiont now writes every one of them byte for
byte. Those pages set rules that they don't pin down: a rule fits the
widths that the probe printed, and another rule would fit them too.
`docs/DEVIATIONS.md`, [Phase 161], lists each as unconfirmed. This
probe prints the pages that tell the rules apart.

| File | What it holds |
| ---- | ------------- |
| `prt211b.probe` | The probe: its script, the procedure it sends, the printer's host file, its capture |
| `prt211b.script` | The cases, in the script language: one line a case |
| `prt211b.com` | The VMS side, in three sections: `SETUP`, `CASE`, and `END` |
| `vax/prt211b.capture` | VMS's session, the capture `govax probe` writes |
| `vax/prt211b.lpt` | Every byte that VMS sent the printer |

## How a case works

`@PRT211B CASE id width length job file` defines a form and prints on
it:

1. `DEFINE/FORM P211id n/STOCK=DEFAULT/WIDTH=width/LENGTH=length`. The
   form keeps the default margins, so a page has six lines fewer than
   the form's length.
2. The file, if it isn't there yet: three short lines.
3. A marker job: one line, `#### CASE id`, with no flag page, trailer
   page, or form feed. The procedure waits until the queue is empty.
4. `PRINT/FORM=P211id` of the file. Job `T` is `/TRAILER`, `FT` is
   `/FLAG/TRAILER`, and `L` is `/BURST/FLAG/TRAILER/HEADER/SPACE`. Jobs
   `J` and `JB` have no qualifier: the procedure stops the queue, sets
   it `/SEPARATE=(FLAG,TRAILER)` or `/SEPARATE=(BURST,TRAILER)`, starts
   it, and shows it, so the job has the job's own pages. The procedure
   waits again, and takes the separation pages off the queue.

So `vax/prt211b.lpt` divides at each `#### CASE` line, and the bytes
between two markers are one case's pages. The terminal shows each
case's form and its PRINT's status.

A case doesn't delete its form. VMS 7.1 mounts a job's form on the
queue when the job starts (`testdata/prt211`), and DELETE/FORM refuses a
mounted form. END deletes the queue first and then every form.

## What the cases ask

| Cases | Form | Job | Question |
| ----- | ---- | --- | -------- |
| S00 | | | The starting point: the printer and the queue |
| T01 to T34 | 66 lines, at 34 widths from 40 to 132 columns | T | A file name of 26 characters, `ABCDEFGHIJKLMNOPQRSTUVWXYZ.TXT`: how many of its characters does a trailer page show at each width? govax shows `2 * (width / 14)`, which fits the five widths that `prt211` printed. The widths stand on either side of each step of that rule, and where a rule of seven columns a character would differ. Every column from 50 to 60 is here for the border's middle line too: where the shorter banner begins, between 51 and 54 columns, and how the blanks beside the banner go, between 56 and 60 |
| G01 to G04 | 66 lines, at 98, 102, 103, and 104 columns | T | `ABCDEFGHI.TXT;1`, 15 characters, is 103 columns in block letters. Is it whole from 103, and cut to the name below? |
| F01 to F13 | 66 lines, at 40 to 132 columns | FT | A flag page on a full-length form narrower than 132 columns, where the double-size name and type don't fit: what does it show in their place? Names of 9, 10, and 26 characters, with the widths at which a name of 9 begins to fit |
| P01 to P14 | 16, 18, 20, 30, 36, 46, and 56 lines, at 80 and 132 columns | FT | A page of 10 to 50 lines: how many of the form's pages does each flag and trailer page take, and what is left out? `prt211` printed pages of 17 and 60 lines only |
| P15, P16 | 30 and 46 lines, at 132 columns | L | The same for a burst page |
| B01 to B20 | 66 lines, at 20 widths from 43 to 126 columns | L | The burst page's bars: `(width - 18) / 9` "OpenVMS"s or `(width - 19) / 9`? They differ at each multiple of nine: 45, 54, 63, 72, 81, 90, 99, 108, 117, and 126. The same jobs have a `/HEADER` line at each width: where does the time go, and when is it left out? |
| H01 to H04 | 66 lines, at 45, 60, 80, and 132 columns | L | A `/HEADER` line whose file name is too long for it, with and without its device |
| J01 to J07 | 66 lines, at 40 to 132 columns | J | The job's flag and trailer pages: "END OF JOB" or a shorter text, and what fits at each width |
| J08, J09 | 26 lines, at 80 and 132 columns | J | The job's pages on a short form |
| J10, J11 | 66 lines, at 60 and 132 columns | JB | The job's burst page |
| C01, C02 | 66 lines, 132 columns | FT | The block letters that no probe has printed: `U$V_W-Z.CGH` and `Q0123456789.TXT`. The T cases' pages at 126 and 132 columns show C, G, H, and Q at ordinary size |
| Z99 | | | What is left: the queue's jobs and the forms. Then `SHOW QUEUE/FULL/ALL/OUTPUT=file` and the file typed: does a display that goes to a file wrap at the terminal's 80 columns? |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[PRT211B]`, gets the
  procedure, the six files that the cases print, the marker's file, and
  Z99's listing.
- **simh's line printer is attached to the run's own file.** The
  connection's PRINTER_LOAD types `ATTACH LPT file` at `sim>`, and
  PRINTER_UNLOAD types `DETACH LPT`. A file that your configuration
  attaches to LPT is detached. Nothing reaches a real printer.
- A printer queue, `PRT211_Q`, on LPA0:, from SETUP to END, which
  deletes it with any job left. SETUP makes it only if no other started
  queue is on LPA0:. Otherwise it says so, and no case prints.
- 104 forms, numbers 2201 to 2304, each from its case to END. Every
  name begins `P211`. SETUP and END delete every form of that
  beginning.
- 208 print jobs, two a case, each a page or two. They take entry
  numbers.
- Three global symbols, `PRT211_OK`, `PRT211_N`, and `PRT211_LATE`,
  until END deletes them.

Nothing on the system disk changes but the queue manager's database,
which is as it was afterwards. The queue manager must be running; S00
shows its state.

## Running it

The run needs what `testdata/prt211`'s needed, and that run worked:
VMS's LPA0:, and a connection that defines PRINTER_LOAD and
PRINTER_UNLOAD. From the repository root, through your simh
connection:

    go run ./cmd/govax probe --connection simh testdata/prt211b

govax asks SYSTEM's password, builds the exchange volume and the empty
printer file, boots, attaches the file to the printer, runs the cases,
detaches the file, shuts down, and brings back the session as
`vax/prt211b.capture` and the pages as `vax/prt211b.lpt`. `govax probe
--check testdata/prt211b` loads it all without running anything.

The run takes about twenty-five minutes: 106 cases, each two small
print jobs. It is one of three that Phase 211 asks for at its third
sitting, with `testdata/fil211b` and `testdata/pwd211`.

If a run stops partway, `@PRT211B END` in `[PRT211B]` puts everything
away, and so does the next run's SETUP. If the exchange volume is gone,
these do the same by hand:

    $ STOP/QUEUE/RESET PRT211_Q
    $ DELETE/QUEUE PRT211_Q
    $ SHOW QUEUE/FORM P211*
    $ DELETE/FORM name

## The dry run at govax (2026-12-29, before the VAX run)

The probe ran at govax through `TestPrt211bOracle`: all 106 cases
passed, in three and a half minutes. govax's printers print through a
host command, so the dry run has no printer file; the govax
connection's PRINTER_LOAD only notes that.

The dry run found one gap. govax's SHOW QUEUE had no `/OUTPUT`, which
Z99 uses. It has `/OUTPUT[=file]` and `/NOOUTPUT` now, and its file's
lines wrap at 132 columns, which is the answer that Z99 asks VMS for.

## The run at the VAX (2026-12-29)

All 106 cases passed, on VMS 7.1 under simh. The terminal's side
matches govax in every case. The pages differed in 48 of the 104 jobs,
and govax's symbiont follows VMS in each now but one. The answers, by
the table's questions:

| Cases | VMS 7.1's answer |
| ----- | ---------------- |
| T01 to T34 | The trailer page shows `2 * (width / 14)` characters of the name at all 34 widths, as govax did. The shorter banner is for 51 columns and less. From 52 to 55 columns the full banner is cut, at 56 it is whole with no blanks, and the blanks beside it come one at a time: after it at 57, on both sides at 58 |
| G01 to G04 | The name, type, and version are one row wherever the count holds the name with its type: at 98 and 102 columns too, where the row's 103 columns are cut at the form's right edge |
| F01 to F13 | The flag page has the name, type, and version in one row of ordinary letters where the form is wide enough for the whole row (120 columns for `ABCDEFGHIJ.TXT;1`). Otherwise it has the name in one row and `.TXT;1` in the next, one blank line between. A name too wide for the form begins at the left edge and is cut at the right one, through a letter if the edge falls there: 26 letters show eleven and part of the twelfth at 80 columns |
| P01 to P16 | A separation page is a whole number of the form's pages less six lines, and never less than 34 lines: forms of 16 and 18 lines have pages of 42 and 48 lines, which are three of the form's pages, and forms of 30 and 36 lines have two. With the lines that are left between the user's name and the paragraphs, a flag page at 80 columns has nothing of the file's name (8 lines), one row (14 and 16 lines), two rows (22 to 36 lines), or three, the name, `.TXT`, and `;1` (40 lines). At 132 columns it has the one row with all three, or the double-size name and type on a form of 36 lines, whose page is 66 lines |
| B01 to B20 | The bars are `(width - 18) / 9` "OpenVMS"s at every multiple of nine. The `/HEADER` line's time needs two blanks on either side: it is there from 66 columns and not at 64, for a name of 35 characters |
| H01 to H04 | A name that would reach the page's number is written without its device, and one that would reach it even so without its directory: `ABCDEFGHIJKLMNOPQRSTUVWXYZ.TXT;1` at 45 columns. The name without its device was used at 45 columns for a name that would have touched the number |
| J01 to J07 | "END OF JOB" at 120 columns and more, "EOJ" at 100 and less. The flag page's user name is in ordinary letters at 60 and 40 columns, and the job's number is `184` alone at 40. The trailer page has `JOB 190` beside the operator's box at 100 columns, `188` alone beside it at 80, and the box alone at 60 and 40 |
| J08, J09 | The flag page has no job number: its seven rows would fit in the nine and ten free lines, and VMS left it out. J09's trailer page has the box and no number. J08's has neither above the paragraph, and VMS wrote the number over the paragraph and the border |
| J10, J11 | The burst page is the flag page twice, as a file's is |
| C01, C02 | C, G, and U weren't as VMS draws them, and are corrected. H, Q, V, W, Z, the digits, and `.`, `;`, `_`, `-`, and `$` were right |
| Z99 | The file's lines are longer than 80 columns: a display that goes to a file doesn't wrap at the terminal's width |

One paragraph showed a rule that no case asked for. T10's file
paragraph, at 54 columns, has `TXT;1(13,1,0)` with no blank between,
and two blanks after `IS A 1`. The symbiont first breaks a paragraph at
its blanks, and a line there doesn't begin with a blank: the line after
the file's name, which was cut at 54 columns, was moved left over the
blank that began it. When the breaking took too many lines, the text
was cut every 54 columns as that had left it.

## The oracles

`TestPrt211bOracle` (`internal/multitest`) holds govax to the terminal's
side of the capture, with no case listed as differing. Z99's listing is
typed at a terminal of 80 columns, which wraps its lines, so the oracle
joins each wrapped line before it compares.

The pages are the symbiont's own test's, as `prt211`'s are:
`internal/symbiont`'s `TestSymbiontPrt211b` prints each case's job and
compares the bytes with `vax/prt211b.lpt`'s. One case is listed as
differing, J08: govax leaves out the job's number that VMS wrote over
the trailer page's paragraph, which looks to be a defect of VMS's
symbiont. The test holds J08's pages to VMS's up to that paragraph.
`GOVAX_PRT211_PAGES=DIR` leaves each case's two streams in a directory,
`ID.vms` and `ID.govax`.

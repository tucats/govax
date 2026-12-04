# The Phase 142 probe: command tables and the CLI$ routines

These fixtures are `docs/planning/PHASE-142 - DCL API support.md`'s
subtask 2. They ask VMS what the manuals (the 6.0 CDU manual and the 7.3-1
Utility Routines manual's chapter 4) leave open about CLI$PRESENT,
CLI$GET_VALUE, CLI$DCL_PARSE, CLI$DISPATCH, SET COMMAND, and the command
definition language: the phase doc's questions P1 to P9 (A.7).

`gen.go` writes everything here but this README and the `vax/` files:

    go run testdata/cli142/gen.go

| File | What it holds |
| ---- | ------------- |
| `cli142.com` | The probe: 166 cases in ten sections, run as SYSTEM, its log `[CLI142LOG]CLI142.LOG` |
| `cli142r2.com`, `cli142r2t.com` | Round 2: 29 cases, its log `[CLI142LOG]CLI142R2.LOG`, and its terminal part (Round 2, below) |
| `cli142b.com` | The batch job it submits to SYS$BATCH (B01–B03: a qualifier's BATCH clause) |
| `cli142p.com` | The subprocess it spawns (C13A–C13D) |
| `cli142t.com` | The terminal part: sets the verbs up and lists what to type by hand |
| `cliqsub.mar` | The query engine, linked into both programs |
| `cliq.mar` | CLIQ, the image the probe's verbs run |
| `clip.mar` | CLIP, a program that parses commands by its own table |
| `cliptab.cld` | CLIP's table, made into an object by SET COMMAND/OBJECT |
| `cli142a.cld` ... `cli142z.cld` | The verbs, a file per area: `a` the query rules (QA, QB, QN), `v` value types (QT, QR), `k` a keyword's syntax (QK), `s` syntax changes (QS), `x`, `y`, `z` DISALLOW (QDA ... QDP), `c`, `n`, `r`, `w1`, `w2`, `u` SET COMMAND's cases |
| `cli142e01.cld` ... `cli142e29.cld` | One fault each, for CDU's messages, and the value types the 6.0 manual doesn't list |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts that build the exchange volume and bring the logs back |
| `vax/` | VMS's answers: round 1's `cli142.log`, `cliq.map`, `clip.map`, `terminal.log`; round 2's `cli142r2.log`, `cli142r2c.lis`, `cli142r2g.lis`, `terminal2.log` |

Each case in the log starts with a `#### CASE id: title` line, then its
commands (the procedure runs with SET VERIFY), what they wrote, and a
`STATUS %Xnnnnnnnn message` line after each command.

## CLIQ: what an image is told about its command

Every verb the probe defines runs CLIQ (`IMAGE "CLI142$DIR:CLIQ"`). CLIQ
asks the CLI$ routines about the command that ran it: the entities named
by the DCL symbol `CLIQ_ITEMS`, a comma list, so a case is a symbol
assignment and a command. For each item:

| Item | What CLIQ does |
| ---- | -------------- |
| `NAME` | CLI$PRESENT, then CLI$GET_VALUE until it returns SS$_NORMAL or a failure (at most 12 times); after each value, CLI$PRESENT of each name in `CLIQ_LOCAL` (a local qualifier answers for the parameter value fetched last) |
| `+NAME` | The same, with 3 more CLI$GET_VALUE calls after SS$_NORMAL (does the list start again?) |
| `@NAME` | CLI$PRESENT only |
| `#NAME` | One CLI$GET_VALUE, then the locals (two lists interleaved) |
| `!F` | LIB$GET_FOREIGN |

A name can be a label, a keyword path (`KQ.K4.S1`), `$VERB`, or `$LINE`.
Its lines:

    PRESENT name R0=xxxxxxxx message
      VALUE name R0=xxxxxxxx retlen=xxxx "value" message
        LOCAL name R0=xxxxxxxx message
    FOREIGN R0=xxxxxxxx retlen=xxxx "text" message
      SIGNAL xxxxxxxx

`retlen` is the word given for the length, `5555` if it wasn't written.
Every call runs under a condition handler that prints each signal's
condition and then its message, as `$PUTMSG` formats it. A software
signal (a CLI$ routine's) is continued, so the log shows both what a
routine signals and what it returns; a hardware condition, or any after
the 50th in one image, unwinds the call instead, its condition the call's
R0.

## CLIP: a program's own table

CLIP is linked with `CLIPTAB.OBJ`, which `SET COMMAND/OBJECT` makes from
`cliptab.cld` (MODULE CLIP_TABLE: SEND, SEARCH, LISTP, NOROUT, SWITCH,
EXIT, each but NOROUT with a ROUTINE in CLIP). It reads lines from
SYS$INPUT, the data lines after its RUN in case P01 and P02, and parses
each with

    CLI$DCL_PARSE(line, CLIP_TABLE, LIB$GET_INPUT, LIB$GET_INPUT, "CLIP> ")

then, if the parse worked, `CLI$DISPATCH(%X1234)`. The action routine
prints `ROUTINE name args=n userarg=xxxxxxxx` and asks about the command
as CLIQ does. Because CLI$DCL_PARSE's prompts also read SYS$INPUT, a data
line can answer them: the log's `INPUT "..."` lines are the lines CLIP
itself read, so a line missing from them was read by CLI$DCL_PARSE (a
continuation, a parameter it asked for). Lines starting with `*` are
CLIP's own: `*ITEMS`, `*LOCAL`, `*NOLOCAL`, `*NOPROMPT text` (no
routines), `*NULL` and `*NULLDEF` (a command string of 0, with and
without a prompt string), `*RESTORE` (0 and 0: the invoking command's
parse back), `*QUERY`, `*DISPATCH`, `*NOARG` (CLI$DISPATCH with no
argument), `*EXIT`. At the end of its input it prints `CLIP END R0=...`.

## The sections

- **BUILD (L01–L04):** MACRO and LINK of CLIQ, with a full map, of which
  the lines naming `CLI$`, STARLET, IMAGELIB, and LIBRTL are shown (P1:
  where the routines come from); SET COMMAND/OBJECT of CLIP's table and
  LINK of CLIP; SET COMMAND of each verb file, a status each.
- **QUERY RULES (A01–A45, P2):** parameters, lists with `,` and `+`, global,
  local, and positional qualifiers before and after a parameter is
  fetched, DEFAULT, NONNEGATABLE, optional, required, and defaulted
  values, value lists, keywords with values, keyword paths short, long,
  and ambiguous, labels, abbreviated and lowercase entity names, entities
  the table lacks, `$VERB` and `$LINE` (blanks, case, a comment, numbers),
  a verb's synonym, a keyword parameter present by default, two lists
  interleaved, a list asked for twice.
- **VALUE TYPES (T01–T29, P3):** `$NUMBER`, `$DATETIME`, `$DELTATIME`,
  `$EXPRESSION`, `$FILE`, `$QUOTED_STRING`, `$PARENTHESIZED_VALUE`,
  `$ACL`, an untyped value, `$REST_OF_LINE`: each accepted and refused.
- **KEYWORD SYNTAX (K01–K06), SYNTAX CHANGES (S01–S14, P4):** a keyword
  parameter's syntax, and what a syntax inherits: IMAGE alone, its own
  qualifiers or parameters, NOQUALIFIERS, NOPARAMETERS, NODISALLOWS, a
  change before and after the first parameter, two changes.
- **DISALLOW (D01–D17, P9):** each operator, a keyword path, a default
  qualifier, a definition path, a local qualifier; the message.
- **IMAGES (I01–I06, P6):** what an image started by RUN, by MCR, and by a
  foreign command is told (the manual: a foreign command leaves the
  previous command's values), LIB$GET_FOREIGN in a verb's image, a verb
  with no IMAGE clause.
- **CDU MESSAGES (E01–E29, P5, P3):** a CLD file per fault (an unknown
  clause, an abbreviated statement, P9, a gap in P1..P8, qualifiers or
  verbs alike in four letters, an unknown type, REQUIRED with DEFAULT,
  an unknown SYNTAX=, an unterminated string, a verb twice, ROUTINE in a
  process table, a long prompt, unquoted strings, clauses on one line,
  REQUIRED after an optional parameter) and the value types VMS's own
  tables use (`$INFILE`, `$OUTFILE`, `$DEVICE`, `$DIRECTORY`, `$UIC`,
  `$PROTECTION`, `$LOGICAL`, `$SYMBOL`, `$NODE`, `$PROCESS`,
  `$PRIVILEGE`, `$NUMBER` lists): SET COMMAND's messages and status, and
  the verb run where the file was accepted.
- **SET COMMAND (C01–C14, P5):** `/LISTING` (the listing typed),
  `/NOOUTPUT`, a wildcard, a verb replaced, `/DELETE` of a synonym, of a
  verb, of one that isn't there, `/OBJECT` refusals, a missing file,
  conflicting modes, `/TABLE` and `/OUTPUT`; a subprocess (its own log
  typed): the parent's verbs there, a system verb (TYPE) deleted and then
  replaced there, and TYPE still the parent's afterward.
- **DCL_PARSE AND DISPATCH (P01–P02, P7, P8):** CLIP's run: a parse
  dispatched, errors (MAXPARM, IVQUAL, IVVERB, an ambiguous verb), no
  ROUTINE (INVROUT), a required parameter prompted for, a null reply, a
  continued line, a comment, an apostrophe (no symbol substitution), an
  empty line, a command string of 0, `*RESTORE`, no parameter routine,
  dispatch twice and with no userarg, a list with local and positional
  qualifiers, a syntax change's ROUTINE; P02 ends while CLI$DCL_PARSE is
  asking for a parameter.
- **BATCH (B01–B03):** a BATCH qualifier in a batch job, run if SYS$BATCH
  is there and started; its log is typed into the main log.

## What the run changes on the VAX

Nothing outside the exchange volume and the process. The probe's verbs
go into the process's command table (gone at LOGOUT). It defines two
process logical names, `CLI142$DIR` and `CLI142$LOG`, and the global
symbols `CLIQ_ITEMS`, `CLIQ_LOCAL`, and `CQF`, a foreign command. The
subprocess deletes and replaces TYPE in its own table only. The batch
job runs as SYSTEM on SYS$BATCH and changes nothing either.

## The VAX run

1. **Build the exchange volume**, from the repository root on the host:

       go run testdata/cli142/gen.go
       rm -f testdata/disks/cli142-exchange.dsk
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/cli142/exchange.cmd

   This makes `testdata/disks/cli142-exchange.dsk` (RD53, label CLI142,
   gitignored). Check that `%MOUNT-I-MOUNTED` names CLI142 and that
   `[CLI142]` holds 48 files.

2. **Attach it** to the simh VAX on a free disk unit, at the `sim>`
   prompt:

       attach rq1 testdata/disks/cli142-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. **As SYSTEM**, mount the volume and run the probe. For the batch
   cases, SYS$BATCH must be there and started (`SHOW QUEUE SYS$BATCH`);
   without it the log says so and goes on.

       $ MOUNT DUA1: CLI142
       $ @DUA1:[000000]CLI142

   It writes one line to the terminal when it ends; its log is
   `DUA1:[CLI142LOG]CLI142.LOG`, whose last line is `CLI142 FINISHED`.

4. **The terminal**, as SYSTEM at a terminal, after step 3 (it uses the
   images step 3 built), keeping everything the terminal shows from the
   procedure's list to the last command:

       $ @DUA1:[000000]CLI142T

   It lists the commands to type and what to answer at each prompt. Paste
   the terminal's text into `testdata/cli142/vax/terminal.log` on the
   host; its last line is `CLI142T FINISHED`, from the WRITE the list
   ends with.

5. **Dismount** and detach:

       $ DISMOUNT DUA1:

       sim> detach rq1

6. **Bring the logs back**, from the repository root:

       mkdir -p testdata/cli142/vax
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/cli142/copyout.cmd

If a run stops partway, run it again as it is: it deletes what it built
before and builds again.

## The rehearsal

On govax (2026-12-03, before the phase's routines exist) the procedure
runs to its end, all 166 cases. govax has no SET COMMAND yet and no CLI$
routines (LINK leaves CLI$PRESENT and CLI$GET_VALUE undefined, so each
call is an access violation the handler unwinds), so nearly every case is
an error there. Subtask 13's `TestCli142Probe` replays the log and holds
each case to VMS's.

## The run

The author ran the probe on VMS V7.1 (a simh VAX 8600) on 2026-12-03, to
its end: `vax/cli142.log` (with the batch job's and the subprocess's logs
typed into it), `vax/cliq.map`, `vax/clip.map`, and `vax/terminal.log`.
The phase doc's Part B has what they settled. Read the terminal log with
two slips in mind: step 7a was typed `SEMD X -` (IVVERB, so it says
nothing of a continued command string), and `*NULLDEF` was typed at the
prompt `*NULL`'s CLI$DCL_PARSE wrote, which is CLIP's own `CLIP> `, so
the default prompt wasn't seen. Round 2 asks both again.

## The replay

`internal/console`'s `TestCli142Probe` runs `CLI142.COM` on govax, on a
volume made as the exchange volume is with SYS$BATCH started, and holds
each case to `vax/cli142.log` (times, devices, and the batch job's
accounting normalized). With the phase's work done, 166 of the 173 cases
(the procedure's, the batch job's, and the subprocess's) answer as VMS
7.1 did; the other seven are its known list, each with why:
govax's own CLI$INTERFACE module and table format in the maps and the
object's size (L01 to L03), its utility's name in the listing (C01),
`/TABLE=file` refused (C12), T12 (the probe's own line, below), and
SYS$SYSTEM, which the replay's volume hasn't (I06).
`CLI142_DUMP` names a file for govax's log, and `CLI142_ALL` shows the
known cases' differences too.

## Round 2

Round 2 asks what round 1 left open, and what govax chose where neither
the manuals nor round 1 said. `gen.go` writes it with round 1, and the
exchange volume holds it: `CLI142R2.COM` (29 cases, R01 to R41), its
command definitions (`cli142d2.cld`, `cli142f1.cld` to `cli142f6.cld`,
`cli142o2.cld`, `cli142g.cld`), and `CLI142R2T.COM`, its terminal part.

- **DELTA TIMES (R01 to R07)**: IVDTIME's segment for bad delta times, and
  T12 asked properly (round 1's `QT/DELTA=1-` ended its line, so DCL
  continued it with the next).
- **QUERIES (R10 to R15)**: `$VERB` and `$LINE` asked for again and again;
  a parameter's VALUE(DEFAULT=), given and not; a verb and a keyword typed
  past their first four letters where two are alike there.
- **CDU (R20 to R27)**: DUPDEF's line when another DEFINE ends the
  duplicate; a name of 32 characters; two P1s; a DISALLOW naming no entity;
  a syntax with a verb's name; `/OBJECT` of IMAGE and ROUTINE together; a
  listing of more lines than a page (its pages); and which of the
  listing's two times is the file's and which the listing's (the file is
  revised, then the listing made a minute later: `CLI142_WAIT`, which
  govax's rehearsal makes short).
- **SET COMMAND (R30 to R35)**: whether the files after a refused one and
  after a missing one are read; `/DELETE` of an abbreviation; `/REPLACE`
  with `/OBJECT`, `/LISTING` with `/DELETE`; and `/OBJECT` of two files,
  linked as CLIP2.
- **DCL_PARSE (R40, R41)**: whether CLIP2's table has the second file's
  verb; a command string (not a prompt's reply) ending in a hyphen.
- **The terminal (`CLI142R2T.COM`)**: a command typed at CLIP ending in a
  hyphen, and CLI$DCL_PARSE's default prompt, which round 1's terminal
  part mistyped.

To run it, after round 1 (the same exchange volume, mounted as before):

    $ @DUA1:[000000]CLI142R2
    $ @DUA1:[000000]CLI142R2T

The first writes `[CLI142LOG]CLI142R2.LOG`, whose last line is `CLI142R2
FINISHED`; the second lists what to type at the terminal, whose text goes
in `vax/terminal2.log`. `copyout.cmd` copies `CLI142R2.LOG` and the two
listings (`CLI142R2C.LIS`, `CLI142R2G.LIS`) into `vax/`. On govax
(`TestCli142Round2`) round 2 runs to its end, every case with its status.

### Round 2's run

The author ran round 2 on the same VMS V7.1 on 2026-12-03, to its end:
`vax/cli142r2.log`, the two listings, and `vax/terminal2.log` (in which
the list of what to type appears twice: the terminal's echo of the
procedure's `TYPE SYS$INPUT`). `TestCli142Round2` holds govax's log to
`vax/cli142r2.log` case by case, as `TestCli142Probe` holds round 1's. At
first 18 cases differed; all 29 now answer as VMS 7.1 did but R26 and R27,
whose listing headings name govax's utility (their pages, page numbers,
and times are VMS's). The phase doc's Part B (B.11) has what round 2
settled.


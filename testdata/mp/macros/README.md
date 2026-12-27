# The Phase 45 system service macro probes

govax's own system macros (`internal/bootdata/files/starlet.mar`) have
`$ASSIGN_S`, `$DASSGN_S`, `$EXIT_S`, `$QIO_S`, and `$QIOW_S` and the RMS
macros, but none for the process-management services. The ones added for
Phase 45 (`$CREPRC`, `$DELPRC`, `$WAKE`, `$HIBER`, `$SCHDWK`, `$CANWAK`,
`$FORCEX`, `$SUSPND`, `$RESUME`, `$SETPRI`, `$SETPRN`, `$GETJPI(W)`,
`$GETDVI(W)`, `$CREMBX`, `$DELMBX`, `$SETIMR`, `$CANTIM`, `$WAITFR`,
`$SETEF`, `$CLREF`, `$READEF`) are written from the System Services
Reference Manual's argument lists, and checked against what real VAX MACRO
makes of these probes (the same method as `testdata/mar/rms`, Phase 32):
the objects and `ANALYZE/OBJECT` reports, never a listing of an expansion.

Everything here except `vax/` is written by `gen.go`:

    go run testdata/mp/macros/gen.go

| Files | What they hold |
| ----- | -------------- |
| `svc_*.mar` | One program per service. It calls the service's macro in the short form (`$NAME_S`, `CALLS`) and the long form (`$NAME`, an argument list), with no arguments, only the required ones, all of them, each optional one left out in turn, each one alone, and each one in every addressing form the macros must tell apart (`(R6)`, `4(R6)`, `@4(R6)`, `@#ADR1`, `ADR1[R7]`, `(R6)+`, `-(R6)`, `R6`, `#5`, `0`, ...) |
| `err_svc.mar` | Forms that may not exist: `$CREPRC_G` and the other `_G` forms, `ITEMLST` and `NODE` for `$CREPRC`, `NULLARG` for `$GETDVI`, `FLAGS` for `$CREMBX`, and a keyword that doesn't exist. MACRO may report errors; they go to `ERRORS.LOG` |
| `macros.com`, `macroserr.com` | Assemble and analyze them |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts that build the exchange volume and copy the results back |

Each probe was checked with govax's own assembler before the VAX run, with
empty stub macros whose keywords are the ones in the program: all assemble.

## Round 1 and round 2

Round 1 (2026-10-07; its objects, analyses, and logs are in `vax/round1/`)
showed that the `_S` forms follow one model, that the unsuffixed forms
build an argument list in line (a `.LONG` count, then a `.LONG` for each
argument), and that several services have required arguments the probe had
wrong (`SCHDWK`'s `DAYTIM`, `SETPRI`'s `PRI`, `GETJPI`'s and `GETDVI`'s
`ITMLST`, `CREMBX`'s `CHAN`, `SETIMR`'s `DAYTIM`, ...), so a call without
one made a broken stream that could not be matched to its source line.
Round 2 (this directory's generator) names the true required arguments and
ends every call with a marker, `.LONG ^X7A7Axxxx`, that `dumpcode.go`
finds in the object. `svc_*.calls` lists the calls in order. To see what
real MACRO did for a probe:

    go run testdata/mp/macros/dumpcode.go -calls testdata/mp/macros/svc_wake.calls \
        testdata/mp/macros/vax/svc_wake.anl

## Round 3

Round 2's `_S` results are in `vax/` (`svc_*`), and govax's macros match
them (`TestServiceMacroObjects`). Round 3 asks what round 2 left open, and
adds the other system services:

| Files | What they hold |
| ----- | -------------- |
| `lst_*.mar` | The 23 services again, in the argument-list form (`$NAME`, values written without `#` or `^X`: a bare `^X` would be read as a delimited string) and the `_G` form (`CALLG`) in several spellings of the list's address, including `ARGLST=` |
| `ext_*.mar` | The other system services govax implements (`$ADJSTK` through `$UNWIND`, `$FAO`, `$GETMSG`, the logical name services, the memory services, ...), each in all three forms. The argument lists are the manual's as best they are known; a keyword that is wrong shows as an error, and a later round tries another |
| `ext_extra.mar` | `$GETDVI`'s `NULLARG` and `$CREMBX`'s `FLAGS` alone and beside the arguments they pair with, and candidate keywords for `$CREPRC`'s two extra arguments |

govax's macros have the `$NAME` and `$NAME_G` forms for the 23 services and
`TestServiceMacroObjects` compares them (`lst_*`) with these objects. The
`ext_*` services have no macros yet.

Round 3's results are in `vax/` (`lst_*`, `ext_*`; log `vax/macros3.log`).
What they showed: a keyword a `_S` macro doesn't have is not an error. It
is taken for the text of the first positional argument not yet given, and
the object refers to a global symbol of that name. So a wrong keyword
shows in the object as a reference to it, and a missing required argument
as an error MACRO reports at the call (the log's code offset names the
call, `gen.go`'s markers say where each call starts). The errors left
`$TRNLOG` (really `RSLLEN`, `RSLBUF`), `$CRELOG` and `$DELLOG` (`TBLFLG`),
`$IDTOASC`, `$ALLOC`'s fifth argument, and the required arguments of
several services undecided.

## Round 4

| Files | What they hold |
| ----- | -------------- |
| `r4_*.mar` | One program for each of 53 services (the ones round 3 covered, `$BRKTHRU(W)`, and `$CREPRC`'s thirteenth and fourteenth arguments), `_S` form only. Each has: no arguments; all of them by keyword; each left out in turn (an error is a required argument); each alone, as `ADRk` and as `-(R6)` (which shows what size of thing an address argument points to); other names for a keyword round 3 found unknown; the first `k` by position (`ADR1, ADR2, ...`: how each is passed and in what order, whatever the macro calls it); each adjacent pair left out (the pairs a macro joins into one `CLRQ`); and all as zero. `$FAO` has `P1` to `P17` |

Round 4's results (`vax/r4_*`, log `vax/macros4.log`) gave every service's
keywords, which are required, what an omitted one pushes, which are pushed
as pairs, and the size of each address (all in `starlet.mar`'s macros for
them, and compared with these objects by `TestServiceMacroObjects`). To see
which calls MACRO reported an error for, find the log's code offsets in
`dumpcode.go`'s output, which shows each call's start (`=== n @offset`); the
test does the same. Every service has the manual's keywords, with these
exceptions: `$TRNLOG`'s are `RSLLEN` and `RSLBUF` (not `RLENGTH`, `RESBUF`),
`$CRELOG`'s and `$DELLOG`'s first is `TBLFLG`, and `$IDTOASC`'s third
(a descriptor) has a keyword that is not `RESNAM`.

## Round 5

`r5_misc.mar` (48 calls; the scripts are for it alone, the log is
`vax/macros5.log`): what round 4 left open: the sizes of `$TRNLOG`'s LOGNAM
and RSLLEN and of `$CRELNT`'s TABNAM (no call had the other required
arguments for `-(R6)` to show them), and `$IDTOASC`'s third argument, by
position and in forms that show its size, and a list of candidate keywords.

## Round 6

`r6_*.mar` (gen.go's `r6Services`, round 4's method and generator): one
program each for `$CRMPSC`, `$MGBLSC`, and `$DGBLSC`, which govax
implements (Phase 46) but has no macros for, and for `$ENQ`, `$ENQW`,
`$DEQ`, `$GETLKI`, and `$GETLKIW`, which Phase 47 implements. The keywords
are the System Services Reference Manual's; `$ENQ`'s `RSDM_ID` may be
later than VMS 7.3, and if so shows as a reference to a symbol of that
name. Each was assembled with govax before the VAX run, with stub macros
whose keywords are the program's: all assemble. Round 6's log is
`vax/macros6.log`.

Rounds 5 and 6 ran on 2026-10-08 (logs audited by the author). Round 5:
`$IDTOASC`'s third keyword is `NAMBUF` (a quadword); `$TRNLOG`'s LOGNAM
is a quadword and RSLLEN a word; `$CRELNT`'s TABNAM a quadword. Round 6:
the section services' address arguments are all quadwords, and their
pairs and required arguments are in `starlet.mar`'s comment; VMS 7.3's
`$ENQ` takes 13 arguments and `$GETLKI` 7, the last ones' keywords
unknown (not `NULLARG`). `TestServiceMacroObjects` compares every call
real MACRO assembled without error, in both rounds.

## Round 8

`r8_purgws.mar` (gen.go's `r8Services`, round 4's method): `$PURGWS`, the
one working set service govax's STARLET had no macro for
(`docs/planning/PHASE-63 - working sets.md`). It ran on 2026-10-16 from Phase 63's
probe volume (`../../pg63`, whose `pg63.com` runs `MACROS8.COM`), on VMS
V7.1; its log (`vax/macros8.log`, audited by the author) shows errors only
for the two calls without INADR, which is required, and govax's
`$PURGWS_S` matches the other five (`TestServiceMacroObjects`).

## The VAX run

Rounds 5 and 6 run with the other end-of-Phase-46 runs, on one volume:
see `../run46/README.md`. (`exchange.cmd` and `copyout.cmd` here, written
by gen.go, build and empty a volume of this directory's programs alone,
`testdata/disks/mp-macros.dsk`, if they're ever wanted by themselves; run
`@MACROS` there.) `MACROS.COM` runs `MACROS5.COM` and `MACROS6.COM`, each
writing its own log.

**Before committing, audit `vax/macros5.log` and `vax/macros6.log`.**
(Round 2's logs were read and quote only the probe's own lines and the
generated bytes.) MACRO's error messages may quote the line in error,
which for these probes could be a line of a macro's expansion. Remove any
such line (or the whole log) before committing. Claude's clean-room hook
(`.claude/hooks/cleanroom.sh`) lists both logs as unaudited, and refuses
any tool call that names them until the author takes them out of its
list.

## After the run

`internal/asm`'s `TestServiceMacroObjects` assembles each probe with
govax's own macros and requires the same object. govax's macros are written
first from the manual, and changed, probe by probe, until every object
matches.

## Round 9

Round 9 (`r9_*`, `macros9.com`; Phase 93's subtask 10) is the security
services, by round 4's method: `$CHANGE_ACL`, `$PARSE_ACL`, `$FORMAT_ACL`,
`$CHKPRO`, `$CHECK_ACCESS`, `$GET_SECURITY`, `$SET_SECURITY`, and
`$SETDFPROT` (which both manuals say has no macro: its program is there to
confirm it). The keywords are the VMS 5.0 System Services manual's and
VSI's; one 7.1's macro lacks shows as a reference to a symbol of that
name. It runs from Phase 93's round 3 volume (`testdata/prot93`'s
`SEC93.COM`, README.md's "Round 3"), whose `copyout-r3.cmd` brings its
objects, analyses, and log back to `vax/`.

## Round 10

Round 10 (`r10_*`, `macros10.com`; Phase 98's subtask 3) is the queue
services, by round 4's method: `$SNDJBC`, `$SNDJBCW`, `$GETQUI`, and
`$GETQUIW`, with the VMS 5.0 System Services manual's and VSI's argument
lists (efn, func, nullarg or context, itmlst, iosb, astadr, astprm; func a
word by value). govax's macros for them (`starlet.mar`'s last section) were
written first, on `$GETJPI`'s model; before the run,
`TestServiceMacroObjects` rehearsed the probes (each assembling with govax's
macros, refusing exactly the calls that leave out FUNC).

It ran on VMS V7.1 on 2026-11-16 (`vax/r10_*`, log `vax/macros10.log`,
audited by the author: clean). Real MACRO refused every call without FUNC
(its MOVZWL left with no operand), and only those; govax's macros refuse
the same calls and match the other 80 (20 a program), keywords, order,
pairs, and the word FUNC included. Two refused calls had a second error:
`CONTEXT=-(R6)` an assignment syntax error, and the misspelled `CONTXT=`
taken for FUNC's text. Every call that showed an address argument's size
(`-(R6)` alone) also left out FUNC, so those sizes stay unconfirmed.

To run it, build this directory's exchange volume from the repository
root (`exchange.cmd`; delete an old `testdata/disks/mp-macros.dsk` first):

    go run ./cmd/govax --profile tbprobe --system-file none console < testdata/mp/macros/exchange.cmd

attach it to the simh VAX, and as any user, with the volume mounted and
its `[000000]` the default directory:

    $ @MACROS

which writes `MACROS10.LOG`. Then `copyout10.cmd` brings round 10's
objects, analyses, and log back to `vax/`, leaving the earlier rounds'
results alone (`copyout.cmd` copies every round's). **Audit `vax/macros10.log` before
committing it**, as rounds 5 to 9's were: MACRO's messages may quote a line
of a macro's expansion. The clean-room hook refuses tool calls naming it
until the author takes it out of the hook's `unaudited` list.

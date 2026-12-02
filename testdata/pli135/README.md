# The Phase 135 probe round

`docs/planning/PHASE-135 - Errata.md`'s subtask 13 (its Part A's A.8). One
exchange volume carries three probes, run on VMS by one procedure:

| Probe | Files | What it settles |
| ----- | ----- | --------------- |
| P1 | `testdata/pli130/pli130.mar`, `pli130.com` | DEVIATIONS.md's "[Phase 130] An AST unwound by a condition handler stays active": whether VMS delivers an AST after a handler `$UNWIND`s out of another (`testdata/pli130/README.md`) |
| P2 | `cmplx135.mar` (written by `gen.go`) | VMS's own OTS$MULCG_R3 and OTS$DIVCG_R3, bit for bit, on 96 pairs of G_floating complex numbers: 64 random, 32 whose products nearly cancel. Settles Phase 133's unconfirmed double rounding in PCALC's CMUL, and checks the routines a COMPLEX extension calls (Phase 136) |
| P3 | `shr135.mar` | DEVIATIONS.md's "[Phase 127] Shared messages under another facility's name": `$GETMSG`'s whole text for each shared (SHR$) message number, ^X200 to ^X27F, under PLI's facility, so govax's `sharedMessages` can have the 103 it lacks |

All three are MACRO-32 written here and run by VMS's own MACRO and LINK:
there is no VAX-11 PL/I to run (A.9), and these questions are VMS's.

## What the output says

`CMPLX135-VAX.TXT` (P2):

    M nn xxxxxxxx xxxxxxxx xxxxxxxx xxxxxxxx    pair nn's a*b: R0 to R3,
                                                the real part then the
                                                imaginary, as longwords
    D nn xxxxxxxx xxxxxxxx xxxxxxxx xxxxxxxx    pair nn's a/b
    E 96                                        the end

`SHR135-VAX.TXT` (P3):

    S nnnn ssssssss text    a message number, $GETMSG's status, and
                            its whole message (identification, text)
    E 128                   the end

`PLI130-VAX.TXT` (P1) is `testdata/pli130/README.md`'s.

## Running it

1. Build the exchange volume, from the repository root:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli135/exchange.cmd

   This makes `testdata/disks/pli135-exchange.dsk` (RD53 size, label
   PLI135), holding PLI130.MAR, PLI130.COM, CMPLX135.MAR, SHR135.MAR, and
   PLI135.COM.

2. On the VAX, mount it as DUA5 and run the procedure from its top
   directory:

       $ MOUNT DUA5: PLI135
       $ SET DEFAULT DUA5:[000000]
       $ @PLI135/OUTPUT=PLI135.LOG
       $ DISMOUNT DUA5:

   It runs P1's own procedure (PLI130.LOG, PLI130-VAX.TXT), then
   assembles, links, and runs P2 and P3 (CMPLX135-VAX.TXT,
   SHR135-VAX.TXT). Each takes a few seconds.

3. Back on the host, make the output directories and copy the files off:

       mkdir -p testdata/pli130/vax testdata/pli135/vax
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli135/copyout.cmd

   which brings `pli135.log`, `cmplx135-vax.txt`, and `shr135-vax.txt` into
   `testdata/pli135/vax/`, and `pli130.log` and `pli130-vax.txt` into
   `testdata/pli130/vax/`.

## The VAX run (2026-12-02)

Run on VMS 7.1 (a simh VAX 8600) by the author; `vax/` holds the log and
output. The VAX's clock was about 10 hours off, so the times the log shows
mean nothing.

- **P1:** VMS delivers the third AST at once (`testdata/pli130/README.md`);
  govax's unwind now ends the AST.
- **P2:** every one of the 192 results is the instruction-at-a-time form:
  `(ac - bd, ad + bc)` with each product rounded before the sum, and for a
  quotient `c*c + d*d`, then `(ac + bd)` and `(bc - ad)` each divided by
  it. govax's exact-then-rounded parts differed in a last bit in 133 of
  them. testdata/mth77's limit cases add that the divisor is scaled by a
  power of two first. govax's OTS$MULCx and OTS$DIVCx now compute so
  (`vaxfloat.ComplexMulSteps`, `ComplexDivScaled`), and so does PCALC's
  CMUL.
- **P3:** 116 numbers, ^X200 to ^X273, have a message; the 12 after are
  NOMSG (status ^X621, SS$_MSGNOTFND). govax's `sharedMessages` is now that
  table.

## The tests

`internal/console`'s `TestPLI135Complex` runs `cmplx135.mar` on govax and
holds govax's OTS$MULCG_R3 and OTS$DIVCG_R3 to VMS's, line for line;
`TestPLI135Messages` runs `shr135.mar` and holds govax's `$GETMSG` to
VMS's, line for line. (Without `vax/`, each checks only the lines' form.)
`TestPLI130Probe` is P1's.

Regenerate `cmplx135.mar` (its pairs come from a fixed seed, so it doesn't
change unless `gen.go` does) with:

    go run testdata/pli135/gen.go

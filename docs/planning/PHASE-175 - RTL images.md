# Phase 175 — the run-time libraries as images in SYS$SHARE

**Status:** planned 2026-12-13, from the author's request below. Part A
(a first survey), Part B (proposed decisions), the open questions, and
Part C (subtasks) were written 2026-12-13. The author agreed to every
recommended answer the same day, and suspended for this phase the rule
against reading VMS's images directly. Subtask 1 (the survey and the
probe) was done the same day: the images read (A.6), the probe run on
the simh VAX (`testdata/rtl175`), and govax's side surveyed (A.7).
Subtask 2 folded the probe's answers into A.8 and Part B. Subtasks 3
and 4 (dispatch by key, and the shared pieces) were done the same day,
and subtask 5 (LIBRTL.EXE end to end), which revised B.9, and subtasks
6 to 11 (LIBRTL2.EXE, MTHRTL.EXE, LBRSHR.EXE, SECURESHR.EXE and
SECURESHRP.EXE, HFSRTL.EXE, DECC$SHR.EXE and CMA$TIS_SHR.EXE), and
subtask 12 (the traceback, debugger, and image views, held to the probe
by `TestRTL175Oracle`), and subtask 13 (DECC$EXIT, by the exit probe,
`testdata/exit175`).

"Where things stand", after the progress log, will be the follow-up
list.

The author's request (2026-12-13): build a "real" LIBRTL.EXE and
MTHRTL.EXE that live in SYS$SHARE: and can be linked against. These are
real VMS shareable images, but each entry point's implementation uses an
XFC to jump back into the Go code that implements it. An exception raised
in a library routine, even in the Go code, is reported as being in
LIBRTL (or MTHRTL). Over time some routines may move from Go to native
VAX code, at the source level of these libraries. Don't start on the
implementation until the plan is agreed; subtask 1 may be a fuller
survey, with a probe of the simh VAX or a look at the RTL files of the
VMS system disk at hand.

What the author added the same day, while the plan was being written:

- "If the 'real' VMS doesn't provide any module or routine data in the
  default shareable images for LIBRTL and MTHRTL, then we don't have to
  either -- the goal is to look as much like VMS as practical."
- "The size of the resulting RTL images does not have to match VMS's
  size since ours will initially be much smaller having only essentially
  shim code. It will grow over time as more things are migrated to be
  'VAX native' but that is a future phase."
- "Ideally, the sources for the RTLs would be somewhere in the examples
  or sources directories, and could be rebuilt by the user. They might
  include a macro that defines shims, so the library initially is mostly
  shims but the user can see the structure. We'd modify that source over
  time as more of the RTL migrates to VAX native code in the future."
- "I would love it to have all the emulated libraries (LBRSHR, host file
  access, etc.) get the same treatment in this phase, since you will have
  worked out the pattern for them and it should be straightforward to add
  the whole suite of emulated RTLs."
- After the plan's review, the author agreed to every recommended answer
  to Q.1 to Q.6, and suspended a rule for this phase: "I am okay, for
  this phase, with suspending the rules about being able to look at the
  local copies of VMS RTL libraries in local container images. If the
  probe is essentially creating an indirect level of access to these
  images (by examining them on the VMS system, or writing things linked
  against them) then we can save some time and effort by using the copies
  of those images we already have." The images were read for their
  structure only: header, sections, GST, and each vector slot's form,
  not their code (A.6). The clean-room hook, which guards the directory
  of licensed definition files, wasn't needed: the VMS 7.1 system disk
  at hand has every library.

This phase is PLAN.md's candidate phase "The RTLs as images in
SYS$SHARE" (discussed 2026-12-09, at Phase 159).

## Goal

Each run-time library govax carries out in Go is a shareable image in
SYS$SHARE, linked by govax's MACRO and LINK from MACRO-32 sources:

| Image | Its routines in Go | Its offsets from |
| --- | --- | --- |
| LIBRTL.EXE | `internal/librtl` | VMS 7.3's vector (`vmsdef.ImageSymbols`) |
| LIBRTL2.EXE | `internal/librtl` | VMS 7.3's |
| MTHRTL.EXE | `internal/mthrtl` | VMS 7.3's |
| LBRSHR.EXE | `internal/lbrrtl` | VMS 7.3's |
| SECURESHR.EXE (and SECURESHRP.EXE) | `internal/securertl` | VMS 7.1's map and the shims' rows |
| HFSRTL.EXE | `internal/hfsrtl` | govax's own vector |
| DECC$SHR.EXE, CMA$TIS_SHR.EXE | `corevms.CRTLLinks`, kernel.asm | VMS 7.1's images (A.6) |

The images are built by `go generate` and committed, as FTNRTL, PLIGRTL,
and DCLSHR are. They are built into govax for a run with no system
volume, installed by STARTUP.COM, and shipped with their sources in
SYS$SOURCES with a build procedure each, so a user can read and rebuild
them.

Each transfer vector entry is at the library's fixed offset. Behind an
entry is either a short VAX routine whose XFC runs the Go code that
carries the routine out today, written with a shim macro the sources
share, or the routine in VAX code (LIB$CALLG, and DECC$SHR's routines
in kernel.asm).

A program's references to these libraries resolve to the images, mapped
in its P0 space as VMS maps them, not to stubs in a system-space page.
So:

- a condition raised in a library routine, by its own instruction or by
  its Go code, has a PC in the library's pages;
- the traceback, SHOW CALLS, and SHOW IMAGE show it as VMS shows a frame
  in VMS's library;
- LINK, LIB$FIND_IMAGE_SYMBOL, DIRECTORY, ANALYZE/IMAGE, and INSTALL see
  a file;
- a routine moves from Go to VAX code by editing the library's source,
  with no change to a program linked against it.

The libraries govax only *stands for* (BASRTL, COBRTL, FORRTL, PASRTL,
PLIRTL, VAXCRTL, DPML$SHR, CMA$RTL, UVMTHRTL, VMTHRTL, ...) have no
routines in govax to put behind a vector. They stay as they are: a
reference to one resolves to a stub that signals NOTIMPL
(`machine/unresolved.go`). So does the console's pseudo-image EVAX
(EXE$INPUT).

## Part A — the survey (first pass, 2026-12-13)

### A.1 How a program reaches an emulated library today

- **No file.** The libraries in `machine`'s `runtimeLibraries` and in
  `ShimTable` are *emulated* (`machine.Emulated`).
  `rms.ImageLocator.Find` returns `Emulated: true` for one before it
  looks at any volume, unless a logical name defines the image's name.
  So a LIBRTL.EXE placed in SYS$SHARE is never activated today; a
  logical name is the only way to run VMS's own LIBRTL
  (FORTRAN-INTERNALS.md: "VMS's LIBRTL runs").
- **Stubs in S0.** `machine.EnsureShims` writes one 12-byte stub per
  routine in a system-space page and its S0 overflow:
  - a CALL routine's stub is `.WORD 0; MOVL I^#code,R0; XFC #XFC$SHIM; RET`;
  - a JSB routine's is `PUSHL I^#code; XFC #XFC$JSBSHIM; RSB`;
  - LIB$SIGNAL's and LIB$STOP's (`CallerR0Stub`) push R0 first.

  It also copies each data entry (LIB$AB_UPCASE and the other tables)
  into S0, and resolves a code-0 row to its kernel.asm routine (LIB$CALLG
  at LIBRTL's `^X810`; DECC$MAIN, DECC$EXIT, DECC$STRLEN, and others;
  CMA$TIS_ERRNO_GET_ADDR). Each gets the symbol `SHIM$<image>_<offset>`.
  The activator's fixup of a G^ cell for an image plus an offset lands
  on that symbol.
- **Codes.** A shim code is a `corevms.ShimTable` key:
  - LIBRTL's routines count up from 1, its missing routines from 1000
    (CALL) and 2000 (JSB);
  - EXE$TRACEBACK is 3000;
  - MTHRTL's base is 4000, LBRRTL's 5000, SECURERTL's 6000, and HFSRTL's
    7000, each code its base plus the entry's offset;
  - the C library's (`CRTLLinks`) are small numbers that kernel.asm's
    `.shim` table shares.

  No file records a code today; only Go knows them.
- **XFC.** `cpu/xfc.go`: `XFC$SHIM` (`^X7D`) and `XFC$JSBSHIM` (`^X05`)
  look the code up in the process's shim table and run the Go function
  with the argument list, or with the registers for a JSB shim. A shim
  that calls back into the program runs on a goroutine of its own
  (`callsBack`, `Environment.Callback`), and one may end with a tail
  call (`CallRequest.Tail`). XFC doesn't check where its PC is, so an
  XFC in P0 user code works as one in S0 does. The cost is unchanged:
  any program can already run `XFC #XFC$SHIM` with any code.
- **A vector already exists once.** A link with `BASE=` that placed
  LIBRTL (testdata/link68's EXE1) gets a synthesized transfer vector
  (`machine.placeEmulated`): demand-zero pages with an entry mask and a
  `JMP` to the S0 stub at each routine's offset, and each table's
  contents.
- **LINK** (`dclcmd/linksource.go`) takes a library's symbols from
  IMAGELIB.OLB plus the image file's GST, if VMS's libraries are at hand.
  Otherwise it uses govax's tables: `vmsdef.ImageSymbols` and
  `vmsdef.SharedImages`, captured from VMS 7.3's LIBRTL, LIBRTL2,
  MTHRTL, LBRSHR, and CRFSHR; `vmsdef.KnownImages` (SECURESHR and
  SECURESHRP, from VMS 7.1's map); and the shim rows for an image not
  captured (DECC$SHR, HFSRTL: by name only, any ident). The committed
  RTL builds (`internal/rtlbuild`) link `/NOSYSLIB` against those
  tables.
- **Traceback** (`machine.go`'s `sys.TraceName`) already leaves a PC in
  S0 or in a secondary image unnamed, as VMS 7.1's traceback leaves a
  frame in its run-time libraries unnamed. In testdata/for80's VMS log,
  FORRTL's and LIBRTL's frames show only their PCs:

  ```
                                                             0002AC92  0002AC92
                                                             0002AB8F  0002AB8F
  FOR80E          PART_A                                     00000025  00000425
  ```

  A Go shim's condition today has a PC in S0 (`8000xxxx`), which no VMS
  frame in a library ever has.
- **The debugger** names an address in a shareable image without
  symbols `SHARE$name+offset` (`sharedSymbolizer`, after VMS's
  `SHARE$MTHRTL+3000` in testdata/legacy72's log), and names a SHIM$
  stub by its routine.
- **LIB$FIND_IMAGE_SYMBOL** of an emulated image (`imagesymbol.go`)
  returns each routine's stub address. Phase 158 marked as unconfirmed
  that the distances between symbols aren't VMS's.
- **Installed images.** STARTUP.COM installs SYS$SHARE:FTNRTL, PLIGRTL,
  and DCLSHR `/OPEN/SHARED/HEADER_RESIDENT`. A privileged main image may
  use only known images; `findShareable` counts emulated and built-in
  images as known (Phase 159, V.9).
- **Sources on the system volume.** SYS$SOURCES (`[SYSTEM.SOURCES]`)
  already holds FTNRTL's, PLIGRTL's, the kernel's, and STARLET's
  sources. BUILDFTN.COM rebuilds FTNRTL.EXE from them into SYS$SHARE,
  where RUN and LINK find it before the built-in copy.

### A.2 What VMS's images are (from the tables govax holds)

| Image | Pages | Ident | Match | Universal symbols | JSB-style names |
| --- | --- | --- | --- | --- | --- |
| LIBRTL | 264 | 1, 14 | LEQUAL | 305, offsets 0 to `^XC00` | about 40 (`_Rn`, `DXDX6`) |
| LIBRTL2 | 66 | 1, 12 | LEQUAL | 17 | |
| MTHRTL | 337 | 129, `^X800D` | LEQUAL | 404 names for 402 entries | 153 (`_Rn`) |
| LBRSHR | 1 | 2, 9 | LEQUAL | 77 | |
| SECURESHR | 2 (6 sections) | 1, 2 | LEQUAL | the shims' rows only | |
| SECURESHRP | protected, 8 sections | | | (none known) | |

- LIBRTL's GST defines no `LIB$_` condition values; they come from
  STARLET. So the GST is routines and data only. Whether LBRSHR's
  `LBR$_` values are in its GST is a survey question (A.5).
- A data table can sit inside the vector's range: LIB$AB_ASC_EBC is at
  LIBRTL's offset 0, and LIBRTL2's tables are at `^X100` to `^XA00`. The
  vector isn't a plain run of 8-byte slots, so each offset's form (CALL,
  JSB, data, unused) is a survey question.
- govax adds one entry past VMS's last, LIB$GET_LOGICAL at LIBRTL's
  `^XC08` (`vmsdef.GovaxImageSymbols`; DEVIATIONS.md).
- Of LIBRTL's and LIBRTL2's entries, 49 have no Go routine (Phase 158);
  a call to one signals `GOVAX-E-NOTIMPL`.
- govax knows SECURESHR's offsets only for the routines its shims carry
  out, and DECC$SHR's and CMA$TIS_SHR's only for kernel.asm's rows. VMS
  7.3's whole vector for each isn't captured (Q.1, Q.6).

### A.3 What changes, and the risks

- **P0 layout.** The libraries' pages join every image's P0 space,
  after the main image, in VMS 7.1's order (testdata/link68's R1: the
  list's last image first). Each address above them moves by their size:
  the heap, `$EXPREG`, LIB$GET_VM's blocks, JPI$_FREP0VA. The new
  addresses match neither VMS's (264 and 337 pages of VMS's own) nor
  today's (none). Oracles that compare such addresses with VMS's logs,
  and govax's own expected outputs, move. This is the main risk, as the
  candidate note said. Subtask 1 measures it before any image exists
  (A.5 item 6).
- **LINK's maps.** With a file to read, LINK writes the file's ident and
  page count into the images it links. The ident is VMS's (B.6); the
  page count is ours. A map that lists a library's pages, or an oracle
  that compares one with VMS's, differs there. By the author's
  clarification this is an accepted difference, listed with its reason.
- **Images linked on VMS** name each library with VMS's ident and page
  count. The activator maps the file it finds, so only the ident check
  (LEQUAL against our ident) has to pass. Subtask 1 checks that nothing
  in the activator relies on the linked page count for an image that
  isn't based.
- **Our images run only on govax.** On a real VAX, an XFC whose
  selector has no microcode behind it faults (`SS$_OPCCUS`). A govax
  LIBRTL.EXE copied to a VMS system would break every program, so the
  documentation, and each build procedure's header, must say so.
- **Speed.** A call costs one more instruction, the vector's `JMP`. RUN
  maps two to four more images for most programs. Subtask 1 takes a
  baseline.

### A.4 The traceback, by the author's rule

VMS's libraries are linked without traceback or debug records (to be
confirmed by ANALYZE/IMAGE, A.5), and VMS's traceback shows their
frames with blank module and routine columns. govax's will be the same:
no DST, a GST of universal symbols only, and blank columns in the
traceback. The PC is what reports the frame as the library's: it falls
inside the library's own P0 pages, where VMS's would. A Go shim's
condition carries the PC of the stub's XFC, which is in the library.
The debugger names it by the nearest universal symbol, or
`SHARE$LIBRTL+offset`, as it names VMS's.

### A.5 Still to survey (subtask 1)

Items 1 to 3 were answered from the images themselves (A.6), and item 4
is the probe in `testdata/rtl175`, written and dry-run on govax
2026-12-13. Items 5 to 8 are govax's side, answered in A.7.

1. **The images' structure.** Read structure only, from VMS 7.3's image
   files (the ones `internal/vmsdef/gen` reads) and from ANALYZE/IMAGE of
   VMS 7.1's on the simh VAX:
   - the header (ident, match control, flags such as whether it was
     linked with traceback, the INISHR flag);
   - the image sections (how many, which are shared, writable, or
     demand-zero, which protected);
   - the GST and its order;
   - each vector offset's form (`.MASK` and `JMP`, `JMP` alone, data,
     or unused).

   Never read the routines' code, by the rule that keeps VMS's FORRTL a
   black box. Do this for every image of the Goal's table: SECURESHR,
   SECURESHRP, DECC$SHR, and CMA$TIS_SHR too, where a file is at hand
   (on the simh VAX if not among 7.3's).
2. **VMS 7.1 against 7.3.** Compare the vectors and idents, so that an
   image linked on the simh VAX runs against ours, and one linked
   against ours runs there where it does today.
3. **MTHRTL's file on VAX VMS 7.x:** MTHRTL.EXE itself, or a logical
   name over UVMTHRTL or VMTHRTL; what SHOW IMAGE names.
4. **The probe** (`testdata/rtl175`, scripted with ttprobe.py), on the
   simh VAX:
   - the traceback of a fault inside a LIB$ routine (LIB$MOVC3 given a
     bad address);
   - the traceback of a condition a routine signals itself (MTH$SQRT
     of a negative number, MTH$_SQUROONEG);
   - the traceback of a JSB routine's fault (an `MTH$..._R4` routine);
   - the traceback of an error in an LBR$ routine;
   - the PC and the condition's PC in the signal array, from a handler;
   - the debugger's SHOW CALLS, EXAMINE/INSTRUCTION at the PC, and SHOW
     IMAGE at a breakpoint inside a LIB$ call, with and without SET
     IMAGE LIBRTL;
   - where VMS 7.1 maps LIBRTL, MTHRTL, LBRSHR, and SECURESHR (and
     SECURESHRP) for a program linked against them, and in what order;
   - LIB$FIND_IMAGE_SYMBOL's values for two LIBRTL routines, whose
     distance VMS's vector fixes;
   - INSTALL LIST of the libraries.
5. **govax's emulated branch, inventoried.** Everything that treats
   these libraries as emulated, and what each becomes:
   - `Emulated` and `runtimeLibraries`;
   - `placeEmulated` (a based library);
   - `sharedName`, `imagesymbol.go`'s emulated branch;
   - LINK's `GovaxSymbols` and `vmsdef.KnownImages`;
   - kernel.asm's `.shim` rows (the first table's, codes 1 to 40; the
     code-0 rows);
   - the console's own S0 stubs, which the interactive assembler's
     programs call by name;
   - the copying loader (no paging) beside the mapping one;
   - Phase 159's known-image exception;
   - tests that name `SHIM$` symbols.
6. **The P0 spike** (throwaway, not committed). Make the activator
   reserve, say, 16 pages for each library a program names, where the
   images will go, and run the whole suite. The failing tests are the
   fallout to plan for: VMS oracles whose addresses come nearer to or
   further from VMS's, and govax's own expected outputs.
7. **The system volume.** How a new file reaches an existing system
   volume (FTNRTL.EXE's path through `sysvol`'s manifest), and what
   happens when SYS$SHARE already holds a library file that isn't
   govax's (Q.5).
8. **A speed baseline:** the console suite's time and a call-heavy
   program's instructions per second (docs/PERFORMANCE.md).

### A.6 What the images showed (2026-12-13)

The libraries were copied with govax's COPY/HOST/BINARY from the VMS 7.1
system disk (`testdata/disks/rq0-ra92.dsk`, `[VMS$COMMON.SYSLIB]`, all
dated 10-DEC-1996) to the session's scratch directory, never the tree.
They were read with govax's ANALYZE/IMAGE (`govax analyze --image`) and a
throwaway scanner over `vmsimage` and `obj` that listed each GST symbol
and classified each 8-byte slot of the vector region:

- **C:** an entry mask, then `JMP` (relative or absolute);
- **J:** a `JMP` alone;
- **B:** a `BRW`;
- **Z:** zeros;
- **D:** anything else (data).

The scanner read nothing past a slot's first bytes.

| Image | Ident | Sections | GST | Vector | Uses |
| --- | --- | --- | --- | --- | --- |
| LIBRTL | 1,14 LEQUAL | 264 shared PIC pages; 15 demand-zero writable | 305 relocatable: 246 entry points, 59 plain | `^X0`–`^X2FF` three 256-byte tables; then 245 C and 44 J slots to `^XC00`, every one named | none |
| LIBRTL2 | 1,12 | 66 shared; a writable page; a fixup page | 17: 6 entry points, 11 tables | 6 C entries at `^X0`–`^X28`; 26 unnamed C spares at `^X30`–`^XF8`; tables at `^X100`–`^XB00` | LIBRTL |
| MTHRTL | 129,`^X800D` | 337 shared; a fixup page | 404: 260 entry points | 260 C and 142 J, `^X0`–`^XC88`, no gaps | LIBRTL |
| LBRSHR | 2,9 | 4 sections, a fixup page | 29 relocatable (27 entry points, 2 data), **48 absolute** (the `LBR$_` values) | **5-byte entries**, an entry mask then `BRW`, at `^X0`, `^X5`, ... `^X8C`; LBR$GL_CONTROL and LBR$GL_RMSSTV, longwords at `^X200` and `^X204` in a writable page | LIBRTL |
| SECURESHR | 1,2 | 6 sections, a fixup page | 38: 23 entry points, 15 plain | 38 C, `^X0`–`^X128`, no gaps | SECURESHRP, LIBRTL |
| SECURESHRP | 1,1, protected | 8 protected sections | 19 entry points, `SYS$$` names | 19 entries, not in C form (inner-mode dispatch) | none |
| DECC$SHR | 2,1, INISHR | 10 sections (1,024 pages of code) | 1,411: 1,168 entry points, 140 other relocatable, **103 absolute** (`C$_` values) | 1,022 C, 2 J (DECC$MAIN, DECC$MAIN_ARGS), data and spares to `^X30B0` | MTHRTL, LIBRTL, CMA$TIS_SHR |
| CMA$TIS_SHR | 1,5 | 4 sections, a fixup page | 61: 60 entry points, 1 data | 72 C (13 unnamed spares), 7 zero slots | LIBRTL |

What this settles or changes:

- **VMS 7.1's vectors are VMS 7.3's.** LIBRTL, LIBRTL2, MTHRTL, and
  LBRSHR have the same names at the same offsets, and the same idents,
  as `vmsdef.ImageSymbols` captured from 7.3. LIB$GET_LOGICAL at `^XC08`
  is govax's own. So an image linked on either VMS runs against
  govax's (A.5 item 2).
- **MTHRTL.EXE is a file,** a copy of UVMTHRTL.EXE (same ident, same
  contents), not a logical name. VMTHRTL.EXE, the vector-processor
  version, is a different library that uses MTHRTL (A.5 item 3). govax
  ships MTHRTL.EXE; UVMTHRTL and VMTHRTL stay among the libraries it
  only stands for.
- **The vector's form is the library's own.** Most libraries use 8-byte
  `.MASK`/`JMP` slots, but LBRSHR packs 5-byte mask-and-`BRW` entries,
  LIBRTL starts with three tables, and LIBRTL2 starts with entries and
  then tables. B.2 now follows each library's form, offset by offset.
- **Spare slots exist** (LIBRTL2's 26, CMA$TIS_SHR's 13): CALL-form
  entries that no symbol names. govax's are NOTIMPL entries in the same
  places.
- **The GSTs carry more than routines.** Some C-form slots are plain
  symbols in the GST, not entry points: FOR$CNV_IN_I and OTS$DIV_PK_SHORT
  in LIBRTL, 15 of SECURESHR's. LBRSHR's and DECC$SHR's GSTs define
  their condition values as absolute symbols, so a program linked against
  the image finds `LBR$_NORMAL` there. govax's GSTs keep each symbol's
  kind, and the absolute ones.
- **Universal data symbols are in writable sections:**
  - LBRSHR's LBR$GL_CONTROL and LBR$GL_RMSSTV;
  - DECC$SHR's 140, among them the ctype tables' pointers that
    kernel.asm stands for today;
  - CMA$TIS_SHR's CMA$DECC$G_REENTRANCY.

  A program addresses them directly, so they need their offsets and
  pages in govax's images too (B.8 revised).
- **SECURESHR holds services.** On VMS 7.1 SYS$GETUAI, SYS$SETUAI, the
  rights-database services (SYS$ADD_HOLDER ... SYS$REM_IDENT), the
  proxy and intrusion services, and SYS$PERSONA_* are SECURESHR entries,
  not P1-vector services. A program VMS linked reaches them through
  SECURESHR. govax's LINK finds no SYS$GETUAI at all (the dry run), and
  govax has no `$GETUAI` yet.
- **DECC$SHR's whole vector is known,** so Q.1's condition holds: every
  offset gets an entry, NOTIMPL where govax has nothing. VMS's DECC$SHR
  initializes itself at activation (INISHR); govax's needs no such
  routine unless a native routine wants one.
- **VMS's libraries have no debug symbol table,** as A.4 expected (no
  DST; LNKDEBUG clear), and LIBRTL's first transfer address is the
  leftover `^XCD4` FORTRAN-INTERNALS.md describes.

The dry run of the probe on govax (`testdata/rtl175/README.md`) showed
one thing the image alone won't change: **a condition a Go shim raises
has its caller's PC and frame.** TB175's access violation in LIB$MOVC3
is at a PC inside TB175, the handler at depth 0, where VMS's will be
inside LIBRTL at depth 1. B.12 is the decision this needs.

### A.7 govax's side (items 5–8, 2026-12-13)

**Item 5: the emulated branch, and what each piece becomes.** "In
scope" means the nine libraries of the Goal's table. The others
(BASRTL, COBRTL, FORRTL, PASRTL, PLIRTL, VAXCRTL, VAXCRTLG, DPML$SHR,
CMA$RTL, CMA$OPEN_RTL, UVMTHRTL, VMTHRTL) keep every piece as it is.

| Piece | Where | What it becomes for an in-scope library |
| --- | --- | --- |
| `Emulated`, `runtimeLibraries` | `machine/shareable.go` | The name leaves the list (B.1). |
| The locator's emulated check, ahead of the volumes | `rms/shareable.go` `Find` | Not reached. The ordinary search (logical name, SYS$SHARE) finds the file, else `Builtin` finds the copy built into govax. |
| `errEmulated` and its catchers | `image.go` (activation), `legacyshare.go` (V1 images), `imagesymbol.go` (LIB$FIND_IMAGE_SYMBOL's `foundImage{emulated}`) | Ordinary loads. Each catcher stays for the others. |
| `placeEmulated` and `vectorEntry` | `activate.go` | A BASED link (EXE1's LIBRTL, placed by `BASE=`) maps the file at the linked address. `imageBase` already does this for a linked ISD with `isdBASED`. The synthesized vector stays for the others. |
| `resolveFixupTarget`'s `SHIM$` lookup | `image.go` | Not reached: the library is on the ICB list, so a G^ cell resolves to its base plus offset. |
| `unresolvedStub` | `unresolved.go` | Not reached: a vector slot with no routine is the image's own NOTIMPL entry (B.2). |
| `sharedName` (ShimTable, then `vmsdef.ImageSymbols`) | `shared.go` | Answered first from the loaded image's own GST; the tables stay as the fallback. |
| `GovaxSymbols` and `vmsdef.ImageSymbols` | `dclcmd/linksource.go`, `link.go`, `userlib.go`; `rtlbuild.go` | The user's LINK reads the file (B.9). `rtlbuild` keeps linking the committed images against the tables, so FTNRTL.EXE, PLIGRTL.EXE, DCLSHR.EXE, WHAT.EXE, FCALC.EXE, and PCALC.EXE don't change. |
| `vmsdef.KnownImages` (SECURESHR, SECURESHRP) | `vmsdef/images.go` | Kept for `rtlbuild`'s links. For the user's LINK, the files' own headers take its place. |
| kernel.asm's `.shim` rows (49: codes 1 to 40, then the code-0 natives: LIB$CALLG at `^X810`, the DECC$ natives, CMA$TIS_ERRNO_GET_ADDR) | `bootdata/files/kernel.asm` | Stay for the console (B.10). A code-0 native's VAX code is copied into its image's source: LIB$CALLG into LIBRTL's (subtask 5), the DECC$ natives into DECC$SHR's (subtask 11). |
| The ShimLink tables (`librtl.Links`, `corevms.CRTLLinks`, the other RTLs' `Routines`) | each RTL package | The source each image's vector is written and checked from (B.7's consistency tests). Their codes stay, for the console. |
| `EnsureShims`, the S0 stub page, SHOW of the shims | `shim.go`, `vminit.go`, `show.go` | Stay (B.10). |
| Phase 159's exception | `shareable.go` `findShareable` | `case found.Emulated` is tested before the check that a privileged image's shareable images are known images, so WHAT.EXE (installed `/PRIVILEGED`) uses the emulated libraries freely. With files, each library must be a known image. STARTUP.COM's `INSTALL ADD`, as on VMS (I01), does that, and must come before anything installed with privileges runs. |
| The copying loader (no paging) | `image.go`, `imagemap.go` `mapsImages` | Nothing: it loads files already. |
| Tests that name `SHIM$` or the emulated branch | console's `sharefind_test.go`, `show_test.go`; machine's `image_test.go`, `regression_test.go`, `run_test.go`, `shim_test.go` | Revisited in subtask 5. |

Two constraints follow from the activator's code:

- **The images must be linked position-independent.** `imageBase`
  maps a shareable image without `IHD$V_PICIMG` at its own addresses,
  base 0.
- **The linked page count isn't relied on.** For an image that isn't
  BASED, `imageBase` ignores the linked page count, so a program linked
  on VMS, naming VMS's 264 pages of LIBRTL_001, maps our smaller image
  at the high-water mark. Only the ident check (`identMatches`) reads
  the linked section. That answers A.3's "Images linked on VMS".

**Item 6: the P0 spike.** A throwaway change, reverted, never committed:
wherever activation skipped an in-scope library, the activator gave it
16 demand-zero pages at P0's high-water mark. No ICB was made, so G^
cells still reached the shims. `go test -count=1 ./...` ran the whole
suite. Five tests failed, all in `internal/console`:

| Test | Why it failed |
| --- | --- |
| `TestFor83ContinueOnFORRTL` | VMS's FORRTL.EXE run on govax (Phase 83). |
| `TestFor83GoneOnFORRTL` | The same. |
| `TestNML80RunsOnFORRTL` | The same, Phase 80. |
| `TestFor114XOracle` | The same, Phase 114. |
| `TestMappedImage` | Activation charges the writable and demand-zero pages (62, now 78). |

The four FORRTL tests' expected files are govax's own runs, written with
`FOR83E_WRITE` and its kin, not VMS's. Regenerating one showed the only
change: r0 and r1 in the mechanism array, addresses inside FORRTL, which
moved up by the pages put ahead of it (`0000B6D0` became `0000F6D0`).
The fix is to rewrite those files, or mask the two values as the PC is
masked already. `TestMappedImage`'s count gains the libraries' writable
sections.

No VMS oracle and no debugger log changed: none prints a P0 address above
the main image. The main risk A.3 named is small. The spike doesn't
measure what a real image adds, SHOW IMAGE's rows and the traceback's;
those are subtask 12's.

**Item 7: the system volume.** `sysvol.Files()` lists each supplied
file. FTNRTL.EXE, PLIGRTL.EXE, and DCLSHR.EXE are `Binary` files in
`SysLib`, `[SYSTEM.SYSLIB]`. `Refresh` runs at every start on a volume
mounted for writing:

- it writes a supplied file that is missing;
- it updates a file govax wrote that the user hasn't changed, as a new
  version;
- it keeps any other file: changed, or not in the manifest at all. It
  never writes over it, and Notify tells the user once per new govax
  copy.

So the new images reach an existing volume at its next start, with one
row each in `files.go`, their sources in `Sources`, and an `INSTALL ADD`
each in STARTUP.COM. A VMS LIBRTL.EXE the user copied into SYS$SHARE is
not in the manifest: it is kept, and is what programs get. That is Q.5's
answer, as agreed.

**Item 8: a speed baseline,** to compare at close-out.

- **The whole suite.** `go test -count=1 ./...` took 1 min 31 s wall
  clock; `internal/console` took 86.7 s. This was the spike's run; the
  spike's pages cost nothing measurable.
- **A call-heavy program.** `testdata/rtl175/speed`'s CALLS.MAR calls
  LIB$MOVC3, a routine in Go, 200,000 times to move four bytes:
  - eight instructions an iteration;
  - 115 ms over three runs (114 to 116), 13.9 million instructions a
    second;
  - 0.575 µs an iteration.
- **The same moves in line.** LOOP.MAR, with MOVC3 in line: 35 ms,
  0.175 µs an iteration.
- **What the vector costs.** It adds one `JMP` a call, about 72 ns at
  that rate. That is about 12% for this loop, the worst case, and less
  for a routine that does real work.

One thing that looks wrong but isn't: `--stats` gave "Process CPU Time
26m40s" for this 115 ms run. A run that isn't interactive uses the
instruction-count clock (`cmd/govax/clockdefault.go`), where each
quantum tick is an emulated millisecond, so the figure is that clock's.

### A.8 What the probe settled (VMS 7.1, run 2026-12-13)

The author ran `testdata/rtl175` on the simh VAX. Its output is in
`testdata/rtl175/vax`:

- `rtl175.raw`, the session;
- TB175.EXE, TB175D.EXE, TB175.MAP, and TB175.ANL.

The dry run's govax figures (`testdata/rtl175/README.md`) are the
"before".

**Where the libraries are found and how they're installed** (S00, I01):

- **Logical names.** Only MTHRTL has one: `"MTHRTL" [exec] =
  "SYS$SHARE:MTHRTL.EXE" (LNM$SYSTEM_TABLE)`. LIBRTL, LIBRTL2, UVMTHRTL,
  LBRSHR, SECURESHR, SECURESHRP, DECC$SHR, and CMA$TIS_SHR have none.
- **Files.** All ten are in `SYS$COMMON:[SYSLIB]`, dated 10-DEC-1996.
- **INSTALL LIST/FULL.** Each is installed `Open Hdr Shar` and is
  `Lnkbl`, with two exceptions:
  - SECURESHRP is also `Prot`. That confirms the column `install.go`
    puts Prot in.
  - CMA$TIS_SHR has no `Shar`: it is installed `/OPEN/HEADER_RESIDENT`
    only.
  - UVMTHRTL isn't installed (`NOKFEFND`).
- **Global section counts.** LIBRTL 1, LIBRTL2 1, MTHRTL 1, LBRSHR 2,
  SECURESHR 2, SECURESHRP 3, DECC$SHR 4; CMA$TIS_SHR shows no count.
  These follow each image's own sections, so ours will show ours.
- **Image idents.** The images' idents, as the map's Object Module
  Synopsis shows them, are VMS's own strings:

  | Library | Ident |
  | --- | --- |
  | LIBRTL | V06-001 |
  | LIBRTL2 | V05-000 |
  | MTHRTL | VMS V6-002 |
  | LBRSHR | V09-20 |
  | SECURESHR, SECURESHRP | X-6 |
  | DECC$SHR | X7.1-1 |
  | CMA$TIS_SHR | V3.13-560 |

  Each was made by "Linker V11-38". All ten images set `IHD$V_PICIMG`.

**P0** (T01, D01). TB175 is at 00000200–00000FFF. Each library follows
at the page after the last, in the image's shareable image list from its
end. That is govax's rule already (testdata/link68's R1):

| Image | Base | End |
| --- | --- | --- |
| SECURESHRP | 00001000 | 0000F3FF |
| SECURESHR | 0000F400 | 0001E9FF |
| LIBRTL | 0001EA00 | 000417FF |
| MTHRTL | 00041800 | 0006BBFF |
| LBRSHR | 0006BC00 | 00073DFF |
| DECC$SHR | 00073E00 | 001019FF |
| CMA$TIS_SHR | 00101A00 | 001037FF |

- **Addresses and FREP0VA.** JPI$_FREP0VA is 00103800, and under the
  debugger DEBUG.EXE is mapped there. A G^ cell and LIB$FIND_IMAGE_SYMBOL
  both give the vector entry, base plus offset. For example,
  LIB$PUT_OUTPUT is 0001EE78, LIBRTL's base plus `^X478`.
- **The list's order.** TB175.EXE's shareable image list is CMA$TIS_SHR,
  DECC$SHR, LBRSHR, LIBRTL, MTHRTL, SECURESHR, SECURESHRP. There is one
  GBL ISD per library: its first section, its ident, `ISD$K_MATLEQ`.
- **Section types.** These follow each image's sections: CMA$TIS_SHR_001
  is `PRVPIC` (writable), LBRSHR_001 is `SHRFXD`, and the rest are
  `SHRPIC`. The map lists every section of every library.

**Conditions** (T02–T08). Status is the image's exit status, VMS's and
govax's the same.

| Case | VMS 7.1: signal array; depth; traceback rows above TB175's | govax before | Status |
| --- | --- | --- | --- |
| T02 LIB$MOVC3, ACCVIO | `0C 0 10 000308DE 0BC00000`; 1; one blank row, 000308DE | PC 00000958 (TB175's), depth 0 | `%X1000000C` |
| T03 MTH$SQRT(−1) | `001682A4 1 00000968 00043A08 03C00000`; 2; two blank rows, 00043A08 and 00068F28 | PC 00000968, depth 0 | `%X101682A4` |
| T04 MTH$SQRT_R3 (JSB) | as T03, user PC 00000978; 2; the same two rows | PC 00000978, depth 0 | `%X101682A4` |
| T05 STR$COPY_DX, class 99 | `00248054 0003D83E 03C00000`; 1; one blank row | PC 0000098E, depth 0 | `%X10248054` |
| T06 LIB$CALLG of FAULT | `0C 0 10 00000A11 03C00000`; 2; FAULT, then one blank row, 00028918 in LIBRTL | the same depth, the row 80027DCB (S0) | `%X1000000C` |
| T07 LBR$INI_CONTROL, a write to page 0 | `0C 4 10 000718EC 03C00004`; 2; two blank rows, 000718EC and 00070B38 | PC 000009BC, depth 0 | `%X1000000C` |
| T08 DECC$STRLEN(page 0) | `0C 0 10 000EA22A 0BC00000`; 1; one blank row | PC 80027DB9 (S0), depth 1 | `%X1000000C` |

What the table settles:

- **The PC.** A fault inside a library has the faulting instruction's PC,
  in the library's code past the vector. A signal has the PC after the
  CALLS of LIB$SIGNAL, also in the library.
- **The traceback rows.** Each library frame is a row with blank module
  and routine, and its rel PC equal to its abs PC (A.4's rule). The
  user's own row follows.
- **The depth.** The depth is the number of library frames, which
  differs by family:
  - LIB$MOVC3, STR$COPY_DX, and DECC$STRLEN: one frame.
  - MTH$: two frames, whether the routine is reached by CALLS or JSB.
    The two inner PCs are the same for both entries, so MTH$SQRT and
    MTH$SQRT_R3 share one error path. MTH$_SQUROONEG's one FAO argument
    is the user's PC, the return address in TB175. govax gives it
    already.
  - LBR$INI_CONTROL: two frames.
- **The PSL.** It is the library's own: FPD set (`0BC00000`) when a
  string instruction faulted part way, and condition codes as its code
  left them. govax models neither the same way: it never sets FPD
  (DEVIATIONS.md, Phase 35), and its condition codes are its own
  routines'.
- **The mechanism frame.** It is TB175's FP in every case, 7FED5370 on
  VMS, a P1 address of VMS's own layout.

**The debugger** (D01–D03):

- **SHOW IMAGE** lists every image by name, with "set", base, and end.
  This includes the debugger's own images (DEBUG, DBGSSISHR, DBGTBKMSG,
  VAXCMSG), then "total images: 12  bytes allocated: n". The libraries
  start not set.
- **An exception in a library** breaks "at SHARE$LIBRTL+11EDE" for a
  fault. For a signal it is "preceding SHARE$MTHRTL+2208", the PC being
  a return address. govax's debugger has both forms already
  (`image.go`).
- **SHOW CALLS** names a library frame by its image alone: module
  `SHARE$LIBRTL`, routine and line blank, **rel PC 00000000**, abs PC
  the PC.
  - After SET IMAGE LIBRTL, the main image's frames, now not set, are
    named the same way: `SHARE$TB175D`, rel PC 0.
  - With MTHRTL set, a frame at a routine the GST names shows the
    routine and a rel PC from it: `SHARE$MTHRTL  MTH$SQRT  00000002
    00041EA2`.
- **A library's symbols** are known only once its image is set. SET
  BREAK MTH$SQRT is `%DEBUG-E-NOSYMBOL` until SET IMAGE MTHRTL, and then
  "break at routine MTH$SQRT", at the vector entry plus 2, past the
  mask. SHOW SYMBOL/ADDRESS LIB$MOVC3, with LIBRTL set, is
  "routine LIB$MOVC3 (global)" then "address: 0001F2A8".
- **In a routine LIB$CALLG called,** SHOW CALLS shows FAULT, then
  LIBRTL's frame (00028918), then TB175. The dry run's govax stopped
  after FAULT ("Where things stand").

**LINK's map** (TB175.MAP):

- The Object Module Synopsis lists each library as a module with its
  ident, file, creation date, and creator.
- The Image Section Synopsis lists every section of every library
  (`-R`, relocatable; `P-` for SECURESHRP's protected ones), with its
  global section name, LESS/EQUAL, and the major and minor ids.
- A symbol a library defines is listed `-RX` at the address of the
  program's own G^ cell in its fixup vector section. For example,
  `LIB$MOVC3 00000C7C-RX`, in the section at 00000C00.

  Subtask 5 compares govax's map of TB175 with this one.

## Part B — decisions (proposed, for the author's review)

- **B.1 The images and where they live.**
  - One package, `internal/rtlimage`, a leaf importing nothing of govax.
    It holds every library's sources (`src/`), options files, and
    images, the `go generate` build (`build/`, `mkrtl`), and a
    `TestCommittedImage` for each image.
  - `builtinimage.Images` gains a row per image, so a run with no system
    volume still has them; `embedzip` gets a target.
  - `sysvol` installs the images in SYS$LIBRARY (SYS$SHARE) with FTNRTL.
    STARTUP.COM installs each as VMS 7.1 does (A.8):
    - `/OPEN/HEADER_RESIDENT/SHARED` for most;
    - SECURESHRP adds `/PROTECTED`;
    - CMA$TIS_SHR is `/OPEN/HEADER_RESIDENT` only.

    The libraries are installed before anything installed with
    privileges, as the known-image check now covers them (A.7).
  - STARTUP.COM defines `MTHRTL` in LNM$SYSTEM_TABLE, in executive
    mode, as `SYS$SHARE:MTHRTL.EXE`. This is VMS 7.1's one logical name
    for these libraries (A.8). It must come with MTHRTL.EXE (subtask 7),
    not before: while MTHRTL is emulated, a logical name defining it
    sends the locator to the volumes instead.
  - Each image leaves `runtimeLibraries` and `ShimTable`'s emulated set,
    so the locator finds a file, a logical name first as for any image.
    DEFINE LIBRTL to another file still works, VMS's own included.
- **B.2 The vector.** One entry per offset, in the library's own form
  (A.6):
  - a CALL routine: `.TRANSFER name; .MASK name; JMP L^name+2`, as
    FTN_VECTOR.MAR writes it;
  - LBRSHR's 5-byte entries: `.MASK name; BRW name+2`;
  - a JSB routine: `JMP L^name`, padded to its slot;
  - a table: its bytes, at its offset;
  - a spare slot VMS leaves unnamed: a NOTIMPL entry.

  Each symbol keeps its GST kind (an entry point, or a plain symbol),
  and an image whose GST defines absolute symbols (LBRSHR's `LBR$_`,
  DECC$SHR's `C$_`) defines them too. govax's own entries follow VMS's
  last. The vector is a cluster of its own, first, so it starts the
  image. Offsets never change; a new entry goes at the end.
- **B.3 The routine behind an entry.** For a routine in Go, a short
  routine in the image body:
  - a CALL routine: `.ENTRY name,^M<>; MOVL #key,R0; XFC #XFC$RTLSHIM;
    RET`;
  - a JSB routine: `PUSHL #key; XFC #XFC$RTLJSB; RSB`;
  - LIB$SIGNAL and LIB$STOP push R0 first, as `CallerR0Stub` does.

  The vector's `JMP` adds no call frame, so every frame rule holds as
  today: LIB$ESTABLISH and LIB$REVERT on the caller's frame, LIB$SIGNAL's
  PC, a callback's frames. For a routine in VAX code, the routine itself
  is in the image. LIB$CALLG moves from kernel.asm into LIBRTL's source
  in this phase, and DECC$SHR's kernel.asm routines into DECC$SHR's if
  Q.1 includes it.
- **B.4 What the XFC carries (Q.2).** The key is the entry's identity,
  not a Go table index: the image's number (a constant govax defines per
  library) in the high word, the vector offset in the low word. Two new
  selectors, `XFC$RTLSHIM` and `XFC$RTLJSB`, look the key up in a
  registry built from each package's `Links()` by library and offset,
  then run the same dispatch as `XFC$SHIM` (shim table, callbacks, tail
  calls). A key with no Go routine signals NOTIMPL, so the missing
  routines need no codes. MTHRTL's, LBRRTL's, SECURERTL's, and HFSRTL's
  codes are already base plus offset, so the key only makes that the
  rule for all of them. The committed images then depend only on what
  can never change (the offsets), and the Go codes stay free. The
  alternative, the candidate note's: freeze today's codes in the images,
  append-only, as HFSRTL's are.
- **B.5 The traceback and debugger** (A.4): no traceback or debug
  records (`/NOTRACEBACK`, no `/DEBUG`), and a GST of the universal
  symbols only, matching VMS. The traceback's columns stay blank; the
  PCs are the library's.
  - govax's debugger treats the libraries as VMS's does (A.8). They are
    SHOW IMAGE's rows, not set at first. A frame in an image that isn't
    set is `SHARE$name` with rel PC 0. A library's GST symbols are known
    once it is set, and a frame at one is named by it.
  - SHOW IMAGE's rows for VMS's debugger's own images (DEBUG, DBGSSISHR,
    DBGTBKMSG, VAXCMSG) are a listed difference: govax's debugger is in
    Go, with no images.
- **B.6 Ident and match control.**
  - VMS's libraries keep VMS's ident, the same on 7.1 and 7.3 (A.6):
    LIBRTL 1,14; LIBRTL2 1,12; MTHRTL 129,`^X800D`; LBRSHR 2,9;
    SECURESHR 1,2; SECURESHRP 1,1; DECC$SHR 2,1; CMA$TIS_SHR 1,5; all
    LEQUAL. So an image linked on VMS runs on govax's library, and one
    linked on govax names the ident it names today.
  - CLAUDE.md's "raise an RTL's GSMATCH minor id with each new entry"
    doesn't apply to these; govax's own entries past VMS's vector stay
    the existing exception (DEVIATIONS.md).
  - HFSRTL is govax's own: its ident starts at 1,1 LEQUAL, and its minor
    rises with each new entry, as FTNRTL's does.
  - **The image ident string** (`.IDENT`, the map's Ident column) is
    VMS's too, so a map lists the libraries as VMS's does (A.8): LIBRTL
    V06-001, LIBRTL2 V05-000, MTHRTL "VMS V6-002", LBRSHR V09-20,
    SECURESHR and SECURESHRP X-6, DECC$SHR X7.1-1, CMA$TIS_SHR
    V3.13-560. The image can still be told from VMS's by its link date
    and its linker's ident, govax's. HFSRTL's is govax's own, V1.0
    to start.
- **B.7 The sources, as the user sees them.** They ship in SYS$SOURCES,
  beside FTNRTL's, and are the truth: written once in this phase
  (possibly by a one-off generator that is not kept), then edited by
  hand.
  - `RTLSHIM.MAR` is a macro library source, built into
    `SYS$SOURCES:RTLSHIM.MLB` by the build procedures with
    LIBRARY/MACRO. It defines `$RTL_VECTOR` (a vector entry, by form),
    `$RTL_SHIM` (a CALL routine carried out in Go), `$RTL_JSB_SHIM`, and
    `$RTL_SHIM_R0`. Its comments explain what the XFC does, so a reader
    sees how a library is mostly shims and what replacing one means.
  - Each library has a few modules, named with its prefix as FTNRTL's
    are (`LIB_VECTOR.MAR`, `LIB_SHIMS.MAR`, `LIB_TABLES.MAR`,
    `LIB_CALLG.MAR`; `MTH_VECTOR.MAR`, `MTH_SHIMS.MAR`; `LBR_...`,
    `SEC_...`, `HFS_...`). It also has an options file and a build
    procedure (`BUILDLIBRTL.COM`, `BUILDMTHRTL.COM`, ...) whose header
    says how to move a routine to VAX code, and that the image runs only
    on govax.
  - A shim is one line, `$RTL_SHIM LIB$GET_VM,0478`: the name and the
    vector offset, four hex digits, which the key's low word is. Every
    vector macro takes its offset too and checks it, so an entry in the
    wrong place is an assembly error (subtask 4). Moving a routine to VAX
    code means replacing that line with the routine, deleting its Go
    row, and rebuilding.
  - Tests hold the sources to the Go side:
    - every offset is in the vector, in its form;
    - every entry has a shim or a native routine, not both;
    - every Go routine has a shim, so none is left orphaned when one
      moves to VAX code;
    - each table is the Go table's bytes.
- **B.8 Writable data.** LIBRTL's per-image state (event flag and LUN
  pools, the timers' block) stays in Go (`Environment.ImageData`), as do
  the other libraries'. A universal data symbol a program can address is
  part of what it sees (A.6): LBRSHR's LBR$GL_CONTROL and LBR$GL_RMSSTV,
  DECC$SHR's data, CMA$TIS_SHR's CMA$DECC$G_REENTRANCY. Each has its
  offset in a writable section of govax's image, with the contents govax
  gives it today (kernel.asm's ctype tables) or zeros, and Go reads and
  writes it there when a routine needs it.
- **B.9 LINK reads the file.** Once the locator finds a file, LINK
  reads its GST and header, as VMS's LINK reads VMS's.
  `vmsdef.ImageSymbols` stays for the images still emulated, and as the
  source `rtlbuild`'s committed links use, so FTNRTL.EXE and the other
  committed images don't change. Each oracle's list of differing cases
  records the map differences of A.3.

  *Revised in subtask 5 (2026-12-13), in VMS's favour.* For a library
  govax has an image of, LINK takes the image's description from VMS's
  own image, as govax captured it (`vmsdef`): its page count, sections,
  and GST order. It resolves each of VMS's symbols from govax's tables,
  which hold the same offsets as the file (`TestLibrariesMatchGovax`).
  Only a name the tables lack, an entry a site added to the sources,
  comes from the file (`dclcmd`'s `rtlFileSource`). Where LINK reads
  the file itself, through IMAGELIB.OLB, the description is replaced
  the same way (`asVMSImage`). Why:
  - **The images LINK writes stay VMS's.** An image linked on govax is
    the one VMS's LINK makes, byte for byte, so it names LIBRTL with
    VMS's 264 pages and runs on VMS against VMS's library. WHAT, built
    to run on VMS 7.1, depends on that.
  - **No accepted differences are needed.** Reading the header made
    every link oracle differ at the page count. EXE1, which places
    LIBRTL with BASE=, differed in its whole layout.
  - **The image list keeps its order.** LINK orders a program's
    shareable images by the source each came from. A separate source
    for LIBRTL put it ahead of the images the tables supply, and
    changed DCLSHR's and TYPE's images, which BUILDDCLSHR must
    reproduce.
  - **The GST order isn't ours to match.** VMS's interleaves entry
    points and plain symbols in an order govax's linker doesn't make,
    and a program's fixup cells follow it.

  govax's activator doesn't rely on the page count of an image that
  isn't based. A based link (EXE1) lays out VMS's sections, and govax's
  smaller image is mapped at their address.
- **B.10 The S0 stubs stay for the console.** The console's assembler
  programs and kernel.asm call routines through the console's own
  symbols. Those stubs stay; no RUN image reaches them for a library
  that has a file. `placeEmulated` and `unresolved.go` stay for the
  libraries govax only stands for.
- **B.11 One library end to end first.** LIBRTL goes all the way first:
  sources, image, activation, LINK, the test fallout. The pattern is then
  proven before the others follow, each a subtask of its own.
- **B.12 A shim's condition is raised in the library.** A Go routine
  that signals, or that faults on an argument as VMS's routine's own
  instruction would, raises the condition in the library's own frames,
  with a PC in the library's pages. Today's shims raise it at the
  caller's return address, in the caller's frame (the dry run). By A.8:
  - **One library frame, the rule.** The condition is raised in the
    stub's call frame, one below its caller's (depth 1 from the caller's
    handler), with the PC of the stub's XFC. This matches VMS for
    LIB$MOVC3, STR$COPY_DX, and DECC$STRLEN (T02, T05, T08).
  - **MTH$, two frames.** A Go MTH$ routine's error leaves its stub by
    a status, and the stub calls an error routine in MTHRTL's own VAX
    code, govax's, which calls LIB$SIGNAL with the user's PC as the FAO
    argument. That gives two library frames whether the entry was
    reached by CALLS or JSB (T03, T04):
    - for a CALLS entry, the stub's frame and the error routine's;
    - for a JSB entry, which has no frame of its own, a small VAX
      routine between them.

    The one error path serves the whole MTH$ family, as VMS's does.
  - **The exact PC isn't VMS's.** VMS's is an instruction inside its
    routine's code; ours is in the stub. The oracle checks that the PC
    is in the library and that the traceback row is blank with rel PC
    equal to abs PC, not the number.
  - **Depths VMS gets from its own internal calls are a listed
    difference.** LBR$INI_CONTROL's fault is two frames deep on VMS
    (T07) and one on govax. Which other LBR$ routines are two deep is
    unconfirmed.

  `TestRTL175Oracle` holds govax to this (B.14). Phase 53's Decision 5
  ("as VMS's routine's own instruction would fault") is then true of
  the frame as well as the condition.
- **B.13 SECURESHR's services.** SECURESHR.EXE has all 38 of VMS 7.1's
  entries. The four the shims carry out go to Go. An entry whose service
  govax has as a system service is VAX code that calls it through the P1
  vector. The rest are NOTIMPL. SECURESHRP.EXE has its 19 entries, all
  NOTIMPL, at ident 1,1, and SECURESHR uses it, so LINK lists it as
  VMS's LINK does. Whether govax gains `$GETUAI` and `$SETUAI` is a
  follow-up, not this phase's.
- **B.14 The oracle, `TestRTL175Oracle`** (subtask 12), replays
  `testdata/rtl175/vax/rtl175.raw`'s T and D cases on govax. It runs
  them twice: with TB175 as govax's LINK links it, and with VMS's own
  TB175.EXE (`vax/tb175.exe`), an image linked on VMS against VMS's
  libraries, running against ours (A.3).
  - **Compared exactly:** the condition, the FAO arguments, the depth,
    the exit status, the number of traceback rows and which are blank,
    and SHOW CALLS' and SHOW IMAGE's library rows by name.
  - **Compared as relations:** a PC is in the right library's range;
    the mechanism frame equals TB175's FP; LIB$FIND_IMAGE_SYMBOL's
    values equal the G^ cells', and two LIBRTL routines lie the distance
    apart their vector offsets give.
  - **Masked:** the PSL's FPD bit and condition codes (A.8), and every
    address that depends on the images' sizes, beyond the main image.
  - **Listed differences, each with its reason:** LBR$INI_CONTROL's
    depth, and VMS's debugger's own images.

## Open questions for the author

*Answered 2026-12-13:* the author agreed to every recommendation below.
Q.3's bound was then widened by the author's suspension of the rule for
this phase (structure read from the images directly, A.6). Q.1's
condition holds (A.6), so DECC$SHR and CMA$TIS_SHR are in scope. Q.4 is
B.13.

- **Q.1 DECC$SHR and CMA$TIS_SHR?** govax carries about 35 C library
  routines in Go and 8 in kernel.asm (DECC$MAIN, reached by JSB, among
  them), at the offsets kernel.asm gives. VMS's whole DECC$SHR vector
  (past `^X309C`) isn't captured, so an image would hold only the
  offsets govax knows. An image linked on VMS that calls an offset we
  don't hold would then fault in our vector, where today it gets
  NOTIMPL. *Recommended:* include them if subtask 1 can capture VMS's
  vectors (from 7.3's files or the simh VAX's ANALYZE/IMAGE), so every
  offset gets an entry, NOTIMPL where govax has nothing. Otherwise leave
  them emulated, with a follow-up.
- **Q.2 The XFC key.** B.4's (image, offset) key with two new XFC
  selectors, or today's shim codes frozen into the images?
  *Recommended: the key.*
- **Q.3 The bound on reading VMS's images.** A.5's item 1 reads only
  structure from VMS 7.3's files and the simh VAX's ANALYZE/IMAGE
  output: header, sections, GST, and each vector slot's form, never a
  routine's code. *Is that the line you want?*
- **Q.4 SECURESHRP.** Images VMS's LINK made name SECURESHRP in their
  list. *Recommended:* a minimal protected image of that name with no
  entries, so the name resolves to a file and nothing stays emulated for
  SECURESHR's family, unless the survey shows a program reaches
  something in it.
- **Q.5 A SYS$SHARE that already has one of VMS's own files.** On a
  system volume where someone copied VMS's own LIBRTL.EXE (say) into
  SYS$SHARE, should `sysvol` leave it (VMS's then runs, as a logical name
  would make it) or replace it? *Recommended: leave a file that isn't
  govax's, and say so once at startup.* Subtask 1 checks what `sysvol`
  does today.
- **Q.6 The phase's size.** Six to eight images make this a large phase
  (fourteen subtasks below). It stays one phase, as asked, with LIBRTL
  done end to end first (B.11). *Is that order right, or would you
  rather see MTHRTL follow LIBRTL before the smaller libraries?*

## Part C — subtasks

1. **The survey and the probe.** Write A.5's items 1–3 and 5–8 into Part
   A. Write the probe (A.5 item 4) as `testdata/rtl175`, with its README
   and a ttprobe.py script, for the author to run on the simh VAX. Revise
   Part B by what the survey found. *(done 2026-12-13: items 1–3 from
   the images, A.6; the probe written, dry-run on govax, and run on the
   simh VAX by the author; items 5–8, A.7.)*
2. **The probe's answers.** Fold the VMS run into Part A (A.8, what the
   probe settled) and Part B, and confirm the plan with the author.
   *(done 2026-12-13: A.8; B.1, B.5, B.6, and B.12 revised; B.14
   added; the author agreed to every revision.)*
3. **Dispatch by key.** `XFC$RTLSHIM` and `XFC$RTLJSB` in `cpu/xfc.go`,
   the registry by library and offset, and the NOTIMPL default, with Go
   tests at the instruction level (no image yet). *(done 2026-12-13)*
4. **The shared pieces.**
   - `internal/rtlimage`: its build, embedding, and `TestCommittedImage`
     harness.
   - `RTLSHIM.MAR` and its macro library.
   - The consistency-test harness (B.7), written once for every library.
   - The `builtinimage`, `embedzip`, and `sysvol` plumbing.
   *(done 2026-12-13)*
5. **LIBRTL.EXE, end to end.**
   - Its sources, options file, image, and build procedure.
   - LIB$CALLG moved from kernel.asm.
   - LIBRTL out of the emulated set; STARTUP.COM's INSTALL line.
   - LINK reading the file (B.9).
   - The copying and mapping loaders, `imagesymbol.go`, and the
     known-image rule.
   - The test fallout A.5's spike measured, settled: expected outputs
     updated, VMS oracles' differing cases listed with reasons.
   *(done 2026-12-13; B.9 revised, B.12 done for every library with an
   image)*
6. **LIBRTL2.EXE.** The same pattern, at its 17 offsets.
   *(done 2026-12-13)*
7. **MTHRTL.EXE,** with its 153 JSB entries.
   *(done 2026-12-13; 142 JSB entries, as B.12 and A.6 count them)*
8. **LBRSHR.EXE.** *(done 2026-12-13)*
9. **SECURESHR.EXE and SECURESHRP.EXE** (Q.4). *(done 2026-12-13)*
10. **HFSRTL.EXE,** govax's own ident (B.6). *(done 2026-12-13)*
11. **DECC$SHR.EXE and CMA$TIS_SHR.EXE,** with kernel.asm's routines
    moved into them (DECC$MAIN a JSB entry), their data symbols in
    writable sections (B.8), and every other entry NOTIMPL.
    *(done 2026-12-13)*
12. **The traceback, debugger, and image views,** held to the probe by
    an oracle (`TestRTL175Oracle`): the blank traceback rows with library
    PCs, SHOW CALLS, SHOW IMAGE, LIB$FIND_IMAGE_SYMBOL's distances,
    ANALYZE/IMAGE, DIRECTORY, and INSTALL LIST of the files.
    *(done 2026-12-13)*
13. **DECC$EXIT, settled by a probe** (added 2026-12-13, at the
    author's request). The exit probe (`testdata/exit175`) asks VMS 7.1
    what DECC$EXIT, DECC$__POSIX_EXIT, DECC$_EXIT, and DECC$__POSIX__EXIT
    give SYS$EXIT for each status, whether exit needs DECC$CRTL_INIT,
    and the order of atexit routines and exit handlers on the way out.
    Then DECC$EXIT (and what else the probe shows is practical in
    govax's minimal C library: DECC$_EXIT, DECC$ATEXIT, the POSIX forms)
    ends the image as VMS's does, held to the probe by an oracle.
    *(done 2026-12-13)*
14. **Documentation.** *(done 2026-12-13)*
    - VAX-VMS-INTERNALS.md's account of how a program reaches a run-time
      library.
    - USERS-GUIDE.md: SYS$SHARE's and SYS$SOURCES' contents, LINK, RUN,
      and a library rebuilt with its procedure.
    - Each Go package's `doc.go`.
    - CLAUDE.md's architecture map.
    - DEVIATIONS.md (the images run only on govax; the page counts).
15. **Close-out.** *(done 2026-12-13, the author's check pending)*
    - The speed compared with subtask 1's baseline.
    - The whole suite.
    - PLAN.md's summary; the candidate note marked done.
    - The author's hands-on checklist:
      - a program faulting in LIB$ and MTH$ routines at a terminal;
      - the debugger in a LIB$ call;
      - LIBRTL rebuilt with one routine moved to VAX code, through
        BUILDLIBRTL.COM;
      - an image linked on the simh VAX run on govax.

## Progress log

### 2026-12-13

- The phase planned, from the author's request and the four messages
  added while it was written (traceback columns as VMS's; the images'
  size their own; sources in SYS$SOURCES with a shim macro, rebuildable;
  every emulated library in scope). Part A's first pass, Part B's
  proposals, the open questions, and Part C written for review. No code
  changed.
- The author agreed to every recommended answer, and suspended for this
  phase the rule against reading VMS's images directly.
- **Subtask 1 (in progress):**
  - **The images.** The ten library files were copied off the VMS 7.1
    system disk into the session's scratch directory, outside the tree,
    with COPY/HOST/BINARY. They were read with govax's ANALYZE/IMAGE and
    a throwaway scanner, not committed. A.6 has what they showed.
  - **What that changed in Part B:** each library's own vector form
    (LBRSHR's 5-byte entries), the GSTs' symbol kinds and absolute
    symbols, and the data symbols (B.2, B.6, B.8). It also added
    SECURESHR's services (B.13).
  - **The probe.** `testdata/rtl175` was written: TB175.MAR, RTL175.COM,
    genscript.py and its script, exchange.cmd, copyout.cmd, README.md.
    TB175 assembled, linked, and ran on govax, every part. RTL175.COM
    and the debugger sessions D01 and D03 ran through govax's console on
    a scratch copy of the exchange volume.
  - **What the dry run showed:** a Go shim's condition has its caller's
    PC and frame, hence B.12. The libraries aren't images to govax's
    debugger (SHOW IMAGE, SET IMAGE). SHOW CALLS in a routine LIB$CALLG
    called stops at its own frame.

- **Subtask 1, finished:**
  - **The probe was run** on the simh VAX by the author, and its output
    copied out to `testdata/rtl175/vax` (`rtl175.raw`, TB175.EXE,
    TB175D.EXE, TB175.MAP, TB175.ANL). Subtask 2 reads it.
  - **govax's side** (A.7):
    - the emulated branch inventoried, piece by piece;
    - the P0 spike: five tests fail, four of them govax's own FORRTL
      goldens with two addresses each, and no VMS oracle;
    - the system volume's path for new files;
    - the speed baseline, whose two programs are kept in
      `testdata/rtl175/speed`.
  - **Two constraints from the activator:** the images must be linked
    position-independent, and the linked page count isn't relied on.
  - **A new candidate phase:** PLAN.md gained "Terminal scripts as a
    probe driver", from the author's question about ttprobe.py and
    `govax script` (VAX-VMS-INTERNALS.md's 12.4).

- **Subtask 2, the probe folded in** (A.8):
  - VMS 7.1 maps the seven libraries a program names in govax's order
    already, each at the page after the last.
  - A library's fault has the faulting instruction's PC; a signal has
    the PC after its CALLS of LIB$SIGNAL. Both are blank traceback rows,
    and the depth is the number of library frames: one for LIB$MOVC3,
    STR$COPY_DX, and DECC$STRLEN; two for MTH$ (CALLS or JSB) and
    LBR$INI_CONTROL.
  - The debugger names a frame in an image that isn't set `SHARE$name`,
    rel PC 0, and knows a library's symbols once its image is set.
  - Only MTHRTL has a logical name; CMA$TIS_SHR is installed without
    `/SHARED`; SECURESHRP is `/PROTECTED`.
  - **What changed in Part B:** STARTUP.COM's installs and MTHRTL's
    logical name (B.1); the debugger's view (B.5); the image ident
    strings (B.6); B.12 by family, MTH$'s errors through a VAX error
    routine for VMS's two frames; and the oracle's rules (B.14).
  - Checked against the images: all ten set `IHD$V_PICIMG`, so A.7's
    first constraint matches VMS. LBRSHR's first section is `SHRFXD`,
    but the image is PIC, and VMS 7.1 maps it at the high-water mark,
    as `imageBase` would.

- **Subtask 3, dispatch by key:**
  - **The selectors.** `cpu/xfc.go` has `XFC$RTLSHIM` (`^X06`, the key
    in R0) and `XFC$RTLJSB` (`^X07`, the key on the stack). They share
    XFC$SHIM's and XFC$JSBSHIM's bodies (`runShim`, `runJSBShim`) after
    the lookup: waits, callbacks, tail calls, and image exit work the
    same. `cpu.SystemServices` gained `RTLShim` and `RTLJSBShim`.
  - **The key.** `corevms/rtlkey.go` holds `RTLImages`, the libraries'
    numbers: LIBRTL 1, LIBRTL2 2, MTHRTL 3, LBRSHR 4, SECURESHR 5,
    SECURESHRP 6, HFSRTL 7, DECC$SHR 8, CMA$TIS_SHR 9. They are
    append-only, pinned by `TestRTLImageNumbers`, since the images carry
    them. `RTLKey` and `SplitRTLKey` convert. The shim table maps a key
    to its routine's code (`BindKey`).
  - **NOTIMPL.** A key of a library with no routine bound, or with a
    routine of the other kind (CALL or JSB), runs a routine from
    `SetMissing`. A key of no library is a reserved operand fault.
  - **Binding.** `machine/rtlkeys.go`'s `bindRTLKeys` binds every
    ShimTable routine with a code, at the machine's start. Its missing
    routines are librtl's NOTIMPL, naming the image's symbol at the
    offset, or "at LIBRTL2+^X30".
  - **Names.** The assembler knows `XFC$JSBSHIM`, `XFC$RTLSHIM`, and
    `XFC$RTLJSB`; HELP XFC describes the two new ones.
  - **Tests:** cpu's `xfcrtl_test.go` (instruction level), corevms's
    `rtlkey_test.go`, and machine's `rtlkeys_test.go`. The last includes
    an image-style stub run on a machine, which reaches DECC$ISASCII by
    key. The whole suite passes.

- **Subtask 4, the shared pieces:**
  - **`internal/rtlimage`,** a leaf (`TestLeaf`). It holds:
    - the `Libraries` list, empty until each library's subtask adds it;
    - `Find`, and `Image`, which reads each image once;
    - `Sources`;
    - per library, `OptionsFile`, `ImageFile`, and `BuildProcedure`
      (`build<name>.com`, BUILDLIBRTL.COM on the volume);
    - its embedding (`embed_files.go`, `embed_zip.go`; embedzip's
      targets).

    `mkrtl` is `go generate`'s command.
  - **`src/rtlshim.mar`, the macros:**
    - `$RTLDEF` and `$RTL_LIBRARY`;
    - the vector's `$RTL_VECTOR`, `$RTL_CALL`, `$RTL_JSB`, `$RTL_BRW`,
      `$RTL_SPARE`, `$RTL_DATA`, and `$RTL_FILL`, each checking its
      offset (`$RTL_AT`);
    - the stubs' `$RTL_CODE`, `$RTL_SHIM`, `$RTL_SHIM_R0`,
      `$RTL_JSB_SHIM`, and `$RTL_SPARE_SHIM`.

    Offsets are written as four hex digits, so a spare's routine can be
    named `RTL$$SPARE_0030`. The XFC is written `.BYTE ^XFC,...` with
    the macros' own symbols, so the sources are plain MACRO-32.
  - **`rtlbuild`** gained `MacroLibrary`, a source built into a macro
    library with `lbr` and searched before the system macros, as
    `MACRO X+RTLSHIM/LIBRARY` does, and `NoTraceback`. FTNRTL's and
    PLIGRTL's images are unchanged.
  - **`rtlimage/build`:**
    - `Build`: /NOTRACEBACK, the macro library, a fixed time.
    - `Check`, the B.7 harness: VMS's symbols at VMS's offsets; a stub of
      the right kind (CALL, JSB, keeping R0) with the right key behind
      each Go routine; VAX code behind each native one; each table's
      bytes; and no stub with another entry's key.
    - `expectFor`, a test helper, builds the expectation from
      `vmsdef.ImageSymbols` and `machine.ShimTable`.
    - `TestLibrariesMatchGovax` and `TestCommittedImages` run over
      `Libraries`.
    - A test library, `testdata` (TSTRTL), has one entry of each form.
      Its tests show the image is PIC, has no traceback, and builds the
      same twice. Check catches each kind of mistake, and a misplaced
      entry doesn't assemble.
  - **Plumbing:**
    - `builtinimage.Find` falls back to `rtlimage.Image`, so the
      locator's last resort has the libraries.
    - LINK's prefix table is untouched (B.9 is subtask 5's).
    - `sysvol` puts RTLSHIM.MAR in SYS$SOURCES and, per library, its
      image in SYS$SHARE and its modules, options, and procedure in
      SYS$SOURCES (`rtlImageFiles`).
  - **Noted for subtask 5:** a GST's order is the linker's own; LINK
    orders an image's fixup cells by VMS's GST order
    (`vmsdef.ImageSymbol.Order`). When LINK reads our file, check that
    the cells of a program linked against it come out in VMS's order.
  - **A flake:** `TestConsoleTerminalKeys` timed out once in the
    full-suite run and passed alone (1.7 s).

- **Subtask 5, LIBRTL.EXE end to end.**
  - **The sources** (`internal/rtlimage`), written once by a one-off
    generator, not kept:
    - `src/lib_vector.mar`: the three tables' bytes, then 290 entries
      to `^XC08` (LIB$GET_LOGICAL, govax's own, last).
    - `src/lib_shims.mar`: a line per Go routine or missing one.
    - `src/lib_callg.mar`: LIB$CALLG in VAX code.
    - `librtl.opt` (VMS's GSMATCH 1,14 and ident V06-001) and
      `buildlibrtl.com`.

    The generator read the GST kinds from VMS 7.1's LIBRTL.EXE
    (structure, under the phase's suspension). VMS gives thirteen
    entries a second name: twelve plain symbols, and COB$CNVOUT an
    entry point beside OTS$CNVOUT. RTLSHIM.MAR gained `$RTL_ALIAS` and
    `$RTL_ENTRY_ALIAS` for them, and the alias that is an entry point
    gets its own stub, with the same key. govax's GST now has VMS's 305
    symbols, each of VMS's kind, plus LIB$GET_LOGICAL. The image is
    15,872 bytes.
  - **A bug the GST showed:** VMS's OTS$$CVT_MUL is a JSB entry (a
    `JMP` slot, a plain symbol), but librtl's name rule made it a CALL
    one. `librtl.isJSBEntry` now lists it.
  - **Activation.** `machine.Emulated` is false for a library
    `rtlimage` has, and LIBRTL left `runtimeLibraries`. The locator then
    finds SYS$SHARE:LIBRTL.EXE (sysvol's copy) or the copy built into
    govax. STARTUP.COM installs it first, `/OPEN/HEADER_RESIDENT/SHARED`,
    so WHAT, installed with privileges, may use it.
  - **LINK** (B.9, revised above): `rtlFileSource` wraps govax's tables
    and `asVMSImage` describes the file as VMS's. Every link oracle,
    and the committed images, are unchanged.
  - **B.12, the condition in the library.** `Environment.inLibrary` is
    set while XFC$RTLSHIM or XFC$RTLJSB runs a routine. SignalFailure (a
    routine's own failure, never LIB$SIGNAL's condition) then raises
    the condition at the stub's XFC:
    - a CALL entry in the stub's frame, so the caller's handler sees
      depth 1;
    - a JSB entry in its caller's frame.

    `TestLibrtlConditionInLibrary` checks LIB$ADAWI's access violation:
    depth 1, the PC in LIBRTL. MTH$'s two frames are subtask 7's.
  - **The test fallout:**
    - LIB$FIND_IMAGE_SYMBOL's census (lib158) is held to VMS's exactly
      for LIBRTL, distances included, as the vector is now VMS's.
      LIB158F's image list starts with LIBRTL.
    - The mapped-image tests count the libraries' sections too.
    - The two missing-routine tracebacks start with a blank row at a
      LIBRTL PC. In the JSB case START's row is gone: the condition is
      in START's frame, at the library's PC, as on VMS.
    - The four goldens of runs on VMS's FORRTL.EXE (for83e, for83g,
      nml80e, for114x) were rewritten with their `_WRITE` variables.
      Every change is an address that moved up by LIBRTL's pages, or a
      traceback PC now in LIBRTL rather than the S0 stubs. They move
      again whenever an image ahead of FORRTL changes size.
    - Tests of the locator, LINK's sources, and builtinimage name
      FORRTL where they meant "a library govax stands for".
  - **`TestSystemLIBRTL`**, on a system volume:
    - LIBRTL comes from SYS$SHARE;
    - BUILDLIBRTL makes version 2, the committed image but for its
      times, and installs it in version 1's place;
    - a routine a site adds (LIB$SITE_HELLO, VAX code at `^XC10`) is
      built in, found by LINK in the file, and called.
  - `go test ./...` passes.
- **Subtask 6, LIBRTL2.EXE (done).**
  - **The vector** (`src/lib2_vector.mar`), at VMS's offsets:
    - six routines, `$RTL_CALL`, at `^X0` to `^X28`;
    - VMS's 26 spare entries, `^X30` to `^XF8`, each a stub that
      signals NOTIMPL;
    - the eleven translation tables, `$RTL_DATA`, from `^X100` to
      `^XB13`: ten of 256 bytes, and LIB$AB_CVT_U_O of 20.
  - **The tables' bytes.** librtl had them as names only (`missing.go`
    skipped LIBRTL2). They are now `tables2.go`, and `librtl.Table`
    carries a table's `Data`. They were read from VMS 7.1's LIBRTL2.EXE,
    under the phase's suspension. That is what a probe printing each
    table would show, and the LIB$ manual prints them too (tables LIB-8
    and LIB-10 to LIB-20). Each was checked against the manual's OCR,
    and `TestLIBRTL2Tables` checks how the tables agree:
    - the reversible pair undo each other, and agree with LIB$AB_ASC_EBC;
    - the upcase table undoes LIB$AB_LOWERCASE;
    - the overpunch and packed tables agree with one another.
  - **The image** is 5,120 bytes. Its GST is VMS's 17 symbols, each of
    VMS's kind and value, and its tables are VMS's byte for byte.
    GSMATCH and IDENTIFICATION are VMS 7.3's.
  - **Activation.** LIBRTL2 left `runtimeLibraries`, and STARTUP.COM
    installs it after LIBRTL. `BUILDLIBRTL2.COM` builds it again from
    SYS$SOURCES.
  - **`TestSystemLIBRTL2`.** A program translates a string through
    LIB$AB_LOWERCASE, which it addresses in the library's writable
    section. It runs against SYS$SHARE:LIBRTL2.EXE, and again after
    BUILDLIBRTL2 makes version 2. `rebuildLibrary` is now the check
    both libraries' build procedures share.
  - `go test ./...` passes.

- **Subtask 7, MTHRTL.EXE (done).**
  - **The vector** (`src/mth_vector.mar`) is VMS's 402 entries, `^X0`
    to `^XC88`, generated once from VMS 7.1's GST and slot forms (the
    phase's suspension):
    - 260 CALL entries and 142 JSB ones. The JSB ones are exactly the
      `MTH$..._Rn` names mthrtl's rule picks; the eleven `OTS$..._R3`
      names are CALL entries.
    - Two second names, MTH$IINT and MTH$JINT, are plain symbols
      (`$RTL_ALIAS`).

    The image is 22,528 bytes. Its GST is VMS's 404 symbols, each of
    VMS's kind and offset, and GSMATCH (LEQUAL 129,32781) and
    IDENTIFICATION ("VMS V6-002") are VMS's. Like VMS's, it uses LIBRTL
    and has a fixup section for it.
  - **B.12's two frames.** MTHRTL raises its own conditions in its VAX
    code, as VMS's does:
    - Each stub has an error path (RTLSHIM's new `$RTL_SHIM_SIGNAL`
      and `$RTL_JSB_SHIM_SIGNAL`, through `MTH_SHIMS.MAR`'s `$MTH_SHIM`
      and `$MTH_JSB_SHIM`).
    - A Go routine with a condition calls corevms's `SignalFromStub`.
      When the stub follows its XFC with a BVS, the condition is left
      for the stub: the XFC returns with V set, the argument list
      (condition, 1, user PC) pushed, and R0:R1 the result a
      continuing handler gives (the reserved operand, or 0.0).
    - The stub then calls `MTH$$SIGNAL` (`MTH_SIGNAL.MAR`), which
      calls LIB$SIGNAL. A JSB stub calls `MTH$$SIGNAL_JSB` first,
      whose frame stands in for the one a JSB routine lacks.
    - The handler sees depth 2 either way, the PC in MTHRTL after the
      CALLG, as VMS's T03 and T04 show.
    - Called from one of the console's stubs in S0, which has no BVS,
      `SignalFromStub` signals as before.
    - The exceptions an instruction would take (SS$_ROPRAND, SS$_ACCVIO,
      the floating and integer traps) keep subtask 5's one-frame rule.

    `TestMthrtlConditionInLibrary` checks MTH$SQRT and MTH$SQRT_R3 of
    -1.0: depth 2, the PC in MTHRTL, the user PC, and R0 ^X8000 after
    a continue. `build.Check` holds every MTHRTL stub to the error-path
    form (`Library.Signals`), and every other library's to the plain one
    (`TestCheckFindsErrorPaths`).
  - **Activation.** MTHRTL left `runtimeLibraries`. STARTUP.COM defines
    `MTHRTL` (system table, executive mode) as `SYS$SHARE:MTHRTL.EXE`,
    as VMS 7.1 does, and installs it.
  - **BUILDMTHRTL.COM** names its files `MTHRTL.EXE` and `MTHRTL.OPT`
    with their types. A bare `MTHRTL` is the logical name, on VMS too:
    LINK read the image as its options file. `TestSystemMTHRTL` checks
    the logical name, the program run against the file, and the
    rebuilt version 2.
  - **The fallout:**
    - The PL/I corpus's mathneg and powund tracebacks start with
      MTHRTL's two blank rows, as VMS's T03 does. Their `.out` files
      were changed by hand.
    - mthrtl's `TestHelpersFromAProgram` now finds the signal PC in
      the library, not at the return address.
  - `go test ./...` passes.

- **Subtask 8, LBRSHR.EXE (done).**
  - **The vector** (`src/lbr_vector.mar`) is VMS's:
    - 27 five-byte entries, an entry mask and a BRW (`$RTL_BRW`), at
      `^X0` to `^X8C`;
    - zeros at `^X19` and `^X55`, the two slots VMS leaves zero
      (`$RTL_FILL`);
    - LBR$GL_CONTROL and LBR$GL_RMSSTV, longwords of 0 at `^X200` and
      `^X204`. They are in a writable program section of the vector's
      cluster, so the linker starts them on the page after the vector,
      as VMS's are;
    - the 48 LBR$_ condition values as absolute universal symbols
      (`LBR$_NORMAL == ^X00268001`, and a UNIVERSAL= line each).

    The image is 3,584 bytes. Its GST is VMS's 77 symbols, flags
    included, and GSMATCH (LEQUAL 2,9) and IDENTIFICATION ("V09-20") are
    VMS's. Its sections are PIC (A.7), where VMS's are based at 0
    (`SHRFXD`). Nothing in it calls LIBRTL, so it has no fixup section;
    LINK describes it as VMS's anyway (B.9).
  - **Check** reads a demand-zero section's bytes as zeros. The
    longwords' page is all zeros, so the linker leaves it out of the
    file.
  - **Activation.** STARTUP.COM installs it after MTHRTL.
    `TestSystemLBRSHR` opens and closes HELPLIB.HLB through it. The
    program ends with LBR$_NORMAL, which LINK took from the image's
    absolute symbols, and the test also checks BUILDLBRSHR's rebuild.
  - VMS's two-frame fault in LBR$INI_CONTROL (T07) stays one frame
    here, the listed difference B.12 names.
  - `go test ./...` passes.

- **Subtask 9, SECURESHR.EXE and SECURESHRP.EXE (done).**
  - **SECURESHR** (`src/sec_*.mar`, library 5) has VMS 7.1's 38
    entries, `^X0` to `^X128`. VMS's GST makes 15 of them plain symbols
    at CALL-form slots: the rights database services, $CHANGE_CLASS,
    $CHECK_ACCESS, $GETUAI, $SETUAI, $CREATE_USER_PROFILE, and
    $SEND_SECSRV_MESSAGE, which on VMS SECURESHRP carries out.
    - RTLSHIM's new `$RTL_CALL_PLAIN name,off,routine` gives each its
      kind: a label (UNIVERSAL=), not a `.TRANSFER`, and the routine
      behind it named SEC$ for the service.
    - GSMATCH LEQUAL 1,2 and IDENTIFICATION "X-6", VMS's.
  - **SECURESHRP** (`src/secp_*.mar`, library 6) has its 19 entries,
    all NOTIMPL, LEQUAL 1,1, "X-6". PROTECT=YES precedes the one
    cluster that holds both modules, so every section is protected, as
    VMS's are; the stubs in the default cluster weren't, at first.
    STARTUP.COM installs it `/PROTECTED`, then SECURESHR.
  - Both GSTs are VMS's exactly. B.13's "VAX code calling the service
    through the P1 vector" has no case: none of the 38 services is in
    govax's P1 vector.
  - **securertl** lists all 38 entries, the 34 govax lacks with no
    routine, so a call names its service in the NOTIMPL message rather
    than `SECURESHR+^X80`. LINK now finds SYS$GETUAI and the rest in
    SECURESHR, as VMS's LINK does, where it said the symbol was
    undefined before.
  - **A difference:** govax's SECURESHR doesn't use SECURESHRP, since
    nothing in it calls SECURESHRP, where VMS's names it among its
    images. A program's link lists SECURESHRP after SECURESHR anyway
    (`vmsdef.ImageUses`), so only ANALYZE/IMAGE of SECURESHR.EXE shows
    it.
  - **`TestSystemSECURESHR`** checks:
    - SECURESHRP is installed protected;
    - a program calling SYS$GETUAI links, runs against both files, and
      gets SYS$GETUAI's NOTIMPL;
    - both build procedures rebuild their libraries.
  - `go test ./...` passes.

- **Subtask 10, HFSRTL.EXE (done).**
  - **The vector** (`src/hfs_*.mar`, library 7) is hfsrtl's 20 entries,
    8 bytes apart, in the order they were added. The ident is govax's:
    GSMATCH LEQUAL 1,1 and IDENTIFICATION "V1.0". The minor id rises
    by one with each entry the vector gains, and
    `TestHFSRTLMatchControl` holds it to the vector's length (1 for the
    first 20).
  - **LINK describes HFSRTL from its file.** `rtlFileSource.Image` falls
    back to the library's file when the tables have no VMS description
    of it. govax's own builds (`BuiltinSources`) wrap the tables the
    same way, with the copies built into govax, so BUILDDCLSHR still
    makes the committed images.
    - Before, a program recorded HFSRTL as an image LINK had no header
      of: ident 0,0, match control ALWAYS, no pages.
    - Now it records 1,1 LEQUAL. DCLSHR.EXE and TYPE.EXE were rebuilt
      (`go generate ./internal/dclshr`) and changed only there.
  - **The activator** (`identMatches`): ALWAYS now takes any image,
    whatever its own control. Before, the controls had to agree, so
    every image linked against HFSRTL until now (0,0 ALWAYS) would be
    refused by HFSRTL.EXE's LEQUAL. VMS's rule for ALWAYS against
    another control was never tried, so this is unconfirmed.
    `TestIdentMatches` holds the rules.
  - A program linked against a later govax's new HFSRTL entry, run on
    an earlier govax, is now refused at activation (SS$_SHRIDMISMAT).
    Before, it reached the unresolved stub's NOTIMPL at the call.
  - **Activation.** HFSRTL left `runtimeLibraries`, and STARTUP.COM
    installs it last of the libraries. `TestSystemHFSRTL` runs TYPE.EXE,
    which uses HFSRTL, against SYS$SHARE's file before and after
    BUILDHFSRTL.
  - `go test ./...` passes.

- **Subtask 11, DECC$SHR.EXE and CMA$TIS_SHR.EXE (done).**
  - **DECC$SHR's vector** (`src/dec_*.mar`, library 8) is VMS 7.1's
    whole vector, 1,024 slots to `^X1FF8`, written from its GST:
    - 584 CALL entries; 24 CALL-form slots VMS makes plain symbols
      (DECC$LABS, DECC$MEMMOVE, ...), through `$RTL_CALL_PLAIN` with
      routines named `DEC$`; DECC$MAIN and DECC$MAIN_ARGS as JSB
      entries, plain symbols as on VMS;
    - 424 spares: 30 among the entries and every slot from `^X13B0`.
      VMS's all jump to one routine; govax's each signal NOTIMPL;
    - the data on the next page, `^X2000` to `^X30B3`, each of the 45
      cells at VMS's offset (a `$DEC_AT` check), writable and private;
    - the 102 absolute symbols (`C$_` values, `SHELL$K_`,
      `C$V_CTYPEDEFS`, `CC$_GFLOAT`) as universal symbols.

    GSMATCH LEQUAL 2,1 and "X7.1-1" are VMS's. Every uppercase name,
    its value, its kind, and its slot's form match VMS's GST (757
    symbols), compared with the scratch scanner.
  - **A difference: the lowercase names.** VMS's GST names nearly
    every symbol twice, the second in lowercase (`decc$strcpy`, 654 of
    them), for programs compiled /NAMES=AS_IS. govax's MACRO-32 and
    LINK's options make every name uppercase, so govax's image lacks
    them. A program compiled that way on VMS runs against govax's
    image, which has the entries at the same offsets, but can't be
    linked against it on govax.
  - **kernel.asm's routines** are in `DEC_CRTL.MAR`, VAX code: DECC$MAIN
    (RSB), DECC$EXIT, STRLEN, STRCPY, STRCAT, and CALLOC.
    - strcpy and strcat now return dst, as C's do. kernel.asm's, which
      the console's programs still use, return a length.
    - exit still returns to its caller, as kernel.asm's did, rather
      than ending the image: ending it needs SYS$EXIT, which the
      library, linked /NOSYSLIB, can't name. A follow-up.
    - The character class table follows the data, and
      DECC$$GA___CTYPET's `.ADDRESS` points to it.
      DECC$$GL___CTYPEA is 1. VMS sets the other pointers as a program
      starts; govax's are zero.
    - kernelLinks keeps the routines' code-0 rows, so that
      `TestLibrariesMatchGovax` finds VAX code at their entries. The two
      data rows went.
  - **The Go routines** keep govax's names in `corevms.CRTLLinks`.
    DECC$PRINTF and DECC$SPRINTF are at VMS's DECC$DPRINTF and
    DECC$DSPRINTF (D_floating's printf, DEC C's default): a program
    names either. LINK finds VMS's name in the file.
  - **CMA$TIS_SHR's vector** (`src/cma_*.mar`, library 9) is VMS's:
    - seven empty slots, with CMA$DECC$G_REENTRANCY at `^X14` among
      them. So the vector psect is writable and private, as VMS's is;
    - 60 CALL entries from `^X38`;
    - spares to `^X2E8`.

    GSMATCH LEQUAL 1,5 and "V3.13-560" are VMS's. All 61 symbols match
    VMS's GST.
  - **errno** is a longword in CMA$TIS_SHR's own writable psect
    (`CMA_ERRNO.MAR`). CMA$TIS_ERRNO_GET_ADDR and TIS$ERRNO_GET_ADDR
    return its address. CMA$TIS_VMSERRNO_GET_ADDR and
    TIS$VMSERRNO_GET_ADDR return vaxc$errno's, the next longword.
    kernel.asm had the first only, one cell for the whole system. The
    other 56 routines signal NOTIMPL.
  - **Activation.** Both left `runtimeLibraries`. STARTUP.COM installs
    DECC$SHR /OPEN/HEADER_RESIDENT/SHARED, and CMA$TIS_SHR
    /OPEN/HEADER_RESIDENT only, as VMS 7.1 does (B.1).
  - **`TestSystemDECCSHR`** links a program against both and runs it
    before and after both build procedures. The program:
    - sets and reads back errno;
    - calls strcpy, strcat, and strlen;
    - reads the class table through DECC$$GA___CTYPET;
    - prints with DECC$DPRINTF.

    The test also checks that CMA$TIS_SHR isn't installed /SHARED.
  - `go test ./...` passes. multitest's `TestScriptTerminalWaitInput`
    failed once under the full suite's load ("WaitingForInput held
    while LOOP.COM was writing"), then passed alone and with its
    package: a timing flake, nothing of this subtask's.

- **Subtask 12: the traceback, debugger, and image views.**
  `TestRTL175Oracle` (`internal/console/rtl175oracle_test.go`, package
  `console_test`, over `consoletest.NewSystem` for the real debugger)
  replays the probe's T01–T08, D01–D03, I01, and X01 on govax. It runs the T
  and D cases twice: with TB175 as govax's MACRO and LINK build it, and
  with VMS's own `vax/tb175.exe` and `tb175d.exe`, linked on VMS against
  VMS's libraries, running against govax's.
  - **How the outputs are compared.** The libraries' code and sizes
    aren't VMS's, so each address is compared by what it is:
    - in the main image, exactly;
    - in a library's vector or data, by the library and its offset;
    - in a library's code, by the library alone;
    - in P1, as P1.

    Any other longword (a condition value, a count) is compared exactly.
    A PSL's FPD bit and condition codes are masked (A.8). Under the
    debugger its trace bit is masked too: VMS's debugger steps past a
    breakpoint's instruction with T set, so D03's ACCVIO there has
    `PSL=03C00010`.

    What the masks hide is held by relations instead:
    - the mechanism array's frame is the main routine's FP;
    - a blank traceback row has its rel PC equal to its abs PC;
    - FREP0VA is the page after the last image.

    A step that compares nothing would pass, so the test also checks the
    number of steps compared.
  - **The JSB entries' signal (T04).** The JSB stub's error path called
    `MTH$$SIGNAL` with three arguments, so the frame above the library's
    was the stub's. It now does `CALLS #4,ERROR`, the JSB return address
    the fourth longword. `MTH$$SIGNAL_JSB` (`mth_signal.mar`) moves that
    address into its own frame's saved PC, then calls `MTH$$SIGNAL` with
    the three condition arguments. The frame above the library's is now
    the program's, at the user PC, as on VMS: T04's two blank rows and
    its handler's words match T03's.
  - **A library's condition, to the debugger.** A condition a library
    raises (from Go, inside a library) reaches the debugger at the
    signal array's PC, in the library (`conditionDispatch.inLibrary`).
    It is worded "at" for a hardware condition and "preceding" for any
    other. D01's "break on exception at SHARE$LIBRTL+off" and D02's
    "preceding SHARE$MTHRTL+off" match. An exception at a routine's
    first instruction is "at routine NAME" (D03's FAULT).
  - **SET IMAGE, as VMS's debugger has it** (`machine/libsymbols.go`).
    Only the main image is set at first. SET IMAGE name makes name the
    current image, and the main image's symbols are no longer set.
    - A library with no debug symbols is known by its global symbol
      table (`dbgsym.ReadGlobals`, read from its file once and kept with
      its ICB). ReadGlobals relocates the GST's relocatable symbols to
      where the image is loaded and keeps its constants as they are.
    - Before SET IMAGE a library's names are unknown: SET BREAK MTH$SQRT
      is `%DEBUG-E-NOSYMBOL`. After it, "break at routine MTH$SQRT", and
      SHOW SYMBOL/ADDRESS gives VMS's form.
    - The console's own names for the libraries' routines (the shims'
      stubs, kernel.asm's routines) are hidden from a program's debugger
      session (`Machine.HiddenFromDebugger`, the evaluator's `Hidden`).
  - **SHOW CALLS.** A frame in an image that isn't set is a ` SHARE$NAME`
    row, routine and line blank, rel PC 00000000
    (`dbgcalls.go`'s `shareCallRow`). With a library set, a frame whose
    PC is in one of its GST's entries is named by that entry, with its
    rel PC from the entry. D02's `SHARE$MTHRTL  MTH$SQRT  00000002` and
    D03's FAULT, LIBRTL's frame, and TB175 match. That last answers the
    follow-up on SHOW CALLS under LIB$CALLG: LIB$CALLG is in LIBRTL.EXE
    now, and its frame shows.
  - **Names from the image's GST.** The disassembler's names for a
    library's addresses, and a G^ fixup cell's name, come first from
    the loaded image's own GST (`Machine.globalNameAt`); govax's tables
    (`sharedName`) are the fallback. LIBRTL+958 is now COB$CVTDP_R9,
    the first name LIBRTL's GST gives that entry, as VMS's does, not
    OTS$CVTDP_R9 (`TestSharedImageReference`).
  - **INSTALL LIST/FULL (I01).** Each library's name and flags match
    VMS's. VMS's LIBRTL, LIBRTL2, and MTHRTL each have one global
    section, where govax's had two: their options files made the vector
    a cluster of its own, which split the shared code into two sections.
    Naming the vector's object first in the default cluster keeps the
    vector at the image's start in one section. HFSRTL's options file
    does the same.
    - Each of the four images is a page smaller.
    - LIBRTL's code moved 0x1F0 lower within LIBRTL, and every library
      after it one page lower.
    - The four FORRTL goldens were rewritten. Every change was checked
      to be one of those two shifts.

    SECURESHRP's count (VMS 3, govax 1) and DECC$SHR's (VMS 4, govax 2)
    are listed differences: govax's sections are its own layout, and a
    program sees neither. The access and sharing counts are left out of
    the comparison; they count the processes that ran before.
  - **How a program's image names the libraries (X01).** VMS's
    ANALYZE/IMAGE of TB175.EXE (`vax/tb175.anl`) and its full map list
    every library's sections. Two of govax's ISDs differed:
    - CMA$TIS_SHR_001 was 2 pages, VMS's 3;
    - LBRSHR_001 was `ISD$K_SHRPIC`, VMS's `SHRFXD`.

    LINK takes a library's description from VMS's image where `vmsdef`
    has it (B.9). It had LIBRTL's and SECURESHR's section lists, not the
    rest. `vmsdef.SharedImageSections` now has MTHRTL's, LBRSHR's,
    CMA$TIS_SHR's, and DECC$SHR's too, from VMS's map of TB175.
    `KnownImages` has DECC$SHR and CMA$TIS_SHR (pages, ident, symbol and
    section counts), and `ImageUses` the images each uses.
    - govax's TB175.EXE now has VMS's ISDs: every type, flag, page
      count, name, and ident. The oracle's X01 check holds it there.
    - The map's Image Section Synopsis matches VMS's line for line, and
      its image section count is VMS's 40.
    - FCALC.EXE and PCALC.EXE, which use LBRSHR, changed by one byte
      each, LBRSHR_001's type. They were rebuilt.
    - **A bug fixed on the way:** ANALYZE/IMAGE and /OBJECT
      `/OUTPUT=SYS$OUTPUT` wrote the report to a file. It now shows the
      report at the terminal, then the count of errors, as
      ANALYZE/RMS_FILE does (`TestAnalyzeToSysOutput`). That /IMAGE
      shows the count there is unconfirmed.
  - **The listed differences** (`rtl175Differences`), each with its
    reason:
    - T07: LBR$INI_CONTROL is one Go routine, one frame deep, where
      VMS's calls another of LBRSHR's routines. The depth and VMS's
      second blank row are left out.
    - D01–D03: the banner (govax's own), and SHOW IMAGE's rows for VMS's
      debugger's own images and its totals line.
    - At a break on an exception, govax is paused in the condition
      dispatcher, where its debugger takes the break, so SHOW CALLS and
      EXAMINE %PC there aren't compared.
  - **What isn't replayed:**
    - S00's DIRECTORY sizes, since the images' sizes are govax's own.
      govax has no UVMTHRTL or VMTHRTL. Its SHOW LOGICAL answers match
      VMS's: only MTHRTL has a name.
    - The rest of LINK's map: its statistics count what VMS's LINK read
      (STARLET.OLB's SYS$P1_VECTOR, DECC$SHR's lowercase names), as in
      subtask 5.
  - **Unconfirmed:**
    - A frame is named by a library's entry only while its PC is within
      the entry's 8-byte vector slot (`vectorSlot`). D02 shows rel PC 2,
      and nothing past the vector.
    - A SHARE$NAME+offset is measured from the image's lowest address.
    - Where two GST names share an entry, the table's first is shown.
  - `go test ./...` passes.

- **Subtask 13, begun: the exit probe.** At the author's request,
  DECC$EXIT is to end the image as VMS's does, as correctly as govax's
  minimal C library allows, settled by a probe. `testdata/exit175`
  (README, `ex175.mar`, `exit175.com`, `genscript.py` and its
  `exit175.script`, `exchange.cmd`, `copyout.cmd`) calls VMS 7.1's own
  DECC$SHR as a black box. EX175 declares an exit handler, which writes
  the status the image's exit was given, then calls one of the four exit
  entries with a status. Options call DECC$CRTL_INIT first, and register
  two atexit routines. The 35 cases cover:
  - exit's mapping of 0, 1, 2 to 4, SS$_ABORT, 255, 256, `%X10000001`,
    `%X10000002`, RMS$_FNF, and -1, with and without DECC$CRTL_INIT;
  - the POSIX exit's, for C$_EXITn;
  - `_exit`'s, and whether it runs atexit routines;
  - the order of the atexit routines and the exit handler;
  - the main routine's own return, for comparison.

  The dry run on govax assembled, linked, and ran every path: today
  DECC$EXIT returns and the image ends with SS$_NORMAL, and DECC$ATEXIT,
  DECC$CRTL_INIT, and the POSIX entries signal NOTIMPL. The subtasks
  after it were renumbered: documentation is 14, close-out 15.

- **Subtask 13, done: DECC$EXIT, by the exit probe.** The author ran
  `testdata/exit175` on the simh VAX. Its answers are in its README.
  In short:
  - exit and `_exit` give SYS$EXIT 0 as SS$_NORMAL and anything else as
    it is;
  - the POSIX forms take the low byte n and give C$_EXITn,
    `%X0035A000` + 8n (n = 1 an inhibited error, 2 to 255 successes),
    or SS$_NORMAL for 0;
  - atexit routines run last first from the library's own exit handler,
    declared at the first atexit call, so after exit, `_exit`, and the
    main routine's return alike;
  - none of it needs DECC$CRTL_INIT, which returns 10.

  The author's notes (from a secondary summary, not a DIGITAL manual)
  give exit's whole framework. In order, exit(status):
  1. runs the routines atexit() registered, last first;
  2. flushes and closes the C streams and files, and deletes tmpfile()'s
     files;
  3. in a vfork() child, goes back to the parent's context instead of
     ending;
  4. turns status into a condition value;
  5. calls SYS$EXIT with it, which runs the $DCLEXH handlers and ends
     the image.

  The probe showed step 1 is done by an exit handler, during step 5.
  govax's DECC$SHR has no streams or vfork, so steps 1, 4, and 5 are
  what exit does now.

  What changed:
  - **DEC_CRTL.MAR** has, in VAX code, DECC$EXIT and DECC$_EXIT (one
    routine), DECC$__POSIX_EXIT and DECC$__POSIX__EXIT (one routine),
    DECC$ATEXIT with its exit handler and a private writable psect of
    32 slots (C's least), and DECC$CRTL_INIT. Their shim lines left
    DEC_SHIMS.MAR. exit no longer returns.
  - **SYS$EXIT and SYS$DCLEXH** resolve, with /NOSYSLIB, from govax
    LINK's own tables (the P1 vector). VMS's LINK would need
    STARLET.OLB's SYS$P1_VECTOR named. govax's reproducible build takes
    only object modules in an options file, and the library runs only
    on govax, so DECC$SHR.OPT says so instead.
  - **Facility 53, C** (`vmsdef.CFacility`), so F$MESSAGE and $PUTMSG
    show "%C-E-NOMSG" as VMS 7.1's did.
  - **NOTIMPL names an entry from the image's GST** when govax's tables
    lack it (`rtlImageEntry`): "DECC$ABORT", not "routine at
    DECC$SHR+^X510" (`TestRTLKeyRoutineFromImage`).
  - **`TestExit175Oracle`** replays all 35 cases with govax's EX175 and
    with VMS's `vax/ex175.exe`, each case's output and $STATUS line by
    line. The one listed difference is E11's $STATUS: after an exit
    status of -1, VMS's DCL set `%X00038004`, %CLI-F-NOMSG. That is a
    rule of DCL's that one value doesn't show (a follow-up).
  - The first build's atexit handler called `@ATEXIT_ROUTINES[R2]`,
    which is deferred-indexed: it indexes the address the table's first
    longword holds, not the table. The oracle caught it (ROPRAND); the
    handler now loads the routine's address first.
  - `go test ./...` passes.

- **Subtask 14, the documentation** (done 2026-12-13):
  - VAX-VMS-INTERNALS.md: 10.5 rewritten for the libraries as images
    (the vector and the stub, the key, the four kinds of stub, the
    routines in VAX code, where a condition is, the console's stubs and
    their codes, the libraries govax stands for without an image); 2.3's
    introduction and package table (`rtlimage`); 10.1's XFC table (06
    and 07); 10.6's callback rule (a stub's key or code); 10.10's
    bullets; 11.10's locator list, fixups, driver step, and
    LIB$FIND_IMAGE_SYMBOL; 11.11's bullets; the source map.
  - USERS-GUIDE.md: the overview's run-time library bullet; STARTUP's
    installs; SYS$SHARE's and SYS$SOURCES' contents; a new "Rebuilding
    a run-time library" section (BUILDLIBRTL.COM, moving a routine to
    VAX code); tracing's four instructions; the activator's locator
    rules and idents; how a program reaches the library, a library
    condition's traceback row, and SHOW SHIM; installed images.
  - `machine` and `corevms` doc.go (rtlimage's own was written in
    subtask 4; cpu's selectors are documented in `xfc.go`, and HELP XFC
    has 06 and 07 since subtask 3).
  - CLAUDE.md: `internal/rtlimage` in the map, with its oracles, in the
    `go generate` list, and the phase in the overview.
  - DEVIATIONS.md: a Phase 175 entry (the images run only on govax; the
    sizes govax's own while LINK records VMS's; one frame for VMS's
    several; tracing; the debugger at an exception; the vector slot
    rule; SYS$EXIT's resolution; E11's $STATUS; exit without streams).

- **Subtask 15, the close-out** (done 2026-12-13, the author's check
  pending):
  - **The speed** (`testdata/rtl175/speed`, its README): CALLS, 200,000
    calls of LIB$MOVC3, takes 133 ms and 1,800,020 instructions, against
    the morning's 115 ms and 1,600,020, and 121 ms for a build from just
    before the phase rerun now. The difference is one instruction a
    call, the vector entry's JMP, at the same 13.5 million instructions a
    second. LOOP is unchanged, 35 ms.
  - **The whole suite** passes (`go test ./...`, after subtask 14; the
    close-out changed only documents).
  - **PLAN.md**: the phase's summary, its row, and the candidate note
    marked done.
  - **A dry run of the author's checklist** on a scratch system:
    - LIB$MOVC3 moved to VAX code: its line deleted from LIB_SHIMS.MAR,
      a module LIB_MOVC3.MAR (`MOVC3 @4(AP),@8(AP),@12(AP)`) added to
      BUILDLIBRTL.COM and LIBRTL.OPT, and `@SYS$SOURCES:BUILDLIBRTL`
      made LIBRTL.EXE;2 and installed it. A program moving four bytes
      exited with them as its status, and CALLS ran eight instructions
      a call (the JMP, MOVC3, and RET in the library), 115 ms.
    - At a terminal, LIB$MOVC3 from address 0 (in the rebuilt library,
      so the MOVC3 itself faulted) showed ACCVIO with LIBRTL's PC and
      its blank traceback row; MTH$SQRT of -4.0 showed
      %MTH-F-SQUROONEG, "user PC", and MTHRTL's two blank rows.
  - **An observation outside the phase:** `govax --stats`'s "Process CPU
    Time" for `govax run` is 1 ms per instruction (30m0s for CALLS's
    1,800,020); a build from before the phase shows the same (26m40s
    for 1,600,020).

## Where things stand

- **The author's hands-on check** (Phase 175's last step):
  1. **A program faulting in LIB$ and MTH$ routines at a terminal.** A
     program that passes LIB$MOVC3 an address it can't read, and one that
     calls MTH$SQRT with a negative value: each shows its message and a
     traceback with the library's row (blank module and routine, rel PC
     equal to abs PC), MTH$SQRT with "user PC" and two of MTHRTL's rows.
  2. **The debugger in a LIB$ call**, as the probe's D01 and D02 did:
     RUN/DEBUG a program whose LIB$MOVC3 call faults; at the exception,
     SHOW CALLS (a SHARE$LIBRTL row), SHOW IMAGE (LIBRTL listed), SHOW
     SYMBOL/ADDRESS LIB$MOVC3 before and after SET IMAGE LIBRTL; and
     SET BREAK MTH$SQRT, refused before SET IMAGE MTHRTL and taken
     after it.
  3. **LIBRTL rebuilt with one routine moved to VAX code**, by
     BUILDLIBRTL.COM's own steps: delete the routine's line from
     SYS$SOURCES:LIB_SHIMS.MAR, write it in LIB_name.MAR, add that to
     BUILDLIBRTL.COM and LIBRTL.OPT, `@SYS$SOURCES:BUILDLIBRTL`, and run
     a program that calls it. Delete LIBRTL.EXE;2 afterward (or start
     with `--system-initialize`) to go back.
  4. **An image linked on the simh VAX run on govax**: a program linked
     there against LIBRTL and MTHRTL, copied with `COPY/BINARY`, runs
     against govax's libraries with no logical names defined.
- **A follow-up: DCL's $STATUS for some exit statuses.** After an image
  exited with -1, VMS 7.1's DCL set `$STATUS` to `%X00038004`
  (%CLI-F-NOMSG) and showed no message; govax's keeps `FFFFFFFF`
  (`testdata/exit175`'s E11). A probe of DCL with more values (bits 29
  to 31 set, facility 4095, severities 5 to 7) would show the rule.
  *(Resolved in Phase 211, subtask 14: `testdata/svc211`'s X cases
  showed it, and dclshell's `imageStatus` follows it.)*
- **A follow-up: the rest of exit's framework.** The C library's streams
  and vfork (the author's notes, subtask 13's log) aren't in govax's
  DECC$SHR. When they are, exit flushes and closes the streams before
  SYS$EXIT, as VMS's does.
- **Later:** the four FORRTL goldens hold absolute
  addresses inside FORRTL and the libraries ahead of it, so they were
  rewritten again in subtask 12. Masking them by image and offset, as
  `TestRTL175Oracle` does, would save rewriting them each time a library
  changes size (a routine moved to VAX code, say).
- *(Resolved in subtask 12:* `sharedName`'s callers answer from the
  loaded image's GST first; SHOW CALLS under LIB$CALLG shows LIBRTL's
  frame. *In subtask 13:* DECC$EXIT ends the image; NOTIMPL names an
  entry from the image's GST.)

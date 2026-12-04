# Phase 126 — PL/I storage classes and based data

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), written
2026-12-01 and accepted under the author's standing instruction ("The
review"); subtasks 2 to 11 done 2026-12-01. "Where things stand", at the
end, is the follow-up list. Needs Phase 125. Part of the PL/I program laid out in
`PHASE-119 - PLI support.md` (Decisions 9, 13).

## Goal

The storage classes beyond AUTOMATIC and STATIC, and PL/I's pointer
world, as the 1983 manual's chapter 9 and the User's Guide's chapters 15
and 18 describe them:

- **BASED** variables, with and without a default pointer, `P->X`
  references, chained `P->Q->X`; **POINTER** values, ADDR, NULL;
- **ALLOCATE** and **FREE** of based variables (with `SET`), in the heap
  or `IN` an **AREA**; **OFFSET** values relative to an area, the OFFSET
  and POINTER built-ins, AREA assignment, the AREA condition's behavior
  as the manual gives it (an ERROR when an area is full);
- **CONTROLLED** variables: ALLOCATE pushes a generation, FREE pops it,
  ALLOCATION counts them;
- **DEFINED** variables (simple and overlay defining, POSITION), and the
  manual's matching rules for based references (9.5.7);
- **REFER** in based structures (self-defining structures);
- **UNION**;
- **EXTERNAL** variables shared between compilations and with FORTRAN
  COMMON and MACRO psects; **GLOBALDEF** (with a psect name),
  **GLOBALREF**, **READONLY**, **VALUE**;
- the storage built-ins INT, POSINT, SIZE, STRING of aggregates, UNSPEC
  of any variable. *(STRING of aggregates, built-in and pseudovariable,
  and UNSPEC of the computational types moved to Phase 124 by its
  review; UNSPEC of pointers, offsets, areas, and the rest stays here.)*

## Non-goals

- AREA's full-PL/I features the manual doesn't name.

## What exists

- Phase 121's declarations and layouts of these classes; LIBRTL's
  LIB$GET_VM, LIB$FREE_VM, and zones; FORTRAN's COMMON psects and
  Fortran 90's pointer machinery as models.

## What must be created

- GOVAX$PLIRTL's storage module (`plig_storage.mar`): heap allocation through
  LIB$GET_VM, AREA management (an area's header and free list inside the
  area itself, so areas can be moved and written to files, as PL/I
  requires), CONTROLLED generation stacks;
- the compiler's based references, REFER's run-time member offsets,
  DEFINED's address arithmetic, GLOBALDEF/GLOBALREF symbol definitions.

## What must be carried forward

- An AREA's layout is GOVAX$PLIRTL's and documented in PLI-MANUAL.md, since programs
  may write areas to files and read them back.

## Design notes

- **AREAs**: an area is a contiguous block with a header (size, free
  list head as offsets) and blocks addressed by OFFSET, so an area keeps
  meaning after it's copied; ALLOCATE IN finds a block first fit.
- **REFER**: a based structure's member extents are read from the
  structure itself at each reference; the compiler computes offsets of
  later members at run time and comments the arithmetic.
- **GLOBALREF VALUE** names a link-time constant (as `SS$_NORMAL` is),
  so `IF STATUS = SS$_NORMAL` compiles to a compare with `#SS$_NORMAL`.

## Open questions

- The heap: LIB$GET_VM's default zone or a zone of GOVAX$PLIRTL's own.
- How ALLOCATE of a CONTROLLED array with run-time bounds records them.

## Subtasks

Revised by the survey (A.14, question 14) and accepted at its review.

1. **Survey** (done 2026-12-01; accepted, "The review"): chapter 9,
   10.2.2.2, 19.2's storage built-ins, the User's Guide's 18.1 and 18.2
   and its messages, written as Part A.
2. **POINTER, BASED, ADDR, NULL** (done 2026-12-01): pointer values, `P->X` and
   `P->Q->X`, a based variable's own locator, based scalars, arrays, and
   structures with constant extents, = and ^=.
3. **ALLOCATE and FREE** (done 2026-12-01) in the heap: SET, the declared locator,
   extents computed at ALLOCATE (a based CHARACTER(N)), a block's size
   kept in a hidden header for FREE.
4. **AREA and OFFSET** (done 2026-12-01): area storage and assignment, offsets and their
   conversions to and from pointers, OFFSET() and POINTER(), a based
   variable located by an offset, null offsets.
5. **CONTROLLED** and ALLOCATION (done 2026-12-01): generations stacked by GOVAX$PLIRTL,
   ADDR of a generation, ERROR with none.
6. **DEFINED and POSITION** (done 2026-12-01): simple and string overlay defining, a base
   reference's subscripts evaluated at each use, the VAX's looser
   matching; UNION checked in the IR.
7. **REFER** (done 2026-12-01; REFER'd arrays left, see the log): a based structure's extents read from its own members.
8. **Sharing storage** (done 2026-12-01): EXTERNAL with FORTRAN COMMON and MACRO psects,
   GLOBALDEF(psect), GLOBALREF VALUE as a link-time constant.
9. **The storage built-ins** (done 2026-12-01): SIZE, INT and POSINT (and their
   pseudovariables), UNSPEC of pointers, offsets, and areas.
10. **End to end** (done 2026-12-01): a linked list and a tree in the heap, the User's
    Guide's Sample Program 18-1 managing an area, a program sharing data
    with a FORTRAN routine.
11. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on storage; PLI-MANUAL.md's
    chapter 8; HELP PLI's topic.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A: the 1983
  manual's chapter 9 (storage classes, 9.5's based variables, pointers,
  areas and offsets, ALLOCATE and FREE, 9.5.7's matching, 9.6's
  controlled variables, 9.7's defined variables), 10.2.2.2's REFER, and
  19.2's ADDR, ALLOCATION, INT, NULL, OFFSET, POINTER, POSINT, and SIZE;
  the User's Guide's 18.1 (psects, sharing with FORTRAN COMMON) and 18.2
  (allocation in an area, Sample Program 18-1) and its messages (LOCNEED,
  NOLOCNEED, NOTBASED, NOTLOCATOR, NONCONEXTN); what Phase 121 left.
  Found that VAX-11 PL/I has no ALLOCATE ... IN(area) and no AREA
  condition (the User's Guide's 18.2: it "does not provide support for
  allocation of storage for variables within the area"; the program
  manages an area itself, as Sample Program 18-1 does), so the phase's
  goal names IBM's features there; that an area's first longword is
  reserved and a null offset is 0; and that Phase 121 already compiles
  EXTERNAL, GLOBALDEF, GLOBALREF, READONLY, VALUE, and UNION.
- **2026-12-01:** The review: the author's standing instruction is to
  accept the survey's recommendations; every one of A.14's is accepted
  ("The review").
- **2026-12-01:** Subtask 2, pointers and based variables. sema
  (`pointers.go`): the POINTER kind (`PointerValue`, a longword; `IsLocator`,
  and `Noncomputational`, which with LABEL and ENTRY values gets = and ^=
  only and assignment only from its own kind: POINTERUSE); BASED's home
  (`BasedHome`: no storage, nothing laid out); `Ref` and `Elem` carry a
  `Locator`, given by `locate` to every reference of a based variable (or
  its member or element): the one written with `->` (`locateRef`, and
  P->Q->X the X at the Q found at P), else the declaration's, analyzed
  once in the declaring block (`declaredLocator`) and its variables marked
  for the using block's static link (`usesLocator`); LOCNEED, NOLOCNEED,
  NOTLOCATOR. Every name, qualified name, and `->` reference now goes
  through `ref`, which locates. ADDR (ADDRARG: a variable starting on a
  byte) and NULL() (a constant 0); POINTER and BASED in the subset, and
  BASED on a major structure. The IR: a pointer is a longword value
  throughout (stores, compares, arguments, R0); `symMem` makes a based
  reference's place: its locator's value in a temporary, the place reached
  through it (`Mem.Deferred`), a member's offset and bit added
  (`memberPlace`); every place a reference's symbol alone gave
  (`placeOf`, `elemMem`, `holdOf`, `eachScalar`, `nthElement`'s callers)
  now passes the locator. ADDR is an `Addr` value. Found while testing:
  `expr` analyzed a plain name without `ref`, so a based one lost its
  locator (a COMPILERBUG, fixed by routing every reference through
  `ref`). Corpus: `pointers.pli` (both paging modes); goldens `pointers`
  in sema (every message), ir, and codegen. PLI-MANUAL.md's 8.1.
- **2026-12-01:** Subtask 3, ALLOCATE and FREE. GOVAX$PLIRTL's new
  PLIRTL_STORAGE module: `PLIG$ALLOCATE(size)` (LIB$GET_VM of the size
  and an 8-byte header holding it, R0 the address after the header) and
  `PLIG$FREE(address)` (LIB$FREE_VM of the header's size and the header);
  a null pointer, or no storage, is `PLIG$ERROR` code 6 (code 5 named for
  subtask 5's CONTROLLED); vector entries 216 and 224, GSMATCH 1,10, the
  options file, BUILDPLIRTL.COM, and the system volume's sources list
  updated. sema: `Allocate` (the size, a constant or a CHARACTER(N)
  BASED's N, and the pointer to set, SET's or the declaration's) and
  `Free` (the locator); NOTBASED (the target not a based variable's own
  name), ALLOCSET (no SET, and no pointer variable declared); LOCNEED now
  where the unqualified reference stands. A BASED CHARACTER(N) with N an
  expression is a `Star` string like a CHARACTER(*) parameter: its place a
  temporary holding its address and N's value, computed at each reference
  (`symMem`), and not laid out at block entry (`runTimeExtents` skips it).
  The dump writes a based reference as `P->X`. Corpus: `heap.pli` (both
  paging modes); goldens `allocate` in sema (every message), ir, and
  codegen. PLI-MANUAL.md's 8.2.
- **2026-12-01:** Subtask 4, areas and offsets. sema (`areas.go`): the
  OFFSET kind (a locator, like POINTER) and the AREA kind (its extent the
  type's Length; `completeArea`, 0 to 500,000,000, AREA alone 1,000
  bytes as IBM's default, unconfirmed); a BASED AREA(n) with n an
  expression is a `Star` area, its size at ALLOCATE (any other computed
  extent NOTIMPL). An OFFSET variable's area (`offsetArea`, analyzed once
  in its block; a member's own declaration's). `Relocate`, a locator
  converted between POINTER and OFFSET by an area, made by assignment
  (`convertTo`: to a pointer by the value's area, `areaOf`; to an offset
  by the target's, `areaHint`, which `assign` sets), by an offset locating
  a based variable (`locate`), and by the OFFSET and POINTER built-ins; a
  NULL() constant converts with no area, and compares with an offset as
  the null offset; OFFSETAREA without an area. An area is assigned only an
  area of its extent (AREAASSIGN) and is in no expression (AREAUSE). The
  IR: `relocate` (the value, if nonzero, plus or minus the area's
  address, in a `When`); an area assigned as a `Move` of its bytes; its
  first longword zeroed when an AUTOMATIC area of four bytes or more is
  made and after ALLOCATE of a based one (`zeroArea`; STATIC areas are
  zero already). Corpus: `areas.pli` (both paging modes); goldens `areas`
  in sema (every message), ir, and codegen. PLI-MANUAL.md's 8.3.
- **2026-12-01:** Subtask 5, controlled variables. sema: CONTROLLED's
  home (`ControlledHome`), in the subset and on major structures; a
  CHARACTER(N) CONTROLLED is a `Star` string, N analyzed for ALLOCATE;
  ALLOCATE and FREE of a controlled variable (CTLSET for SET; a `->`
  qualifier is NOLOCNEED); ALLOCATION (and ALLOCN), NOTCTL for anything
  but a controlled variable's name. The IR, all in line, no new run-time
  routine (A.6's plan had GOVAX$PLIRTL keep the stacks; lowering them
  needed nothing it couldn't write): an anchor longword in `$DATA` per
  variable (`statics.go`'s `anchor`); a generation a PLIG$ALLOCATE block
  with a 16-byte header (the previous generation, the count, the extent,
  reserved: `genPrevious` and the rest), linked and counted at ALLOCATE
  (`allocateGeneration`), unlinked and freed at FREE (`freeGeneration`);
  a reference's place the newest generation's storage, the ERROR
  condition with none (`generation`, PLIG$ERROR code 5); ALLOCATION the
  newest's count; ADDR of a whole controlled variable the newest's
  storage or null. Found while testing: ALLOCATION refused a controlled
  structure (a major structure has a member record too; fixed); a
  traceback's header line ends in a carriage return, which an expected
  file must keep. Corpus: `control.pli` (both paging modes) and
  `ctlerr.pli`; goldens `controlled` in sema (every message), ir, and
  codegen. PLI-MANUAL.md's 8.4.
- **2026-12-01:** Subtask 6, defined variables. sema (`defined.go`):
  DEFINED's home (`DefinedHome`), DEFINED and POSITION in the subset and
  on major structures; the base reference and the position analyzed in
  the declaring block at the first use (`defineOf`, from `locate`), its
  variables marked for the using block's link (`usesDefined`); the rules:
  identical types and shapes, or the same string overlay (`overlayOf`,
  the STRING built-in's test), POSITION only with an overlay
  (DEFPOSITION), anything else no larger than the base accepted with
  DEFMATCH unless both are scalars of four bytes or fewer (A.7, for
  Sample Program 18-1), DEFSIZE past the base's end (from a constant
  position), DEFBASE for a based, defined, controlled, or VALUE base. The
  IR: `definedMem`, the base's place lowered at each reference, moved on
  by POSITION (bytes, or bits for a bit overlay: `bitAt`) and by a
  member's place. UNION's members are read through each other in the
  corpus program. Found while testing: govax's assembler took the name
  DEFINED, alone, as its DEFINED("sym") function (an eVAX console
  extension MACRO-32 hasn't), so `.END DEFINED`, a program named DEFINED,
  failed to assemble; fixed in `internal/asm` (no argument list, no
  call), MACRO-32's behavior winning. Corpus: `defined.pli` (both paging
  modes); goldens `defined` in sema (every message), ir, and codegen.
  PLI-MANUAL.md's 8.5.
- **2026-12-01:** Subtask 7, REFER. sema (`refer.go`): a CHARACTER (not
  VARYING) or AREA member of a BASED structure with `e REFER(I)` is a
  `Star` string or area with a `Refer` (its element; its object found by
  `referLayout`, a FIXED BINARY scalar member before it, REFERUSE
  otherwise, or for a structure that isn't BASED); it is laid out with no
  size (`sizeNode`), and every member after it gets `ReferAfter`. ALLOCATE
  of such a structure has `Refers`, each element analyzed in the
  allocating block, the size the constant part. The IR: a REFER'd member's
  place holds its address and its object's value as its length; a member
  after one adds the REFER'd members' current lengths to its offset
  (`referSizes`, each object read through the same locator); ALLOCATE
  computes the elements, gets the constant part plus their sum, and
  stores each in its object in order, the later objects' places using
  the earlier lengths just stored. Left NOTIMPL: a REFER'd array (its
  bounds; arrays with computed bounds in BASED and CONTROLLED structures
  were refused with no message before, now NOTIMPL), REFER of a bit or
  VARYING string, REFER in an array of structures or a union; the
  structure used whole (assignment, PUT) isn't checked and would use the
  constant part's layout. Corpus: `refer.pli` (both paging modes); goldens
  `refer` in sema (every message), ir, and codegen. PLI-MANUAL.md's 8.6.
- **2026-12-01:** Subtask 8, sharing storage. Phase 121's psects already
  do what A.10 asks: an EXTERNAL variable's psect has FORTRAN COMMON's
  attributes, GLOBALDEF(psect) puts its variable in that psect with a
  global label, and a GLOBALREF VALUE is an `.EXTRN` compared as `#LIMIT`.
  The modules corpus's new `common` program holds them to it: PL/I
  EXTERNAL data filled by a govax FORTRAN subroutine's COMMON blocks, an
  EXTERNAL array a MACRO psect initializes, a GLOBALDEF read by MACRO,
  and a GLOBALREF VALUE MACRO defines, linked in two orders, both paging
  modes; the FORTRAN no-F90 baseline gains `fillcom.for`. Nothing needed
  fixing. PLI-MANUAL.md's 8.7.
- **2026-12-01:** Subtask 9, the storage built-ins (`storagefns.go`).
  SIZE: a constant (an element's whole array, a member's own size), or
  for a scalar string of a run-time length its length then (`FnSize`);
  SIZE of a REFER structure NOTIMPL. INT and POSINT: x a scalar
  expression or connected storage, p and l FIXED BINARY(31), l's default
  the bits from p to the storage's end (a computed p with no l NOTIMPL);
  constant fields checked (BUILTINARGS), computed ones not (A.12's ERROR
  code 7 isn't made: unchecked, as the manual leaves it). The IR: a
  `Field`, signed for INT (`Field.Signed`, EXTV) and zero-extended for
  POSINT, at x's place or a dummy's moved on by p-1 bits (`intField`);
  as pseudovariables (`intTarget` in sema), an `Insert` (INSV), the
  value's low bits. ALLOCN and PTR, the abbreviations, are recognized
  (BIN, DEC, and the rest still aren't: noted for the conversion
  built-ins). UNSPEC of pointers, offsets, and areas needed nothing.
  Corpus: `storfns.pli` (both paging modes); goldens `storfns` in sema
  (every message), ir, and codegen. PLI-MANUAL.md's 8.8.
- **2026-12-01:** Subtask 10, end to end. `arealloc.pli` is the User's
  Guide's Sample Program 18-1 (its algorithm and names; the area passed as
  AREA(512) by reference where the sample takes AREA(*) by descriptor,
  which isn't compiled, and so its size written where the sample reads it
  from the descriptor; and its member named SIZE hides the built-in, as
  it would on VMS), with a main program showing the free list after each
  step, worked by hand against the Guide's figures 18-1 to 18-3.
  `treeheap.pli` builds, walks, searches, and frees a tree of based nodes.
  Found while testing, and fixed: a DO whose control variable is a
  POINTER or OFFSET (`DO P = HEAD REPEAT(P->NEXT)`) was NOTIMPL, now any
  locator a REPEAT DO assigns; RETURN(NULL()) from an OFFSET function was
  BADRETVAL (a pointer constant meeting an offset type), now converted as
  assignment does; and the sample's procedure, a function with two
  subroutine entry points, was NOTIMPL: a function whose value comes back
  in R0:R1 may now have entry points with no RETURNS (`Block.Mixed`: a
  RETURN there has no value, and the END returns), the
  different-type case still NOTIMPL. The linked list in the heap is
  subtask 3's `heap.pli`, and the program sharing data with FORTRAN
  subtask 8's `modules/common`. Corpus: `arealloc.pli`, `treeheap.pli`
  (both paging modes); the sema `entries` golden gains the mixed case.
- **2026-12-01:** Subtask 11, the close-out: PLI-INTERNALS.md's section
  10 (locators, based references, the heap and controlled generations,
  areas, defined variables and REFER, the storage built-ins, testing,
  what is left); PLI-MANUAL.md's chapter 8 finished; HELP PLI Storage
  (helplib.hlb regenerated); PLAN.md's summary; "Where things stand"
  below. The full suite passed.

# Part A — the survey (2026-12-01)

What PL/I's storage classes and pointer data must do, from the 1983
manual (*Programming in VAX-11 PL/I*: chapter 9, 10.2.2.2, 19.2, cited by
section) and the 1980 *VAX-11 PL/I User's Guide* (UG, cited by chapter),
with what govax has and the choices this phase makes.

## A.1 Where earlier phases left storage

- **The parser** reads every statement and attribute of this phase:
  `ast.Allocate` (target, SET), `ast.Free`, `ast.Locate` (`P->X`),
  `ast.Refer`; ALLOCATE has no IN option to read (A.5).
- **Attribute sets** (Phase 121) merge and complete BASED[(loc)],
  CONTROLLED, DEFINED(ref), POSITION(e), POINTER, OFFSET[(area)],
  AREA[(n)], with the manual's conflicts (EXTERNAL against BASED,
  CONTROLLED, DEFINED; INITIAL against all three; ...).
- **Compiled already**: AUTOMATIC, STATIC, EXTERNAL (a psect per
  variable, OVR GBL SHR), GLOBALDEF (with a psect name), GLOBALREF,
  READONLY, VALUE (a global symbol's value), UNION and LIKE layouts
  (`modules/shared` links three compilations sharing them).
- **NOTIMPL now**: the words POINTER, OFFSET, AREA, BASED, CONTROLLED,
  DEFINED, POSITION (`subsetWords`); `->`; ALLOCATE and FREE; ADDR, NULL,
  OFFSET, POINTER, ALLOCATION, SIZE, INT, POSINT; REFER; Phase 125's
  POINTER and OFFSET VALUE parameters.
- **LIBRTL** has LIB$GET_VM and LIB$FREE_VM (Phase 59), the default zone
  and user zones.

## A.2 Pointers (9.5.1.1, 19.2)

- A POINTER is a longword, the address of its data; **NULL()** is 0
  (unconfirmed: the manual never says, and 0 can't be a variable's
  address in govax's P0 space, whose page 0 is no access).
- Pointers are assigned and compared with `=` and `^=` only; a pointer
  converts to and from an offset by assignment (A.5).
- **ADDR(x)**: x must be addressable (9.5: not suitable for bit-string
  overlay defining, not an unconnected array, not VALUE); a parameter's
  address is valid only during its procedure's activation; ADDR of a
  CONTROLLED variable is its current generation's, or null with none
  (9.6.2).
- A pointer is a scalar of 4 bytes, ALIGNED on a longword in the frame;
  a function may return one (R0) and a parameter be one, by reference or
  VALUE (Phase 125's A.10 left POINTER VALUE here).

## A.3 Based variables (9.5.2, 9.5.5, 9.5.7)

- `DECLARE X ... BASED [(loc)]`: no storage of its own. loc, when given,
  is a reference to a pointer variable, a pointer-valued function, or an
  offset variable declared with an area, **evaluated at each reference**
  to X written without a qualifier. A reference with no loc and no
  qualifier is **LOCNEED** (UG); a qualifier on a variable that isn't
  BASED is **NOLOCNEED**; a qualifier that isn't a pointer or offset is
  **NOTLOCATOR**.
- `P->X`: P evaluated, then X's storage there; `P->Q->X` when Q is
  itself a based pointer (Q located by P); `P->S.M(I)` reaches a member
  or element of a based structure or array; a qualifier on a member
  qualifies its level-1 structure.
- A based variable may be a scalar, an array, an area, or a major
  structure; its extents may be expressions (CHARACTER(N) BASED),
  evaluated at each reference (A.4) or REFER'd (A.9).
- **Matching** (9.5.7): VAX-11 PL/I allows any based reference whose
  size is no more than the storage's (9.5.7.3): govax checks nothing
  (it can't, at compile time), and the manual's REPRESENTATION example
  (a FLOAT's bits as a structure) is a test.
- In the IR a based variable's place is a pointer value: `Mem` reached
  through a slot holding the address (the `Deferred` form Phase 124 made
  for stack strings), the pointer loaded into a temporary at each
  reference.

## A.4 ALLOCATE and FREE (9.5.3, 9.5.4)

- `ALLOCATE X [SET(p)]`: storage for X's current extents (expressions
  evaluated now, REFER elements stored in their objects), its address
  in p, or in X's own loc (which must then be a pointer: NOTBASED if X
  isn't based or controlled). The heap is **LIB$GET_VM's default zone**
  (PHASE-126's open question; one zone shared with LIBRTL's other
  users, nothing for GOVAX$PLIRTL to keep).
- `FREE X` or `FREE p->X`: gives the storage back. LIB$FREE_VM needs the
  size, and X's extents may have changed since (a REFER object, an
  expression's variables), so **each block has a hidden header**, 8 bytes
  before the address ALLOCATE gives, holding the size asked for; FREE
  gives back what the header says. FREE of a null pointer is the ERROR
  condition (unconfirmed).
- GOVAX$PLIRTL's new PLIRTL_STORAGE module: `PLIG$ALLOCATE(size)` →
  R0 the address, `PLIG$FREE(address)`, with LIB$GET_VM's failure
  signaled (LIB$_INSVIRMEM) as the ERROR condition until Phase 127.
- READ ... SET (9.5.5) is Phase 129's.

## A.5 Areas and offsets (9.5.1.2, UG 18.2)

- `AREA(n)`: n bytes (to 500,000,000), any storage class; `AREA(*)`
  for a parameter or descriptor, an expression extent for AUTOMATIC or
  BASED. **The first longword is reserved to DIGITAL and must be zero**
  (9.5.1.2, UG 18.2): govax makes an area's first longword zero when it
  is made (block entry, STATIC data, ALLOCATE), its other bytes
  undefined. An area is assigned only from an area of the same extent,
  the whole copied (AREAASSIGN otherwise), and is in no expression.
- **No ALLOCATE ... IN, no EMPTY, no AREA condition**: the 1983 manual's
  ALLOCATE has only SET, and the User's Guide's 18.2 says VAX-11 PL/I
  "does not provide support for allocation of storage for variables
  within the area": the program manages an area, as Sample Program 18-1
  does with a free list of OFFSETs. The phase's goal named IBM's
  features: dropped (A.14, question 3).
- `OFFSET[(area)]`: a longword, the byte offset from the area's start;
  the **null offset is 0** (UG Figure 18-3: "The NEXT field is set to
  zero", where Figure 18-1 called it "a null offset value"), never a
  block's offset since the first longword is reserved.
- Conversions (9.5.1.2): `pointer = offset` (offset + ADDR(area), null
  to null), `offset = pointer` (pointer − ADDR(area), null to null), the
  offset variable needing its area; `offset = offset` ignores areas.
  `OFFSET(p, a)` and `POINTER(o, a)` (19.2) do the same explicitly. An
  offset compares with `=` and `^=` only, with an offset or NULL().
- A based variable located by an offset (`BASED(O)`, or `O->X`) is at
  POINTER(O, O's area).

## A.6 Controlled variables (9.6)

- `CONTROLLED`: no storage until ALLOCATE pushes a generation; FREE pops
  the newest; a reference is to the newest; none is the ERROR condition
  (`PLIG$ERROR`, a new code, until Phase 127). INTERNAL only (EXTERNAL
  conflicts, 9.4).
- **Generations** are kept in the heap: each a block with a header
  (the previous generation's address, the count, the extents of this
  generation), the variable's anchor a longword in `$DATA` holding the
  newest. One anchor per variable for the program, so recursion shares
  the stack, as 9.6 means.
- **ALLOCATION(x)**: the count, from the newest generation's header (0
  with none). **ADDR(x)**: the newest's address or null.
- A string's computed extent (CHARACTER(N) CONTROLLED) is recorded in
  the generation's header and read at each reference; an array with
  computed bounds waits with the AUTOMATIC ones (Phase 125's "Where
  things stand").
- The phase's open question, "how ALLOCATE of a CONTROLLED array with
  run-time bounds records them", is answered: in the header, when such
  arrays come. *(Resolved in Phase 135: a class A descriptor after the
  generation's header, the elements after it.)*

## A.7 Defined variables (9.7)

- `DEFINED(base) [POSITION(e)]`: no storage; a reference is to the
  base's storage. The base reference (and the position) is evaluated at
  **each** reference (9.7's `S FIXED DEFINED(A(I))` example), so sema
  analyzes it once and the IR lowers it at each use.
- The base must not be BASED or DEFINED; the two must match: identical
  types, or both suitable for character (or bit) string overlay
  defining, which POSITION requires (its value a character or bit
  position, from 1).
- **The User's Guide's Sample Program 18-1 defines a FIXED BINARY(31) on
  an OFFSET** (`NEXT_OFFSET_VALUE FIXED BINARY(31) DEFINED(NEXT_OFFSET)`),
  which none of 9.7's three rules allows: VAX-11 PL/I accepted it. govax
  accepts a defined variable that matches no rule when its size is no
  more than the base's (9.5.7.3's rule for based references), and warns
  (DEFMATCH, govax's) unless both are scalars of 4 bytes or fewer
  (unconfirmed: the sample compiled without a message).
- Extents of a defined variable are fixed at block activation (constant
  for now; computed ones with the AUTOMATIC ones).

## A.8 UNION and the structures (10.2.2.3)

- Phase 121 lays a UNION out (its members overlaid, the largest's size);
  this phase tests reading one member's bytes through another in the IR
  (a based structure over a union is the manual's common use).

## A.9 REFER (10.2.2.2)

- In a BASED structure, `CHARACTER(e REFER(I))`, `(e REFER(N))` bounds,
  or `AREA(e REFER(N))`: ALLOCATE evaluates e and stores it in the earlier
  member I (a computational scalar, not subscripted, not qualified);
  every reference after reads I. The members after a REFER'd one have
  **offsets computed at each reference** from the refer objects' values
  (the design note: the compiler comments the arithmetic).
- The structure's size, for ALLOCATE, is computed the same way from the
  refer elements.
- Restrictions: a REFER object of a level-1 structure only (not in an
  array of structures), one dimension per REFER'd array (others NOTIMPL).

## A.10 Sharing storage (UG 18.1)

- EXTERNAL variables are psects named for them, PIC OVR REL GBL SHR
  NOEXE RD WRT (UG Table 18-2), so a FORTRAN COMMON /XYZ/ and a PL/I
  `XYZ EXTERNAL` share bytes; Phase 121's psects already follow this.
  Tested here with govax's FORTRAN and a MACRO psect.
- GLOBALDEF(psect) puts a variable in a named psect (Table 18-2); a
  GLOBALREF VALUE (a link-time constant such as SS$_NORMAL) compares as
  an immediate operand (the design note): both checked, fixed if not.

## A.11 The storage built-ins (19.2)

| Built-in | Result |
|---|---|
| ADDR(x) | POINTER: x's address (A.2) |
| NULL() | POINTER 0 |
| OFFSET(p, a) | OFFSET: p − ADDR(a), null to null |
| POINTER(o, a) | POINTER: ADDR(a) + o, null to null |
| ALLOCATION(x) | FIXED BINARY(31): x's generations |
| SIZE(x) | FIXED BINARY(31): x's bytes, a whole array's for an element, a VARYING string's with its length word |
| INT(x[,p[,l]]) | FIXED BINARY(31): the l bits from bit p of x's storage, sign-extended (EXTV); a pseudovariable (INSV) |
| POSINT(x[,p[,l]]) | the same, zero-extended (EXTZV) |

UNSPEC of a pointer, offset, or area is its storage's bits (Phase 124's
A.10 left these here).

## A.12 Conditions, until Phase 127

`PLIG$ERROR` gains codes: 5, a reference to a CONTROLLED variable with no
generation (or FREE of one); 6, FREE of a null pointer or ALLOCATE's
LIB$GET_VM failing. INT and POSINT of a field past 32 bits are compile-
time errors for constants and ERROR (code 7) at run time.

## A.13 New messages

From the UG: LOCNEED, NOLOCNEED, NOTBASED, NOTLOCATOR, NONCONEXTN (E).
govax's own: DEFMATCH (W, A.7), AREAASSIGN (E, an area given anything but
an area of its extent), POINTERUSE (E, a pointer or offset in an
expression other than = and ^=, or given a value of another kind),
REFERUSE (E, REFER outside a based structure, or its object not a
previous scalar member).

## A.14 Questions for the review

1. **NULL() is 0** and a null offset is 0?
2. **The heap is LIB$GET_VM's default zone**, each block with a hidden
   8-byte header holding its size for FREE?
3. **No ALLOCATE IN, EMPTY, or AREA condition**: VAX-11 PL/I's areas are
   managed by the program (UG 18.2), the goal's IBM features dropped?
4. **An area's first longword made zero** when the area is made?
5. **Pointer ↔ offset conversions** by the area's address, null to
   null?
6. **CONTROLLED generations** in the heap, a header per generation, an
   anchor longword per variable in `$DATA`?
7. **DEFINED's base reference** analyzed once, lowered at each use?
8. **DEFINED's looser matching**: any defined variable no larger than its
   base accepted, DEFMATCH warning unless both are scalars of 4 bytes or
   fewer (for Sample Program 18-1)?
9. **No matching check for based references** (9.5.7.3)?
10. **REFER** with offsets computed at each reference; REFER in an array
    of structures NOTIMPL?
11. **PLIG$ERROR codes 5–7** for no generation, FREE of null or a failed
    allocation, and INT's field too long?
12. **Sharing with FORTRAN COMMON and MACRO psects** tested with govax's
    FORTRAN, Phase 121's psects kept?
13. **Sample Program 18-1** (allocation in an area) as the end-to-end
    corpus program, worked by hand?
14. **The subtasks** as revised (the list above)?

## The review (2026-12-01)

The author's standing instruction, given 2026-11-30 while Phase 124 was
being finished, is to accept the survey's recommendations for each next
phase: each of A.14's fourteen is accepted as proposed.

## Where things stand

The phase is done. Left for later, each where it belongs:

- **The ERROR condition** is `PLIG$ERROR` (code 5, no generation; 6, no
  storage or FREE of null) until Phase 127; INT's and POSINT's computed
  fields aren't checked. *(Resolved in Phase 127, the ERROR condition:
  PLI$_ERROR with GOVAX-I-NOGENERATION, PLI$_NOVIRMEM, or
  GOVAX-I-FREENULL, FREE of null now code 7.)*
- **READ ... SET** (9.5.5) is Phase 129's.
- **REFER**: a REFER'd array, bit string, or VARYING string; REFER in an
  array of structures or a union; and a REFER structure used whole
  (assigned, written, SIZE) are NOTIMPL or unchecked.
- **Computed extents**: AREA(*) parameters, AUTOMATIC areas and DEFINED
  variables of computed extent, and arrays with computed bounds in BASED
  and CONTROLLED structures, with Phase 125's AUTOMATIC ones. *(Resolved
  in Phase 135, but for DEFINED strings of computed length and arrays of
  computed bounds as structures' members: AREA(\*) parameters, AUTOMATIC
  AREA(n), DEFINED and CONTROLLED arrays of computed bounds.)*
- **An entry point returning another type than its procedure's** (or a
  function entry of a subroutine) is NOTIMPL; a function returning in
  R0:R1 may now have subroutine entry points.
- **Abbreviations** of built-ins other than ALLOCN and PTR (BIN, DEC,
  CHAR, DIM, ...) aren't recognized; they belong with the conversion
  built-ins. *(Resolved in Phase 130: BIN, DEC, and DIM, the ones the
  1983 manual gives; CHAR isn't one of VAX-11 PL/I's.)*
- **Interoperation with real VAX-11 PL/I object code**: govax's heap
  header, generation header, and the AREA(*) descriptor convention aren't
  VMS's PLIRTL's; programs exchange areas through files only as bytes.
  *(The AREA(\*) descriptor is the User's Manual's since Phase 135: the
  extent in DSC$W_LENGTH, then the area's address.)*

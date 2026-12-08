# Phase 142 — DCL API support: the CLI$ routines, command tables, and SET COMMAND

**Status:** planned, reviewed, and done 2026-12-03 (subtasks 1 to 14;
"Where things stand" has what is left). At the review the author answered the five
questions ("The review"): `/id=` is refused, not ignored; `/TABLE=file`
and `/OUTPUT=file` are refused; govax's CLI$ routines come before
STARLET.OLB's; SET COMMAND may replace or delete a system verb; and the
`.dcl` dialect takes every CLD feature that doesn't conflict with govax's
behavior (Decision 3's table). Part A is the survey, Part B what VMS
7.1 said, then the decisions, the subtasks, the probes, and the review.

## Goal

A VAX program can use DCL's parser the way VMS programs do:

- **An image run by a DCL command asks about that command.** It calls
  CLI$PRESENT to learn whether a parameter, qualifier, or keyword was
  given (and whether negated, defaulted, or local), and CLI$GET_VALUE to
  fetch each value. "The command" is the one DCL just parsed: the one that
  ran the image.
- **A command can run an image.** A verb in govax's grammar can name an
  image (`/image=`) instead of a Go handler; DCL parses the command line
  by the grammar, then runs the image, which reads the parse with the
  CLI$ routines.
- **Users add commands of their own.** SET COMMAND reads a VMS command
  definition file (`.CLD`) and adds its verbs to the process's command
  table; each verb runs an image (CLD's IMAGE clause).
- **A program parses its own command language.** SET COMMAND/OBJECT turns
  a `.CLD` file into an object module holding a command table; the program
  links it, then reads lines and calls CLI$DCL_PARSE to parse each one by
  that table, CLI$DISPATCH to call the routine the verb names (CLD's
  ROUTINE clause), and CLI$PRESENT and CLI$GET_VALUE inside that routine.

On the way, the grammar's `/ID` values, inherited from eVAX, go (A.3 and
Decision 2).

### A note on names

The author's request calls these "LIB$ routines". VMS's names are **CLI$**:
CLI$DCL_PARSE, CLI$DISPATCH, CLI$GET_VALUE, and CLI$PRESENT, the *Utility
Routines Manual*'s chapter 4, "Command Language Interface (CLI) Routines".
VMS keeps them apart from LIB$: they are not in the RTL Library (LIB$)
manual, and no LIB$ routine parses by a command table. (LIB$GET_FOREIGN,
the foreign-command interface, is LIB$, and govax has it; LIB$TPARSE is a
different, table-driven parser that govax already has.) This doc says
CLI$ throughout.

### The milestone (when the phase is done)

1. The *Utility Routines Manual*'s Example 4-1 runs on govax as printed:
   `SET COMMAND SUBCOMMANDS/OBJECT=SUBCOMMANDS`, `FORTRAN INCOME`,
   `LINK INCOME,SUBCOMMANDS`, `RUN INCOME`, and its ENTER, FIX
   `/HOUSE_NUMBERS=(...)`, and REPORT `/OUTPUT` subcommands answer as the
   manual says.
2. The CDU manual's first example (CDU-47): `SET COMMAND SAMPLE` adds
   SAMPLE, whose image (in FORTRAN, PL/I, or MACRO: govax has no BASIC)
   prints `/EDIT IS PRESENT` and `FILESPEC = MYFILE`, and `SAMPLE
   MYFILE/UPDATE` and `SAMPLE MYFILE INFILE` give VMS's IVQUAL and MAXPARM.
3. A verb in CONSOLE.DCL with `/image=` runs its image, which reads its
   command with CLI$PRESENT and CLI$GET_VALUE.
4. The probe's cases (Probes) replay on govax with VMS's statuses and
   values, those still answered otherwise listed with their reasons.

## Sources

- **CDU**: *OpenVMS AXP 1.5 / VAX 6.0 Command Definition, Librarian, and
  Message Utilities Manual* (AA-PV6DA-TK, 1993), chapter 1, pages CDU-3 to
  CDU-50 ("the CDU manual" below): the CLD language, SET COMMAND, two
  worked examples. The author has no 7.1 edition; VMS 7.1/7.3 on the simh
  VAX settles what changed (Probes).
- **The routines**: *OpenVMS Utility Routines Manual* for 7.3-1
  (`OVMS_731_UTILITY_ROUTINES.pdf`), chapter 4, CLI-1 to CLI-14 ("the
  Utility Routines manual"): the four routines, their arguments, statuses,
  keyword paths, `$VERB` and `$LINE`, Example 4-1.
- **SET COMMAND**: the 7.3-1 DCL Dictionary (DCLII-114 to -116), which
  matches the CDU manual and adds `CDU$TABLE_SPACE` and CDU-F-INTNODESPACE.
- *VAX/VMS Internals and Data Structures*: DCL's command tables and the CLI
  callback are described only in outline there; nothing here depends on
  their internal layout (Decision 8).

---

## Part A — The survey

## A.1 What VMS provides

### The four routines (Utility Routines manual, 4.3)

| Routine | Arguments | Returns |
|---|---|---|
| CLI$DCL_PARSE | `[command_string], table [,param_routine] [,prompt_routine] [,prompt_string]` | CLI$_NORMAL; CLI$_NOCOMD (a null line at the command prompt, or Ctrl/Z at a required parameter's); RMS$_EOF (Ctrl/Z at the command prompt); CLI$_IVVERB, IVQUAL, IVKEYW, ONEVAL, ...; CLI$_INVREQTYP (no CLI). An error is **signaled and returned**. |
| CLI$DISPATCH | `[userarg]` (a longword, by value, passed on) | the action routine's status; CLI$_INVROUT (no routine, or not callable); CLI$_INVREQTYP |
| CLI$GET_VALUE | `entity_desc, retdesc [,retlength]` | SS$_NORMAL (last or only value); CLI$_COMMA, CLI$_CONCAT (more follow, after "," or "+"); CLI$_ABSENT (none, or the list is used up); CLI$_INVREQTYP. The value is copied as STR$COPY_DX copies. |
| CLI$PRESENT | `entity_desc` | CLI$_PRESENT, CLI$_NEGATED (global); CLI$_LOCPRES, CLI$_LOCNEG (after a parameter); CLI$_DEFAULTED; CLI$_ABSENT; CLI$_INVREQTYP |

Rules the manual gives:

- **An entity** is named by its LABEL, or by its name when it has none (a
  parameter's name is P1–P8). A keyword is named by a **keyword path**,
  `QUAL1.START`, its leading names omitted where unambiguous, at most eight
  names; an ambiguous name resolves by a fixed order (parameters, then
  qualifiers, then each's keyword paths), without an error. An entity the
  table doesn't have is **signaled** as a syntax error.
- **Special labels**: `$VERB`, the verb's first four letters as the table
  spells it; `$LINE`, the whole command as DCL stores it: blanks
  compressed, uppercased, comments gone, integers in decimal, dates filled
  in and absolute.
- **Lists**: CLI$GET_VALUE is called again for each element until
  CLI$_ABSENT; the caller should fetch all of one entity's values before
  starting another.
- **Local qualifiers**: CLI$PRESENT asked about a local or positional
  qualifier answers for the parameter element most recently fetched by
  CLI$GET_VALUE (LOCPRES/LOCNEG); asked before any parameter is fetched, a
  positional qualifier answers globally (PRESENT/NEGATED).
- **CLI$DCL_PARSE**: a command string of 0 with a prompt routine prompts
  for the whole command with `prompt_string` as given (default
  "COMMAND> ", at most 32 characters); a line ending in "-" is continued
  through the prompt routine with "_" before the prompt; at most 256
  characters, 1024 continued; no symbol substitution; a "!" comment is
  ignored. A command string of 0 **and** a prompt routine of 0 restores
  the parse of the command that ran the image. The parameter and prompt
  routines have LIB$GET_INPUT's three-argument form.
- **Foreign commands**: "Do not use the CLI routines to obtain values from
  foreign commands"; CLI$GET_VALUE then returns the previous command's
  values, or CLI$_ABSENT if there was none.
- **Linking**: "the application program should declare referenced
  constants and return status symbols as external symbols; these symbols
  are resolved upon linking with a utility shareable image." Where the
  routines themselves come from is not said (A.7, P1).

### The command definition language (CDU manual, 1.4 and "CDU File Statements")

Statements: `MODULE name`, `IDENT "string"`, `DEFINE VERB`, `DEFINE
SYNTAX`, `DEFINE TYPE`. Layout is free: a statement and its clauses may run
over several lines with no continuation character, clauses separated by
commas or blanks; `!` comments; names not abbreviated; strings quoted
(`""` for a quote), an unquoted string uppercased.

- **DEFINE VERB** clauses: `IMAGE "spec"` (default `SYS$SYSTEM:verb.EXE`),
  `ROUTINE name`, `SYNONYM name`, `PARAMETER Pn ...` / `NOPARAMETERS` (P1
  to P8, consecutive), `QUALIFIER name ...` / `NOQUALIFIERS` (up to 255;
  first four characters unique), `DISALLOW expr` / `NODISALLOWS`.
- **Parameter clauses**: `DEFAULT` (a keyword present by default),
  `LABEL=`, `PROMPT=` (31 characters; the name if none),
  `VALUE(CONCATENATE | NOCONCATENATE, DEFAULT="...", LIST, REQUIRED,
  TYPE=...)`. Required parameters come first; DCL prompts for the first
  required one until given, then for the optional ones until a null reply.
- **Qualifier clauses**: `BATCH` (present by default in a batch job),
  `DEFAULT`, `LABEL=`, `NEGATABLE` (the default) / `NONNEGATABLE`,
  `PLACEMENT=GLOBAL | LOCAL | POSITIONAL`, `SYNTAX=`, `VALUE(DEFAULT=, LIST,
  REQUIRED, TYPE=)`. Without REQUIRED a value is optional.
- **DEFINE TYPE**: `KEYWORD name` clauses, each with `DEFAULT`, `LABEL=`,
  `NEGATABLE` / `NONNEGATABLE` (**non**-negatable by default, unlike a
  qualifier), `SYNTAX=`, `VALUE(DEFAULT=, LIST, REQUIRED, TYPE=)`: a
  keyword can take a value, which can itself be a keyword of another type
  (hence keyword paths).
- **DEFINE SYNTAX** takes a verb's clauses but SYNONYM, and changes the
  syntax from the entity that names it rightward, never rescanning. It
  **inherits**: no parameters given means the primary's, no qualifiers
  given means the primary's, no disallows given means the primary's; given
  ones replace all of the primary's; `NOPARAMETERS`, `NOQUALIFIERS`,
  `NODISALLOWS` clear. Its parameters are numbered from the **command's**
  first: a syntax reached by a keyword in P1 repeats P1 and adds P2.
- **Value types**: `$ACL`, `$DATETIME`, `$DELTATIME`, `$EXPRESSION` (a DCL
  expression, evaluated), `$FILE`, `$NUMBER` (decimal, octal, hex),
  `$PARENTHESIZED_VALUE` and `$QUOTED_STRING` (kept as written),
  `$REST_OF_LINE`, or a DEFINE TYPE's name. An untyped value is uppercased
  and its blanks compressed unless quoted. (VMS 7's own tables use more,
  `$INFILE`, `$OUTFILE`, `$DEVICE`, ...; whether 7.1's CDU accepts them is
  P3.)
- **DISALLOW expressions**: `AND`, `OR`, `NOT`, `NEG`, `ANY2(...)`,
  parentheses; entities by name or label, keyword path, or **definition
  path** `<verb>entity`. A default-present entity counts as absent; a
  local qualifier is searched for anywhere on the line.

### SET COMMAND (CDU manual's qualifiers; DCL Dictionary DCLII-114)

Modes, one at a time: `/REPLACE` (the default: add or replace verbs),
`/DELETE=(verb,...)`, `/OBJECT[=file]` (one input file; refused if it has
an IMAGE clause). With them: `/TABLE[=file]` (the table to change, the
process's by default; `.EXE`), `/OUTPUT[=file]` / `/NOOUTPUT` (where the
changed table goes, the process by default; `/NOOUTPUT` only checks the
definitions), `/LISTING[=file]`. The parameter is a list of `.CLD` files,
wildcards allowed.

Tables: the system table `SYS$LIBRARY:DCLTABLES.EXE` is copied to each
process at login, and SET COMMAND changes the process's copy. A table file
is an image whose layout is DCL's own and undocumented.

## A.2 govax's grammar today

- **The model** (`internal/dcl/grammar.go`): a `Grammar` of `Entry`s
  (verbs and syntaxes), each with `Parameters`, `Qualifiers`,
  `Disallows`, `Synonyms`; named `Type`s of `Keyword`s; handlers bound by
  entry name (`Bind`). Every entry, parameter, qualifier, and keyword has
  an `ID`.
- **The dialect** (`define.go`): `grammar`, `verb`, `syntax`, `type`,
  `keyword`, `parameter`, `qualifier`, `disallow`, `synonym`; one
  statement per line, `-` continues; switches `/id`, `/alias`,
  `/assignment`, `/type`, `/default`, `/prompt` (which also makes a
  parameter required), `/optional`, `/list`, `/joinable`, `/single`,
  `/separator`, `/syntax`, `/nonegatable`, `/value`, `/placement=positional`
  with `/parameter=`. Types `$any`, `$name`, `$string`, `$file`,
  `$integer`, `$rest_of_line`, `$expression` (a *console address
  expression*, unevaluated: not CLD's), `$protection`, `$uic`, `$acl`.
- **Three grammars** use it: `console.dcl` (2,463 lines), `debug.dcl`
  (791), `authorize.dcl` (455).
- **Results** (`parse.go`): `Present`, `Negated`, `Defaulted`, `String`,
  `Int`, `Keyword`, `List`, `Items` (each list element's positional
  qualifiers), `Joined` (a "+" after the element), and the `Param*` forms
  for parameter-scoped qualifiers (COPY's two `/HOST`s). Values are by
  name; nothing keeps the order or the separators of the whole line.
- **DCL** (`internal/dclshell/dcldispatch.go`): apostrophe substitution,
  the verb as a symbol (foreign commands, aliases), ampersands, then
  `Grammar.Parse` (or `ParsePrompting` at the terminal) and `Dispatch` to
  the bound Go handler. **One `Grammar` serves every process** (the
  console's; subprocess CLIs reuse it), and the `Result` is dropped when
  the handler returns.
- **Images from DCL**: RUN; `MCR image` and a foreign command
  (`X :== $image`), both through `runSystemImage` (`sysimage.go`), which
  looks in `SYS$SYSTEM:.EXE` as VMS does and passes the text after the verb
  as LIB$GET_FOREIGN's (`Environment.CommandLine`).

Where govax's grammar differs from CLD in ways that matter here:

- A keyword parameter's `/syntax=` **restarts** parameter numbering
  (`nextParam = 0`, `parse.go`): `SHOW MEMORY`'s syntax `show_memory` has
  no MEMORY parameter. CLD keeps positions (the syntax repeats P1).
- A syntax **does not inherit** its verb's parameters or qualifiers; each
  govax syntax lists its own.
- A typed qualifier **always** takes a value, explicit or `/default=`;
  CLD's `VALUE` without `REQUIRED` makes the value optional.
- Required means "has a prompt"; CLD has REQUIRED and PROMPT apart.
- `disallow` is a pair or `any2(...)`, no general expression.
- Positional qualifiers exist only on a list parameter, by
  `/parameter=`; CLD's LOCAL and POSITIONAL apply to any parameter.
- No labels, BATCH defaults, keyword values with types, keyword paths,
  verb-level IMAGE or ROUTINE, NOPARAMETERS / NOQUALIFIERS /
  NODISALLOWS, `$DATETIME`, `$DELTATIME`, `$QUOTED_STRING`,
  `$PARENTHESIZED_VALUE`, DCL `$EXPRESSION`.
- `syntaxLater` looks ahead on the line for a syntax-changing qualifier
  (a govax rule console.dcl relies on); CLD changes syntax strictly left
  to right.

## A.3 The `/ID` values

The grammar files carry 1,462 `/id=` clauses (console 1,003, debug 276,
authorize 183). Who reads them:

- **Handlers' `id` argument**: no non-test code. An AST scan of
  `internal/` and `cmd/` for every function taking `(int64, *dcl.Result)`
  whose `int64` is named and used found one,
  `internal/dcl/dispatch_test.go`. The 215 `Bind` calls outside tests
  (in 20 files), and the handler methods they name (29 files declare the
  argument), all ignore it.
- **`Result.ActiveID`**: set by `Parse`, read only by `Dispatch` to pass
  to the handler.
- **Parameter and qualifier IDs**: stored in each matched value
  (`matchedValue.id`), never read back.
- **Keyword IDs**: reach callers through `Result.Int` on a keyword-typed
  item. Cross-checking every `Int("NAME")` call against the grammars'
  keyword-typed items finds exactly two: DEFINE/DEVICE's `/DEVCLASS` and
  `/DEVTYPE` (`internal/console/dispatch.go`), whose `dev_class` and
  `dev_type` keyword IDs are meant to be VMS's `DC$_` and `DT$_` codes.

So the IDs are dead weight except as a device-code table, and that table
is **partly wrong**: compared with `vmsdef`'s `DT$_` values, 14 of the 42
disk types disagree (RX33 is 27 in the grammar and 36 on VMS, RD31 28 and
31, RD52 29 and 27, RD32, RD33, RD53, RD54, RA70, RA82, RA71, RA72, RA90,
RA92, RA73 likewise), and `recmsl_storage` is VMS's `DC$_REMCSL_STORAGE`
misspelled. `internal/io`'s `deviceTypeNames` (SHOW DEVICE/FULL's type
name) has the same wrong numbers. Looking the keyword names up in
`vmsdef` (`"DT$_" + name`) fixes both and needs no IDs.

CLI$PRESENT and CLI$GET_VALUE query by name and label, as the author
expected; nothing in this phase needs IDs either.

## A.4 CLD against govax's grammar, feature by feature

| CLD | govax today | Plan |
|---|---|---|
| DEFINE VERB / SYNTAX / TYPE, KEYWORD | verb / syntax / type, keyword | same model |
| MODULE, IDENT | — | table metadata (SET COMMAND/OBJECT) |
| IMAGE | — | `Entry.Image`; `.dcl` `/image=` |
| ROUTINE | — | `Entry.Routine` (CLI$DISPATCH) |
| SYNONYM (verb) | `verb x/alias=y` | same |
| LABEL | the name is the label | `Label` field; lookup by label, else name |
| Pn numbering across a syntax change | restarts at 0 | CLD-mode entries keep positions |
| Syntax inheritance, NOPARAMETERS, NOQUALIFIERS, NODISALLOWS | none | `Entry` flags, resolved at parse |
| PROMPT and REQUIRED apart | prompt ⇒ required | `Required` field; `.dcl` keeps its rule |
| VALUE(DEFAULT=) | `/default=` | same |
| VALUE(LIST), CONCATENATE | `/list`, `/joinable` | same |
| VALUE without REQUIRED (optional value) | not possible | `ValueOptional` |
| qualifier DEFAULT, BATCH | `/default=` (value only) | present-by-default, interactive or batch |
| NEGATABLE / NONNEGATABLE | `/nonegatable` | same, with keywords' opposite default |
| PLACEMENT=GLOBAL / LOCAL / POSITIONAL | positional, list parameter only | general, any parameter |
| keyword VALUE(TYPE=, LIST, REQUIRED, DEFAULT=) | `/value` (feeds a syntax's P1) | typed keyword values, nested |
| keyword paths `A.B.C` | — | in the query layer and DISALLOW |
| DISALLOW expressions, `<verb>` paths | pairs, any2 | expression trees |
| `$FILE`, `$NUMBER`, `$REST_OF_LINE`, `$ACL` | `$file`, `$integer`, `$rest_of_line`, `$acl` | map |
| `$DATETIME`, `$DELTATIME` | — (commands parse times themselves) | new types, converted as DCL converts |
| `$QUOTED_STRING`, `$PARENTHESIZED_VALUE` | — | new types |
| `$EXPRESSION` (DCL, evaluated) | `$expression` is the console's address text | a new type; the console's keeps its name in `.dcl` |
| `$VERB`, `$LINE` | — | kept with the parse |

Every CLD feature has a place in the one model. None needs the eVAX
dialect to change behavior: the CLD semantics that differ are per entry,
set by the CLD reader (Decision 3).

## A.5 What govax has to build on

- **`corevms.CLI`** (`internal/corevms/cli.go`), the Go interface through
  which LIBRTL's CLI routines reach the process's DCL (Phase 57): symbols,
  Chain, ControlKeys, Pause, Attach. `nil` for a process with no DCL (the
  routines return LIB$_NOCLI). The CLI$ routines extend it.
- **Callbacks** (`corevms/callback.go`, Phase 58): a shim registered with
  `RegisterCallback` runs on its own goroutine and calls VAX procedures
  with `Environment.Callback`; `CallRequest{Tail: true}` makes a procedure
  call the shim's last act, its R0 the result. CLI$DCL_PARSE's parameter
  and prompt routines are callbacks; CLI$DISPATCH is a tail call.
- **Shim stubs** (`corevms/shimlink.go`): `MOVL #code,R0 / XFC #XFC$SHIM /
  RET`, codes registered in Go.
- **A govax module in LINK's search** (`internal/dclcmd/libinit.go`,
  `linksource.go`): govax's LIB$INITIALIZE, MACRO in `internal/bootdata`,
  offered after STARLET.OLB for a program with none. LINK's order:
  IMAGELIB.OLB, STARLET.OLB, govax's tables (with the compilers' RTLs
  before them), govax's LIB$INITIALIZE.
- **Status codes**: `vmsdef` has CLI$_PRESENT, NEGATED, LOCPRES, LOCNEG,
  DEFAULTED, ABSENT, COMMA, CONCAT, NOCOMD, INVROUT, INVREQTYP, ONEVAL,
  CONFLICT, ... and the `$CLIDEF` request codes (CLI$K_PRESENT 0x50,
  GETVALUE 0x51, ENDPARSE 0x52, DCLPARSE 0x53, DISPATCH 0x54, NEXTQUAL
  0x55). There are no CDU$ messages: their texts and codes must come from
  VMS's output (P5).
- **SYS$CLI** (`corevms/cli.go`) handles one request (get symbol, which
  answers "undefined") and halts the machine on any other.
- **The compilers**: FORTRAN needs nothing to call an external function.
  PL/I's `sysdef` makes a declaration module per LIB$ routine from the VSI
  LIB$ manual (`routines_generated.go`); the CLI$ routines aren't there.
- **Object modules from generated MACRO**: FORTRAN and PL/I assemble their
  MACRO in memory (Phase 138); SET COMMAND/OBJECT can do the same.
- **Commands at the terminal prompt for parameters** (`ParsePrompting`),
  which CLD's prompting rules mostly match.

## A.6 Where a parse lives

A parse belongs to a **process**: on VMS, DCL keeps the last command's
parse in the process (P1 space), and CLI$PRESENT in that process's image
reads it. In govax, each process's DCL is an `Interpreter` (process 1's) or
a subprocess CLI (`subcli.go`), each reached through
`Environment.CLI`. The parse to keep is that process's last `Result`, with
what the queries need that `Result` lacks today: the line in `$LINE` form,
the order and separators of list values, each parameter element's local
qualifiers, and the CLD entity names and labels. This also answers the
author's "the /SINCE qualifier for *this* command": there is only ever one
current parse per process, replaced by the next command DCL parses or the
next CLI$DCL_PARSE.

The system grammar can stay one shared object. A process's **command
table** becomes: the system grammar, overlaid by that process's own verbs
(added, replaced, or deleted by SET COMMAND), consulted first.

## A.7 What only VMS can answer (the probe, P1–P9)

- **P1. Where the routines are.** LINK/MAP/FULL of a program calling the
  four: STARLET.OLB's module (which?) or a shareable image's vector.
- **P2. The query rules.** For a CLD with each feature: every status and
  value CLI$PRESENT and CLI$GET_VALUE return; defaults (DEFAULT, BATCH in
  a batch job, keyword DEFAULT); lists with "," and "+"; local and
  positional qualifiers before and after fetching a parameter; keyword
  paths, short and ambiguous; labels (is the name still accepted when a
  label exists?); abbreviated entity names; case; `$VERB`, `$LINE`; an
  entity the table lacks (which condition is signaled?); a keyword-valued
  qualifier's value (the keyword's full name?) and a keyword with a value
  (`/Q=(K=5)`: what `Q` and `Q.K` return).
- **P3. Value types.** What each built-in type accepts, refuses (which
  message), and returns: `$NUMBER` (`%X10` → `16`?), `$DATETIME`
  (`TODAY`, a partial date), `$DELTATIME`, `$EXPRESSION`, `$FILE`,
  `$QUOTED_STRING`, `$PARENTHESIZED_VALUE`, `$REST_OF_LINE`; whether
  7.1's CDU accepts `$INFILE`, `$OUTFILE`, `$DEVICE`, ...
- **P4. Syntax changes.** Inheritance in each case of the CDU manual's
  Table 1-2; a keyword parameter's syntax; IGNQUAL-style warnings for
  qualifiers a change drops; two syntax-changing qualifiers.
- **P5. SET COMMAND.** CDU's messages for bad definitions (texts and
  `$STATUS`); `/DELETE` of a system verb; `/NOOUTPUT`; `/OBJECT` with an
  IMAGE clause; ROUTINE in a process table; `/LISTING`'s format;
  whether SPAWN's subprocess sees the parent's added verbs; LOGOUT.
- **P6. Running an image verb.** What LIB$GET_FOREIGN returns in it;
  `$VERB` and P1 in an image started by RUN, by MCR, by a foreign
  command (the manual: the previous command's values, or ABSENT).
- **P7. CLI$DCL_PARSE.** A string; 0 with a prompt routine; a null line;
  Ctrl/Z at the command and at a required parameter; continuation; a bad
  command (signaled and returned: the message's form); 0 and 0 (the
  invoking command restored); a parse, then CLI$PRESENT on an entity of
  the invoking command's table.
- **P8. CLI$DISPATCH.** userarg's arrival; a verb with no ROUTINE
  (INVROUT); the routine's status returned.
- **P9. DISALLOW.** Each operator; the message (CLI$_CONFLICT?) and its
  segment.

---

## Part B — What VMS 7.1 said (the probe, rounds 1 and 2)

The probe (`testdata/cli142`, its README) ran on VMS V7.1 (a simh VAX
8600) on 2026-12-03, to its end: `vax/cli142.log` (166 cases, the batch
job's 3 and the subprocess's 4 typed into it), `vax/cliq.map` and
`vax/clip.map`, and `vax/terminal.log` (the terminal part, by hand). A
few terminal rows didn't ask what they meant to (a mistyped `SEMD`, and
`*NULLDEF` typed at `*NULL`'s prompt, which is CLIP's own `CLIP> `);
B.8 says what is still open. In P01, the second `SEARCH`'s prompt took
the blank line (asked again) and then `SEND X -` and `/EDIT` as its
continued reply, so that case shows continuation in a prompted reply,
not in a command string.

### B.1 Where the routines are (P1)

STARLET.OLB's module **CLI$INTERFACE** (VAX BLISS-32, 543 bytes) defines
CLI$PRESENT, CLI$GET_VALUE, CLI$DCL_PARSE, CLI$DISPATCH, and a fifth,
CLI$NEXT_QUAL; it calls SYS$CLI. The statuses come from CLI$GLOBALS. No
shareable image is involved: Decision 6 stands as written. SET
COMMAND/OBJECT's module is named by MODULE (CLIP_TABLE, ident from
IDENT, "OpenVMS Command Definition Uti..."), its one psect `CLI$TABLES`
(PIC, USR, CON, REL, LCL, NOSHR, NOEXE, RD, NOWRT, NOVEC, longword
aligned; 824 bytes for `cliptab.cld`), its global the MODULE name, and
the ROUTINE names are references LINK resolves (SEND_RTN ...).

### B.2 The query rules (P2)

| # | What VMS did |
|---|---|
| 1 | The statuses are the manual's: PRESENT, NEGATED, DEFAULTED, ABSENT, LOCPRES, LOCNEG; a list's values COMMA or CONCAT, the last SS$_NORMAL (A01–A07, A24). |
| 2 | **An entity the table doesn't have** is signaled, `%CLI-F-SYNTAX, error parsing 'NAME'` (%X000310FC) with `-CLI-E-ENTNF, specified entity not found in command tables`, and returned (the handler continued it). CLI$GET_VALUE also writes the name into the buffer, its length in retlen (A02, A35). |
| 3 | **A label replaces the name**: P1 with LABEL=FIRST is ENTNF as P1 (A02), as is K5 with LABEL=K5LBL (A29) and LB with LABEL=LBLQ (A32). |
| 4 | **No abbreviation** (A33: LONGQ, LONG, LON are ENTNF); case doesn't matter (A34). |
| 5 | **Keyword paths**: short forms resolve (K3, S1, K4.S2, KQ.K4.S1; A26). An ambiguous name is the first by the qualifiers' order in the table (A27: K3 is KQ.K3; A31: K1 is KQ.K1, ABSENT, though KD.K1 is DEFAULTED), and the two names are one entity, one cursor (A27: after K3 gave "7", KQ.K3 gave ABSENT). |
| 6 | **A keyword-valued entity's values are the keywords as typed, with their values**: "K1", "NOK2", "K3=5", "K4=(S1,S2)" (A26); a keyword parameter "AL" (K06). A keyword path's value is the keyword's own ("5"; S1, S2); a keyword without one PRESENT and ABSENT; a negated one NEGATED. |
| 7 | **Defaults**: a DEFAULT qualifier left out is DEFAULTED, its value ABSENT, or VALUE(DEFAULT=)'s (A01, A22); given bare, VALUE(DEFAULT=)'s value (A20); negated, NEGATED and ABSENT (A23). A keyword-typed qualifier given bare has its type's DEFAULT keyword (A30); one present by default too, its keyword path DEFAULTED (A31). A keyword's DEFAULT without its entity's does nothing (E12). A keyword parameter with DEFAULT (A39). |
| 8 | **Lists**: after the last value, ABSENT, and a parameter never starts again (A03, A42, A45). A qualifier's list starts again when another entity's value was fetched in between, a parameter's doesn't (A41: LV A, FIRST X, LV A, FIRST Y, then LV A B C and FIRST Z). A qualifier given twice: the last (A44). |
| 9 | **Local and positional qualifiers**: after a value is fetched, LOCPRES or LOCNEG for that value's own, and asked plainly then, the same (A07); before any value, a positional one is answered for the command (A09), a local one is ABSENT (CLIP's LISTP). A positional one after a value that has none of its own: the command's answer (A09 PRESENT, A10 ABSENT). A local one after the verb: `%DCL-W-IVQLOC` (A08). Its value (A43). |
| 10 | **`$VERB`** is the verb's first four letters as the table spells it: QB for QBSYN (A38), SEAR, LIST, SWIT, QAZZ for QAZZ2 (E14). **`$LINE`** is the line upcased outside quotes, the quotes removed (`"Quoted  Text"` became `Quoted  Text`), blanks compressed outside them, the comment gone, the verb as typed (QBSYN, SEARCJ), and values as typed (`%X1F`, A37) but for the types DCL converts ($NUMBER `QT/NUM=31`, $DATETIME, T02, T07) and $REST_OF_LINE's as kept (T29). |
| 11 | **Messages**: a negated qualifier or keyword that isn't negatable is `%DCL-W-NOTNEG, qualifier or keyword not negatable - remove "NO" or omit` (%X000380D8), its segment as typed (A13, A28); a missing required value VALREQ (A18); a list where one value goes ONEVAL, its segment from the second value on, `\B)\` (A17, E23); a "+" in a qualifier's list NOPAREN, its segment the element before it (A25). |

### B.3 Value types (P3)

- **$NUMBER**: decimal, %X, %O, and a sign; the value, and `$LINE`'s, in
  decimal (T01–T04; a list, E29). Not a number: `%DCL-W-NUMBER`, its
  segment the value (T05); `1+2`: `%DCL-W-PARMDEL, invalid parameter
  delimiter - check use of special characters`, segment `\+2\` (T06).
- **$DATETIME**: `3-DEC-2026 00:00:00.00`, the day unpadded (TODAY, a
  date, a combination, a time; T07–T10); `$LINE` holds it too. A bad one
  IVATIME with the value (T11).
- **$DELTATIME**: the fields as typed and the missing ones filled, `0:10`
  giving `0 0:10:00.00` (T13). `1-` was refused, `%DCL-W-IVDTIME` with
  the segment `\0 \` but `$STATUS` IVATIME (T12); `X` IVDTIME, `\0\`
  (T14).
- **$EXPRESSION**: evaluated, strings and symbols too (T15–T17).
- **$FILE**: upcased, wildcards and a version kept; a bad directory
  DIRECT (T18–T21).
- **$QUOTED_STRING** keeps its quotes, and **$PARENTHESIZED_VALUE** its
  parentheses (upcased inside); **each takes a value without them**,
  upcased (T22–T25).
- **$ACL** as typed (T26). **No type**: upcased; quoted, the quotes
  removed and `""` one quote (T27, T28). **$REST_OF_LINE**: upcased
  outside quotes, blanks compressed, quotes kept (T29).
- 7.1's CDU also takes **$INFILE, $OUTFILE, $DEVICE, $DIRECTORY, $UIC,
  $PROTECTION, $NODE, $PROCESS, $PRIVILEGE** (each a plain value here;
  $PROTECTION's `(S:RWED,O:RWED)` was ONEVAL without LIST) and refuses
  **$LOGICAL** and **$SYMBOL** (`%CDU-E-INVTYPE`; E18–E28).

### B.4 Syntax changes (P4)

- A keyword parameter's syntax keeps positions: QK ALPHA X has TARGET
  X (K01), as subtask 3 made it.
- A syntax with IMAGE alone inherits everything, the DISALLOW too (S01,
  S12). One with its own qualifiers has only those: the verb's, and the
  qualifier that changed to it, are ENTNF there (S02, K01), and given
  after the change IVQUAL (S03, K03). NOQUALIFIERS: a qualifier after is
  `%DCL-W-NOQUAL, qualifiers not allowed - supply only verb and
  parameters`, segment the qualifier (S05). NOPARAMETERS: MAXPARM, with
  the parameter's segment when it comes after the change (S09) and none
  before (S10). Own parameters, before or after the change (S07, S08).
  NODISALLOWS (S13).
- **Qualifiers given before a change that replaces the qualifiers are
  dropped**, with `%DCL-I-IGNQUAL, qualifiers appearing before this item
  were ignored`, its segment the item that changed the syntax (the
  keyword `ALPHA`, `XQ`, `XN`), and the command goes on (K04, S04, S06).
  This settles subtask 3's unconfirmed NOQUALIFIERS rule the other way.
- Two changes: the last's syntax (S11).

### B.5 DISALLOW (P9)

Each operator as the CDU manual has it (D01–D17); an entity present by
default is absent (D13); a local qualifier counts anywhere (D16); a
definition path in a syntax works (D15); a keyword path (D11). The
refusal is **`%DCL-W-CONFLICT`** (%X00038258), its segment **the first
entity in the expression's order that is true, as typed**: `\A\`, `\C\`
for `C AND (A OR B)`, `\NOA\` for NEG A, `\X\` for E.X, `\D\`, `\LQ\`.

### B.6 Images (P6)

- **RUN**: the parse is RUN's own (`$VERB` RUN, `$LINE`, P1 the file);
  LIB$GET_FOREIGN "" (I01).
- **MCR**: `$VERB` MCR, P1 ENTNF; LIB$GET_FOREIGN the rest, "ABC/X" (I02;
  govax's rehearsal gave "").
- **A foreign command**: the parse is the last command DCL parsed (here
  the procedure's WRITE: `$VERB` WRIT, QA's entities ENTNF), but
  `$LINE` is the foreign command's, its symbol expanded:
  `CLI142$DIR:CLIQ ABC/X` (I03, I04).
- **In a verb's image**, LIB$GET_FOREIGN gives the line after the verb,
  upcased and compressed: "ABC/GQ SECOND" (I05).
- **No IMAGE clause**: `SYS$SYSTEM:verb.EXE`, `%DCL-W-ACTIMAGE, error
  activating image QN` and `-CLI-E-IMAGEFNF` (I06), Decision 10's rule.

### B.7 SET COMMAND and CDU (P5)

- **Statuses and messages**: success is %X10118009; CDU's messages are
  not in the system's message file (F$MESSAGE: `%CDU-S-NOMSG, Message
  number 10118009`). Seen: INVITEM `Invalid item "FROBNICATE"
  encountered.  Some text will be skipped` (%X1011804A, for an unknown
  clause and for `DEF`); INVPARM `Parameter identifiers must be in the
  form Pn` (%X101180AA); UNDEFTYPE `Line 3: Type NOSUCHTYPE is not
  defined` (%X1011816A); CONFDEFREQ `Only one DEFAULT or REQUIRED clause
  is allowed` (%X10118132); UNDEFSYNTAX `Line 3: Syntax NOSUCHSYNTAX is
  not defined` (%X10118162); MISSQUOTE `Quoted string not terminated
  before end-of-line` (%X1011803A); DUPDEF `Duplicate definition of XE10
  encountered` (%X1011806A); INVROUT `Line 1: A ROUTINE clause is valid
  only when generating an object file` (%X10118192); INVREQPARM `Line 4:
  All required parameters must precede optional ones` (%X10118182);
  INVTYPE `Built-in type $LOGICAL is not defined` (%X10118152); ROUTREQ
  `Line 2: A ROUTINE clause is required when generating an object file`
  (%X1011818A, once per verb); NOSUCHVERB (W) `The CLI table does not
  contain verb name NOSUCHVERB` (%X10118028); OPENIN `error opening
  DUA1:[CLI142]NOSUCHFILE.CLD; as input` (%X1011109A, with
  `-RMS-E-FNF`; F for /TABLE's, %X1011109C). Some are preceded by the
  source line, its number in eight columns (`       3      FROBNICATE`);
  others say `Line n:`.
- **An error leaves the whole file out** (E08, E10, E11, E17, E24: the
  verb isn't there after).
- Accepted: P2 with no P1 (one parameter then, E04); qualifiers alike in
  four letters, `/ABCDF` then matching the first, ABCDE (E05); a 40
  character prompt (E13); verbs alike in four letters (E14); unquoted
  IMAGE and PROMPT (E15); clauses on one line (E16).
- `/LISTING` (C01): a header (date, `OpenVMS Command Definition Utility
  V05-13`, `Page 1`; the file's date and name, `(1)`) and the source
  lines numbered. `/NOOUTPUT` changes nothing (C02); a wildcard reads
  every file (C03); a verb is replaced (C04). `/DELETE`: a synonym alone
  (C05), a verb (C06); one not there is NOSUCHVERB, the others still
  deleted (C07). `/OBJECT`: ROUTREQ for each verb without ROUTINE (C08);
  **two input files taken** (C09). `/REPLACE/DELETE`: `%DCL-W-CONFLICT`,
  `\DELETE\` (C11). `/TABLE=` tried to open the table (C12; govax
  refuses it, the review's answer 2).
- **A subprocess has the system's table, not its parent's**: QA was
  IVVERB in the spawned process (C13A); its SET COMMAND/DELETE=TYPE and
  replacement changed only its own (C13B–C13D), the parent's TYPE was
  untouched (C14).
- BATCH (B01–B03): DEFAULTED in a batch job, NEGATED for /NOBQ, PRESENT
  given.

### B.8 CLI$DCL_PARSE and CLI$DISPATCH (P7, P8)

- Success is CLI$_NORMAL (%X00030001). An error is signaled and returned:
  MAXPARM, IVQUAL, IVVERB, ABVERB for `SE`, NOQUAL, and INSFPRM for a
  missing required parameter with no prompt routine.
- No symbol substitution (`'SYM'` kept); a comment removed; upcased. A
  verb matches by its first four letters (`SEARCJ` was SEARCH, its
  `$LINE` `SEARCJ FOUND`).
- **Prompting**: a missing required parameter through the prompt routine,
  `_String: `; an empty reply asks again; once one was asked, the
  optional ones after it are asked, an empty reply leaving it out
  (terminal b and d, P01). A prompted reply ending in "-" is continued.
  Ctrl/Z at a parameter prompt is NOCOMD (terminal c; P02 at the end of
  its input).
- **A command string of 0** with a prompt string prompts with it as given
  (`CLIP> `); a null line is NOCOMD, Ctrl/Z RMS$_EOF (%X0001827A,
  terminal h).
- A failed parse leaves the last good one (P01's `*QUERY` after a NOCOMD
  answered for SEND). **0 and 0** restores the invoking command's parse,
  RUN's (`*RESTORE`).
- **CLI$DISPATCH** calls the routine with userarg as its one argument;
  called with no argument, the routine gets none (`args=0`); the routine's
  status is returned; a syntax's ROUTINE wins (SWITCH/OTHER). No ROUTINE:
  `%CLI-E-INVROUT, invalid routine specified in command tables - check
  .CLD file` (%X00038912), signaled and returned.
- **Still open** (round 2): a command string ending in "-" (terminal a's
  `SEMD X -` was IVVERB without asking for more, which says nothing of
  SEND); the default prompt `COMMAND> ` (terminal f and g). *(Settled by
  round 2: B.11.)*

### B.9 DCL's prompts at the terminal

- **A parameter with PROMPT but not VALUE(REQUIRED) is never asked for**
  (QC and QA ran without a prompt). This is what CLD means; govax's
  `.dcl` rule (a prompt makes a parameter required) stays the `.dcl`
  reader's, and the CLD reader sets `Required` from REQUIRED alone.
- A required one: `_What: `; Ctrl/Z drops the command (` Exit `); RETURN
  asks again. Once one was asked, the optional ones after it, in the
  syntax it led to, are asked by their prompt, or by their label when
  they have none (`_TARGET: `).
- A command continued at `_$ ` that gives the required parameter asks
  for nothing more (`QK -`, `ALPHA`).
- `@` of a `.CLD` file runs its lines as DCL commands (`DEFINE VERB QNO`
  as DEFINE; `IMAGE` IVVERB): nothing govax needs.

### B.10 What Part B changes

- **Decision 9**: a subprocess starts with the system's command table,
  not a copy of its parent's (B.7).
- **Decision 12**: the new forms and types of B.3; the types VMS's CDU
  takes beyond the manual's are added as plain values.
- **Subtask 3's model**: qualifiers before a replacing syntax change are
  dropped with IGNQUAL (B.4), which needs a way for a parse to report an
  informational message and go on.
- **Subtask 4's model**: $DELTATIME's fields as typed; $QUOTED_STRING and
  $PARENTHESIZED_VALUE take bare values; $NUMBER's `1+2` is PARMDEL; a
  CLD DISALLOW's CONFLICT carries the first true entity as typed; CLD's
  negation of a non-negatable entity is NOTNEG.
- **Subtask 5**: CDU's messages and codes (B.7), the whole file refused
  on an error, `Required` from REQUIRED alone (B.9), a label replacing the
  name, the extra types.
- **Subtask 6**: B.2's rules, among them the cursors (8), the values as
  typed (6), and ENTNF's signal.
- **Subtask 8**: LIB$GET_FOREIGN in a verb's image and under MCR (B.6).
- **Subtask 10**: `/OBJECT` takes several files; ROUTREQ per verb in
  place of refusing IMAGE; the psect `CLI$TABLES` (B.1).

### B.11 Round 2 (2026-12-03)

Round 2 (`testdata/cli142`'s README, "Round 2") ran on the same VMS V7.1
to its end: `vax/cli142r2.log` (29 cases), the listings
`vax/cli142r2c.lis` and `vax/cli142r2g.lis`, and `vax/terminal2.log`.

- **$DELTATIME (R01–R07)**: `1-` is a valid delta time (one day,
  `1 0:00:00.00` as CLI$GET_VALUE returns it: a missing hour is `0`, the
  other missing fields `00`, the fields typed kept as typed). IVDTIME's
  segment is the text as built up to the fault: before a misplaced `.`,
  the fields before it; a field that isn't a number, the whole text cut
  after the last `:`, ` `, or `.` before it; a field out of range, the
  whole text; trailing blanks dropped. (Round 1's `\0\` for X and
  `\0 \` were these.)
- **$VERB and $LINE (R10, R11)** return their value at every call, not
  through a cursor. VALUE(DEFAULT=) (R12) as govax had it.
- **A verb typed past four letters (R13)**: the first verb in the table's
  order whose first four letters match is taken, as for qualifiers (E05);
  a keyword likewise (R14, R15, as govax had it).
- **CDU (R20–R25)**: DUPDEF is echoed with the duplicate's DEFINE line
  even when another DEFINE follows (R20, as govax had it); a 32-character
  name is `%CDU-E-SYMTOOLONG, The symbol NAME is longer than 31
  characters` with the line echoed (R21); two P1s are accepted, the later
  standing (R22); a DISALLOW naming nothing is `%CDU-E-PATHUNRES, Line n:
  Path NAME cannot be resolved` (R23, govax's own UNDEFENT gone); a
  syntax may have a verb's name, verbs and syntaxes being apart (R24); an
  IMAGE and a ROUTINE in one verb is `%CDU-E-CONFROUTIMG, Only one
  routine or image clause is allowed`, echoed with the second clause's
  line (R25), with or without /OBJECT.
- **The listing (R26, R27)**: a page is 56 source lines; each new page
  starts with a form feed, the two heading lines with the page's number,
  and two blank lines. The heading's first time is the listing's, the
  second the file's revision (govax's choice, confirmed).
- **Several files (R30, R31)**: a file CDU refuses ends the reading, the
  files after it not read; a file that can't be opened (OPENIN) doesn't,
  the files after it read.
- **SET COMMAND's qualifiers (R32–R35)**: `/DELETE` of an abbreviation
  and `/REPLACE` with `/OBJECT` as govax had them; `/LISTING/DELETE` is
  CONFLICT with the segment LISTING (with `/REPLACE`, DELETE). `/OBJECT`
  of two files reads the first alone (R35, R40: CLIP2's table hasn't the
  second file's verb), as govax had it.
- **A command string ending in "-" (R41, the terminal)**: continued with
  the next line read, the two joined with no blank before a qualifier
  (`SEND X -` and `/EDIT` are `$LINE` `SEND X/EDIT`).
- **CLI$DCL_PARSE's default prompt** is `COMMAND> `, and a continued
  line's `_COMMAND> `, as govax had them.

---

## Decisions

Proposed; each is the author's to change. "Unconfirmed" items are logged
as such in the progress log until a probe settles them.

1. **The routines are CLI$DCL_PARSE, CLI$DISPATCH, CLI$GET_VALUE, and
   CLI$PRESENT**, by VMS's names and calling sequences (A.1). LIB$ is
   unchanged, except as P6 shows LIB$GET_FOREIGN must answer for an image
   verb.

2. **`/ID` goes.** The model's `ID` fields, `Result.ActiveID`, and the
   handler's `id` argument are removed: `Handler` becomes
   `func(r *Result) error`, and the 215 `Bind` calls and their handlers
   lose the argument.
   The three grammar files drop every `/id=`. DEFINE/DEVICE's `/DEVCLASS`
   and `/DEVTYPE` read the matched keyword's name and look it up in
   `vmsdef` (`DC$_` + name, `DT$_` + name), which corrects the 14 wrong
   disk type codes and the misspelled class (A.3); `internal/io`'s type
   names are made from the same table. The grammar reader **refuses** an
   `/id=` as it refuses any unknown switch (CLI_BADSWITCH; the author,
   2026-12-03). A system volume's CONSOLE.DCL that govax supplied is
   replaced by the new one through the volume's manifest; one the user
   edited no longer parses, so govax warns VAX_SYSGRAMMAR and uses its
   own copy, as for any bad volume copy, until the user takes the `/id=`
   clauses out (MANUAL.md says so). The correction of the DT$ codes is a
   fidelity fix in scope, logged in DEVIATIONS-RESOLVED.md.

3. **One grammar model, two readers.** The CLD reader (new) and the
   `.dcl` reader both build `dcl.Grammar`; one parser and one query layer
   serve both. The model gains what A.4 lists. Where CLD's rules differ
   from those console.dcl relies on (parameter positions across a syntax
   change, inheritance, required versus prompted, look-ahead for a
   syntax-changing qualifier), the entry records which rules it follows
   (the CLD reader sets them), so no existing command changes behavior.
   The `.dcl` dialect gains every CLD feature that doesn't conflict with
   govax's behavior (the author, 2026-12-03), each with its model feature
   in subtasks 3 and 4:

   | CLD | In `.dcl` | Notes |
   |---|---|---|
   | IMAGE | verb, syntax `/image="spec"` | the author's request |
   | LABEL | `/label=` on parameter, qualifier, keyword | the statement's name stays the name |
   | REQUIRED | `/required` on parameter | `/prompt=` still makes a parameter required, as now, unless `/optional` |
   | VALUE without REQUIRED | `/optional_value` on a typed qualifier or keyword | a typed qualifier still needs a value without it |
   | VALUE(DEFAULT=) | `/value_default=` on a qualifier | the value given bare, the qualifier not present by default (subtask 3) |
   | qualifier, parameter, and keyword DEFAULT (present) | `/present` | `/default=` keeps meaning what it always has here, a qualifier present by default with that value (CLD's DEFAULT and VALUE(DEFAULT=) together) |
   | BATCH | `/batch` on qualifier | |
   | PLACEMENT | `/placement=global \| local \| positional` | positional or local without `/parameter=` applies to every parameter (CLD's); with it, to that one, as now |
   | NEGATABLE / NONNEGATABLE | `/negatable`, `/nonegatable` | defaults unchanged: a `.dcl` keyword stays negatable unless `/nonegatable` (CLD's keywords are not) |
   | keyword VALUE(TYPE=, LIST, REQUIRED, DEFAULT=) | `/type=`, `/list`, `/required`, `/default=` on keyword | the keyword then takes a typed value; `/value` keeps its meaning (the value goes to the syntax's first parameter) |
   | DISALLOW expressions, keyword and definition paths | `disallow` takes the full expression | `a and b` and `any2(...)` read as today; `noX` stays `NEG X` |
   | DEFINE SYNTAX inheritance, positions kept across a keyword's syntax change, NOPARAMETERS, NOQUALIFIERS, NODISALLOWS | `syntax name/inherit`, and statements `noparameters`, `noqualifiers`, `nodisallows` | opt-in: a syntax without `/inherit` keeps govax's rules (restarted parameters, no inheritance, the look-ahead for a syntax-changing qualifier), which console.dcl's SET and SHOW depend on |
   | `$DATETIME`, `$DELTATIME`, `$QUOTED_STRING`, `$PARENTHESIZED_VALUE`, `$NUMBER` | the same names | `$number` takes CLD's radixes; `$integer` unchanged |
   | `$EXPRESSION` (DCL's, evaluated) | `$dcl_expression` | `$expression` is the console's address text and keeps that meaning |
   | verb SYNONYM | `/alias=` | already there |

   Not taken into `.dcl`: ROUTINE, MODULE, and IDENT, which mean
   something only in a table a program links (`.dcl` grammars are the
   console's, debugger's, and AUTHORIZE's, run by Go); and parameter names
   P1–P8 as the only names, which would break every `.dcl` grammar's
   named parameters (a `.dcl` parameter's name is already its label).

4. **Each process keeps its last parse.** DCL stores the `Result` of every
   command it parses (a Go command's too) in the process's DCL, until the
   next. An image run by that command (an image verb, RUN, MCR) reads it
   through `Environment.CLI`; P6 says what a foreign command leaves. A
   CLI$DCL_PARSE replaces it, remembering the invoking command's for
   "0, 0". The kept parse carries, beside today's values: the entities'
   order, each list element's separator, each parameter element's local
   qualifiers, labels, defaults by kind, and the `$LINE` text.

5. **The query layer is Go, in `internal/dcl`** (`Query`, over a kept
   parse): `Present(entity)` and `GetValue(entity)` returning VMS's
   statuses, with a cursor per entity for lists and the "last parameter
   fetched" context for local qualifiers. Entities are found by label,
   else name, keyword paths by suffix in the manual's order, `$VERB` and
   `$LINE` specially. It knows nothing of VAX memory, so it is tested
   alone.

6. **The routines' home: a govax module, searched before STARLET.OLB for
   these four names.** `internal/bootdata`'s `clirtn.mar` (like
   `libinit.mar`) defines the four entries, each a shim stub; their Go
   code is in `internal/librtl`. LINK offers this module **before**
   STARLET.OLB for CLI$DCL_PARSE, CLI$DISPATCH, CLI$GET_VALUE, and
   CLI$PRESENT (the author, 2026-12-03), so a user with VMS's libraries
   still gets govax's
   (VMS's would call SYS$CLI with request blocks govax doesn't decode).
   If P1 shows the routines in a shareable image, they become shims at
   that image's offsets instead, as LIBRTL's are. SYS$CLI is unchanged:
   decoding VMS's request blocks needs knowledge no manual at hand gives
   (logged as a deviation).

7. **No CLI: CLI$_INVREQTYP.** A process with no DCL (`$CREPRC`'s image,
   `govax run`) gets CLI$_INVREQTYP from every routine, as the manual
   says.

8. **A command table in VAX memory is govax's own format.** SET
   COMMAND/OBJECT writes an object module (MACRO generated and assembled
   in memory, as the compilers do) whose global symbol, the MODULE name
   (else the file name), addresses a table: a header (the text
   `GOVAXCLD`, a format version, lengths), a vector of the ROUTINE
   clauses' addresses (`.ADDRESS`, so LINK relocates them), and the
   definitions as CLD text, normalized (comments and layout gone, ROUTINE
   names replaced by vector indexes). CLI$DCL_PARSE reads the table at the
   address it is given, checks the header, parses the text with the CLD
   reader once, and caches the grammar per process by address. A table
   VMS's CDU made is not readable (CLI$_INVREQTYP, unconfirmed; a
   deviation): its layout is DCL's private one. Text keeps the table
   inspectable with DUMP and the reader single.

9. **The process command table is an overlay, not a DCLTABLES image.**
   SET COMMAND (`/REPLACE`) adds or replaces verbs in the process's
   overlay, a system verb too, one in Go included; `/DELETE=` removes a
   verb, a system one too (VMS allows it; the author agreed, 2026-12-03),
   by a tombstone, for that process only; `/NOOUTPUT` checks the files and changes nothing;
   `/LISTING` writes the definitions with any messages (format per P5,
   else govax's). Several files and wildcards are taken. LOGOUT drops the
   overlay; a subprocess starts with the system's table, not a copy of
   its parent's, as VMS 7.1's did (Part B, B.7). `/TABLE=file` and `/OUTPUT=file`, which edit table image
   files, are refused with a message (the author, 2026-12-03); the system-wide
   way to add a command is CONSOLE.DCL's `/image=` (Decision 10). CDU's
   messages are VMS's texts and codes from P5, kept by hand in `vmsdef`
   as the other utilities' are (`jbcmessages.go`, ...).

10. **Image verbs.** An entry with an image (CLD IMAGE, `.dcl` `/image=`;
    the last one a syntax change names wins) is run, after a successful
    parse, as MCR runs an image: `SYS$SYSTEM:.EXE` defaults, the verb's
    name when CLD gives no IMAGE (`runSystemImage`). `Grammar.Unhandled`
    counts an image verb as handled. A Go handler and an image on one
    entry is a grammar error. *(Changed in Phase 154: an entry may have both; DCL
    runs the image when it finds it, the handler when it doesn't.)*

11. **CLI$DCL_PARSE** is a callback shim: it reads or prompts for the line
    (the prompt routine, as a callback, with "_" for continuations),
    parses it by the table without symbol substitution, prompts for
    missing required parameters through the parameter routine, stores the
    parse (Decision 4), and returns CLI$_NORMAL; on an error it signals
    the condition (with the segment, as DCL shows it) and returns it.
    **CLI$DISPATCH** tail-calls the parsed entry's routine with userarg as
    its one argument by value, or returns CLI$_INVROUT.

12. **Value types.** `$FILE`, `$NUMBER`, `$REST_OF_LINE`, `$ACL` map to
    govax's; `$DATETIME` and `$DELTATIME` are converted as the DCL
    Dictionary says DCL converts (the absolute form in `$LINE` and the
    value), with the time rules SET's and the selection qualifiers' code
    already uses; `$QUOTED_STRING` and `$PARENTHESIZED_VALUE` keep their
    delimiters; `$EXPRESSION` is evaluated by DCL's expression code. The
    console's own `$expression` keeps its meaning in `.dcl` files (the CLD
    reader never produces it). Any further types are added as P3 shows
    7.1 accepts them.

13. **The compilers.** FORTRAN needs nothing; its tests use the manual's
    Example 4-1. PL/I gets declarations for the four routines, written
    from the Utility Routines manual beside the generated LIB$ ones, and
    a test in PL/I. Both languages' `$CLIMSGDEF` (the CLI$_ statuses) is
    checked to be there.

14. **Where tests go.** The CLD reader, the model, and the query layer in
    `internal/dcl`; SET COMMAND in `internal/dclcmd` where it can be
    (its parsing of files and its object writing), the process overlay in
    `internal/dclshell`; the routines in `internal/librtl`; end-to-end
    runs and the probe's replay in `internal/console`, kept few (the slow
    suite).

---

## Subtasks

One commit each, tested (`go build ./...`, `go vet ./...`,
golangci-lint, the affected packages' tests, the full suite before the
commit), marked "(done DATE)" here, then stop for review.

1. **Remove `/ID`** (done 2026-12-03). `internal/dcl`: the `ID` fields, `ActiveID`, the
   handler signature, `parseID`; `/id=` refused as an unknown switch
   (CLI_BADSWITCH), with a test. Every `Bind` call (215, in 20 files),
   the handlers (29 files), and the tests. The `/id=` clauses out of
   console.dcl, debug.dcl, authorize.dcl. DEFINE/DEVICE's class and type
   by `vmsdef` name, `internal/io`'s type names from the same table
   (RECMSL → REMCSL, the 14 codes); a test that every `dev_class` and
   `dev_type` keyword has a VMS code. (The grammars are embedded by
   `go:embed`; nothing to regenerate.) MANUAL.md: a word where it
   describes the volume's CONSOLE.DCL, that an edited copy with `/id=`
   clauses is no longer read (VAX_SYSGRAMMAR) until they are taken out;
   the old phase docs keep their `/id` as history.

2. **The probe, round 1 (written; the author runs it)** (done 2026-12-03; the VAX run is the author's).
   `testdata/cli142/`: a `gen.go` writing a CLD per area (P2–P9), MACRO
   probe programs that call the routines and print each status and value
   (`#### CASE id: title` blocks, as `sel139`'s), a driver procedure
   (`cli142.com`) with its cases, a batch part for BATCH, a terminal part
   by hand for the prompts, the exchange scripts, and a README. The
   author runs it on VMS 7.1 (and 7.3 where they differ) while subtasks
   3–6, which need few of its answers, go on.

3. **The model, part 1** (done 2026-12-03). Labels; `Required` apart from the prompt;
   optional qualifier values; present-by-default qualifiers (DEFAULT,
   BATCH) and keywords; placement GLOBAL / LOCAL / POSITIONAL on any
   parameter; `Image` and `Routine`; NOPARAMETERS / NOQUALIFIERS /
   NODISALLOWS and syntax inheritance; CLD parameter positions across a
   syntax change; strict left-to-right syntax changes for CLD entries.
   The parser honors each, and the `.dcl` reader takes each one's switch
   or statement from Decision 3's table (`/image=`, `/label=`,
   `/required`, `/optional_value`, `/present`, `/batch`, `/placement=`,
   `/negatable`, `syntax .../inherit`, `noparameters`, `noqualifiers`,
   `nodisallows`), each with a test grammar. The existing grammars' tests
   all pass unchanged.

4. **The model, part 2** (done 2026-12-03). DISALLOW as expression trees (AND, OR, NOT,
   NEG, ANY2, parentheses, keyword and definition paths; the `.dcl`
   pair and `any2` forms become trees); keyword values with their own
   type, list, required, and default; keyword paths in the model; the new
   value types (`$DATETIME`, `$DELTATIME`, `$QUOTED_STRING`,
   `$PARENTHESIZED_VALUE`, `$NUMBER`'s radixes, DCL `$EXPRESSION`). In
   `.dcl`: `disallow`'s full expressions (today's two forms read as
   before), a keyword's `/type=`, `/list`, `/required`, `/default=`, and
   the types by Decision 3's names (`$dcl_expression` for DCL's).

5. **The CLD reader** (done 2026-12-03). `dcl.ParseCLD`: MODULE, IDENT, the three DEFINEs and
   every clause; free layout (multi-line, commas or blanks, `!`), quoting
   and uppercasing, limits (P1–P8, 255 qualifiers, name lengths), and
   CDU's checks with VMS's messages and codes (Part B, B.7), a file with
   an error refused whole; `Required` from REQUIRED alone (B.9). With it,
   B.10's corrections to subtasks 3 and 4: IGNQUAL for qualifiers a
   syntax change drops, $DELTATIME as typed, bare $QUOTED_STRING and
   $PARENTHESIZED_VALUE, PARMDEL, CONFLICT's segment, NOTNEG, and the
   extra types. Tests: every example in the CDU manual and Example 4-1,
   and malformed files.

6. **The kept parse and the query layer** (done 2026-12-03). `Result` extended (Decision 4),
   `$LINE` built; `dcl.Query` with `Present` and `GetValue` (Decision 5).
   Tests in `internal/dcl` for every status, lists, local and positional
   qualifiers, keyword paths, labels, defaults, `$VERB`, `$LINE`, by
   Part B's B.2.

7. **CLI$PRESENT and CLI$GET_VALUE** (done 2026-12-03). `corevms.CLI` extended; each
   process's DCL keeps its last parse; the shims in `internal/librtl`
   (statuses, STR$COPY_DX-style copy, retlength, signaling an unknown
   entity); `clirtn.mar` and LINK's order (Decision 6, or P1's image);
   CLI$_INVREQTYP with no CLI. Tests: a MACRO program run by RUN reading
   RUN's own parse (`$VERB`), and by MCR.

8. **Image verbs** (done 2026-12-03). `.dcl`'s `/image=`; DCL runs an image verb with its
   parse kept; LIB$GET_FOREIGN's answer in it (P6); `Unhandled` and
   `TestNoCommandWithoutHandler`; Ctrl/Y and the debugger with an image
   verb (DEBUG's `/DEBUG` path, if any applies). Test: a test grammar
   verb whose MACRO image prints its qualifiers.

9. **SET COMMAND** (done 2026-12-03). The process overlay in DCL (lookup before the system
   grammar, tombstones, SPAWN's copy, LOGOUT); SET COMMAND's grammar,
   `/REPLACE`, `/DELETE=`, `/NOOUTPUT`, `/LISTING`, file lists and
   wildcards, the refusal of `/TABLE=file` and `/OUTPUT=file`; CDU's
   messages; HELP SET COMMAND. Test: the CDU manual's SAMPLE example
   end to end.

10. **SET COMMAND/OBJECT** (done 2026-12-03). The table format (Decision 8), its MACRO,
    assembled in memory to `.OBJ`; MODULE and IDENT; refusal of IMAGE;
    one input file. Tests: the object's symbol and table read back, LINK
    with a program, `ANALYZE/OBJECT` of it.

11. **CLI$DCL_PARSE and CLI$DISPATCH** (done 2026-12-03). Reading and caching a table;
    the prompt and parameter routines as callbacks (LIB$GET_INPUT, or the
    program's own); continuation; NOCOMD and RMS$_EOF; signal and return;
    "0, 0"; the dispatch tail call with userarg; INVROUT. Tests: Example
    4-1 in FORTRAN and the CDU manual's second example in MACRO, scripted
    input.

12. **PL/I and FORTRAN** (done 2026-12-03). PL/I's declarations of the four routines and a
    PL/I program using them; `$CLIMSGDEF` in both; FORTRAN-MANUAL.md's and
    PLI-MANUAL.md's word on calling them.

13. **The probe's replay** (done 2026-12-03; round 2 run and replayed, B.11). `TestCli142Probe` holds govax to round 1's
    log, case by case; the differences fixed, or listed with reasons;
    round 2 written for what round 1 left open.

14. **The documents** (done 2026-12-03). MANUAL.md (a section on SET COMMAND and command
    definition files, image verbs in CONSOLE.DCL, the CLI$ routines),
    VAX-VMS-INTERNALS.md (how DCL hands its parse to an image, and a
    program's own tables), DEVIATIONS.md (VMS-made tables, SYS$CLI's
    requests, `/TABLE` and `/OUTPUT` files, the unconfirmed rules),
    PLAN.md's summary, this doc's "Where things stand".

Subtasks 3 and 4 may split again if either outgrows a commit; each half
must leave the existing grammars' behavior unchanged.

## Probes

`testdata/cli142` (subtask 2), run by the author on the simh VAX. Like
the earlier probes, its programs are MACRO (the most certain to build on
both systems and on govax), it is generated by `gen.go`, its cases are
`#### CASE` blocks with `$STATUS` lines, its README says how it was run,
and the logs it brings back (`vax/`) are what the replay test
(`TestCli142Probe`, subtask 13) holds govax to. Round 1 covers P1–P9
(A.7); round 2 what round 1 leaves open. VMS's CDU and DCL are asked only
through their behavior: no table image or CDU code is read.

## The review (2026-12-03)

The author's answers to the five questions the plan asked:

1. **A stale `/id=`** (Decision 2): refused, not ignored. (Proposed was
   to accept and ignore it.)
2. **`SET COMMAND/TABLE=file` and `/OUTPUT=file`** (Decision 9): refused
   this phase, as proposed; CONSOLE.DCL's `/image=` is the system-wide
   way to add a command.
3. **LINK's precedence** (Decision 6): govax's CLI$ module comes before
   VMS's STARLET.OLB, as proposed.
4. **SET COMMAND over govax's own verbs** (Decision 9): a process table
   may replace or delete a system verb, one in Go too, as on VMS, as
   proposed.
5. **The `.dcl` dialect** (Decision 3): it takes every CLD feature that
   isn't in conflict with govax's behavior, irreconcilably. (Proposed was
   `/image=` alone.) Decision 3's table says how each is written and what
   was left out and why; where a CLD rule would change an existing
   grammar's meaning (syntax inheritance, keyword negation's default,
   `/default`, `$expression`), the `.dcl` form is opt-in or named apart.

## Where things stand

Subtasks 1 to 14 done (2026-12-03): the phase is done. The probe has run on VMS 7.1 twice
(Part B). govax answers 166 of round 1's 173 cases (the procedure's 166,
the batch job's 3, and the subprocess's 4) as VMS did (the other seven
are `TestCli142Probe`'s known list), and 27 of round 2's 29 (R26 and R27,
the listing heading's utility, are `TestCli142Round2`'s). DEVIATIONS.md's
Phase 142 entry has what still differs and the rules no probe settled.
Left for later: SET COMMAND/TABLE= and /OUTPUT= files; tables VMS's CDU
made; CLI$NEXT_QUAL; P1-style labels for the rest of govax's own
commands' entities.

Found in subtask 5 for later subtasks:

- **Subtask 8 or 9**: DCL shows a parse's informational messages
  (`Result.Info`, IGNQUAL) before it runs the command; nothing prints
  them yet, as no command DCL runs has a CLD-style syntax yet. *(Done in
  subtask 8.)*
- **Subtask 6**: a parameter's VALUE(DEFAULT=) is kept
  (`Parameter.Default`) but not filled in when the parameter is left
  out; the query layer's DEFAULTED. *(Done in subtask 6.)*
- **Subtask 13** (the replay): VMS 7.1 matched a CLD qualifier by its
  first four letters even where the whole name typed is another's (E05:
  `/ABCDF` was ABCDE); govax's matching takes the exact name. $DELTATIME's
  refusals show the value as their segment where VMS showed `\0\` and
  `\0 \`, and `1-` left $STATUS CLI$_IVATIME (T12, T14). $PROTECTION's
  and $UIC's values are plain values (TypeAny), unchecked against E23's
  ONEVAL segment. *(Done in subtask 13: E05 and E23 now answer as VMS's;
  T12 was the probe's own line, continued, and T14's segment was settled
  by round 2, B.11.)*
- **Subtask 13**: the entities of govax's own `.dcl` commands are named
  as the `.dcl` names them (RUN's parameter is FILE, MCR's IMAGE and
  TEXT), where VMS's tables have P1 and the like: VMS 7.1 gave RUN's P1
  the file (I01) and had no P1 for MCR (I02, ENTNF). A `/label=p1` where
  VMS has one would make govax's agree. *(RUN's done in subtask 11; the
  other commands' entities are still the `.dcl`'s.)*

## Progress log

- **2026-12-03.** Survey and plan written at the author's request: the
  CDU manual (6.0) and the Utility Routines manual (7.3-1) read; the
  grammar engine, DCL's dispatch, LINK's sources, the callback and shim
  machinery surveyed; the `/ID` uses found by an AST scan and a
  cross-check of `Result.Int` (A.3), which turned up DEFINE/DEVICE's wrong
  DT$ codes.
- **2026-12-03.** Reviewed by the author ("The review"): Decisions 2, 3,
  6, and 9 updated with the answers; Decision 3 now lists the CLD features
  the `.dcl` dialect takes, which subtasks 3 and 4 add with their model
  features.
- **2026-12-03, subtask 1.** `/ID` removed. `dcl.Handler` is
  `func(r *Result) error`; `Result.ActiveID`, the model's `ID` fields,
  and `parseID` are gone, and the 1,462 `/id=` clauses are out of the
  three grammars. A parameter or qualifier statement now refuses any
  switch it doesn't take (`checkSwitches`), as a verb and a keyword
  always did, so `/id=` is CLI_BADSWITCH on every statement
  (`TestIDRefused`, `TestUnknownSwitchRefused`). `Result.Int` is 0 for a
  keyword. DEFINE/DEVICE's `/DEVCLASS` and `/DEVTYPE` take their codes
  from `vmsdef` by the keyword's name (`iodev.DeviceClassCode`,
  `DeviceTypeCode`); `internal/io`'s type names are built from the same
  codes and looked up by class (`DeviceTypeName(class, type)`), since
  VMS's DT$ numbers repeat across classes (RA92 and VT52 are both 64),
  which also retired SHOW DEVICE's `DevType >= 64` test for a terminal.
  The 14 wrong disk codes and RECMSL_STORAGE (now REMCSL_STORAGE, in HELP
  too) are in DEVIATIONS-RESOLVED.md; `TestDeviceKeywordsAreVMSCodes`
  holds every keyword to a VMS code. MANUAL.md's "When govax is
  upgraded" says an edited CONSOLE.DCL with `/ID=` clauses is no longer
  read. The help library was regenerated. Full suite passes.
- **2026-12-03, subtask 2.** The probe, round 1, written: `testdata/cli142`
  (`gen.go` and its 52 files, README.md). 166 cases in `cli142.com`, 3 in
  the batch job, 4 in the subprocess, and a terminal part typed by hand.
  Its programs: CLIQ, the image every probe verb runs, which asks the CLI$
  routines about the entities a DCL symbol lists (`CLIQ_ITEMS`), so a case
  is an assignment and a command; and CLIP, linked with a table SET
  COMMAND/OBJECT makes, which parses the procedure's data lines with
  CLI$DCL_PARSE (whose prompts read the next data lines) and dispatches
  them. Each call runs under a handler that prints a signal and continues
  a software one, so the log shows both what a routine signals and what
  it returns; a hardware condition is unwound (continuing an access
  violation only raised it again, as the rehearsal found). The verbs are
  in a CLD file per area and each fault in a file of its own, so a
  statement CDU refuses costs only its own cases. The three programs
  assemble with govax's MACRO, the exchange volume builds, and on govax
  the procedure runs to its end, nearly every case an error until the
  phase's work is there. The rehearsal noticed, for subtask 13: govax's
  `$PUTMSG` leaves an access violation's `!XB` and `!XL` unformatted;
  LIB$GET_FOREIGN in an image MCR ran gave "" (MCR CLI142$DIR:CLIQ
  ABC/X); F$MESSAGE has no text for LINK's NUDFSYMS-style warning status
  (%X10648268); and the spawned subprocess couldn't find `CLI142$DIR`, a
  process logical name SPAWN copies on VMS.
- **2026-12-03, subtask 3.** The model, part 1 (`internal/dcl`). New
  fields: `Label` on parameters, qualifiers, and keywords; a parameter's
  `Required` (the `.dcl` reader sets it for a prompt without `/optional`,
  as before, or `/required`, and `prompt()` asks with the name when there
  is no prompt text); `ValueOptional` (`/optional_value`), a bare value
  being the qualifier's value default, else its type's default keywords
  (`Keyword.PresentDefault`, `/present` on a keyword), else none;
  `PresentDefault` on qualifiers and keyword parameters (`/present`,
  `Defaulted` true); `Batch` (`/batch`), made present by
  `Result.ApplyBatchDefaults`, which the caller, knowing the mode, calls;
  `Placement` (`/placement=global|local|positional` without
  `/parameter=`): an entry's local and positional qualifiers are each
  parameter value's (`Entry.elementQualifiers`, through `readItems`, now
  also for a parameter that isn't a list), a local one after the verb is
  IVQLOC; an entry's `Image` and `Routine`, on `Result` too; `Inherit`,
  `NoParameters`, `NoQualifiers`, `NoDisallows` (`syntax x/inherit`, and
  the statements `noparameters`, `noqualifiers`, `nodisallows`). A
  syntax change to an inheriting syntax goes through `enter`, which
  merges it with the entry that changed to it (a copy) and keeps the
  parameter position, so a keyword parameter's syntax repeats P1 and goes
  on at P2; `syntaxLater`'s look-ahead skips such a syntax. `/default=` on
  a qualifier keeps meaning present by default with that value
  (`PresentDefault` with `Default`); `/value_default=`, new, is CLD's
  VALUE(DEFAULT=) alone. Reading the value of an entry's local or
  positional qualifier stops at a comma (the element's end); a
  parameter's own positional qualifiers read theirs as before, so a
  compiler's `/OBJECT=[1,4]X` is untouched. Unconfirmed until the probe
  (S06): NOQUALIFIERS here forgets no qualifier given before the change,
  where the CDU manual's Table 1-2 says they are "ignored". Tests:
  `cldmodel_test.go`, every feature through a `.dcl` grammar; the
  existing grammars' tests unchanged.
- **2026-12-03, subtask 4.** The model, part 2 (`internal/dcl`).
  **DISALLOW** is an expression tree (`disallow.go`: `Disallow.Expr`,
  `DisallowExpr`), read by precedence (ANY2, NEG, NOT; AND; OR;
  parentheses), its entities resolved when the grammar is validated:
  names and labels, keyword paths, and definition paths (`<VERB>Q`, an
  entry's name only; a DEFINE TYPE's is not taken). Entities and keyword
  paths are the model's (`entity.go`): `Entry.entityPaths` lists them in
  the Utility Routines manual's order (parameters, qualifiers, then
  keyword paths, shortest first, to eight names) for the query layer to
  reuse; a reference matches a path's last names exactly. A reference that
  names nothing is CLI_DISALLOWNOTFOUND, one that names more than one the
  new CLI_DISALLOWAMBIGUOUS. As the CDU manual has it, an entity present
  only by default counts as absent, and a local or positional qualifier
  counts wherever it stands. The `.dcl` forms read as before ("a and b",
  "any2(...)"), "NOX" being NEG X when the entry has no NOX of its own, and
  their refusal still names two of the entities that made the expression
  true (CLI_BADQUALIFIERCOMBO); one with fewer than two, and every
  DISALLOW with `Conflict` (which the CLD reader will set), is
  CLI$_CONFLICT. Every existing DISALLOW resolves by its full names.
  **Keyword values**: a keyword's `/type=`, `/list`, `/required`, and
  `/default=` (`Keyword.ValueType`, `ValueTypeName`, `ValueList`,
  `ValueRequired`, `ValueDefault`); a type with such keywords
  (`Type.valued`) is read a keyword at a time by `readKeywords`
  (`keywords.go`), for a qualifier (`/Q=(START=5,END=10)`, `/Q=K=(A,B)`),
  a parameter (`K=5`, a list `K=5,L`), and a parameter value's local
  qualifier, nested through keyword types; each matched value keeps its
  keywords with their negation and values (`matchedValue.keys`,
  `Value.sub`), which a keyword path follows. Messages: CLI$_NOVALU for a
  value to a keyword that takes none, CLI$_VALREQ for a required one left
  out, the new CLI_ONEVAL (DCL's CLI$_ONEVAL text) for several values
  where one is taken. A value left out is the keyword's default, or its
  keyword type's default keywords, marked defaulted. **Value types**
  (`valuetypes.go`): `$datetime`, `$deltatime`, `$quoted_string`,
  `$parenthesized_value`, `$number`, `$dcl_expression`; `$DATETIME` and
  DCL's `$EXPRESSION` are converted by the caller, through the new
  `ParseOptions` (`Grammar.ParseWith`; `Parse` and `ParsePrompting` are
  its two old forms), whose `ParseTime` and `Evaluate` DCL's
  `parseCommand` now passes (its `ParseTime`, BOOT and LOGIN included, and
  `EvaluateExpression`); without them a value is kept as typed.
  `Result.Int` reads a `$number`'s value too, and a `/default=` that reads
  as an integer keeps its text. Unconfirmed until the probe: the forms a
  `$DATETIME` and a `$DELTATIME` take ("9-OCT-2026 14:23:45.12", "3
  04:00:00.00", what `$BINTIM` reads; P3), whether `$NUMBER` takes a sign
  and its range (a longword here), the message for an unquoted
  `$QUOTED_STRING` (CLI$_IVVALU here), CLI$_ONEVAL for a list given a
  keyword that takes one value, DISALLOW's refusal (CLI$_CONFLICT with no
  segment; P9), and that an entity with a label is named by its label
  only (P2). Tests: `cldmodel2_test.go` (the CDU manual's COLOR, TEST,
  NEWCOMMAND, and FILE examples, the operators, the errors, the types).
- **2026-12-03, the probe's round 1 run.** The author ran `testdata/cli142`
  on VMS V7.1 and brought back `vax/cli142.log`, the two maps, and
  `vax/terminal.log`; Part B has what they settled. Among them: the
  routines are STARLET.OLB's CLI$INTERFACE (Decision 6 stands); a label
  replaces the name and names aren't abbreviated; values of keyword types
  come back as typed; a qualifier's list cursor restarts when another
  entity is fetched between, a parameter's doesn't; `$VERB` is four
  letters; CLD's PROMPT doesn't make a parameter required; a syntax
  change drops earlier qualifiers with IGNQUAL; DISALLOW's refusal is
  CONFLICT with the first true entity's text; CDU's messages and codes;
  a subprocess doesn't get its parent's verbs (Decision 9 changed);
  `/OBJECT` takes two files. B.10 lists what it changes in the decisions
  and subtasks, among them corrections to subtasks 3 and 4, which subtask
  5 makes.
- **2026-12-03, subtask 5.** The CLD reader (`internal/dcl/cld.go`).
  `dcl.ParseCLD(text, CLDOptions{Object})` reads a command definition
  file into a `Grammar` (marked `cld`) and its MODULE and IDENT
  (`CLDTable`): free layout (clauses over lines with no continuation,
  commas or blanks between them, blanks around "=", `!` comments),
  quoted strings with `""` and unquoted ones uppercased, and every
  clause of the CDU manual's DEFINE VERB, SYNTAX, and TYPE. The model it
  makes: a parameter is named Pn, its label LABEL; `Required` from
  VALUE(REQUIRED) alone and `Optional` for the others, so they are asked
  for only after a required one was, by prompt, else label (`prompt()`
  now falls back to the label, B.9); a list parameter takes "+" unless
  NOCONCATENATE; a qualifier with no VALUE takes no value, one with VALUE
  a value (untyped: `$any`) that may be left out unless REQUIRED; a
  keyword is non-negatable unless NEGATABLE; every syntax inherits; a
  SYNONYM is a verb standing for its verb; a verb with no IMAGE runs its
  name (SYS$SYSTEM:verb.EXE) in a process table; every DISALLOW is
  `Conflict`. The built-in types are the manual's and the ones 7.1's CDU
  also took (B.3: $INFILE and $OUTFILE as `$file`, the others as plain
  values). CDU's checks give VMS's messages, texts, and statuses
  (`vmsdef/cdumessages.go`, facility 17 now named CDU, its own messages
  kept out of F$MESSAGE's tables as VMS's were): INVITEM, MISSQUOTE,
  INVPARM, CONFDEFREQ, INVTYPE, and DUPDEF follow the source line they
  are about, its number in eight columns; UNDEFTYPE, UNDEFSYNTAX,
  INVREQPARM, INVROUT (a ROUTINE for the process's table), and ROUTREQ
  (/OBJECT, a definition with IMAGE and no ROUTINE: B.7's C08 gave none
  for QN, which has neither) say "Line n:". A fault skips to the next
  statement and the reading goes on, so every fault is reported; any
  fault refuses the whole file (`*CLDError`, its `Status()` the first
  most severe). **B.10's corrections**: a CLD-style syntax change that
  replaces the qualifiers drops those given before it but the one that
  made it, with CLI$_IGNQUAL in the new `Result.Info`, its segment the
  item as typed; a qualifier after NOQUALIFIERS is CLI$_NOQUAL;
  $DELTATIME's fields as typed, the missing ones "0" and "00", "1-"
  refused; $QUOTED_STRING and $PARENTHESIZED_VALUE take a bare value;
  $NUMBER's `1+2` is CLI$_PARMDEL, segment `+2`; a CLD DISALLOW's
  CLI$_CONFLICT carries the first true entity as typed (`matchedValue`
  and `Value` keep the qualifier and keyword text); in a CLD's table, a
  NO given an entity that can't be negated is CLI$_NOTNEG, its segment
  as typed (govax's grammars keep CLI_NONEGATE). Subtask 3's NOQUALIFIERS
  test and subtask 4's FILE definition-path test (a /RECEIPTS before a
  syntax with qualifiers of its own is now dropped) follow Part B, as do
  subtask 4's value-type expectations. Unconfirmed: DUPDEF's line when
  the duplicate is ended by another DEFINE (that DEFINE's line here); a
  name over 31 characters and a 256th qualifier or keyword are INVITEM;
  a DISALLOW naming nothing is govax's own UNDEFENT (`CDUUndefEnt`, a
  number above any VMS showed); two P1s are DUPDEF; IMAGE and ROUTINE
  together in /OBJECT are taken; the status of several messages is the
  first most severe one. Tests: `cld_test.go` (the probe's fault files,
  message lines and statuses; its accepted files; the model; the layout,
  with Example 4-1's SUBCOMMANDS.CLD; the CDU manual's examples parsed;
  faults the probe didn't try; the probe's refusals, segments, IGNQUAL,
  values, and prompts against VMS's log).
- **2026-12-03, subtask 6.** The kept parse and the query layer
  (`internal/dcl/query.go`). `dcl.NewQuery(r)` answers CLI$PRESENT
  (`Present`) and CLI$GET_VALUE (`GetValue`) about a parse with VMS's
  statuses (`dcl.StatusPresent` ... `StatusConcat`, SS$_NORMAL for a
  list's last value). An entity is found by label, else name, no
  abbreviation, any case, a keyword path by its last names, the first in
  the table's order when ambiguous (`findEntities`, subtask 4's); one the
  active entry lacks is `StatusSyntax` (%X000310FC, SHR$_SYNTAX in CLI's
  facility, which CLI$_ENTNF follows when subtask 7 signals it), and
  GetValue gives the name back as its value, as VMS wrote it into the
  buffer. The cursors are B.2's: a parameter's values are given once
  (its own position, never starting again); a qualifier's, a keyword
  path's, `$VERB`'s, and `$LINE`'s share one position that starts again
  when another entity's values were fetched in between, two names for
  one entity being one (A27). The parameter value fetched last is the
  context of a local or positional qualifier: its own is LOCPRES or
  LOCNEG; without its own, or before any value, a local one is ABSENT and
  a positional one the command's. Values are as typed for a keyword type
  (`Value.text`: "NOK2", "K3=5", "K4=(S1,S2)", "AL"), a default keyword's
  name when present by default, a list's elements with COMMA, or CONCAT
  after a "+" (`Result.items`' `joined`), and none for a negated entity
  (A23). `$VERB` is `Result.VerbText()`, the verb's first four letters
  (a synonym's verb's); `$LINE` is the new `Result.Line()`, built as the
  parse ends (`buildLine`): uppercased, blanks compressed and quotation
  marks removed outside quotes but in a $REST_OF_LINE value, which keeps
  them, a comment gone, and $NUMBER's and $DATETIME's values as
  converted (the parse records each conversion, `ParseOptions.edit`).
  With it: a quoted value takes `""` for a quotation mark (T28; in every
  grammar); a CLD's $REST_OF_LINE value has its blanks compressed outside
  quotes (T29); a CLD's parameter with VALUE(DEFAULT=) left out has that
  value, defaulted (unconfirmed: the probe didn't ask). Unconfirmed: a
  second GetValue of `$VERB` or `$LINE` straight after the first is
  ABSENT, as a qualifier's would be; a positional qualifier's keyword
  path follows the same context rule. Test: `query_test.go` replays every
  command of the log that CLIQ answered (113, as CLIQ asks:
  `cliqsub.mar`'s loop), each parsed by the probe's own table, line for
  line against VMS's statuses, values, and lengths; those left to later
  subtasks are listed with why (E05's four-letter match, the images,
  SET COMMAND's process table, CLI$DCL_PARSE, the batch job). The
  $DATETIME and $EXPRESSION cases use the run's date and a table of
  values for DCL's conversions.
- **2026-12-03, subtask 7.** CLI$PRESENT and CLI$GET_VALUE.
  `corevms.CLI` has `Command()`, a `corevms.CommandQuery` (what
  `dcl.Query` answers), nil before DCL has parsed a command; each
  process's DCL keeps a `dcl.Query` of every command it parses
  (`Shell.command`, set in `dispatchLine` after the parse, before the
  command runs, so an image the command runs asks about it), and in a
  batch job applies CLD's BATCH defaults to it first. The routines are
  shims in `internal/librtl/clirtn.go` (`CLIRoutines`, codes 900 to 904,
  registered with LIBRTL's but not in its transfer vector): CLI$PRESENT
  returns the query's status; CLI$GET_VALUE copies the value as
  STR$COPY_DX does (`writeString`: a fixed string padded, a dynamic one
  sized) and its length as a word into retlength; an entity the table
  lacks is signaled, `%CLI-F-SYNTAX, error parsing 'NAME'` with
  `-CLI-E-ENTNF` (the name a descriptor in the routine's frame), and
  CLI$_SYNTAX returned if a handler continues it, GET_VALUE having
  written the name as VMS did. No CLI: CLI$_INVREQTYP; a CLI that hasn't
  parsed a command yet: CLI$_ABSENT (unconfirmed). CLI$DCL_PARSE,
  CLI$DISPATCH, and CLI$NEXT_QUAL (VMS's CLI$INTERFACE's fifth entry)
  are defined too, each signaling as a routine govax lacks until subtask
  11, so a program naming one never pulls VMS's module in beside govax's.
  Their stubs are `internal/bootdata/files/clirtn.mar` (module
  CLI$INTERFACE, a `SHIM` macro per entry: MOVL #code,R0, XFC
  #XFC$SHIM, RET, in `_LIB$CODE` as govax's LIB$INITIALIZE is); LINK's
  `clirtnSource` (`internal/dclcmd/clirtn.go`) offers it first, before
  IMAGELIB.OLB and STARLET.OLB, and in a link with /NOSYSLIB or none of
  the libraries. Tests: `librtl/clirtn_test.go` (no CLI, no parse, the
  statuses and copies through a fake query, the stubs' codes against
  `CLIRoutines` and unique in the shim table); `console/clirtn_test.go`
  (a MACRO program run by RUN and by MCR prints `$VERB` and `$LINE` as
  VMS 7.1 gave them, I01 and I02, and an unknown entity's signal ends it
  with VMS's two lines; the map shows the five stubs linked).
- **2026-12-03, subtask 8.** Image verbs. A command whose active entry
  has an image (`Result.Image`: `.dcl`'s `/image=`, CLD's IMAGE, a
  syntax's or its verb's) and no Go handler runs it once parsed
  (`dispatchLine`'s `runImageVerb`), as MCR runs one (`runSystemImage`:
  SYS$SYSTEM:.EXE's defaults, VMS's ACTIMAGE and IMAGEFNF for a missing
  one, I06), with the parse kept for CLI$PRESENT and CLI$GET_VALUE and
  the line after the verb, uppercased and compressed, for
  LIB$GET_FOREIGN (I05). DCL prints a parse's informational messages
  (`Result.Info`, %DCL-I-IGNQUAL with its segment) before it runs the
  command. A foreign command, which DCL doesn't parse, gives its image
  the last command DCL parsed with its own `$LINE`, the symbol replaced
  by the image's name (`dcl.ForeignQuery`, I03 and I04). `Grammar.Unhandled`
  counts an image entry as handled; `Grammar.ImageConflicts` lists
  entries that have both an image and a handler (Decision 10's grammar
  error), and a system volume's CONSOLE.DCL that has one is VAX_SYSGRAMMAR's
  warning, govax's own grammar used instead, as for one missing a
  command; elsewhere the handler runs. *(Changed in Phase 154: `ImageConflicts` is gone, and
  the image runs when it is there, the handler when it isn't.)* Ctrl/Y and the debugger need
  nothing of their own: the image runs as MCR's does, and a verb a table
  gives an image has no /DEBUG. The rehearsal's LIB$GET_FOREIGN of ""
  under MCR wasn't reproduced: MCR and a foreign command, typed or in a
  procedure, give the text after the image's name, as VMS 7.1 did (I02).
  Tests: `console/imageverb_test.go` (CLIQT, a `.dcl` verb with an image,
  told its global, list, local, and keyword-list entities, CONCAT after
  "+", and LIB$GET_FOREIGN's text; CLIQS's `/inherit` syntax change
  dropping /GQ with IGNQUAL; a foreign command told the last parse);
  `dcl/query_test.go` (`TestImageEntries`, `TestForeignQuery`);
  `cmd/govax`'s `TestRun_systemVolumeGrammar` (a volume grammar giving
  EXIT an image).
- **2026-12-03, subtask 9.** SET COMMAND. The process's command table
  (`internal/dclshell/setcommand.go`): over the system's grammar, shared
  by every process, each process's DCL keeps a `commandTable` of its own
  (`Shell.commands`, nil until SET COMMAND changes it): the verbs and
  synonyms SET COMMAND added, each with the grammar of the file that
  defined it, and the system's verbs it deleted. With one, a command's
  verb is matched among the process's names and the system's not deleted
  or replaced, by DCL's rule (the new `dcl.MatchVerbName`, matchVerb's
  rule made generic), and the command parsed by its table's grammar with
  the verb already chosen (the new `ParseOptions.Verb`); a command parsed
  by a CLD's table is dispatched by that grammar, so a CLD verb that
  replaces one of govax's (TYPE, say) runs its image, and isn't taken
  for DCL's own or process 1's command by its name. A subprocess's Shell
  is new, so it starts with the system's table (C13A), and the table
  goes with the process. SET COMMAND (`set_command`, CONSOLE.DCL's new
  SET keyword; bound in the console, which hands `Interpreter.SetCommand`
  `dclcmd.Context.ReadCommandDefinitions`): the files a list, .CLD the
  default type, wildcards searched (C03); each read and parsed
  (`dcl.ParseCLD`), CDU's messages written as VMS 7.1 wrote them, a file
  with an error left out whole and the others taken, the status the
  worst message's or %X10118009 (CDU's success, STS$M_INHIB_MSG set as
  VMS's was); a file not found is %CDU-E-OPENIN with RMS's reason (C10).
  /REPLACE (the default) adds or replaces verbs; /NOOUTPUT checks only
  (C02); /DELETE=(verb,...) deletes verbs and synonyms, the system's too,
  one not there %CDU-W-NOSUCHVERB with the others deleted (C05 to C07);
  /REPLACE or /LISTING with /DELETE is %DCL-W-CONFLICT, \DELETE\ (C11;
  /LISTING's unconfirmed); /TABLE= and /OUTPUT= naming a file are govax's
  CLI_CMDTABLEFILE (the review's answer 2), bare they mean the process's
  table. /LISTING[=file] writes the listing (`cduListing`): a form feed,
  the two heading lines seven tabs in (the listing's time, "GOVAX Command
  Definition Utility V" and the build, Page 1; the file's revision time,
  name, and "(1)"), two blank lines, the numbered lines, any messages,
  two blank lines (C01; unconfirmed: which heading time is which, and
  where a long file's pages break, VMS 7.1's run showing one short
  page). HELP SET COMMAND, the help library regenerated. Unconfirmed: a
  verb of the process's own is matched against the system's by the one
  rule, abbreviations and all, as VMS matches one table; that the files
  after a refused one are still read; OPENIN ends the reading; /DELETE
  takes exact names. *(Resolved by round 2, B.11: the files after a
  refused one aren't read, OPENIN doesn't end the reading, the listing's
  times and pages as B.11 says, /LISTING/DELETE's segment LISTING, and
  /DELETE as govax had it. The matching is DEVIATIONS.md's.)* Tests: `console/setcommand_test.go` (the CDU
  manual's SAMPLE end to end: IVVERB before, the image's two lines
  after, IVQUAL and MAXPARM with their segments; /NOOUTPUT, a refused
  file's message and status, a wildcard and success's status, /DELETE of
  a synonym, a system verb, and one not there, OPENIN, CONFLICT,
  CMDTABLEFILE, the listing).
- **2026-12-03, subtask 10.** SET COMMAND/OBJECT[=file]
  (`internal/dclcmd/setcommandobj.go`). The first file's table, read for
  an object (`CLDOptions.Object`: ROUTREQ for each definition with IMAGE
  and no ROUTINE, VMS 7.1's C08, and no object written), is written as
  MACRO and assembled in memory as the compilers' is
  (`assembleCompiled`, `writeObjectModule`, the language header govax's
  CDU): `.TITLE` the module's name, the file's MODULE, else the object
  file's name, else the definition file's (the CDU manual); `.IDENT` the
  file's IDENT; in the section CLI$TABLES with VMS 7.1's attributes
  (B.1), the global symbol of the module's name addressing the table:
  "GOVAXCLD", a version (1), the number of routines, the text's length,
  an `.ADDRESS` per routine (`.EXTRN`, which LINK resolves to the
  program's), and the text. Decision 8 changed in one respect: the text
  keeps the ROUTINE clauses' names (readable with DUMP), and the vector
  is in the order the definitions first give them, each once (the new
  `dcl.CLDTable.Routines`), which CLI$DISPATCH finds from the same text,
  in place of names replaced by indexes. The text is `dcl.NormalizeCLD`'s:
  comments gone, blanks outside quotes compressed, lines trimmed, empty
  ones dropped. /OBJECT reads the first file alone (VMS 7.1 took two
  without a message, C09; unconfirmed what it made of the second) and
  leaves the process's table as it was; /OBJECT with /REPLACE is
  CONFLICT \OBJECT\, with /DELETE \DELETE\ (unconfirmed). *(Resolved by
  round 2, B.11: /OBJECT reads the first file alone, and the CONFLICT
  segments are VMS's.)* HELP SET
  COMMAND /OBJECT. Tests: `console/setcommandobj_test.go` (the probe's
  CLIPTAB made into an object, $STATUS CDU's success; LINK with a MACRO
  program that prints the table's header and text through CLIP_TABLE and
  calls SEND_RTN through the vector; ANALYZE/OBJECT names the module,
  its ident, and CLI$TABLES; CLI142A's two ROUTREQs and their status, no
  object; CONFLICT); `dcl/cld_test.go`'s `TestCLDRoutinesAndNormalized`.
- **2026-12-03, subtask 11.** CLI$DCL_PARSE and CLI$DISPATCH
  (`internal/librtl/clidclparse.go`). CLI$DCL_PARSE (a routine that calls
  back, registered with `RegisterCallback`) reads the table at the
  address it is given (`GOVAXCLD` and version 1, else CLI$_INVREQTYP) and
  parses its text with the CLD reader each call (no cache: the text is
  small); the line is the command string, or one the prompt routine
  reads with the prompt string ("COMMAND> " without one, unconfirmed,
  B.8); a line ending in "-" goes on with the prompt routine and "_"
  before the prompt; a comment is dropped; no symbol is substituted; a
  line with no command is CLI$_NOCOMD, and the prompt routine's failure
  (RMS$_EOF at Ctrl/Z) returned, neither signaled (P01, terminal h). A
  missing required parameter is asked for with the parameter routine
  (`ParseOptions.Ask`), its replies continued too; Ctrl/Z there is
  NOCOMD; with no parameter routine INSFPRM. Both routines are called
  back with LIB$GET_INPUT's three arguments, a 1,024-character fixed
  buffer, the prompt, and a length word, all put below SP
  (`StackString`), which the stub's RET gives back. A refusal is
  signaled and returned as VMS 7.1's were: DCL's condition by its
  CLI$ name (`dcl.Condition`), then its segment as a second message
  shown as text alone (SHR$_TEXT in CLI's facility, the text-only flag),
  " \B\" under "%CLI-W-MAXPARM, ...". DCL's translation of a parse error
  into its message moved from `dclshell` to `dcl` (`dcl.CommandError`,
  `verbError` as was) so both use it. A good parse is the image's
  (`ImageData`, gone at rundown), which the CLI$ routines answer from in
  place of DCL's until a call with neither a command string nor a
  prompt routine gives back the command that ran the image (P01's
  *RESTORE: RUN's); a failed parse leaves the last good one. Its routine
  is the vector's address at the place of the active entry's ROUTINE in
  `CLDTable.Routines` (a syntax's wins). CLI$DISPATCH tail-calls it
  (`CallRequest` with `Tail`, the argument list below SP) with userarg
  as its one argument, or none when it was given none, the routine's R0
  its status; no routine is CLI$_INVROUT, signaled and returned. Three
  fixes P01 showed: a CLD verb with no qualifiers refuses one with
  CLI$_NOQUAL, not IVQUAL (SEARCH/EDIT, as the CDU manual's second
  example also says); `$VERB` and `$LINE` are given each time asked,
  not as a list (subtask 6's unconfirmed rule was wrong: a second
  dispatched routine got `$VERB` again); RUN's file parameter has
  `/label=p1` in CONSOLE.DCL, so an image RUN started is told P1 (I01).
  Tests: `console/clidclparse_test.go`: the probe's CLIP (its MACRO, the
  CDU manual's second example's table extended) run with P01's and P02's
  data lines, held to VMS 7.1's log line for line (statuses, values,
  signals with their messages and segments, prompts, continuation,
  NOCOMD, INVROUT, userarg and no argument, local qualifiers, a syntax's
  routine, "0, 0", the input's end at a parameter's prompt); and the
  Utility Routines manual's Example 4-1 as printed (SUBCOMMANDS.CLD,
  INCOME.FOR in FORTRAN, SET COMMAND SUBCOMMANDS/OBJECT=SUBCOMMANDS,
  FORTRAN, LINK, RUN), its subcommands and a bad one, IVVERB with its
  segment.
- **2026-12-03, subtask 12.** PL/I and FORTRAN. `$CLIMSGDEF` is a new
  definition family (`vmsdef.DefinitionFamilies`, prefix `CLI$_`), so
  both compilers have it, `INCLUDE '($CLIMSGDEF)'` and `%INCLUDE
  $CLIMSGDEF;`, the statuses moving there from `$CLIDEF`, which keeps
  the `CLI$K_` and other names, as VMS's two modules divide them. PL/I's
  declarations of the four routines are hand-written modules
  (`internal/pli/sysdef/modules/cli$*.pli`), from the Utility Routines
  manual: CLI$PRESENT `(char(*))`; CLI$GET_VALUE `(char(*), char(*),
  fixed bin(15))`; CLI$DCL_PARSE `(char(*), any, entry value, entry
  value, char(*))`, `OPTIONS(VARIABLE)` so the command string is left out
  between commas and "0, 0" is `CLI$DCL_PARSE(, )`, the table a GLOBALREF
  by reference; CLI$DISPATCH `(fixed bin(31) value)`; each returning
  FIXED BINARY(31). A PL/I program using them is the system volume's new
  example, at the author's request: `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]`
  (`sysvol.CLIExamples`, from `internal/bootdata/files/examples/cli`):
  LEDGER.PLI, an account book that shows both uses (its LEDGER command
  from LEDGER.CLD, which SET COMMAND adds, asking about its owner,
  /BALANCE, and /CURRENCY with CLI$PRESENT and CLI$GET_VALUE; and its own
  DEPOSIT, WITHDRAW, BALANCE, HISTORY, and EXIT from LEDGERCMD.CLD, which
  SET COMMAND/OBJECT makes a table of, parsed with CLI$DCL_PARSE and
  dispatched to external procedures), and README.TXT, which says how to
  copy, build, and add the command and shows an example session. LEDGER
  writes each line with LIB$PUT_OUTPUT, as PL/I's stream output and
  $PUTMSG's messages interleaved badly, and shows CLI$DCL_PARSE's
  refusals with an ON ANYCONDITION unit and SYS$PUTMSG, RESIGNALing
  anything not a warning. Found on the way: DCL's message for a refused
  qualifier value was govax's BADQUALIFIER wrapping the value's own;
  `dcl.CommandError` now gives the value's (VMS 7.1's NUMBER with the
  value, T05; IVKEYW and ABKEYW for a keyword, K05), for every command.
  FORTRAN.md (chapter 8, "DCL's command routines") and PLI-MANUAL.md (12.6)
  describe the routines; MANUAL.md's volume table names the new
  directory. Tests: `console/cliexample_test.go` (builds LEDGER from the
  volume's directory with README.TXT's own commands, and holds README's
  example session and its DCL refusals to what govax prints, line for
  line); `pli/sysdef` and `fortran/sysdef` check `$CLIMSGDEF` and the
  four modules. Example 4-1, in FORTRAN, is subtask 11's.
- **2026-12-03, subtask 13.** The probe's replay and round 2.
  `TestCli142Probe` (`internal/console/cli142_test.go`) runs CLI142.COM
  on a volume made as the exchange volume is, with a queue manager and
  SYS$BATCH started, and holds each case to `vax/cli142.log`, times,
  devices, and the batch job's accounting normalized; `CLI142_DUMP` and
  `CLI142_ALL` as `sel139`'s. At first 17 cases differed and 7 were
  missing; the differences fixed:
  - SPAWN had no /LOG, so the probe's `/NOLOG` was `/NOLOGICAL_NAMES`,
    and the subprocess had no logical names (the rehearsal's missing
    CLI142$DIR, and C13A to C13D's DEVNOTMOUNT): SPAWN has `/[NO]LOG`
    now, `/NOLOG` leaving out SPAWNED, ATTACHED, and RETURNED (C13);
    HELP SPAWN; a test that wrote `SPAWN/HOST/LOG` for
    `/LOGICAL_NAMES` says the whole name.
  - A list in parentheses given a CLD's qualifier that takes one value
    is CLI$_ONEVAL, its segment from the second value on (A17, E23); a
    "+" in a CLD qualifier's list CLI$_NOPAREN, the element before it
    its segment (A25).
  - A CLD's qualifier typed with four letters or more is matched by its
    first four, the first in the table's order taken, NO before it
    negating (`Grammar.matchQualifier`, E05).
  - A change to a NOPARAMETERS syntax after a parameter was given is
    CLI$_MAXPARM with no segment (S10); subtask 3's test said otherwise
    and follows VMS now.
  - A qualifier that changed the syntax is dropped by a later change
    without CLI$_IGNQUAL (S11).
  - CLI$_SYNTAX's message names the part of a keyword path that names
    nothing (`Query.FailedName`: 'K5' of KQ.K5; A26, A29); CLI$GET_VALUE
    still writes the whole name.
  - The listing ends with the SET COMMAND command, `$` and its $LINE,
    after the two blank lines (C01).
  - govax's own UNDEFENT names the DISALLOW's entity, not its expression.
  165 of the 173 cases now answer as VMS 7.1 did, B01 to B03 and C13A to
  C13D among them. The eight left are the known list, each with why:
  L01 to L03 (govax's CLI$INTERFACE module and table format in the maps
  and the object's size, Decisions 6 and 8), C01 (the listing heading
  names govax's utility), C12 (`/TABLE=file` refused, the review's
  answer 2), T12 (the probe's own line: `QT/DELTA=1-` ended its line,
  so DCL continued it with the next, on VMS as on govax), T14
  (IVDTIME's segment, VMS's `\0\` for X), and I06 (the replay's volume
  has no SYS$SYSTEM). **Round 2** (`testdata/cli142`'s gen.go, its
  README's "Round 2"): CLI142R2.COM, 29 cases on its own volume after
  round 1 (it builds CLIQ and CLIP again), and CLI142R2T.COM, its
  terminal part, asking IVDTIME's segments and T12 again; `$VERB` and
  `$LINE` asked repeatedly; a parameter's VALUE(DEFAULT=); verbs and
  keywords alike in four letters typed past them; DUPDEF's line before
  another DEFINE; a 32-character name; two P1s; a DISALLOW naming
  nothing; a syntax with a verb's name; /OBJECT of IMAGE and ROUTINE;
  a long listing's pages and the heading's two times (a WAIT,
  `CLI142_WAIT`, between revising the file and listing it); the files
  after a refused and a missing one; /DELETE of an abbreviation;
  /REPLACE with /OBJECT, /LISTING with /DELETE; /OBJECT of two files
  (CLIP2, R40); a command string ending in a hyphen; and, at the
  terminal, CLI$DCL_PARSE's default prompt. `TestCli142Round2` rehearses
  it on govax to its end, every case with its status.
- **2026-12-03, subtask 13 (round 2's answers).** The author ran round 2
  on VMS 7.1 (B.11); `TestCli142Round2` now holds govax's log to
  `vax/cli142r2.log` (`compareCli142`, shared with round 1's test). 18
  cases differed at first; fixed:
  - $DELTATIME (`dcl.convertDeltaTime`): `1-` is one day; the fields
    filled as VMS's; IVDTIME's segment as B.11 says (R01–R06; round 1's
    T14 answers as VMS's now and leaves the known list).
  - A CLD verb typed past four letters takes the first in the table's
    order whose four letters match (`matchVerbIn`, R13).
  - CDU: SYMTOOLONG, CONFROUTIMG, and PATHUNRES (`vmsdef/cdumessages.go`;
    UNDEFENT, govax's own, gone); two P1s accepted; verbs and syntaxes
    named apart, a syntax with a verb's name renamed within the table
    (`separateSyntaxes`) (R21–R25).
  - SET COMMAND's listing in pages of 56 lines (`cduPageLines`, R26); a
    refused file ends the reading, a missing one doesn't (R30, R31);
    `/LISTING/DELETE`'s CONFLICT segment LISTING (R34).
  - CLI$DCL_PARSE joins a continued command string with no blank before
    a qualifier (R41).
  R26 and R27 differ only by the listing heading's utility, as round 1's
  C01, and are round 2's known list.
- **2026-12-03, subtask 14.** The documents. MANUAL.md: SET COMMAND in
  6.6; 11's new "Commands of your own" (command definition files, the
  GREET example in FORTRAN, run on govax for its transcript, CLI$PRESENT
  and CLI$GET_VALUE, CLI$DCL_PARSE and CLI$DISPATCH, a verb with
  `/image=` in CONSOLE.DCL, the differences from VMS); LINK's order for
  the CLI$ routines (9); SPAWN's /NOLOG; Appendices B and C.
  VAX-VMS-INTERNALS.md's new 10.9 (DCL's parse, handed to a program),
  the old 10.9 now 10.10 with a bullet. DEVIATIONS.md's Phase 142 entry.
  PLAN.md's index and summary. Found and fixed: %DCL-E-CMDTABLEFILE's
  text showed `/!AS=file`, as govax's message table formats strings with
  `!S` (the test now checks the text); HELP SET COMMAND said the files
  after a refused one are read (round 2 said otherwise), the help
  library regenerated. Unconfirmed items in the subtask 9 and 10 log
  entries that round 2 settled are marked there.


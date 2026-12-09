# Writing style for govax's manuals

This guide describes the style of govax's user documentation: USERS-GUIDE.md,
PLI-MANUAL.md, FORTRAN-MANUAL.md, and the other documents in `docs/` that a user
reads. It was drawn from two editing passes, USERS-GUIDE.md's (December 2026)
and PLI-MANUAL.md's (PLI-GUIDE.md, December 2026), which took prose written in a
compressed, idiosyncratic voice and brought it to conventional
technical-writing standards. The INTERNALS documents and the phase docs
are written for developers and may stay more informal, but the
sentence-level rules below help them too.

The aim is prose that a reader new to govax can follow at first reading,
that translates cleanly, and that says exactly one thing per sentence.

## What a rewrite may change

- **Prose and headings only.** Examples, code blocks, command output,
  message texts, and tables of facts are not reworded. A message quoted
  in prose (`%PLIG-E-NOTIMPL`) is quoted exactly.
- **Structure stays.** Sections keep their numbers and order. Turning a
  run-on sentence that lists four or five parallel items into a bulleted
  list is acceptable, and usually an improvement; moving material
  between sections is not.
- **Anchors follow headings.** When a heading changes, update its
  table-of-contents entry and every `#anchor` link to it, in the same
  document and in the others (`grep -rn 'PLI-MANUAL.md#' docs/`).
- **Facts don't change.** If a sentence is wrong, fix it and say so in
  the commit or to the reviewer; don't let a rewording slip in a
  correction unannounced.

A mechanical check is worth running after any large rewrite: extract
the fenced blocks from the old and new files and compare them, count
the headings, and resolve every `](#anchor)` against the new headings.

## Voice and person

- Address the reader as **you**, and use the imperative for
  instructions: "Compile it with `/NOOPTIMIZE`", not "a program is best
  compiled `/NOOPTIMIZE`".
- Use the **present tense** for what the software does: "LINK finds the
  routine", not "LINK will find the routine".
- Prefer the **active voice** when the actor matters ("the compiler
  reports", "PLIGRTL signals"). The passive voice is fine when the actor
  is obvious or unimportant ("the file is created").
- Contractions are acceptable in moderation (*doesn't*, *isn't*,
  *can't*). Avoid informal ones (*you're*, *won't* in reference text,
  *needn't*).

## Sentences

- **One idea per sentence.** The old style chained clauses with colons
  and semicolons ("A file that can't be read is fatal: the compiler
  stops, writing nothing; an `%INCLUDE` in skipped text is never read,
  so its file needn't exist"). Break such chains into separate
  sentences. As a measure, USERS-GUIDE.md's rewrite cut its semicolons by
  about 60%.
- **Keep "that" in relative clauses.** "The files that you change",
  "the routine that the verb names", not "the files you change", "the
  routine the verb names". Restoring *that* removes many garden-path
  readings.
- **Complete the comparison and the reference.** "the same as
  `%REPLACE`", not "as `%REPLACE`'s"; "the length of the string", not
  "its string's".
- **Parenthetical asides become sentences** when they carry
  information the reader needs. Keep parentheses for short glosses:
  "(the default)", "(see section 7.6)".
- **Lead with the subject.** "If there is no ON-unit, the program
  ends", not "With none, the program ends".

## Possessives

The old voice leaned on possessives, often chained. Rewrite them.

| Avoid | Write |
|---|---|
| VMS's RMS, VMS's services | the VMS RMS, the VMS system services |
| govax's MACRO | the govax MACRO assembler |
| IBM's PL/I | IBM PL/I |
| the 1983 manual's chapter 20 | chapter 20 of the 1983 manual |
| a FIXED BINARY parameter's argument's descriptor | the descriptor of the argument for a FIXED BINARY parameter |
| VAX-11 PL/I's command | the VAX-11 PL/I command |

The possessive stays where it is natural English for a person or a
simple ownership ("the program's output", "the file's name"), and in
titles ("Inside govax's PL/I"). Avoid stacking two possessives.

## Word choice

Replace the informal, general verbs that the old voice used for
everything with precise ones.

| Avoid | Prefer (depending on meaning) |
|---|---|
| says | reports, displays, specifies, states, indicates |
| makes | creates, generates, produces, converts, allocates |
| takes | accepts, requires, receives, uses |
| gives | returns, supplies, assigns, produces |
| gets | receives, obtains |
| goes on | continues |
| leaves out, passes over | omits, skips |
| cut, cuts | truncates |
| a trip (of a loop) | an iteration |
| stepped | incremented |
| run on | continue |
| is fatal | is a fatal error |
| is ERROR, is KEY | raises ERROR, raises the KEY condition |
| has room for | can hold |
| what it holds | its value |
| whatever | regardless of |

Other conventions:

- **Cross-references.** Use "section N" (or "section N.M") for every
  internal reference, never "chapter N", and link it:
  `[section 9.6](#96-...)`. Reserve "chapter" for the chapters of an
  external manual: "chapter 20 of the 1983 manual", "section 12.4.1 of
  the manual". Bare citations such as "(13.1.8)" become "(section 13.1.8
  of the manual)" in prose; in a table cell the short form is fine.
- **Name the thing.** "the `/VARIANT` qualifier", "the `VARIANT()`
  function", "the PLI command", "the MACRO assembler", "the ENDFILE
  condition" — at least at first mention in a passage.
- **Conditions are raised or signaled**; errors are **reported**;
  warnings are **issued**; values are **returned**.
- **Not yet supported** for features that are planned; **not supported**
  for ones that are not. Avoid "isn't accepted yet", "not here".
- **Lowercase** is one word; **uppercase** is one word.
- **Numbers.** Use digits for counts and measurements in technical text
  (8 dimensions, 4 bytes), with thousands separators in prose (65,535,
  1,000) but not in values the software prints or accepts.

## Headings

- Headings name the topic as a **noun phrase**: "Arithmetic errors",
  "Result types", "Conditional compilation". Avoid conversational
  headings: "When arithmetic fails", "What an ON-unit knows", "Things
  to watch", "When no ON-unit takes it".
- A heading may lead with a topic and name the statement after a colon:
  "Conditional compilation: `%IF`, `%DO`, and `%GOTO`".
- Use sentence case. Keep the language's keywords in their case
  (`INITIAL`, `/OPTIMIZE`).
- Avoid "and the rest", "its companions", and other vague tails; say
  "and related routines".
- Avoid possessives in headings ("VMS condition handlers", not "VMS's
  condition handlers").

## Lists and tables

- Use a bulleted list for three or more parallel items that each take
  more than a few words, especially sequences of cases ("a PUT to an
  INPUT file (`NOTOUT`); a GET from an OUTPUT one (`NOTINPUT`); ...").
- Use a numbered list only for an order that matters (a search order, a
  procedure).
- Introduce a list with a complete sentence or a clause ending in a
  colon: "The compiler makes the following choices:".
- Make the items grammatically parallel. Within one list, either every
  item is a sentence or none is.
- In tables, write cells as fragments, not sentences, unless a cell
  needs several sentences, and keep the column headers short ("Effect",
  "Function", "When").

## Status, history, and choices

- State what the software does now. A dated status block at the top of
  a manual is fine; scattered "now", "yet", and "until December 2026"
  remarks belong in it or in a single sentence.
- When govax makes a choice that a manual leaves open, say so plainly:
  "Where the manual does not specify a rule, govax makes the following
  choices:", then list them. Name the source of each rule (the 1983
  manual, the User's Guide, IBM PL/I).
- In PLI-MANUAL.md and FORTRAN-MANUAL.md, cite no phase numbers (see CLAUDE.md).

## Message texts

govax's messages have VMS's form, `%FACILITY-S-IDENT, text`. The rules
below are for the text of a message that govax writes itself. Where VMS
has a message for the same thing, govax uses VMS's text exactly, even when
that text breaks a rule here: real MACRO capitalizes its diagnostics ("Directive
syntax error"), and SET PASSWORD says "; please try again". Changing an
existing VMS text to match these rules would be wrong.

- **Facility.** A message that belongs to a utility uses that utility's
  facility (MOUNT, EDIT, COPY). Any other message of govax's own uses
  `GOVAX`.
- **Form.** Start the text in lowercase, unless it starts with a name, a
  keyword, or a command ("SHUTDOWN is an operator command"). End it with
  no period. Where the text names something, give the name as an FAO
  directive (`!S`, `!UL`) and pass it as an argument.
- **One clause.** Join two short clauses with ", ". Put an instruction,
  at most one, after " - " at the end, as VMS does: "unrecognized
  command verb - check validity and spelling". Use no semicolons.
- **Words.** Follow this guide's rules on possessives: "the definition of
  program section !S", not "program section !S's definition". Leave out
  "yet", "please", and phase or document citations. Say "the built-in
  one", not "govax's own".
- **A second fact goes on a second line**, as VMS shows a second
  condition:
  - a fact in words is a `vmserrors.Reason`, shown as
    `-GOVAX-I-REASON, ...`;
  - a file that couldn't be used is RMS's condition (`rms.Explain`, or
    `rms.ExplainOwn` for an error from govax's own packages), such as
    `-RMS-E-FNF, file not found`;
  - another message is shown as itself, starting with "-".
- **No Go text.** A message never shows Go's error text (`open x: no such
  file or directory`, `rms: ...`). The configuration key
  `vax.messages.cause` shows it on a last line, `-GOVAX-I-CAUSE, ...`, for
  debugging.
- **Host files.** Name a host file by its host path in double quotes
  (`rms.QuoteHost`): `"./notes.txt"`. Name a volume file the way VMS
  does.
- **Width.** With typical arguments, keep each line within 80 columns. A
  VMS terminal wraps a longer line, which breaks the tests that read it.

The compilers' diagnostics follow the same rules.

## Checklist for a rewrite

1. Read the whole section before editing, so that the rewrite keeps its
   meaning.
2. Rewrite headings, then the TOC entries and anchors that name them.
3. Rewrite the prose, applying the rules above. Leave every fenced block
   and message text byte-for-byte unchanged.
4. Verify mechanically: identical code blocks, the same headings in the
   same order, and no broken `#anchor` links in this document or in
   documents that link to it.
5. Note for the reviewer any factual correction made, any broken
   Markdown found, and any heading whose anchor other documents use.

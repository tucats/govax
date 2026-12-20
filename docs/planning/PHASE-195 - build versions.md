# Phase 195 — Build versions in the committed images

## Goal

The author's request (2026-12-19): the images `go generate` builds
(FTNRTL, PLIGRTL, the run-time libraries in SYS$SHARE, FCALC, PCALC,
DCLSHR and TYPE, VMOUNT and DISMOUNT, WHAT) are to name the govax build
that made them, as an image LINK makes at a govax prompt does. Before this
phase, ANALYZE/IMAGE of SYS$SHARE:FTNRTL.EXE showed the linker
identification "GOVAX", with no version: each generator's build package
recorded fixed names, because the version reaches govax only through
`-ldflags` when `cmd/govax` is built, and a generator is a program of its
own. Each generator is to read `cmd/govax/tools/buildver.txt` and use the
version it holds.

The author chose (2026-12-19) to stamp an image only when it changes
(plan A below), and set the rule for a field too short for the whole
name: keep the version, drop "GOVAX" first, then the "V".

After subtask 2 the author asked (2026-12-19) for the same treatment of
the library builds: a library's header names its librarian
(LHD$T_LBRVER, "VAX-11 Librarian V04-00" in VMS's), and govax's said
"GOVAX Librarian" with no version, whoever made it. Subtasks 3 to 5.

## The survey (2026-12-19)

**Where a version can go.** A generator assembles, compiles, and links
in memory, and writes only the image, so only what LINK puts in the image
counts:

- The image header's linker identification (`IHI$T_LINKID`, a counted
  string of at most 15 characters, `internal/link/image.go`), which
  ANALYZE/IMAGE shows.
- A shareable image's global symbol table, an object module in the image
  whose language processor header is "Linker " and the same name
  (`internal/link/debug.go`), with no length limit beyond the record's.

An object module's language processor header ("GOVAX MACRO V…") goes
only to LINK's map, not into the image, and the compilers' version
(`fortran.Options.Version`, `pli.Options.Version`) only into the MACRO
heading's "Compiled by" comment, which the generators never write. They
are set anyway, so a generator's objects say what MACRO's, FORTRAN's, and
PL/I's commands say.

**What the commands write.** `dclcmd` names govax's tools from its
`BuildVersion` (set by cmd/govax): LINK's `linkerID()`, "GOVAX V" and the
version, cut to 15 characters (so a build number of five digits would lose
its last); MACRO's "GOVAX MACRO V…", FORTRAN's "GOVAX FORTRAN V…", PL/I's
"GOVAX PL/I V…", and SET COMMAND's "GOVAX Command Definition Utility V…".

**The generators.** Eight, each with a build package whose `Build` the
generator (`mk…`) and a committed-image test both call:
`internal/rtlbuild` (FTNRTL and PLIGRTL, and through
`internal/rtlimage/build` the eleven libraries of `internal/rtlimage`),
`internal/fcalc/build`, `internal/pcalc/build`, `internal/dclshr/build`
(DCLSHR.EXE and TYPE.EXE), `internal/mountcmd/build` (VMOUNT.EXE and
DISMOUNT.EXE), and `internal/what/build`. Each held fixed names: linker
"GOVAX", assembler "GOVAX MACRO", and a `compiler` constant that was
both the objects' language processor and the compiler's `Version` — so
FCALC's MACRO heading read "Compiled by GOVAX FORTRAN VGOVAX", and the PL/I
builds' "govax PL/I VGOVAX PL/I". Twenty images, 700 KB.

**The version bump.** `tools/build -i` raises the build number in
`buildver.txt` and then runs `go generate ./...`. A generator that
simply wrote the current version would rewrite all twenty images at
every build, each "Build 1.3-nnnn" commit carrying them; every
`TestCommittedImage` would fail between a bump and a regeneration; and
the system volume, which refreshes a shipped file whose SHA-256 changed
(`internal/sysvol/contents.go`), would copy every image again at each
new build.

## Decisions

1. **Plan A: an image is stamped when it changes.** A generator first
   builds the image with the version the committed image records. If
   that is the committed image, byte for byte, the sources (and the
   tools) haven't changed, and the image is left as it is. Otherwise it
   is built with the version in `buildver.txt` and written. An image
   then names the govax build that last built it, and no image changes
   unless what builds it does, so the version bump and the system volume
   behave as before. Images may name different builds, as VMS's own
   images name different linkers.
2. **An image with no version is restamped.** A committed image whose
   linker identification holds no version (every image before this
   phase), and a missing one, are built with the current version. So
   the first `go generate` after this phase stamps every image once.
   `GOVAX_RESTAMP=1 go generate ./...` stamps every image with the
   current version, changed or not (`buildver.RestampVariable`; added in
   subtask 2: deleting an image doesn't work, since its package embeds
   the file and neither it nor its generator builds without it).
3. **The committed-image tests rebuild with the image's own version.**
   Each reads the version from the committed image's header and builds
   with it, so it checks "these sources make this image", whatever
   build made it, and isn't broken by a bump.
4. **The linker identification's form.** The first of these that fits
   in 15 characters (the author's rule: the version first, "GOVAX" the
   first to go, then the "V"): `GOVAX V1.3-1777`, `GOVAX 1.3-10000`,
   `V1.3-10000`, `1.3-10000`, then the version cut to 15. With no
   version it is `GOVAX`. Reading it back takes off a leading
   "GOVAX " and "V" (a version starts with a digit). LINK's command uses
   the same form.
5. **The other names.** No field limits them, so they keep their form:
   "GOVAX MACRO V1.3-1777", "GOVAX FORTRAN V…", "GOVAX PL/I V…", the
   compilers' `Version` the bare version. The commands and the
   generators make them with the same functions.
6. **One package.** `internal/buildver` holds the forms, reading the
   version back from an image, reading `buildver.txt` (found from the
   module's root, above the directory `go generate` runs a generator
   in), and the stamping rule. It imports `vmsimage` to read a header;
   `dclcmd` and the build packages import it.
7. **The bump's order is kept.** A phase's images are generated before
   `build -i`, so an image a commit changes names the build before that
   commit's. That's accepted: the build that ran the generator is the
   one it names.

### The libraries (2026-12-19)

**Survey.** Every library starts in `lbr.Create` (or `lbr.CreateWith`,
`lbr.NewUpdater`), which gave `lbr.LibrarianName`, "GOVAX Librarian";
`lbr.Edit` and `lbr.Rebuild` keep the name the library has. The makers:
LIBRARY/CREATE (`dclcmd/library.go`); LBRSHR's `LBR$OPEN` creating a
library (`lbrrtl/control.go`); `internal/bootdata`'s generators, the
system macro library (`mkstarlet`, `BuildStarlet`) and the seven help
libraries (`mkhelp`, `BuildHelp`), both of which BUILDSTARLET.COM's and
BUILDHELP.COM's libraries are held to by console tests
(`BuildStarletAt`, `BuildHelpAt`); FORSYSDEF.TLB and PLIGSYSDEF.TLB
(`fortran/sysdef.Library`, `pli/sysdef.Library`), which `internal/sysvol`
builds at each refresh of the system volume, at fixed times, and never
commits; and rtlbuild's macro library of a library's own macros
(`rtlshim.mar`), made in memory for its build. The name field is a
counted string of 31 characters at most. The version can't reach LBRSHR
through `dclcmd.BuildVersion`: lbrrtl runs under corevms, and neither the
machine nor corevms imports dclcmd.

8. **The librarian's name.** `GOVAX Librarian V1.3-1779`, after VMS's
   form, by `buildver.Librarian`: within 31 characters, the version kept
   before "GOVAX" and the "V" as in Decision 4. With no version it is
   "GOVAX Librarian". A library a govax edits keeps the name it was made
   with, as before.
9. **Who names it with which version.** LIBRARY/CREATE and `LBR$OPEN`'s
   new library: the running govax's (`dclcmd.BuildVersion`; for LBRSHR,
   a `Machine.BuildVersion` cmd/govax sets as it sets the node's name,
   which the machine gives each System as `System.GovaxVersion`). The
   generators' libraries: plan A, as the images (Decisions 1 to 3), the
   version read back from the library's header (`buildver.FromLibrary`;
   `buildver.Of` reads an image's or a library's). rtlbuild's in-memory
   macro library: the version its image is built with.
10. **FORSYSDEF.TLB and PLIGSYSDEF.TLB committed** (the author's choice,
    2026-12-19). Stamped with the running version at each refresh, they
    would change with every build and every system volume would take
    new copies; left unversioned, they'd be the exception. So each is
    built by `go generate` and committed beside its tables, stamped by
    plan A, held to them by a committed-file test, and the system volume
    takes the committed file (which PERFORMANCE.md had suggested, to save
    building them at each refresh). The two are committed together in a
    package of their own, `internal/sysdeflib`, not in the sysdef
    packages: the compilers never read the libraries (each has its
    modules built in), and so need not embed 1.2 MB of them, and
    embedzip's `TestTargetsComplete` finds a package with an
    `embed_zip.go` one level below `internal/`. The sysdef packages'
    commands, `mkforsysdef` and `mkpligsysdef`, are the generators, so
    the manuals' command lines still write a library.

## Subtasks

1. `internal/buildver`: the linker identification's and the tools'
   names, the version read back from an image, `buildver.txt` read, the
   stamping rule, with tests; `dclcmd`'s LINK, MACRO, FORTRAN, PL/I, and
   SET COMMAND names made by it. (done 2026-12-19)
2. The eight build packages take the version, their generators stamp by
   the rule, and their committed-image tests rebuild with the image's
   version; the compilers' `Version` the bare version (FCALC's and the
   PL/I builds' "VGOVAX" gone); `go generate` once, every image stamped;
   CLAUDE.md's Build & test, PLAN.md, the documents that describe the
   images' fixed names. (done 2026-12-19)
3. The librarian's name: `buildver.Librarian`, `FromLibrary`, and `Of`
   (Stamp and Committed reading either kind of file); LIBRARY/CREATE and
   `LBR$OPEN` naming the running version (`Machine.BuildVersion`,
   `System.GovaxVersion`); rtlbuild's macro library; tests. (done
   2026-12-19)
4. The system macro library and the help libraries stamped by plan A:
   `BuildStarlet`, `BuildHelp`, and their `…At` forms take the version,
   `mkstarlet` and `mkhelp` call `buildver.Generate`, the committed-file
   tests and the console tests of BUILDSTARLET.COM and BUILDHELP.COM
   build with the right version; `go generate` once. (done 2026-12-19)
5. FORSYSDEF.TLB and PLIGSYSDEF.TLB committed: a generator each, the
   embedded files (and `internal/embedzip/gen`'s targets), committed-file
   tests, `internal/sysvol` taking the committed files; `go generate`
   once; the documents; the phase closed again. (done 2026-12-19)

## Progress log

**2026-12-19.** Planned, at the author's request, after a survey of the
generators and the committed-image tests; the author chose plan A and
the rule for the 15-character field.

**2026-12-19, subtask 1.** `internal/buildver` (`buildver.go`):
`LinkerID` and `VersionOfLinkerID` (Decision 4), `Tool` (Decision 5),
`FromImage` over `vmsimage.ReadImage`, `Current` and `CurrentFrom`
(buildver.txt found from the working directory up, its contents checked
as MAJOR.MINOR-BUILD), `Stamp` (Decisions 1 and 2), `Generate` (a
generator's read, stamp, and write of one image file), and `Committed`
(Decision 3). Its tests link a one-routine image with each form and
read the version back, and run Stamp's cases: unchanged (one build, the
committed version), changed (rebuilt with the current version), no
version and no image (one build, current), and the errors. `dclcmd`'s
`linkerID`, `macroAssemblerName`, `fortranCompilerName`,
`pliCompilerName`, and `cduName` are buildver's, so LINK at a govax
prompt follows Decision 4 past 15 characters (before, "GOVAX V" and the
version cut to 15, a fifth digit of the build lost). With no version (a
test's `dclcmd.BuildVersion` unset) a tool is now "GOVAX MACRO", not
"GOVAX MACRO V": console's `TestSetCommandTable` and
`macrolist_test.go` expect it, and `link68oracle_test.go`'s mask takes
the version as optional. A govax program always has one (cmd/govax's
default is 0.0-0).

**2026-12-19, subtask 2.** Each build package's `Build` takes the
version: `rtlbuild.Build(fsys, lib, version)` (and so
`ftnrtl/build`, `plirtl/build`, `rtlimage/build`), `fcalc/build`,
`pcalc/build`, `what/build`, `mountcmd/build`. `dclshr/build`'s `Build`
became `Shareable(fsys, version)` and `Type(fsys, shr, version)`, since
TYPE.EXE links against the DCLSHR.EXE just built and each image is
stamped by its own version. The fixed `compiler`, `assembler`, and
`linker` names are gone: objects name their tool as the commands do
(`buildver.Tool`: "GOVAX MACRO V…" for MACRO modules, "GOVAX FORTRAN V…"
for FCALC's, which said "GOVAX MACRO" before, "GOVAX PL/I V…" for the
PL/I builds'), the images their linker by `buildver.LinkerID`, and the
compilers' `Version` is the bare version (FCALC's MACRO headings said
"GOVAX FORTRAN VGOVAX", the PL/I builds' "govax PL/I VGOVAX PL/I").
Each generator (`mkftnrtl`, `mkplirtl`, `mkrtl`, `mkfcalc`, `mkpcalc`,
`mkdclshr`, `mkmount`, `mkwhat`) calls `buildver.Generate` per image;
each committed-image test builds through `buildver.Committed`. Before
stamping, every test passed against the unstamped images built with no
version, which showed that an object's language processor header never
reaches an image (it goes only to LINK's map) and that the only change
stamping makes is the linker's name: the header's IHI$T_LINKID and, in
a shareable image, the global symbol table's "Linker" header. Then `go
generate` stamped all twenty images GOVAX V1.3-1778. Checked by hand: a
second `go generate` writes nothing; with `buildver.txt` raised to
1.3-9999, `go generate` writes nothing; `GOVAX_RESTAMP=1` at the same
version writes the same bytes. Trying a deleted image as Decision 2 had
it found that the package won't compile without its embedded file, so
`GOVAX_RESTAMP` was added (`generate`, `TestRestamp`), and
`TestNoUncheckedHostAccess` lists `generate` (build tooling). A system
volume made before this phase refreshes the twenty images once, their
contents having changed. The full suite then found eleven console
tests that build a library again at the prompt (MACRO and LINK, or a
BUILDname.COM) and compare it with the built-in image, allowing 32
bytes for the times and the linker's name: `TestFTNRTL`, `TestPLIRTL`,
`TestSystemFTNRTL`, `TestSystemPLIRTL`, and the seven
`TestSystem…` of `syslibrtl_test.go` (`rebuildLibrary`). Their LINK,
with no version, named itself "GOVAX", and a shareable image's global
symbol table carries the linker's name in a header record, so the
longer "GOVAX V1.3-1778" moved what follows it (3,449 bytes of FTNRTL).
They now build with the version the built-in image names (`asBuiltBy`,
`syslibrtl_test.go`, which sets `dclcmd.BuildVersion` for the build in
these isolated tests), as a govax at that build would. Docs: USERS-GUIDE.md's Appendix E (the version
an image names, `GOVAX_RESTAMP`), FORTRAN-INTERNALS.md (FTNRTL's build,
fcalc's), PLI-INTERNALS.md (PLIGRTL's build), CLAUDE.md (Build & test,
the phase list, `internal/buildver`), PLAN.md.

**2026-12-19, reopened.** At the author's request, subtasks 3 to 5 give
the libraries the same treatment (the survey and Decisions 8 to 10
above).

**2026-12-19, subtask 3.** `buildver`: `Librarian` and
`VersionOfLibrarian` (Decision 8; `LinkerID` and `Librarian` now share
`named`, the shortening rule), `FromLibrary` over `lbr.Open`, and `Of`,
which `Stamp` and `Committed` now use, so they take an image or a
library. LIBRARY/CREATE sets the new library's `Librarian` from
`dclcmd.BuildVersion` (`dclcmd/library.go`); an edited one keeps its own
(`lbr.Edit` and `lbr.Rebuild` as before). `LBR$OPEN`'s new library
(`lbrrtl/control.go`) takes `buildver.Librarian(env.GovaxVersion)`:
`corevms.System.GovaxVersion`, set by `Machine.newRTL` from
`Machine.BuildVersion`, which cmd/govax sets beside `NodeName`. rtlbuild's
macro library of `rtlshim.mar` names the version its image is built
with (the SYS$SHARE images unchanged: the library goes only to the
assembler). Tests: buildver's `TestLibrarian` (each form, read back),
`TestFromLibraryAndOf`, `TestStampLibrary`; console's
`TestLibrary_librarianVersion` (made at 1.2-34, edited at 1.2-35 and
still 1.2-34, a new library 1.2-35) and `TestLBROpenLibrarianVersion`
(LBR90X's case 6 creating X6.TLB with a version on the System);
machine's `TestBuildVersion`. The creator masks of multitest's
`lbr155oracle_test.go` and `shr155oracle_test.go`, and console's
`sharelib_test.go`, take the version. USERS-GUIDE.md's and
MACRO32-MANUAL.md's LIBRARY/LIST examples show "Creator:  GOVAX
Librarian V1.3-1779".

**2026-12-19, subtask 4.** `bootdata.BuildStarlet(src, version)`,
`BuildStarletAt(src, when, version)`, `BuildHelp(fsys, dir, version)`,
and `BuildHelpAt(fsys, dir, when, version)` name the librarian;
`mkstarlet` and `mkhelp` stamp each library through `buildver.Generate`;
`TestStarletMatchesSource` and `TestHelpLibrariesMatchSources` build
through `buildver.Committed`. The console tests of BUILDSTARLET.COM's and
BUILDHELP.COM's libraries (`syslibrary_test.go`'s `sameButTimes`,
`syshelp_test.go`) build govax's copy at the library's time and with its
librarian's version (`buildver.VersionOfLibrarian`). `bootdata` now
imports `buildver`, and `buildver`'s tests link images with `asm`, which
imports `bootdata`: an import cycle in the tests, so `buildver_test.go`
became package `buildver_test`, with `export_test.go` for the two
unexported names it uses. `go generate ./internal/bootdata` stamped the
eight libraries (the macro library and seven help libraries) GOVAX
Librarian V1.3-1780; a second run, and one with buildver.txt at
1.3-9999, wrote nothing. USERS-GUIDE.md's Appendix E covers libraries
(LIBRARY/LIST's creator, the 31 characters, an edited library keeping
its creator).

**2026-12-19, subtask 5.** `fortran/sysdef.Library(when, version)` and
`pli/sysdef.Library(when, version)` name the librarian; each package's
`LibraryTime` is the fixed time sysvol held before (`definitionTime`,
`pliDefinitionTime`, now gone). `mkforsysdef` and `mkpligsysdef` write
their file through `buildver.Generate` at `LibraryTime`, so a library is
written only when its modules or the librarian changed; outside
`go generate` they still write `FORSYSDEF.TLB` or `PLIGSYSDEF.TLB` in
the current directory (in the source tree, where `buildver.txt` is
found). The new package `internal/sysdeflib` (Decision 10) runs both
from its `//go:generate` lines and embeds `forsysdef.tlb` and
`pligsysdef.tlb` (`embed_files.go`, `embed_zip.go`, a target in
`internal/embedzip/gen`); `TestCommittedLibraries` holds each to its
modules through `buildver.Committed`, and `TestLibrariesShape` checks
it is a text library with every module, naming a govax build. The
sysdef packages' `TestLibrary` checks the librarian's name.
`internal/sysvol` reads the committed files (`sysdefFile`), so a refresh
builds neither library. `go generate ./internal/sysdeflib` wrote both,
GOVAX Librarian V1.3-1781; a second run, and one with buildver.txt at
1.3-9999, wrote nothing. Documents: USERS-GUIDE.md's Appendix E (the two
libraries have no sources on the volume; `go generate
./internal/sysdeflib`), FORTRAN-INTERNALS.md and PLI-INTERNALS.md (the
committed copy), PERFORMANCE.md's suggestion marked resolved, PLAN.md,
CLAUDE.md (the `go generate` list, the package).

## Where things stand

The phase is done (2026-12-19). Every image and library `go generate`
makes names the govax build that last changed it: an image in its
linker identification, a library as its librarian, LIBRARY/LIST's
creator; LIBRARY/CREATE and `LBR$OPEN` name the running govax's.
FORSYSDEF.TLB and PLIGSYSDEF.TLB are committed in `internal/sysdeflib`.
Nothing here is a VMS rule but the two fields' sizes, 15 and 31
characters. A system volume made before the phase takes the changed
images and libraries once, at the first start of a new govax.

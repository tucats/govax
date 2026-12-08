DCLSHR and TYPE
===============

This directory holds the sources of two images govax supplies:

  SYS$SHARE:DCLSHR.EXE   a shareable image of routines for DCL commands
                         written as programs
  SYS$SYSTEM:TYPE.EXE    the TYPE command, a PL/I program that uses them

DCL runs SYS$SYSTEM:TYPE.EXE for each TYPE command, because the verb
TYPE in SYS$MANAGER:CONSOLE.DCL names it (/image=SYS$SYSTEM:TYPE.EXE).
When the image isn't there, DCL runs govax's own TYPE, built into govax,
instead, with nothing said.

TYPE.EXE also types host files, the files of the computer govax runs on
(a host path, TYPE/HOST, or a name when the default directory is on the
host), which RMS can't open: DCLSHR gives such a file with the flag
DCL$M_HOST, and TYPE reads it with govax's own HFSRTL routines (HFS$OPEN,
HFS$GET_RECORD, HFS$CLOSE; %INCLUDE $HFSDEF). HFSRTL isn't VMS's, so this
part of TYPE runs only on govax.

The files
---------

  DCLSHR_VECTOR.MAR  DCLSHR's transfer vector, in MACRO: one entry per
                     routine, at offsets that never change, so a program
                     linked against one DCLSHR.EXE runs with a later one
  DCLFILES.PLI       the file list routines: DCL$FILE_LIST,
                     DCL$NEXT_FILE, DCL$END_FILE_LIST, DCL$FILE_MESSAGE
  DCLSELECT.PLI      the file selection qualifiers: /EXCLUDE, /SINCE,
                     /BEFORE, /CREATED, /MODIFIED, /EXPIRED, /BACKUP,
                     /BY_OWNER, and /CONFIRM
  DCLSHR.INC         what a program that calls DCLSHR %INCLUDEs: the
                     routines' ENTRY declarations and constants
  FILELIST.INC       what a file list holds between calls
  RMSBLOCKS.INC      RMS's FAB, NAM, RAB, XABDAT, and XABPRO as PL/I
                     structures
  TYPE.PLI           the TYPE command
  TYPEOUT.INC        TYPE's output: the line being built, and /PAGE
  DCLSHR.OPT         LINK's options for DCLSHR.EXE
  TYPE.OPT           LINK's options for TYPE.EXE
  MYTYPE.CLD         a verb, MYTYPE, to try a TYPE.EXE of your own
  BUILDDCLSHR.COM    the procedure that builds both images

Building
--------

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]BUILDDCLSHR

builds DCLSHR.EXE and TYPE.EXE in this directory. With INSTALL as its
parameter, it also copies them to SYS$SHARE and SYS$SYSTEM, where DCL
finds them:

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]BUILDDCLSHR INSTALL

Changing TYPE
-------------

DCL runs SYS$SYSTEM:TYPE.EXE for every TYPE command, so a TYPE.EXE that
fails there leaves you without TYPE (govax's own TYPE runs only when the
image isn't there at all). Build a changed TYPE in a directory of your
own first:

  $ CREATE/DIRECTORY [.MYTYPE]
  $ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]*.* [.MYTYPE]
  $ SET DEFAULT [.MYTYPE]
  $ ! ... change TYPE.PLI ...
  $ @BUILDDCLSHR

then try it as a verb of your own, MYTYPE, which MYTYPE.CLD defines.
TYPE.EXE asks about its command with CLI$PRESENT and CLI$GET_VALUE, so
it needs a command DCL has parsed by a definition; a foreign command
($image) won't do:

  $ DEFINE MYTYPE_DIR DEV:[DIR.MYTYPE]
  $ SET COMMAND MYTYPE_DIR:MYTYPE
  $ MYTYPE LOGIN.COM

and install it with @BUILDDCLSHR INSTALL when it works. To go back to
govax's own TYPE.EXE, delete the versions you installed: govax writes
its own again when a file it supplies is missing, the next time it
starts. Delete SYS$SYSTEM:TYPE.EXE altogether, and TYPE is govax's TYPE
in Go until then.

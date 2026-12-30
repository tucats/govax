$!  BUILDJSONRTL.COM - builds JSONRTL.EXE, the JSON library, from its
$!  sources in the directory this procedure is in,
$!  SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON] on the system volume.
$!
$!  JSONRTL.EXE is a shareable image written in MACRO-32. Its routines
$!  parse a JSON text and read the items of the parsed document. README.TXT
$!  says what each file is.
$!
$!  The library's own macros (JSONMAC.MAR) go into a macro library first,
$!  and each module is assembled with it. The Message utility compiles
$!  the library's messages (JSONMSG.MSG). The modules are linked with the
$!  options in JSONRTL.OPT, the transfer vector first and the messages
$!  last.
$!
$!  The message module is also linked alone, as JSONMSG.EXE. That image
$!  is a message file: SET MESSAGE JSONMSG gives a process the text of
$!  the library's conditions when no program that uses the library is
$!  running.
$!
$!  The images are left in the directory. With "INSTALL" as P1,
$!  JSONRTL.EXE is also copied to SYS$SHARE:JSONRTL.EXE, where RUN and
$!  LINK find it before the copy that is built into govax, and
$!  JSONMSG.EXE to SYS$MESSAGE:JSONMSG.EXE. Each build is a new version
$!  of those files. To go back to govax's own library, delete the
$!  versions that you made.
$!
$!  To add a routine: write it in one of the modules, add an entry for it
$!  at the end of JSON_VECTOR.MAR's transfer vector, and add 1 to the
$!  minor number of GSMATCH in JSONRTL.OPT. To add a condition: add its
$!  message at the end of JSONMSG.MSG, and its value to JSONMAC.MAR's
$!  $JSONDEF.
$!
$!  Usage: @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL [INSTALL]
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ here = f$environment("PROCEDURE")
$ set default 'f$parse(here,,,"DEVICE")''f$parse(here,,,"DIRECTORY")'
$ library/create/macro jsonmac jsonmac
$ macro json_vector+jsonmac/library
$ macro json_parse+jsonmac/library
$ macro json_text+jsonmac/library
$ macro json_query+jsonmac/library
$ macro json_file+jsonmac/library
$ message jsonmsg
$ link/shareable=jsonrtl jsonrtl/options
$ link/shareable=jsonmsg jsonmsg
$ delete json_*.obj;*,jsonmsg.obj;*,jsonmac.mlb;*
$ if f$edit(p1,"UPCASE") .nes. "INSTALL" then goto done
$ copy/quiet jsonrtl.exe sys$share:jsonrtl.exe
$ copy/quiet jsonmsg.exe sys$message:jsonmsg.exe
$ done:
$ set default 'saved_default'
$ write sys$output "JSONRTL.EXE built"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "JSONRTL.EXE was not built"
$ exit status

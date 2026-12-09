$!  BUILDWHAT.COM - builds WHAT.EXE, the WHAT command, from WHAT.PLI, its
$!  source, in the directory this procedure is in (SYS$EXAMPLES on the
$!  system volume). The image is made in your default directory.
$!
$!  WHAT shows what each user on the system is running. WHAT.TXT says
$!  what the files are and how a system manager turns WHAT on; WHAT.PLI
$!  says how the program works.
$!
$!  WHAT is linked /NOTRACEBACK: it is meant to be installed with the
$!  WORLD privilege, and INSTALL refuses to install an image with
$!  traceback /PRIVILEGED.
$!
$!  With "INSTALL" as P1 the image is also copied to SYS$SYSTEM:WHAT.EXE,
$!  which WHAT.CLD names (a new version of govax's own; delete yours to go
$!  back). An image that is installed must be installed again to take the
$!  new version: INSTALL REPLACE SYS$SYSTEM:WHAT.EXE.
$!
$!  Usage: @SYS$EXAMPLES:BUILDWHAT [INSTALL]
$!
$ on error then goto failed
$ here = f$environment("PROCEDURE")
$ source = f$parse(here,,,"DEVICE") + f$parse(here,,,"DIRECTORY") + "WHAT.PLI"
$ pli/object=sys$disk:[]what.obj 'source'
$ link/notraceback/executable=sys$disk:[]what.exe sys$disk:[]what.obj
$ delete sys$disk:[]what.obj;*
$ if f$edit(p1,"UPCASE") .eqs. "INSTALL" then copy/quiet sys$disk:[]what.exe sys$system:what.exe
$ write sys$output "WHAT.EXE built"
$ exit
$!
$ failed:
$ status = $status
$ write sys$output "WHAT.EXE was not built"
$ exit status

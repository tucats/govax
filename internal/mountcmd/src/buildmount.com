$!  BUILDMOUNT.COM - builds VMOUNT.EXE and DISMOUNT.EXE, the MOUNT and
$!  DISMOUNT commands, from VMOUNT.PLI and DISMOUNT.PLI, their sources,
$!  in the directory this procedure is in (SYS$EXAMPLES:[MOUNT] on the
$!  system volume). The images are made in your default directory.
$!
$!  Each program calls a system service, $MOUNT or $DISMOU, which does
$!  the work: the sources say how the commands become the services'
$!  arguments. The images are linked /NOTRACEBACK, as VMS's own are.
$!
$!  With "INSTALL" as P1 the images are also copied to SYS$SYSTEM, where
$!  DCL's MOUNT and DISMOUNT verbs name them (new versions of govax's own;
$!  delete yours to go back).
$!
$!  Usage: @SYS$EXAMPLES:[MOUNT]BUILDMOUNT [INSTALL]
$!
$ on error then goto failed
$ here = f$environment("PROCEDURE")
$ where = f$parse(here,,,"DEVICE") + f$parse(here,,,"DIRECTORY")
$ pli/object=sys$disk:[]vmount.obj 'where'vmount.pli
$ link/notraceback/executable=sys$disk:[]vmount.exe sys$disk:[]vmount.obj
$ pli/object=sys$disk:[]dismount.obj 'where'dismount.pli
$ link/notraceback/executable=sys$disk:[]dismount.exe sys$disk:[]dismount.obj
$ delete sys$disk:[]vmount.obj;*,sys$disk:[]dismount.obj;*
$ if f$edit(p1,"UPCASE") .eqs. "INSTALL"
$ then
$    copy/quiet sys$disk:[]vmount.exe sys$system:vmount.exe
$    copy/quiet sys$disk:[]dismount.exe sys$system:dismount.exe
$ endif
$ write sys$output "VMOUNT.EXE and DISMOUNT.EXE built"
$ exit
$!
$ failed:
$ status = $status
$ write sys$output "VMOUNT.EXE and DISMOUNT.EXE were not built"
$ exit status

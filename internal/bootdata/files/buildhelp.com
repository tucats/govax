$!  BUILDHELP.COM - builds govax's help libraries from their help files,
$!  and installs them in SYS$HELP (docs/planning/PHASE-90 - VMS help.md).
$!
$!  SYS$HELP:HELPLIB.HLB, DCL's HELP, is built from the help files in
$!  SYS$SYSROOT:[SYSHLP.SOURCES], a file for each topic. SYS$HELP:DBG$HELP.HLB, the
$!  debugger's HELP, is built from SYS$SYSROOT:[SYSHLP.SOURCES.DEBUG]: SYSDEBUG.HLP,
$!  the module SYSDEBUG, every debugger command a topic below it, and DEBUG.HLP,
$!  the module DEBUG, the same text without the machine's commands. A change
$!  to a topic that both have is made in both files.
$!  SYS$HELP:UAFHELP.HLB, AUTHORIZE's HELP, is built from
$!  SYS$SYSROOT:[SYSHLP.SOURCES.AUTHORIZE]AUTHORIZE.HLP, a module for each of its
$!  commands. SYS$HELP:SYSMANHELP.HLB, SYSMAN's HELP, is built the same way
$!  from SYS$SYSROOT:[SYSHLP.SOURCES.SYSMAN]SYSMAN.HLP, and
$!  SYS$HELP:DISKQUOTAHELP.HLB, DISKQUOTA's, from
$!  SYS$SYSROOT:[SYSHLP.SOURCES.DISKQUOTA]DISKQUOTA.HLP.
$!  SYS$HELP:EDTHELP.HLB, EDT's HELP, is built from the help files in
$!  SYS$SYSROOT:[SYSHLP.SOURCES.EDT], a file for each topic. Each build is a
$!  new version of the library.
$!
$!  To change govax's help, edit a help file and run this procedure. To
$!  add help of your own, LIBRARY/HELP/INSERT a module into HELPLIB.HLB,
$!  or put it in a library of your own and define HLP$LIBRARY to name it.
$!  When a newer govax starts, it gives HELPLIB.HLB its new modules but
$!  keeps any module you changed or added.
$!
$!  Usage: @SYS$SOURCES:BUILDHELP
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$help
$ library/create/help helplib.hlb [.sources]*.hlp
$ library/create/help dbg$help.hlb [.sources.debug]*.hlp
$ library/create/help uafhelp.hlb [.sources.authorize]*.hlp
$ library/create/help sysmanhelp.hlb [.sources.sysman]*.hlp
$ library/create/help diskquotahelp.hlb [.sources.diskquota]*.hlp
$ library/create/help edthelp.hlb [.sources.edt]*.hlp
$ set default 'saved_default'
$ write sys$output "The help libraries are built in SYS$HELP"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "The help libraries were not built"
$ exit status

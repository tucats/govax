$!  SYSHUTDWN.COM - your own shutdown commands, SYS$MANAGER:SYSHUTDWN.COM
$!  on the system volume.
$!
$!  A multiuser govax (govax --multiuser) runs this procedure as it shuts
$!  down: after every user's session has been logged out and the batch
$!  jobs and other processes have ended, and before the console session
$!  is logged out. It runs as SYSTEM, in process 1, with SYSTEM's
$!  privileges, and what it displays appears at the console. It is the
$!  place for commands of your own that tidy up at the end: volumes to
$!  dismount, files to purge or copy, a log to write.
$!
$!  For example:
$!
$!     $ purge/keep=3 sys$manager:*.log
$!     $ dismount dua1:
$!
$!  The shutdown waits for this procedure to end, so keep it short and
$!  make sure it never waits for input. A command that fails here is
$!  reported, and the shutdown goes on.
$!
$!  govax updates this file when a new version of govax has a new copy,
$!  as long as you haven't changed it. Once you change it, govax leaves it
$!  alone. govax doesn't run it when a single-user session ends.
$!
$ exit

! edt172.inc: what the edt172 family's milestone.script and probe.script
! share. It includes the built-in dcl.inc (govax's script library) for
! DCL, which types a command and waits for DCL's prompt.
INCLUDE "dcl.inc"


! EDT172_DIRECTORY sets the terminal up and empties the family's directory.
!
! The terminal is made a VT100 of 80 columns and 24 rows, as EDT's
! screen pictures in vax/ were taken; Ctrl/Y is allowed and Ctrl/T's
! status line turned off (it would land in a picture). Each script
! makes its files in SYS$SYSDEVICE:[EDT172], which is emptied first,
! so the scripts can run in any order. On govax the directory is new;
! on the VAX it is there from an earlier run.
!
! Example:
!   CASE S01 "the terminal and the directory"
!       EDT172_DIRECTORY
!   END CASE
PROCEDURE EDT172_DIRECTORY
    DCL "SET TERMINAL/DEVICE_TYPE=VT100/WIDTH=80/PAGE=24"
    DCL "SET CONTROL=Y"
    DCL "SET NOCONTROL=T"
    DCL "CREATE/DIRECTORY SYS$SYSDEVICE:[EDT172]"
    DCL "SET DEFAULT SYS$SYSDEVICE:[EDT172]"
    DCL "DELETE SYS$SYSDEVICE:[EDT172]*.*;*"
END PROCEDURE

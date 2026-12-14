! probe.inc: a probe's exchange volume at VMS, from govax's built-in script library.
!
! "govax probe" calls these procedures in a probe's own steps, before
! its scripts and after them (USERS-GUIDE.md's chapter 14):
!
!   LOGIN SYSTEM                                     probe in
!   EXCHANGE_MOUNT "DUA1:" "PROBES" "<$EXCHANGE>"
!   PROBE_DIRECTORY "DUA1:[EXIT175]"
!   ... the probe's scripts ...
!   LOGIN SYSTEM                                     probe out
!   EXCHANGE_DISMOUNT "DUA1:"
!
! A script needn't include this file. A connection whose VMS mounts
! a volume some other way defines all three procedures itself, and
! they are used instead.
!
! The volume is mounted /SYSTEM, so that it stays mounted when a script
! logs in as another account (a private mount is dismounted at its
! process's logout), and PROBE_DIR is a system logical name for the
! same reason. Both need the account's SYSNAM privilege, which SYSTEM
! has.


! EXCHANGE_MOUNT mounts the exchange volume, failing if MOUNT does.
!
! At VMS the volume is attached already (the connection did that) and
! is mounted by its label; at govax, MOUNT takes the container's host
! path as well.
!
!   device      the device VMS sees the volume as: the connection's EXCHANGE
!   label       the volume's label
!   container   the volume's host path: <$EXCHANGE>
!
! Example:
!   EXCHANGE_MOUNT "DUA1:" "PROBES" "<$EXCHANGE>"
PROCEDURE EXCHANGE_MOUNT device label container
    IF TARGET GOVAX
        TYPE "MOUNT/SYSTEM <$device> ""<$container>"""
    ELSE
        TYPE "MOUNT/SYSTEM <$device> <$label>"
    END IF
    DCL_CHECKED "the exchange volume can't be mounted on <$device>"
END PROCEDURE


! PROBE_DIRECTORY makes a probe's directory on the exchange volume the
! default, by the system logical name PROBE_DIR.
!
!   directory   the probe's directory, device and all
!
! Example:
!   PROBE_DIRECTORY "DUA1:[EXIT175]"
PROCEDURE PROBE_DIRECTORY directory
    TYPE "DEFINE/SYSTEM PROBE_DIR <$directory>"
    DCL_CHECKED "PROBE_DIR can't be defined"
    TYPE "SET DEFAULT PROBE_DIR"
    DCL_CHECKED "the default directory can't be set to <$directory>"
END PROCEDURE


! EXCHANGE_DISMOUNT puts the exchange volume away: the default
! directory back to SYS$LOGIN, PROBE_DIR deassigned, the volume
! dismounted, failing if DISMOUNT does.
!
!   device   the device the volume is mounted on
!
! Example:
!   EXCHANGE_DISMOUNT "DUA1:"
PROCEDURE EXCHANGE_DISMOUNT device
    TYPE "SET DEFAULT SYS$LOGIN"
    DCL_CHECKED "the default directory can't be set back to SYS$LOGIN"
    TYPE "DEASSIGN/SYSTEM PROBE_DIR"
    DCL_CHECKED "PROBE_DIR can't be deassigned"
    TYPE "DISMOUNT <$device>"
    DCL_CHECKED "the exchange volume can't be dismounted from <$device>" TIMEOUT 120
END PROCEDURE


! DCL_CHECKED waits for DCL's prompt after a command already typed,
! failing if a message of an error or a fatal error comes first.
!
!   reason    what the failure says
!   TIMEOUT   seconds the command may take; 60 unless given
!
! Example:
!   TYPE "DISMOUNT DUA1:"
!   DCL_CHECKED "DUA1: can't be dismounted"
PROCEDURE DCL_CHECKED reason TIMEOUT=60
    WAIT FIRST TIMEOUT <$TIMEOUT>
        WHEN "<NUL>$ "
        WHEN "-E-"
            FAIL "<$reason>"
        WHEN "-F-"
            FAIL "<$reason>"
    END WAIT
END PROCEDURE

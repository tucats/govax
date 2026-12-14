! probe.inc: a probe's exchange volume at VMS, from govax's built-in script library.
!
! "govax probe" calls these procedures in a probe's own steps, before
! its scripts and after them (docs/SCRIPTING.md's section 13). Through a
! connection whose exchange is a container:
!
!   LOGIN SYSTEM                                     mount
!   EXCHANGE_MOUNT "DUA1:" "PROBES" "<$EXCHANGE>"
!   LOGIN SYSTEM                                     probe in
!   PROBE_DIRECTORY "DUA1:[EXIT175]"
!   ... the probe's scripts ...
!   LOGIN SYSTEM                                     probe out
!   PROBE_DONE
!   LOGIN SYSTEM                                     dismount
!   EXCHANGE_DISMOUNT "DUA1:"
!
! (a LOGIN of the account already logged in does nothing; a run of
! several probes in one session, --keep-connected, mounts before the
! first probe and dismounts after the last), and through one whose
! exchange is typed:
!
!   LOGIN SYSTEM                                     probe in
!   TYPED_DIRECTORY "EXIT175"
!   TYPED_SEND "EXIT175.COM" "exit175.com"          (each file sent)
!   ... the probe's scripts ...
!   LOGIN SYSTEM                                     probe out
!   RECEIVE FILE "EX175.MAP" INTO "vax/ex175.map"    (each file fetched)
!   TYPED_DONE
!
! A script needn't include this file. A connection whose VMS mounts
! a volume some other way defines all of its exchange's procedures
! itself (the container's four, or the typed exchange's three), and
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


! PROBE_DONE puts a probe's directory away: the default directory back
! to SYS$LOGIN, and PROBE_DIR deassigned.
!
! Example:
!   PROBE_DONE
PROCEDURE PROBE_DONE
    TYPE "SET DEFAULT SYS$LOGIN"
    DCL_CHECKED "the default directory can't be set back to SYS$LOGIN"
    TYPE "DEASSIGN/SYSTEM PROBE_DIR"
    DCL_CHECKED "PROBE_DIR can't be deassigned"
END PROCEDURE


! EXCHANGE_DISMOUNT dismounts the exchange volume, failing if DISMOUNT
! does.
!
!   device   the device the volume is mounted on
!
! Example:
!   EXCHANGE_DISMOUNT "DUA1:"
PROCEDURE EXCHANGE_DISMOUNT device
    TYPE "DISMOUNT <$device>"
    DCL_CHECKED "the exchange volume can't be dismounted from <$device>" TIMEOUT 120
END PROCEDURE


! TYPED_DIRECTORY makes a probe's directory for a typed exchange, a
! subdirectory of the login directory that the world may use, and makes
! it the default, by the system logical name PROBE_DIR. A directory
! left by an earlier run is used again, its files' new versions above
! the old.
!
!   name   the probe's name, the directory's
!
! Example:
!   TYPED_DIRECTORY "EXIT175"
PROCEDURE TYPED_DIRECTORY name
    TYPE "SET DEFAULT SYS$LOGIN"
    DCL_CHECKED "the default directory can't be set to SYS$LOGIN"
    TYPE "CREATE/DIRECTORY/PROTECTION=(W:RWED) [.<$name>]"
    DCL_CHECKED "the probe's directory [.<$name>] can't be made"
    TYPE "SET DEFAULT [.<$name>]"
    DCL_CHECKED "the default directory can't be set to [.<$name>]"
    TYPE "DEFINE/SYSTEM PROBE_DIR 'F$ENVIRONMENT(""DEFAULT"")'"
    DCL_CHECKED "PROBE_DIR can't be defined"
END PROCEDURE


! TYPED_SEND sends a host file to VMS by typing it into CREATE, a line
! at a time, then Ctrl/Z. CREATE has no prompt to wait for, so it waits
! for quiet before the lines and after them.
!
!   name   the file's name at VMS
!   file   the host file, from the probe's directory
!
! Example:
!   TYPED_SEND "EXIT175.COM" "exit175.com"
PROCEDURE TYPED_SEND name file
    TYPE "CREATE <$name>"
    SYNC QUIET 1
    TYPE FILE "<$file>"
    SYNC QUIET 2
    KEY CTRL/Z
    DCL_CHECKED "<$name> can't be made by CREATE" TIMEOUT 120
END PROCEDURE


! TYPED_DONE ends a typed exchange: the default directory back to
! SYS$LOGIN, and PROBE_DIR deassigned. The probe's directory and its
! files stay.
!
! Example:
!   TYPED_DONE
PROCEDURE TYPED_DONE
    TYPE "SET DEFAULT SYS$LOGIN"
    DCL_CHECKED "the default directory can't be set back to SYS$LOGIN"
    TYPE "DEASSIGN/SYSTEM PROBE_DIR"
    DCL_CHECKED "PROBE_DIR can't be deassigned"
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

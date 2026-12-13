! utility.inc: steps at a utility's prompt, from govax's built-in script library.
!
! A script reads this file with INCLUDE "utility.inc". A utility.inc in
! the script's own directory is read in its place, so the file can be
! copied out ("govax script --check --library utility.inc" prints it)
! and adapted.
!
! A utility here is a program with a prompt of its own that reads one
! command at a time: SYSMAN> , UAF> (AUTHORIZE), DISKQ> , LIB> , and
! the like. To start one, type the command that runs it and wait for
! its first prompt; to leave, type what ends it and wait for DCL's
! (dcl.inc's DCL):
!
!   UTILITY "RUN SYS$SYSTEM:SYSMAN" "SYSMAN> "
!   UTILITY "DISKQUOTA SHOW *" "SYSMAN> "
!   DCL "EXIT"


! UTILITY types a command at a utility's prompt and waits for the prompt again.
!
! On govax SYNC waits until the utility reads the terminal again; on
! VMS reached through a host program, it waits for the prompt's text.
! Give the prompt with its blank ("SYSMAN> ", not "SYSMAN"): a message
! that names the utility ("%SYSMAN-I-...") holds its name too, but not
! the name followed by "> ".
!
! A command that may ask a question first (a password, a confirmation)
! can't be answered here; write its steps out:
!
!   TYPE "PARAMETERS WRITE ACTIVE"
!   WAIT "SYSMAN> " TIMEOUT 20 ELSE KEY RETURN
!
!   command   the command, without the Return (TYPE adds it)
!   prompt    the prompt after it, as a string
!   TIMEOUT   seconds the command may take; 60 unless given
!
! Examples:
!   UTILITY "RUN SYS$SYSTEM:AUTHORIZE" "UAF> "
!   UTILITY "SHOW SMITH" "UAF> "
!   UTILITY "DISKQUOTA REBUILD" "SYSMAN> " TIMEOUT 300
PROCEDURE UTILITY command prompt TIMEOUT=60
    TYPE "<$command>"
    SYNC "<$prompt>" TIMEOUT <$TIMEOUT>
END PROCEDURE

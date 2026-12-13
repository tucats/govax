! dcl.inc: steps at DCL's prompt, from govax's built-in script library.
!
! A script reads this file with INCLUDE "dcl.inc". A dcl.inc in the
! script's own directory is read in its place, so the file can be
! copied out ("govax script --check --library dcl.inc" prints it) and
! adapted.
!
! Every procedure here types something at DCL and ends when DCL is
! back at its prompt, which it finds with SYNC. On govax, SYNC waits
! until DCL reads the terminal again, and the prompt's text isn't
! looked for: the capture is checked instead. On VMS reached through a
! host program, which can't see when DCL reads, SYNC waits for the
! prompt's text.
!
! Why the prompt is "<NUL>$ " and not "$ ": VMS writes DCL's prompt as
! a carriage return, a NUL, then "$ ". Output often holds "$ " too: a
! command procedure typed or echoed with SET VERIFY, a batch log, a
! line typed into CREATE. None of that has the NUL before it, so it
! can't end the wait early, as "$ " can. In the VMS sessions govax's
! probes recorded, every prompt had the NUL (4,188 of them), and no
! "$ " without one was a prompt. The NUL is DCL's own: VMS puts it
! before a prompt SET PROMPT gave ("<CR><NUL>GO> ") and before the
! prompt after Ctrl/Y, but a utility's prompt ("SYSMAN> ") has none
! (testdata/conn177). So a script that changes the prompt with SET
! PROMPT gives the new one as PROMPT with the NUL: PROMPT "<NUL>GO> ".


! DCL types a DCL command and waits for DCL's prompt after it.
!
!   command   the command, without the Return (TYPE adds it)
!   TIMEOUT   seconds the command may take; 60 unless given
!   PROMPT    DCL's prompt, if SET PROMPT changed it
!
! Examples:
!   DCL "SHOW DEFAULT"
!   DCL "ANALYZE/DISK_STRUCTURE DUA1:" TIMEOUT 300
!   DCL "SHOW TIME" PROMPT "<NUL>GO> "  ! after SET PROMPT="GO> "
!
! The SET PROMPT itself is best typed with TYPE and SYNC QUIET: its
! echo holds the new prompt, so a wait for that would be met at once.
PROCEDURE DCL command TIMEOUT=60 PROMPT="<NUL>$ "
    TYPE "<$command>"
    SYNC "<$PROMPT>" TIMEOUT <$TIMEOUT>
END PROCEDURE


! DCL_STATUS runs a DCL command, then shows the $STATUS it left.
!
! The status is shown with SHOW SYMBOL $STATUS, a second command,
! so that the capture has it when the command itself writes nothing.
! Each command waits for DCL's prompt, as DCL does.
!
!   command   the command, without the Return
!   TIMEOUT   seconds the command may take; 60 unless given
!   PROMPT    DCL's prompt, if SET PROMPT changed it
!
! Example:
!   DCL_STATUS "DELETE NOSUCH.TXT;*"
PROCEDURE DCL_STATUS command TIMEOUT=60 PROMPT="<NUL>$ "
    DCL "<$command>" TIMEOUT <$TIMEOUT> PROMPT "<$PROMPT>"
    DCL "SHOW SYMBOL $STATUS" PROMPT "<$PROMPT>"
END PROCEDURE


! DCL_FILE makes a file from the terminal with CREATE: its lines, then Ctrl/Z.
!
! Each line is typed when CREATE is ready for it: on govax when it
! reads; on VMS after a second with no output, which costs a second a
! line there. For a long file, write it on the host and type it with
! TYPE FILE after DCL "CREATE name". A file needs at least one line.
!
!   name      the file to make
!   lines...  the lines, each a string in quotes
!   TIMEOUT   seconds CREATE may take after Ctrl/Z; 60 unless given
!   PROMPT    DCL's prompt, if SET PROMPT changed it
!
! Example:
!   DCL_FILE "HELLO.COM" "$ WRITE SYS$OUTPUT ""HELLO""" "$ EXIT"
PROCEDURE DCL_FILE name lines... TIMEOUT=60 PROMPT="<NUL>$ "
    TYPE "CREATE <$name>"
    FOR line IN <$lines>
        SYNC QUIET 1
        TYPE "<$line>"
    END FOR
    SYNC QUIET 1
    KEY CTRL/Z
    SYNC "<$PROMPT>" TIMEOUT <$TIMEOUT>
END PROCEDURE


! DCL_INTERRUPT types Ctrl/Y and waits for DCL's prompt: a way back to DCL.
!
! Ctrl/Y interrupts whatever image is running (an editor, a utility,
! a program that is looping) and DCL prompts; the next command other
! than CONTINUE ends the image. It is the usual recovery for a script
! at DCL:
!
!   RECOVER
!       DCL_INTERRUPT
!   END RECOVER
!
! A screen editor interrupted this way leaves the terminal in the modes
! it set (the keypad's, a scrolling region). VMS shows " Interrupt " in
! reverse video at DCL, and the prompt after it has the NUL, as every
! other DCL prompt does (testdata/conn177); "*INTERRUPT*" is Ctrl/Y at
! the login prompts.
!
!   TIMEOUT   seconds to wait for the prompt; 60 unless given
!   PROMPT    DCL's prompt, if SET PROMPT changed it
PROCEDURE DCL_INTERRUPT TIMEOUT=60 PROMPT="<NUL>$ "
    KEY CTRL/Y
    SYNC "<$PROMPT>" TIMEOUT <$TIMEOUT>
END PROCEDURE

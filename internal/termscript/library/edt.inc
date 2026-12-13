! edt.inc: steps in EDT, the editor, from govax's built-in script library.
!
! A script reads this file with INCLUDE "edt.inc". An edt.inc in the
! script's own directory is read in its place, so the file can be
! copied out ("govax script --check --library edt.inc" prints it) and
! adapted.
!
! EDT has three ways of being driven, and a procedure for each:
!
!   EDT_LINE     line mode, at EDT's "*" prompt
!   EDT_CHANGE   change mode at a hardcopy terminal, at its "C*" prompt
!   EDT_KEYS     change mode on the screen, which has no prompt
!
! Each ends when EDT is ready for the next step and synchronizes with
! SYNC: on govax, it waits until EDT reads the terminal again; on VMS
! reached through a host program, it waits for the prompt's text, or,
! on the screen, for the output to stop.
!
! To start EDT, type the EDIT command and wait for its first prompt:
!
!   EDT_LINE "EDIT/EDT MEMO.TXT"        ! EDT's "*" in line mode
!   EDT_LINE "CHANGE"                    ! no: the screen has no "*"
!   TYPE "CHANGE"                        ! yes: then
!   SYNC QUIET 2                         ! the screen drawn
!
! and to leave it, DCL "EXIT" or DCL "QUIT" (dcl.inc), since what comes
! next is DCL's prompt.


! EDT_LINE types a line-mode command and waits for EDT's "*" prompt.
!
! The prompt is looked for as "<CR>*", a carriage return and then the
! asterisk, not "*" alone: SHOW BUFFER marks the current buffer with
! "*", and a line of text may hold one, which met a wait for "*"
! before EDT had finished. The carriage return is the prompt's own:
! a line of output ends with a carriage return and a line feed, so a
! "*" at the start of one follows the line feed.
!
!   command   the command, without the Return (TYPE adds it)
!   TIMEOUT   seconds the command may take; 60 unless given
!
! Examples:
!   EDT_LINE "EDIT/EDT MEMO.TXT"
!   EDT_LINE "TYPE WHOLE"
!   EDT_LINE "SUBSTITUTE/OLD/NEW/ WHOLE"
PROCEDURE EDT_LINE command TIMEOUT=60
    TYPE "<$command>"
    SYNC "<CR>*" TIMEOUT <$TIMEOUT>
END PROCEDURE


! EDT_CHANGE types nokeypad commands in hardcopy change mode, then waits for "C*".
!
! At a terminal EDT doesn't drive as a screen (after EDT's SET
! TERMINAL HCPY, or a terminal DCL doesn't know as a VT100), CHANGE
! prompts "C*" and reads a line of nokeypad commands. The prompt is
! looked for after its carriage return, as EDT_LINE's is, for the
! same reason.
!
!   commands  the nokeypad commands, without the Return
!   TIMEOUT   seconds they may take; 60 unless given
!
! Examples:
!   EDT_CHANGE "W"
!   EDT_CHANGE "5(+L)"
!   EDT_LINE "EX"                       ! EX leaves change mode, so the
!                                       ! prompt after it is line mode's
PROCEDURE EDT_CHANGE commands TIMEOUT=60
    TYPE "<$commands>"
    SYNC "<CR>C*" TIMEOUT <$TIMEOUT>
END PROCEDURE


! EDT_KEYS presses keys on EDT's screen, waits for it to settle, and shows it.
!
! The screen has no prompt to wait for. On VMS, the step ends after a
! second (or QUIET seconds) with no output; on govax, when EDT reads
! again. The screen's picture then goes in the capture (SCREEN), which
! is what a step on the screen is checked by.
!
! Key names are the VT100's (KP7, PF1, UP, RETURN, CTRL/W) or, after
! SET KEYNAMES EDT, EDT's own (GOLD, PAGE, FNDNXT); "*n" presses a key n
! times. Text is typed with TYPE, which adds a Return, or one character
! at a time as keys.
!
!   keys...   the keys, as KEY takes them
!   QUIET     the seconds without output that end the step on VMS; 1
!             unless given (a slow step, such as a FIND through a long
!             buffer, needs more)
!
! Examples:
!   EDT_KEYS PF1 KP7
!   EDT_KEYS DOWN*5 KP2
!   EDT_KEYS GOLD PAGE QUIET 3
PROCEDURE EDT_KEYS keys... QUIET=1
    KEY <$keys>
    SYNC QUIET <$QUIET>
    SCREEN
END PROCEDURE

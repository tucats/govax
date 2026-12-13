! vms.inc: VMS's login and logout dialogs, from govax's built-in script library.
!
! LOGIN and LOGOUT call these procedures: "LOGIN SYSTEM" runs
! LOGIN_DIALOG SYSTEM, and "LOGOUT" runs LOGOUT_DIALOG. A script needn't
! include this file; LOGIN and LOGOUT read it themselves. Unlike the
! library's other files, a vms.inc beside the script isn't read in its
! place: TYPE PASSWORD, which types an account's password, may stand only
! here and in a connection file. A connection that logs in some other way
! (a console that needs no Return before Username:, a site's banner to
! answer) defines both procedures itself, and they are used instead.
!
! The dialogs are VMS's, as testdata/conn177 recorded them: after
! LOGOUT's line, the terminal waits for a Return, then shows the welcome
! and "<CR>Username: "; the name is echoed, then "<CR>Password: ", and
! the password isn't; LOGIN's messages follow, the terminal's inquiries
! (which the session answers as a VT100), and DCL's prompt.


! LOGIN_DIALOG logs in as an account: a Return, the user name, the password.
!
! The login has ended when DCL's prompt comes: the NUL that starts
! every DCL prompt, whatever SET PROMPT in the account's LOGIN.COM
! makes the rest of it. A refused password, or an expired one (VMS
! asks for a new one), fails the dialog.
!
!   account   the user name; LOGIN gives it
!   TIMEOUT   seconds the login may take after the password; 120 unless given
!
! Example (LOGIN is the usual way):
!   LOGIN_DIALOG SYSTEM
PROCEDURE LOGIN_DIALOG account TIMEOUT=120
    SEND "<CR>"
    WAIT "Username: " TIMEOUT 60
    TYPE "<$account>"
    WAIT "Password: " TIMEOUT 30
    TYPE PASSWORD <$account>
    WAIT FIRST TIMEOUT <$TIMEOUT>
        WHEN "<NUL>"
        WHEN "User authorization failure"
            FAIL "VMS refused the login as <$account>: User authorization failure"
        WHEN "New password:"
            FAIL "<$account>'s password has expired, and VMS asks for a new one"
    END WAIT
END PROCEDURE


! LOGOUT_DIALOG logs out: LOGOUT at DCL's prompt, and its "logged out at" line.
!
! LOGOUT runs it at DCL's prompt. A LOGIN of another account, made
! while logged in, runs it with INTERRUPT YES: a Ctrl/Y first, since
! the session may be anywhere (in an editor, a utility), to bring it
! back to DCL. Ctrl/Y's prompt, like every DCL prompt, has the NUL.
!
!   INTERRUPT   YES to type Ctrl/Y first; NO unless given
!
! Example (LOGOUT is the usual way):
!   LOGOUT_DIALOG INTERRUPT YES
PROCEDURE LOGOUT_DIALOG INTERRUPT=NO
    IF <$INTERRUPT> EQ YES
        KEY CTRL/Y
        WAIT "<NUL>" TIMEOUT 60
    END IF
    TYPE "LOGOUT"
    WAIT "logged out at" TIMEOUT 60
END PROCEDURE

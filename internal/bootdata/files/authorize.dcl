!  Copyright (c) 1997-2026 Forest Edge Software
!                See LICENSE for applicable MIT license information.
!
!   DCLRTL grammar definition for AUTHORIZE, govax's account utility
!   (internal/authorize; docs/planning/PHASE-95 - authentication.md,
!   Decision 10). It is parsed apart from console.dcl, as debug.dcl is:
!   these are the commands at AUTHORIZE's "UAF> " prompt, and the one
!   command "AUTHORIZE command" and "MCR AUTHORIZE command" run.
!
!   The account qualifiers are the fields of a record govax keeps
!   (the phase doc's A.3; /PWDLIFETIME, /PWDMINIMUM, /PWDEXPIRED, and
!   /EXPIRATION since Phase 153); the ones it doesn't (/ACCESS,
!   /PRIMEDAYS, /GENERATE_PASSWORD, and the access time qualifiers) are
!   left out, so they are IVQUAL.
!   Every value is $any: internal/authorize reads each as AUTHORIZE does,
!   with its own messages (UICERR, BADVALUE, VALTOOBIG), and checks the
!   flag and privilege names, an unknown one CLI's IVKEYW as on VMS 7.1.
!   The four verbs that take them repeat the list, since a grammar's
!   qualifiers belong to one verb.
!
!   The identifier commands are the verbs' /IDENTIFIER (and SHOW's and
!   LIST's /RIGHTS) switching to a syntax of their own, as CREATE/DIRECTORY
!   does in console.dcl, so a qualifier one form lacks is IVQUAL there
!   (SHOW/RIGHTS/FULL, the probe's case 96).
!

grammar authorize

    ! ADD/IDENTIFIER name [/VALUE=IDENTIFIER=n | /VALUE=UIC=[g,m]]
    ! [/ATTRIBUTES=(...)]: a new identifier.
    syntax add_identifier
        parameter   id_name               -
                    /type=$any                   -
                    /prompt="Identifier"
        qualifier   value/nonegatable     -
                    /type=$any
        qualifier   attributes/nonegatable -
                    /type=$any/list

    ! REMOVE/IDENTIFIER name: the identifier and its holder records.
    syntax remove_identifier
        parameter   id_name               -
                    /type=$any                   -
                    /prompt="Identifier"

    ! RENAME/IDENTIFIER old new.
    syntax rename_identifier
        parameter   old                   -
                    /type=$any                   -
                    /prompt="Identifier"
        parameter   new                   -
                    /type=$any                   -
                    /prompt="New identifier"

    ! MODIFY/IDENTIFIER name [/VALUE=...] [/ATTRIBUTES=(...)] [/NAME=new].
    syntax modify_identifier
        parameter   id_name               -
                    /type=$any                   -
                    /prompt="Identifier"
        qualifier   value/nonegatable     -
                    /type=$any
        qualifier   attributes/nonegatable -
                    /type=$any/list
        qualifier   name/nonegatable      -
                    /type=$any

    ! GRANT/IDENTIFIER name holder [/ATTRIBUTES=(...)], REVOKE/IDENTIFIER
    ! name holder: a holder record of the holder's UIC, which the holder,
    ! a UIC identifier's name, gives.
    syntax grant_identifier
        parameter   id_name               -
                    /type=$any                   -
                    /prompt="Identifier"
        parameter   holder                -
                    /type=$any                   -
                    /prompt="Holder"
        qualifier   attributes/nonegatable -
                    /type=$any/list
    syntax revoke_identifier
        parameter   id_name               -
                    /type=$any                   -
                    /prompt="Identifier"
        parameter   holder                -
                    /type=$any                   -
                    /prompt="Holder"

    ! SHOW/IDENTIFIER [name] [/VALUE=...] [/FULL], LIST/IDENTIFIER the same
    ! into RIGHTSLIST.LIS; SHOW/RIGHTS name and LIST/RIGHTS name, what a UIC
    ! identifier's UIC holds.
    syntax show_identifier
        parameter   id_name               -
                    /type=$any
        qualifier   full
        qualifier   value/nonegatable     -
                    /type=$any
    syntax show_rights
        parameter   id_name               -
                    /type=$any
    syntax list_identifier
        parameter   id_name               -
                    /type=$any
        qualifier   full
        qualifier   value/nonegatable     -
                    /type=$any
    syntax list_rights
        parameter   id_name               -
                    /type=$any

    ! SHOW username [/BRIEF | /FULL]: the accounts the username matches (%
    ! and * wildcards), in username order.
    verb show
        parameter   username               -
                    /type=$any                   -
                    /prompt="Username"
        qualifier   brief
        qualifier   full
        qualifier   identifier/syntax=show_identifier
        qualifier   rights/syntax=show_rights

    ! LIST [username] [/BRIEF | /FULL]: SHOW's report, of every account by
    ! default, into SYSUAF.LIS in the default directory.
    verb list
        parameter   username               -
                    /type=$any
        qualifier   brief
        qualifier   full
        qualifier   identifier/syntax=list_identifier
        qualifier   rights/syntax=list_rights

    ! GRANT and REVOKE have only their /IDENTIFIER forms.
    verb grant
        qualifier   identifier/syntax=grant_identifier
    verb revoke
        qualifier   identifier/syntax=revoke_identifier

    ! CREATE/RIGHTS makes the rights database, which govax's file always
    ! has: it is accepted and does nothing.
    verb create
        qualifier   rights

    ! EXIT ends a session at the UAF> prompt.
    verb exit

    ! HELP [topic]: AUTHORIZE's help, SYS$HELP:UAFHELP.HLB.
    verb help
        parameter   topic                  -
                    /type=$rest_of_line

    ! ADD username [/qualifiers]: a new account, DEFAULT's record with the
    ! qualifiers' fields, and its UIC identifier.
    verb add
        parameter   username                -
                    /type=$any                   -
                    /prompt="Username"
        qualifier   account/nonegatable   -
                    /type=$any
        qualifier   astlm/nonegatable     -
                    /type=$any
        qualifier   biolm/nonegatable     -
                    /type=$any
        qualifier   bytlm/nonegatable     -
                    /type=$any
        qualifier   cli/nonegatable       -
                    /type=$any
        qualifier   clitables/nonegatable -
                    /type=$any
        qualifier   cputime/nonegatable   -
                    /type=$any
        qualifier   defprivileges/nonegatable -
                    /type=$any/list
        qualifier   device/nonegatable    -
                    /type=$any
        qualifier   diolm/nonegatable     -
                    /type=$any
        qualifier   directory/nonegatable -
                    /type=$any
        qualifier   enqlm/nonegatable     -
                    /type=$any
        qualifier   expiration            -
                    /type=$any
        qualifier   fillm/nonegatable     -
                    /type=$any
        qualifier   flags/nonegatable     -
                    /type=$any/list
        qualifier   jtquota/nonegatable   -
                    /type=$any
        qualifier   lgicmd/nonegatable    -
                    /type=$any
        qualifier   maxacctjobs/nonegatable -
                    /type=$any
        qualifier   maxdetach/nonegatable -
                    /type=$any
        qualifier   maxjobs/nonegatable   -
                    /type=$any
        qualifier   owner/nonegatable     -
                    /type=$any
        qualifier   password              -
                    /type=$any
        qualifier   pbytlm/nonegatable    -
                    /type=$any
        qualifier   pgflquota/nonegatable -
                    /type=$any
        qualifier   prclm/nonegatable     -
                    /type=$any
        qualifier   priority/nonegatable  -
                    /type=$any
        qualifier   privileges/nonegatable -
                    /type=$any/list
        qualifier   pwdexpired
        qualifier   pwdlifetime           -
                    /type=$any
        qualifier   pwdminimum/nonegatable -
                    /type=$any
        qualifier   queprio/nonegatable   -
                    /type=$any
        qualifier   shrfillm/nonegatable  -
                    /type=$any
        qualifier   tqelm/nonegatable     -
                    /type=$any
        qualifier   uic/nonegatable       -
                    /type=$any
        qualifier   wsdefault/nonegatable -
                    /type=$any
        qualifier   wsextent/nonegatable  -
                    /type=$any
        qualifier   wsquota/nonegatable   -
                    /type=$any
        qualifier   identifier/syntax=add_identifier

    ! COPY old new [/qualifiers]: a new account, a copy of old's record.
    verb copy
        parameter   old                     -
                    /type=$any                   -
                    /prompt="Username"
        parameter   new                     -
                    /type=$any                   -
                    /prompt="New username"
        qualifier   account/nonegatable   -
                    /type=$any
        qualifier   astlm/nonegatable     -
                    /type=$any
        qualifier   biolm/nonegatable     -
                    /type=$any
        qualifier   bytlm/nonegatable     -
                    /type=$any
        qualifier   cli/nonegatable       -
                    /type=$any
        qualifier   clitables/nonegatable -
                    /type=$any
        qualifier   cputime/nonegatable   -
                    /type=$any
        qualifier   defprivileges/nonegatable -
                    /type=$any/list
        qualifier   device/nonegatable    -
                    /type=$any
        qualifier   diolm/nonegatable     -
                    /type=$any
        qualifier   directory/nonegatable -
                    /type=$any
        qualifier   enqlm/nonegatable     -
                    /type=$any
        qualifier   expiration            -
                    /type=$any
        qualifier   fillm/nonegatable     -
                    /type=$any
        qualifier   flags/nonegatable     -
                    /type=$any/list
        qualifier   jtquota/nonegatable   -
                    /type=$any
        qualifier   lgicmd/nonegatable    -
                    /type=$any
        qualifier   maxacctjobs/nonegatable -
                    /type=$any
        qualifier   maxdetach/nonegatable -
                    /type=$any
        qualifier   maxjobs/nonegatable   -
                    /type=$any
        qualifier   owner/nonegatable     -
                    /type=$any
        qualifier   password              -
                    /type=$any
        qualifier   pbytlm/nonegatable    -
                    /type=$any
        qualifier   pgflquota/nonegatable -
                    /type=$any
        qualifier   prclm/nonegatable     -
                    /type=$any
        qualifier   priority/nonegatable  -
                    /type=$any
        qualifier   privileges/nonegatable -
                    /type=$any/list
        qualifier   pwdexpired
        qualifier   pwdlifetime           -
                    /type=$any
        qualifier   pwdminimum/nonegatable -
                    /type=$any
        qualifier   queprio/nonegatable   -
                    /type=$any
        qualifier   shrfillm/nonegatable  -
                    /type=$any
        qualifier   tqelm/nonegatable     -
                    /type=$any
        qualifier   uic/nonegatable       -
                    /type=$any
        qualifier   wsdefault/nonegatable -
                    /type=$any
        qualifier   wsextent/nonegatable  -
                    /type=$any
        qualifier   wsquota/nonegatable   -
                    /type=$any

    ! MODIFY username [/qualifiers]: the accounts the username matches
    ! (% and * wildcards) changed.
    verb modify
        parameter   username                -
                    /type=$any                   -
                    /prompt="Username"
        qualifier   account/nonegatable   -
                    /type=$any
        qualifier   astlm/nonegatable     -
                    /type=$any
        qualifier   biolm/nonegatable     -
                    /type=$any
        qualifier   bytlm/nonegatable     -
                    /type=$any
        qualifier   cli/nonegatable       -
                    /type=$any
        qualifier   clitables/nonegatable -
                    /type=$any
        qualifier   cputime/nonegatable   -
                    /type=$any
        qualifier   defprivileges/nonegatable -
                    /type=$any/list
        qualifier   device/nonegatable    -
                    /type=$any
        qualifier   diolm/nonegatable     -
                    /type=$any
        qualifier   directory/nonegatable -
                    /type=$any
        qualifier   enqlm/nonegatable     -
                    /type=$any
        qualifier   expiration            -
                    /type=$any
        qualifier   fillm/nonegatable     -
                    /type=$any
        qualifier   flags/nonegatable     -
                    /type=$any/list
        qualifier   jtquota/nonegatable   -
                    /type=$any
        qualifier   lgicmd/nonegatable    -
                    /type=$any
        qualifier   maxacctjobs/nonegatable -
                    /type=$any
        qualifier   maxdetach/nonegatable -
                    /type=$any
        qualifier   maxjobs/nonegatable   -
                    /type=$any
        qualifier   owner/nonegatable     -
                    /type=$any
        qualifier   password              -
                    /type=$any
        qualifier   pbytlm/nonegatable    -
                    /type=$any
        qualifier   pgflquota/nonegatable -
                    /type=$any
        qualifier   prclm/nonegatable     -
                    /type=$any
        qualifier   priority/nonegatable  -
                    /type=$any
        qualifier   privileges/nonegatable -
                    /type=$any/list
        qualifier   pwdexpired
        qualifier   pwdlifetime           -
                    /type=$any
        qualifier   pwdminimum/nonegatable -
                    /type=$any
        qualifier   queprio/nonegatable   -
                    /type=$any
        qualifier   shrfillm/nonegatable  -
                    /type=$any
        qualifier   tqelm/nonegatable     -
                    /type=$any
        qualifier   uic/nonegatable       -
                    /type=$any
        qualifier   wsdefault/nonegatable -
                    /type=$any
        qualifier   wsextent/nonegatable  -
                    /type=$any
        qualifier   wsquota/nonegatable   -
                    /type=$any
        qualifier   identifier/syntax=modify_identifier

    ! DEFAULT [/qualifiers] is MODIFY DEFAULT: the record ADD copies.
    verb default
        qualifier   account/nonegatable   -
                    /type=$any
        qualifier   astlm/nonegatable     -
                    /type=$any
        qualifier   biolm/nonegatable     -
                    /type=$any
        qualifier   bytlm/nonegatable     -
                    /type=$any
        qualifier   cli/nonegatable       -
                    /type=$any
        qualifier   clitables/nonegatable -
                    /type=$any
        qualifier   cputime/nonegatable   -
                    /type=$any
        qualifier   defprivileges/nonegatable -
                    /type=$any/list
        qualifier   device/nonegatable    -
                    /type=$any
        qualifier   diolm/nonegatable     -
                    /type=$any
        qualifier   directory/nonegatable -
                    /type=$any
        qualifier   enqlm/nonegatable     -
                    /type=$any
        qualifier   expiration            -
                    /type=$any
        qualifier   fillm/nonegatable     -
                    /type=$any
        qualifier   flags/nonegatable     -
                    /type=$any/list
        qualifier   jtquota/nonegatable   -
                    /type=$any
        qualifier   lgicmd/nonegatable    -
                    /type=$any
        qualifier   maxacctjobs/nonegatable -
                    /type=$any
        qualifier   maxdetach/nonegatable -
                    /type=$any
        qualifier   maxjobs/nonegatable   -
                    /type=$any
        qualifier   owner/nonegatable     -
                    /type=$any
        qualifier   password              -
                    /type=$any
        qualifier   pbytlm/nonegatable    -
                    /type=$any
        qualifier   pgflquota/nonegatable -
                    /type=$any
        qualifier   prclm/nonegatable     -
                    /type=$any
        qualifier   priority/nonegatable  -
                    /type=$any
        qualifier   privileges/nonegatable -
                    /type=$any/list
        qualifier   pwdexpired
        qualifier   pwdlifetime           -
                    /type=$any
        qualifier   pwdminimum/nonegatable -
                    /type=$any
        qualifier   queprio/nonegatable   -
                    /type=$any
        qualifier   shrfillm/nonegatable  -
                    /type=$any
        qualifier   tqelm/nonegatable     -
                    /type=$any
        qualifier   uic/nonegatable       -
                    /type=$any
        qualifier   wsdefault/nonegatable -
                    /type=$any
        qualifier   wsextent/nonegatable  -
                    /type=$any
        qualifier   wsquota/nonegatable   -
                    /type=$any

    ! REMOVE username: the account, and its UIC identifier.
    verb remove
        parameter   username               -
                    /type=$any                   -
                    /prompt="Username"
        qualifier   identifier/syntax=remove_identifier

    ! RENAME old new: the account's username, and its UIC identifier's.
    verb rename
        parameter   old                    -
                    /type=$any                   -
                    /prompt="Username"
        parameter   new                    -
                    /type=$any                   -
                    /prompt="New username"
        qualifier   identifier/syntax=rename_identifier

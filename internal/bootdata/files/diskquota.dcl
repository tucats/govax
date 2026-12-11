!  Copyright (c) 1997-2026 Forest Edge Software
!                See LICENSE for applicable MIT license information.
!
!   DCLRTL grammar definition for DISKQUOTA, the disk quota utility VMS
!   had before SYSMAN took its commands, which VMS 7.1 still has as
!   SYS$SYSTEM:DISKQUOTA.EXE (internal/sysman's diskq.go;
!   docs/planning/PHASE-164 - disk quotas.md, Decision 14). These are the
!   commands at its "DISKQ>" prompt: SYSMAN's DISKQUOTA commands without
!   /DEVICE and /OUTPUT, and USE, which names the volume.
!
!   SHOW has no qualifiers at all, so its /OUTPUT is a syntax error, as
!   VMS 7.1's was. Every value is $any: internal/sysman reads each.
!

grammar diskquota

    ! ADD owner [/PERMQUOTA=n] [/OVERDRAFT=n].
    verb add
        parameter   owner               -
                    /type=$any
        qualifier   permquota/nonegatable -
                    /type=$any
        qualifier   overdraft/nonegatable -
                    /type=$any

    ! MODIFY owner [/PERMQUOTA=n] [/OVERDRAFT=n].
    verb modify
        parameter   owner               -
                    /type=$any
        qualifier   permquota/nonegatable -
                    /type=$any
        qualifier   overdraft/nonegatable -
                    /type=$any

    ! REMOVE owner.
    verb remove
        parameter   owner               -
                    /type=$any

    ! SHOW owner: one owner's entry, or a wildcard's table.
    verb show
        parameter   owner               -
                    /type=$any

    ! CREATE, ENABLE, DISABLE, REBUILD: the volume's quota file.
    verb create
    verb enable
    verb disable
    verb rebuild

    ! USE device: the volume the commands work on, SYS$DISK's until then.
    verb use
        parameter   device              -
                    /type=$any

    ! EXIT ends the session, as Ctrl/Z does.
    verb exit

    ! HELP [topic]: DISKQUOTA's help, SYS$HELP:DISKQUOTAHELP.HLB.
    verb help
        parameter   topic               -
                    /type=$rest_of_line

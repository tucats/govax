!  Copyright (c) 1997-2026 Forest Edge Software
!                See LICENSE for applicable MIT license information.
!
!   DCLRTL grammar definition for SYSMAN, the System Management utility
!   (internal/sysman; docs/planning/PHASE-164 - disk quotas.md, Decision
!   6). It is parsed apart from console.dcl, as authorize.dcl is: these
!   are the commands at SYSMAN's "SYSMAN> " prompt.
!
!   govax's SYSMAN has the DISKQUOTA commands and the frame a DISKQUOTA
!   session needs: EXIT, HELP, @, DO, SET and SHOW ENVIRONMENT and
!   PROFILE, SHOW TIMEOUT, SPAWN, and ATTACH; and SHUTDOWN NODE
!   (docs/planning/PHASE-184 - web terminal milestone.md, Decision 3).
!   SYSMAN's other command groups (ALF, CLASS_SCHEDULE, CONFIGURATION,
!   LICENSE, PARAMETERS, STARTUP, SYS_LOADABLE) aren't here, so they are
!   IVVERB, as an unknown command is on VMS 7.1.
!
!   An owner and a quota are $any: internal/sysman reads each as VMS 7.1's
!   SYSMAN did, with its own messages (SMI's INVUIC, SYSMAN's
!   INVPERMQUOTA and INVOVERQUOTA).
!

grammar sysman

    ! The DISKQUOTA keywords, each its own syntax.
    type diskquota_types
        keyword     add                 /syntax=dq_add
        keyword     create              /syntax=dq_create
        keyword     delete              /syntax=dq_remove
        keyword     disable             /syntax=dq_disable
        keyword     enable              /syntax=dq_enable
        keyword     modify              /syntax=dq_modify
        keyword     rebuild             /syntax=dq_rebuild
        keyword     remove              /syntax=dq_remove
        keyword     show                /syntax=dq_show

    ! DISKQUOTA ADD owner [/PERMQUOTA=n] [/OVERDRAFT=n] [/DEVICE=dev].
    syntax dq_add
        parameter   owner               -
                    /type=$any                   -
                    /prompt="UIC"
        qualifier   permquota/nonegatable -
                    /type=$any
        qualifier   overdraft/nonegatable -
                    /type=$any
        qualifier   device/nonegatable  -
                    /type=$any

    ! DISKQUOTA MODIFY owner [/PERMQUOTA=n] [/OVERDRAFT=n] [/DEVICE=dev].
    syntax dq_modify
        parameter   owner               -
                    /type=$any                   -
                    /prompt="UIC"
        qualifier   permquota/nonegatable -
                    /type=$any
        qualifier   overdraft/nonegatable -
                    /type=$any
        qualifier   device/nonegatable  -
                    /type=$any

    ! DISKQUOTA REMOVE (or DELETE) owner [/DEVICE=dev].
    syntax dq_remove
        parameter   owner               -
                    /type=$any                   -
                    /prompt="UIC"
        qualifier   device/nonegatable  -
                    /type=$any

    ! DISKQUOTA SHOW owner [/DEVICE=dev] [/OUTPUT[=file]]. With no owner,
    ! SYSMAN asks "_UIC: " until it gets one (internal/sysman).
    syntax dq_show
        parameter   owner               -
                    /type=$any
        qualifier   device/nonegatable  -
                    /type=$any
        qualifier   output              -
                    /type=$any/default=""

    ! DISKQUOTA CREATE, ENABLE, DISABLE, REBUILD [/DEVICE=dev].
    syntax dq_create
        qualifier   device/nonegatable  -
                    /type=$any
    syntax dq_enable
        qualifier   device/nonegatable  -
                    /type=$any
    syntax dq_disable
        qualifier   device/nonegatable  -
                    /type=$any
    syntax dq_rebuild
        qualifier   device/nonegatable  -
                    /type=$any

    ! The CONTAINER keywords (docs/planning/PHASE-191 - containers and
    ! devices.md, Decision 8): a container put in a disk drive, taken
    ! out, and the drives' containers shown. govax's own, as SYSMAN's
    ! ATTACH is VMS's process ATTACH.
    type container_types
        keyword     attach              /syntax=container_attach
        keyword     detach              /syntax=container_detach
        keyword     show                /syntax=container_show

    ! CONTAINER ATTACH device container [/NOWRITE] [/CREATE]
    ! [/CAPACITY=m] [/STEP]: the container a host path, or a name
    ! containers.json gives; /CREATE makes a tape drive's reel, empty,
    ! when its file doesn't exist; /CAPACITY gives a reel's capacity in
    ! millions of bytes; /STEP makes the reel the first of a series the
    ! drive's stacker loads in turn.
    syntax container_attach
        parameter   device              -
                    /type=$any                   -
                    /prompt="Device"
        parameter   container           -
                    /type=$any                   -
                    /prompt="Container"
        qualifier   write
        qualifier   create
        qualifier   capacity            -
                    /type=$number/nonegatable
        qualifier   step

    ! CONTAINER DETACH device.
    syntax container_detach
        parameter   device              -
                    /type=$any                   -
                    /prompt="Device"

    ! CONTAINER SHOW [device]: every drive's, or those whose names begin
    ! with device's (DUA).
    syntax container_show
        parameter   device              -
                    /type=$any
        qualifier   full

    ! SET and SHOW's keywords.
    type set_types
        keyword     environment         /syntax=set_environment
        keyword     profile             /syntax=set_profile
    type show_types
        keyword     environment         /syntax=show_environment
        keyword     profile             /syntax=show_profile
        keyword     timeout             /syntax=show_timeout

    ! SET ENVIRONMENT [/NODE=(node,...)] [/CLUSTER]: the nodes SYSMAN's
    ! commands go to; govax has only the local node.
    syntax set_environment
        qualifier   node/nonegatable    -
                    /type=$any/list
        qualifier   cluster
    ! SET PROFILE [/DEFAULT=dir] [/PRIVILEGES=(priv,...)]: the default
    ! directory and the privileges SYSMAN's commands use.
    syntax set_profile
        qualifier   default/nonegatable -
                    /type=$any
        qualifier   privileges/nonegatable -
                    /type=$any/list
    syntax show_environment
    syntax show_profile
    syntax show_timeout

    ! SHUTDOWN's keyword: NODE, the one SYSMAN has.
    type shutdown_types
        keyword     node                /syntax=shutdown_node

    ! SHUTDOWN NODE, the qualifiers of the System Manager's Manual's
    ! SYSMAN reference. internal/sysman reads /MINUTES_TO_SHUTDOWN, a
    ! decimal number, and the others it uses; /AUTOMATIC_REBOOT,
    ! /CLUSTER_SHUTDOWN, /DISABLE_AUTOSTART, /POWER_OFF, /REBOOT_CHECK,
    ! /REMOVE_NODE, /SAVE_FEEDBACK, and /SPIN_DOWN_DISKS are taken and
    ! change nothing (govax can't reboot itself, and has no cluster).
    syntax shutdown_node
        qualifier   automatic_reboot
        qualifier   cluster_shutdown
        qualifier   disable_autostart/nonegatable -
                    /type=$any
        qualifier   invoke_syshutdown
        qualifier   minutes_to_shutdown/nonegatable -
                    /type=$any
        qualifier   power_off
        qualifier   reason/nonegatable  -
                    /type=$any
        qualifier   reboot_check
        qualifier   reboot_time/nonegatable -
                    /type=$any
        qualifier   remove_node
        qualifier   save_feedback
        qualifier   spin_down_disks

    verb shutdown
        parameter   what                -
                    /type=shutdown_types         -
                    /prompt="What"

    verb diskquota
        parameter   function            -
                    /type=diskquota_types        -
                    /prompt="Function"

    verb container
        parameter   function            -
                    /type=container_types        -
                    /prompt="Function"

    verb set
        parameter   what                -
                    /type=set_types              -
                    /prompt="What"

    verb show
        parameter   what                -
                    /type=show_types             -
                    /prompt="What"

    ! DO command: a DCL command, run in a subprocess on the local node.
    verb do
        parameter   command             -
                    /type=$rest_of_line

    ! SPAWN [command] and ATTACH process: as DCL's.
    verb spawn
        parameter   command             -
                    /type=$rest_of_line
    verb attach
        parameter   process             -
                    /type=$any                   -
                    /prompt="Process"

    ! EXIT ends the session, as Ctrl/Z does.
    verb exit

    ! HELP [topic]: SYSMAN's help, SYS$HELP:SYSMANHELP.HLB.
    verb help
        parameter   topic               -
                    /type=$rest_of_line

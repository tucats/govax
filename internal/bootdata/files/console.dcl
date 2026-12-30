!  Copyright (c) 1997-2026 Forest Edge Software
!                See LICENSE for applicable MIT license information.
!
!   DCLRTL grammar definition for govax console commands
!

grammar console

    ! Logical names (docs/planning/PHASE-25 - logical names.md). DEFINE and
    ! ASSIGN share one handler; /PROCESS, /JOB, /GROUP, /SYSTEM and /TABLE= all
    ! select a table.

    type lnm_attributes
        keyword concealed
        keyword terminal

    ! SHOW MEMORY/FILES is VMS's page file report (Phase 64), with each
    ! file's details under /FULL.
    syntax show_memory
        qualifier   statistics
        qualifier   runtime
        qualifier   full
        qualifier   files

    syntax show_logical
        parameter name/type=$any/list
        qualifier table/type=$any/list
        qualifier process
        qualifier job
        qualifier group
        qualifier system
        qualifier full
        qualifier structure
        disallow any2(process, job, group, system, table)

    syntax show_translation
        parameter name/type=$any/prompt="Log_Name"
        qualifier table/type=$any

    syntax create_name_table
        parameter table/type=$any/prompt="Table"
        qualifier parent_table/type=$any
        qualifier protection/type=$protection
        qualifier quota/type=$integer
        qualifier user_mode
        qualifier supervisor_mode
        qualifier executive_mode
        qualifier log
        disallow any2(user_mode, supervisor_mode, executive_mode)

    !
    ! docs/planning/PHASE-34 - CREATE DIR.md: CREATE/DIRECTORY makes a directory
    ! on a mounted volume, and every missing directory above it
    ! (internal/rms.Session.
    ! CreateDirectory, internal/dclcmd/create.go). OWNER_UIC is a UIC or
    ! PARENT; PROTECTION is a protection code (Phase 93's $UIC and
    ! $PROTECTION: the grammar checks their shape, the command the rest).
    !
    syntax create_directory
        parameter directories/type=$string/list/prompt="Directory"
        qualifier owner_uic/type=$uic
        qualifier version_limit/type=$integer
        qualifier protection/type=$protection
        qualifier allocation/type=$integer
        qualifier log

    !
    ! CREATE/FDL=fdl-file [file] makes an empty file from an FDL file's
    ! description (docs/planning/PHASE-88 - keyed index files.md, subtask 10b;
    ! internal/dclcmd/createfdl.go). The file is optional: without one, the
    ! FDL file's FILE NAME names it. /FDL takes its value, then switches to
    ! this syntax.
    !
    syntax create_fdl
        parameter file/type=$file
        qualifier fdl/type=$string
        qualifier log

    !
    ! CREATE with neither /NAME_TABLE nor /DIRECTORY makes a text file
    ! from SYS$INPUT (internal/dclcmd/createfile.go): the terminal up to
    ! Ctrl/Z, or a command procedure's data lines. /OWNER_UIC names its
    ! owner, /PROTECTION is merged into the protection it would otherwise
    ! get (docs/planning/PHASE-93 - file protection.md, subtask 11b).
    !
    verb create
        parameter file/type=$file/prompt="File"
        qualifier host/parameter=file
        qualifier log
        qualifier owner_uic/type=$uic
        qualifier protection/type=$protection
        qualifier name_table/syntax=create_name_table
        qualifier directory/syntax=create_directory
        qualifier fdl/type=$string/syntax=create_fdl

    !
    ! CONVERT copies records from up to 10 files to one, changing their
    ! organization and format (docs/planning/PHASE-88 - keyed index files.md,
    ! subtask 10c; internal/dclcmd/convert.go).
    !
    verb convert
        parameter input/type=$file/list/prompt="File"
        parameter output/type=$file/prompt="Output"
        qualifier append
        qualifier create
        qualifier exceptions_file/type=$string/default=""
        qualifier exit
        qualifier fast_load
        qualifier fdl/type=$string
        qualifier fill_buckets
        qualifier fixed_control
        qualifier key/type=$integer
        qualifier merge
        qualifier pad/type=$any/default=""
        qualifier prolog/type=$integer
        qualifier read_check
        qualifier share
        qualifier sort
        qualifier statistics
        qualifier truncate
        qualifier work_files/type=$integer
        qualifier write_check

    verb assign
        parameter value/type=$any/list/prompt="Equ_Name"
        parameter name/type=$any/prompt="Log_Name"
        qualifier process
        qualifier job
        qualifier group
        qualifier system
        qualifier table/type=$any
        qualifier user_mode
        qualifier supervisor_mode
        qualifier executive_mode
        qualifier translation_attributes/type=lnm_attributes/list
        qualifier log

    verb deassign
        parameter name/type=$any
        qualifier process
        qualifier job
        qualifier group
        qualifier system
        qualifier table/type=$any
        qualifier user_mode
        qualifier supervisor_mode
        qualifier executive_mode
        qualifier all
        qualifier log
    
    syntax show_device
        parameter name/type=$name
        qualifier full
        qualifier files
        
    type dev_class
        keyword disk
        keyword tape
        keyword scom
        keyword card
        keyword term
        keyword	lp
        keyword workstation
        keyword realtime
        keyword decvoice
        keyword audio
        keyword	video
        keyword	bus
        keyword mailbox
        keyword remcsl_storage
        keyword misc
        
    type dev_type
        keyword	rk06
        keyword	rk07
        keyword	rp04
        ! The null device NLA0: has type 3, too.
        keyword	null
        keyword rp05
        keyword rp06
        keyword rm03
        keyword rp07
        keyword	rp07ht
        keyword rl01
        keyword rl02
        keyword	rx02
        keyword rx04
        keyword rm80
        keyword tu58
        keyword rm05
        keyword rx01
        keyword	ml11
        keyword rb02
        keyword rb80
        keyword	ra80
        keyword ra81
        keyword	ra60
        keyword	rz01
        keyword rd51
        keyword rx50
        keyword RX33
        keyword rd31
        keyword RD52
        keyword RD32
        keyword RD33
        keyword RD53
        keyword RD54
        keyword RA70
        keyword RA82
        keyword RA71
        keyword RA72
        keyword RA90
        keyword RA92
        keyword RA73
        ! DT$_RAM_DISK, an MD device (Phase 96).
        keyword RAM_DISK
        keyword vt100
        ! A line printer's types, DT$_LP11, DT$_LA11, and DT$_LA180 (Phase
        ! 161): LPA0: to LPA7: are LP11s.
        keyword lp11
        keyword la11
        keyword la180
        ! The magtapes' types, DT$_TE16 to DT$_TZ30 (Phase 197): MUA0:
        ! to MUA3: are TU81s, as simh's TQ drives are on VMS 7.1.
        keyword te16
        keyword tu45
        keyword tu77
        keyword ts11
        keyword tu78
        keyword ta78
        keyword tu80
        keyword tu81
        keyword ta81
        keyword tk50
        keyword tk70
        keyword tk60
        keyword ta79
        keyword tape9
        keyword ta90
        keyword tf30
        keyword tf70
        keyword tz30
        
    syntax define_device
        parameter name/type=$name/prompt="Name"
        qualifier cluster/type=$integer
        qualifier cylinders/type=$integer
        qualifier devbufsize/type=$integer
        qualifier devchar/type=$integer
        qualifier devchar2/type=$integer
        qualifier devclass/type=dev_class
        qualifier devdepend/type=$integer
        qualifier devdepend2/type=$integer
        qualifier devtype/type=dev_type
        qualifier freeblocks/type=$integer
        qualifier lockid/type=$integer
        qualifier maxblock/type=$integer
        qualifier maxfiles/type=$integer
        qualifier ownuic/type=$integer
        qualifier recsize/type=$integer
        qualifier sectors/type=$integer
        qualifier serial/type=$integer
        qualifier volname/type=$string
        qualifier medianame/type=$string
        qualifier mediatype/type=$string
        qualifier rootdevname/type=$string
        ! /[NO]LOG: whether an MD device's definition says which unit it
        ! made (docs/planning/PHASE-96 - RAM disk.md, Decision 5).
        qualifier log
        
        
    verb define
        parameter name/type=$any/prompt="Log_Name"
        parameter value/type=$any/list/prompt="Equ_Name"
        qualifier	device/syntax=define_device
        ! DEFINE/CHARACTERISTIC name number (docs/planning/PHASE-158 -
        ! rounding out LIB.md, subtask 4): a queue characteristic.
        qualifier   characteristic/syntax=define_characteristic
        ! DEFINE/FORM name number (docs/planning/PHASE-161 - print
        ! queues.md, subtask 8): a form.
        qualifier   form/syntax=define_form
        qualifier process
        qualifier job
        qualifier group
        qualifier system
        qualifier table/type=$any
        qualifier user_mode
        qualifier supervisor_mode
        qualifier executive_mode
        qualifier translation_attributes/type=lnm_attributes/list
        qualifier log
        
    ! EXIT [status] ends the command procedure it's in, or govax at the
    ! terminal; the status, a DCL expression, is the procedure's.
    verb exit
        parameter   status              -
                    /type=$rest_of_line

    ! LOGOUT ends a subprocess's DCL, and so the process (docs/PHASE-50,
    ! subtask 19); in process 1 it ends govax. /BRIEF is the one line,
    ! /FULL the accounting report too; an interactive process's default
    ! is /BRIEF, a batch job's /FULL. The two are one setting, as in VMS's
    ! CLD: the last one given wins, so LO*GOUT := LOGOUT/FULL then LO/BRIEF
    ! is brief, and /NOFULL is /BRIEF, /NOBRIEF /FULL. /SHUTDOWN is
    ! govax's own: at a multiuser system's console, the shutdown with no
    ! question (dclshell/shutdown.go).
    verb logout
        qualifier   brief
        qualifier   full
        qualifier   shutdown
        synonym     brief nofull

    ! LO is LOGOUT, as on VMS, though LOAD begins with it too.
    verb lo/alias=logout

    ! AUTHORIZE [command]: govax's account utility (internal/authorize,
    ! docs/planning/PHASE-95 - authentication.md, Decision 10), a session
    ! at its UAF> prompt, or the one command given. MCR AUTHORIZE and RUN
    ! SYS$SYSTEM:AUTHORIZE reach it too (dclshell/authorize.go).
    verb authorize
        parameter   command             -
                    /type=$rest_of_line

    ! MCR image [text]: runs the image, with the text for
    ! LIB$GET_FOREIGN, as a foreign command does.
    verb mcr
        parameter   image               -
                    /type=$string               -
                    /prompt="Image"
        parameter   text                -
                    /type=$rest_of_line

    ! ON condition THEN [$] command: what a command procedure does when a
    ! command fails with the condition's severity or worse, or on Ctrl/Y
    ! (docs/PHASE-50, subtask 10). CONTINUE does nothing, and goes on.
    ! The handler reads the condition (WARNING, ERROR, SEVERE_ERROR, or
    ! CONTROL_Y), so that one it doesn't have is DCL's ONERR.
    verb on
        parameter   condition           -
                    /type=$any                  -
                    /prompt="Condition"
        parameter   command             -
                    /type=$rest_of_line         -
                    /prompt="Command"

    verb continue

    ! WAIT delta-time: waits, until Ctrl/Y or Ctrl/C (docs/PHASE-50).
    verb wait
        parameter   delta               -
                    /type=$rest_of_line         -
                    /prompt="Time"

    ! DEBUG starts a debugger session on the machine as it stands, with
    ! nothing running (docs/planning/PHASE-42 - debugger package.md). It is how
    ! to look at memory and registers now that EXAMINE and SHOW REGISTERS are
    ! debugger commands. DEBUG/SYSTEM is SYSDEBUG by another name (dclshell's
    ! dcldispatch.go).
    verb debug
        qualifier   system/nonegatable

    ! SYSDEBUG is the machine debugger in every govax, with the machine's
    ! commands that DEBUG's session refuses: on process 1 in single-user
    ! govax, and a multiuser system's operator's at the console, with the
    ! machine frozen at its prompt (docs/
    ! planning/PHASE-149 - debugger in any process.md, Decision 8). It
    ! needs CMKRNL.
    verb sysdebug

    ! GO and CALL are the debugger's (debug.dcl); ASM is there too. CLEAR
    ! is gone from the console: the debugger's CANCEL (and its alias
    ! CLEAR) took breakpoints, interrupts, the translation buffer, the
    ! machine's symbol table, and the string pool. A DCL symbol is deleted
    ! with DELETE/SYMBOL, as in DCL.


    type show_types
        ! DEFAULT (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 3)
        ! has no reference/eVAX or testdata/dcl/console.dcl counterpart -- see
        ! this file's own "govax-native extension" comment at MOUNT's definition
        ! below.
        keyword     memory              /syntax=show_memory
        keyword         default         /syntax=show_default
        keyword		logical		/syntax=show_logical
        keyword		translation	/syntax=show_translation
        keyword		devices		/syntax=show_device
        keyword         version         /syntax=show_version
        keyword         debug           /syntax=show_debug
        keyword         radix           /syntax=show_radix
        keyword         symbols         /syntax=show_sym
        ! SYSTEM and PROCESS (docs/planning/PHASE-44 - scheduler.md, subtask
        ! 10): the process table and one process, as VMS's DCL shows them.
        keyword         system          /syntax=show_system
        keyword         process         /syntax=show_process
        ! USERS (docs/planning/PHASE-144 - interactive processes.md,
        ! subtask 12): the users and their processes.
        keyword         users           /syntax=show_users
        ! WORKING_SET (docs/PHASE-63, subtask 9): the process's working
        ! set values.
        keyword         working_set     /syntax=show_working_set
        ! EDITOR: the editor EDIT runs, and where it works.
        keyword         editor          /syntax=show_editor
        ! PROTECTION (docs/planning/PHASE-93 - file protection.md,
        ! subtask 5): the process's default file protection.
        keyword         protection      /syntax=show_protection
        ! AUDIT (docs/planning/PHASE-192 - device security.md, Decision
        ! 9): the security alarms and audits enabled.
        keyword         audit           /syntax=show_audit
        ! SECURITY and ACL (docs/planning/PHASE-93 - file protection.md,
        ! subtask 12): a file's owner, protection, and ACL.
        keyword         security        /syntax=show_security
        keyword         acl             /syntax=show_acl
        ! QUEUE (docs/planning/PHASE-98 - batch queues.md): batch queues,
        ! and with /MANAGER the queue manager.
        keyword         queue           /syntax=show_queue
        ! ENTRY (Phase 98, subtask 7): jobs, by entry number or user.
        keyword         entry           /syntax=show_entry
        ! TIME: the system's date and time, as VMS's DCL shows it.
        keyword         time            /syntax=show_time
        keyword         daytime         /syntax=show_time
        ! BROADCAST (docs/planning/PHASE-150 - operators and users.md,
        ! Decision 5): the broadcast classes disabled at the terminal.
        keyword         broadcast       /syntax=show_broadcast
        ! TERMINAL (Phase 150, Decision 10): a terminal's
        ! characteristics, current or permanent.
        keyword         terminal        /syntax=show_terminal
        ! PRINTER (docs/planning/PHASE-161 - print queues.md, subtask 6):
        ! a line printer's characteristics.
        keyword         printer         /syntax=show_printer
        ! QUOTA (docs/planning/PHASE-164 - disk quotas.md, Decision 8):
        ! an owner's disk quota on a volume.
        keyword         quota           /syntax=show_quota
        ! INTRUSION (docs/planning/PHASE-184 - web terminal
        ! milestone.md, Decision 2): the break-in database.
        keyword         intrusion       /syntax=show_intrusion
                

    ! SHOW (docs/planning/PHASE-42 - debugger package.md): the console's
    ! keywords. The machine's (registers, memory, breakpoints, the stack, ...)
    ! are the debugger's. SHOW ASSEMBLER_FLAGS, COMMAND_ARGS, ERROR, EXPAND, and
    ! SHOW SYMBOL/TEMPORARY and /UNRESOLVED had no handler, and are gone (EXPAND
    ! in Phase 113, subtask 11, with an unreachable INSTRUCTIONS syntax: SHOW
    ! INSTRUCTIONS is the debugger's); SHOW SYMBOL/SYSTEM and the
    ! machine's SHOW SYMBOL/ALL are the debugger's now.
    verb show

        parameter       SHOW_TYPE            -
                        /type=show_types            -
                        /prompt="What"

        ! SHOW SYMBOL [/LOCAL | /GLOBAL] [/ALL] [name]: DCL's symbols, as
        ! DCL shows them (dclsym.go). The machine's symbol table is the
        ! debugger's SHOW SYMBOL.
        syntax          show_sym
            qualifier   all
            qualifier   local
            qualifier   global
            parameter   symbol    -
                        /type=$name
        syntax          show_radix
        syntax          show_debug
        syntax          show_broadcast
        ! SHOW TERMINAL [device] [/BRIEF | /FULL] [/PERMANENT] [/OUTPUT]:
        ! internal/dclcmd/showterminal.go.
        syntax          show_terminal
            parameter   device              -
                        /type=$string
            qualifier   brief
            qualifier   full
            qualifier   permanent
            qualifier   output              -
                        /type=$string/default=""
            disallow    brief and full
        ! SHOW PRINTER device [/OUTPUT]: internal/dclcmd/printer.go.
        syntax          show_printer
            parameter   device              -
                        /type=$string/prompt="Device"
            qualifier   output              -
                        /type=$string/default=""
        syntax          show_version
        ! SHOW INTRUSION [/TYPE=ALL|SUSPECT|INTRUDER] [/OUTPUT[=file]]
        ! [/OLD]: internal/dclcmd/intrusion.go. VMS 7.1 had no /NODE.
        syntax          show_intrusion
            qualifier   type/nonegatable    -
                        /type=intrusion_types
            qualifier   output              -
                        /type=$string/default=""
            qualifier   old
        ! SHOW QUOTA [/DISK[=device]] [/USER=owner]:
        ! internal/dclcmd/showquota.go.
        syntax          show_quota
            qualifier   disk                -
                        /type=$string/default=""
            qualifier   user                -
                        /type=$string

        ! DEFAULT (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 3)
        ! has no reference/eVAX or testdata/dcl/console.dcl counterpart -- see
        ! this file's own "govax-native extension" comment at MOUNT's definition
        ! below.
        syntax          show_default

        ! SHOW SYSTEM [/[NO]BATCH] [/[NO]INTERACTIVE] [/[NO]NETWORK]
        ! [/[NO]SUBPROCESS] [/PROCESS=name] [/IDENTIFICATION=pid]
        ! [/OWNER_UIC=uic] [/STATE=state] [/NOHEADING] (docs/planning/
        ! PHASE-193 - mount services.md) and SHOW PROCESS [name]
        ! [/IDENTIFICATION=pid]
        ! [/PRIVILEGES] [/RIGHTS] [/QUOTAS] [/SUBPROCESSES]
        ! (docs/planning/PHASE-44 - scheduler.md, subtask 10; /RIGHTS and
        ! /QUOTAS docs/planning/PHASE-95 - authentication.md; /SUBPROCESSES
        ! docs/planning/PHASE-174 - RUN process.md); internal/dclcmd/showsys.go.
        syntax          show_system
            qualifier   batch
            qualifier   interactive
            qualifier   network
            qualifier   subprocess
            qualifier   heading
            qualifier   process             -
                        /type=$string/default=""
            qualifier   identification      -
                        /type=$string
            qualifier   owner_uic           -
                        /type=$string
            qualifier   state               -
                        /type=$string
        syntax          show_process
            qualifier   identification      -
                        /type=$string
            parameter   process_name        -
                        /type=$string
            qualifier   privileges
            qualifier   rights
            qualifier   quotas
            qualifier   subprocesses
        ! SHOW USERS [username] (docs/planning/PHASE-144 - interactive
        ! processes.md, Decision 14): each user's processes by kind, or
        ! with /FULL each process; internal/dclcmd/showusers.go. /NODE
        ! and /CLUSTER are accepted and change nothing on one node.
        syntax          show_users
            parameter   username            -
                        /type=$string
            qualifier   batch
            qualifier   interactive
            qualifier   subprocess
            qualifier   network
            qualifier   full
            qualifier   heading
            qualifier   output              -
                        /type=$string/default=""
            qualifier   node                -
                        /type=$any/list/default=""
            qualifier   cluster
        syntax          show_protection
        syntax          show_audit
            qualifier   alarm
            qualifier   audit
            qualifier   all
            qualifier   output              -
                        /type=$string/default=""
        ! SHOW SECURITY file [/CLASS=FILE|VOLUME] and SHOW ACL file: one
        ! specification (wildcards allowed; a list is DCL's NOLIST, as on
        ! VMS 7.1), internal/dclcmd/showsecurity.go.
        syntax          show_security
            parameter   file                -
                        /type=$string/single        -
                        /prompt="Object"
            qualifier   class/nonegatable   -
                        /type=$any
            ! The file selection qualifiers (docs/planning/PHASE-139 - file
            ! selection qualifiers.md): which of the files found are taken.
            qualifier   exclude -
                        /type=$string/list
            qualifier   since -
                        /type=$string/default=TODAY
            qualifier   before -
                        /type=$string/default=TODAY
            qualifier   by_owner -
                        /type=$uic/default=""
            qualifier   backup
            qualifier   created
            qualifier   expired
            qualifier   modified
        syntax          show_acl
            parameter   file                -
                        /type=$string/single        -
                        /prompt="Object"
        syntax          show_working_set
        syntax          show_editor
        syntax          show_time


    !
    ! govax-native extension (Phase 22, internal/rms): MOUNT/DISMOUNT have no
    ! reference/eVAX or testdata/dcl/console.dcl counterpart at all -- the C
    ! source never implemented real ODS-2 volume mounting (see
    ! docs/planning/PHASE-22 - ODS2.md, "Why this phase looks different"). This
    ! file and testdata/dcl/console.dcl are expected to diverge starting here:
    ! if upstream eVAX ever changes and testdata/dcl/console.dcl is re-imported
    ! via `git archive`, do NOT copy that import over this file wholesale --
    ! doing so would silently delete this block (and any other govax-native
    ! grammar added below it).
    !
    ! /OVERRIDE's keywords, VMS's (the DCL Dictionary's MOUNT; Phase 191,
    ! Decision 4): IDENTIFICATION skips the label check; the rest change
    ! nothing on govax's disks, ACCESSIBILITY, EXPIRATION, LOCK, SECURITY,
    ! and SHADOW_MEMBERSHIP asking for VOLPRO or the volume's ownership.
    type dismount_override
        keyword checks

    ! INITIALIZE/OVERRIDE's keywords for a tape (Phase 199).
    type initialize_override
        keyword accessibility
        keyword expiration
        keyword owner_identifier

    type initialize_data_check
        keyword read
        keyword write

    type mount_initialize
        keyword continuation

    type mount_override
        keyword accessibility
        keyword expiration
        keyword identification
        keyword limited_search
        keyword lock
        keyword no_forced_error
        keyword owner_identifier
        keyword security
        keyword setid
        keyword shadow_membership

    ! MOUNT is SYS$SYSTEM:VMOUNT.EXE and DISMOUNT SYS$SYSTEM:DISMOUNT.EXE,
    ! PL/I programs that call $MOUNT and $DISMOU (internal/mountcmd;
    ! docs/planning/PHASE-193 - mount services.md, Decision 12), as on
    ! VMS: every check and message is the service's.
    verb mount/image=SYS$SYSTEM:VMOUNT.EXE

        parameter   device               -
                    /type=$name                 -
                    /prompt="Device"
        ! LABEL is the volume's label, LOGICAL_NAME a name for the volume
        ! (Phase 191, Decision 2). Neither has a /prompt=: MOUNT asks for
        ! "Label" and "Log name" itself, when they are wanted
        ! (VMOUNT.PLI's ASK_LABEL; internal/dclcmd/mount.go's askLabel for
        ! the command's Go handler, where the image doesn't run).
        ! A tape volume set's labels are a list, in the order of their
        ! relative volume numbers (Phase 200, "Volume sets: the design");
        ! /INITIALIZE=CONTINUATION labels a volume past them from the
        ! first.
        parameter   label                -
                    /type=$string/list
        parameter   logical_name         -
                    /type=$any
        qualifier   initialize           -
                    /type=mount_initialize
        qualifier   write
        qualifier   log
        ! The kind of volume (Phase 148, Decision 3): every process's,
        ! the UIC group's, or the jobs' that mount it shareable. With
        ! none, a multiuser system's volume is private, a single-user
        ! session's system-wide; /NOSHARE is private in both.
        qualifier   system
        qualifier   group
        qualifier   share
        disallow    any2(system, group, share)
        ! /ASSIST (VMS's default) asks the DISKS and DEVICES operators to
        ! help a mount that fails for want of the volume, and waits
        ! (Phase 191, Decision 5); /NOASSIST fails at once. /COMMENT is a
        ! line for the request, and /NOMESSAGE keeps the request's
        ! messages from the requester.
        qualifier   assist
        qualifier   comment              -
                    /type=$string
        qualifier   message
        qualifier   override             -
                    /type=mount_override/list
        ! /CONTAINER="name" attaches a container for this mount, as an
        ! operator puts a pack in the drive (Phase 191, Decision 3): OPER,
        ! and the container list or the host gate. /NOUNLOAD leaves a
        ! tape's reel in its drive at the dismount (Phase 198); for a disk
        ! /UNLOAD and /NOUNLOAD change nothing (Phase 191, Decision 10).
        qualifier   container            -
                    /type=$string
        qualifier   unload
        ! /FOREIGN mounts a tape for a program to read and write block by
        ! block (Phase 198, Decision 8), with /BLOCKSIZE its default
        ! block size and /DENSITY (DEFAULT, 800, 1600, or 6250) its
        ! density. /QUOTA and /PROCESSOR, which are a volume's, conflict
        ! with it, DCL's refusal naming FOREIGN (testdata/drv198's G02).
        ! /PROCESSOR (MNT$_PROCESSOR) needs OPER and changes nothing:
        ! govax has no ACP processes and no block caches to give a volume.
        qualifier   foreign
        qualifier   blocksize            -
                    /type=$number
        qualifier   density              -
                    /type=$any
        ! A labeled tape's (Phase 199): /RECORDSIZE, its files' record
        ! size, and /NOHDR3, no HDR3 labels written.
        qualifier   recordsize           -
                    /type=$number
        qualifier   hdr3
        qualifier   processor            -
                    /type=$any
        disallow    foreign and quota
        disallow    foreign and processor
        ! /OWNER_UIC and /PROTECTION give the volume an owner and a
        ! protection for this mount, in place of its home block's: VOLPRO
        ! or the volume's ownership, by the DCL Dictionary (Phase 193,
        ! Answer 2). A category /PROTECTION leaves out gets no access.
        qualifier   owner_uic            -
                    /type=$uic
        qualifier   protection           -
                    /type=$protection
        ! Disk quotas (Phase 164, Decision 5): a volume with a quota file
        ! has them on unless /NOQUOTA; /QUOTA on a volume without one says
        ! QUOTAFNF and mounts it all the same.
        qualifier   quota

    ! ALLOCATE and DEALLOCATE (Phase 148, Decision 8): a device reserved
    ! for the process. DEVICE is a list of names to try in turn.
    verb allocate
        parameter   device               -
                    /type=$any/list             -
                    /prompt="Device"
        parameter   logical_name         -
                    /type=$any
        qualifier   generic
        qualifier   log

    verb deallocate
        parameter   device               -
                    /type=$any
        qualifier   all

    verb dismount/image=SYS$SYSTEM:DISMOUNT.EXE

        parameter   device               -
                    /type=$name                 -
                    /prompt="Device"
        ! /ABORT ends every mount of the volume, not one (Phase 148, A.9).
        qualifier   abort
        ! /UNLOAD (VMS's default) unloads a foreign tape's reel, which
        ! leaves the drive empty, and /NOUNLOAD leaves it there (Phase
        ! 198). For a disk they change nothing: a standing attachment
        ! stays in the drive, a mount's own goes with its volume (Phase
        ! 191, Decision 10).
        qualifier   unload
        ! /OVERRIDE=CHECKS: a volume with files open or images installed
        ! is marked for dismount, and goes when the last is closed
        ! (Phase 193, Decision 9).
        qualifier   override             -
                    /type=dismount_override/list

    !
    ! govax-native extension (Phase 23, internal/console + internal/rms):
    ! INITIALIZE unifies the pre-existing INIT (VAX-memory-allocation,
    ! Console.Init -- previously one of dispatch.go's fixedCommands entries,
    ! predating this grammar engine's own existence) and the new
    ! INITIALIZE/CONTAINER (ODS-2 container formatting) under one verb,
    ! selected by /VAX or /CONTAINER -- see docs/planning/PHASE-23 - Files-11
    ! console cmds.md's "INITIALIZE: unifying INIT and INITIALIZE under one
    ! verb" design section. Neither qualifier is a default: this top-level entry
    ! has no handler of its own, so a bare INITIALIZE (or INIT) with no
    ! qualifier falls through to Grammar.Dispatch's own "no handler bound"
    ! error. INIT keeps working as DCL's ordinary unambiguous-prefix
    ! abbreviation of INITIALIZE (Grammar.matchVerb) -- it is not a second,
    ! separate verb.
    !
    verb initialize

        ! VMS's INITIALIZE device label: a volume written over the
        ! container attached to the drive (internal/dclcmd/initdevice.go,
        ! Phase 191), or an ANSI volume over a tape drive's reel
        ! (tapeinit.go, Phase 199). The label is VOLUME_LABEL, so that
        ! /LABEL is free for a tape's qualifier.
        parameter   device               -
                    /type=$name
        parameter   volume_label         -
                    /type=$string
        ! A tape's qualifiers (Phase 199): /DENSITY (DEFAULT, 800, 1600,
        ! or 6250), /ERASE, /INTERCHANGE (no VOL2), /LABEL=
        ! (OWNER_IDENTIFIER:"id",VOLUME_ACCESSIBILITY:"c"), /OVERRIDE=
        ! (ACCESSIBILITY,EXPIRATION,OWNER_IDENTIFIER), and /PROTECTION
        ! with /OWNER_UIC (VOL2). /OWNER_UIC, /PROTECTION, and /ERASE are
        ! a disk's too, and /DENSITY a diskette's (accepted, changing
        ! nothing).
        qualifier   density              -
                    /type=$any
        qualifier   erase
        qualifier   interchange
        qualifier   label                -
                    /type=$any/list
        qualifier   override             -
                    /type=initialize_override/list
        qualifier   owner_uic            -
                    /type=$uic
        qualifier   protection           -
                    /type=$protection
        ! A disk's qualifiers (docs/planning/PHASE-202 - image and
        ! incremental backup.md, subtask 16): the volume's parameters, as
        ! the DCL Dictionary gives them. /ACCESSED (ODS-1's) and
        ! /VERIFIED are accepted, changing nothing; /BADBLOCKS and
        ! /STRUCTURE=1 are refused as not yet supported.
        qualifier   accessed             -
                    /type=$integer
        qualifier   badblocks            -
                    /type=$any/list
        qualifier   cluster_size         -
                    /type=$integer
        qualifier   data_check           -
                    /type=initialize_data_check/list/optional_value
        qualifier   directories          -
                    /type=$integer
        qualifier   extension            -
                    /type=$integer
        qualifier   file_protection      -
                    /type=$protection
        qualifier   group
        qualifier   headers              -
                    /type=$integer
        qualifier   highwater
        qualifier   index                -
                    /type=$any
        qualifier   maximum_files        -
                    /type=$integer
        qualifier   share
        qualifier   structure            -
                    /type=$integer
        qualifier   system
        qualifier   user_name            -
                    /type=$any
        qualifier   verified
        qualifier   windows              -
                    /type=$integer
        qualifier   vax/syntax=initialize_vax
        qualifier   container/syntax=initialize_container
        qualifier   memory/syntax=initialize_memory
        ! INITIALIZE/QUEUE (Phase 98): a batch queue made or changed.
        qualifier   queue/syntax=initialize_queue

    ! No /prompt= on PAGES: cmdInit's original CLI_NEEDPAGES error (a
    ! specific wording, not a formal interactive re-prompt) is preserved by
    ! the INITIALIZE_VAX handler checking Result.Present("PAGES") itself,
    ! rather than letting a formally required parameter produce a different
    ! message -- see docs/planning/PHASE-23 - Files-11 console cmds.md.
    syntax initialize_vax

        parameter   pages                -
                    /type=$rest_of_line

    ! INITIALIZE/CONTAINER's own internal/rms handler lands in Phase 23
    ! subtask 4 -- this syntax is stubbed (parameters/qualifiers only) here
    ! so /CONTAINER parses instead of erroring, even though nothing is bound
    ! to it yet (Grammar.Dispatch's "no handler bound" error covers it until
    ! then).
    syntax initialize_container

        parameter   path                 -
                    /type=$string               -
                    /prompt="Container file"
        parameter   label                -
                    /type=$string
        qualifier   size                 -
                    /type=$integer
        qualifier   cluster              -
                    /type=$integer
        qualifier   device               -
                    /type=$string
        ! VMS INITIALIZE's /HEADERS and /DIRECTORIES (Phase 111, subtask
        ! 11): the index file's headers and the MFD's entries made up front.
        qualifier   headers              -
                    /type=$integer
        qualifier   directories          -
                    /type=$integer
        ! VMS INITIALIZE's /MAXIMUM_FILES and /EXTENSION (Phase 113,
        ! subtask 14b3): the files the index file bitmap allows, and the
        ! volume's default extension quantity.
        qualifier   maximum_files        -
                    /type=$integer
        qualifier   extension            -
                    /type=$integer

    ! INITIALIZE/MEMORY (was VMINIT) lays out virtual memory: the P0, P1,
    ! and S0 regions, the privileged modes' stacks, and the string pool,
    ! sizes in pages.
    syntax initialize_memory

        qualifier   p0                  -
                    /type=$integer
        qualifier   p1                  -
                    /type=$integer
        qualifier   s0                  -
                    /type=$integer
        qualifier   ksp                 -
                    /type=$integer/default=4
        qualifier   esp                 -
                    /type=$integer/default=8
        qualifier   ssp                 -
                    /type=$integer/default=32
        qualifier   isp                 -
                    /type=$integer/default=4
        qualifier   stringpool          -
                    /type=$integer/default=8
        ! /[NO]PAGING (docs/planning/PHASE-62 - VMS paging.md, Decision 1): VMS
        ! paging on or off; without it, vax.sysgen.paging.enable.
        qualifier   paging
        qualifier   debug
        qualifier   verify/alias=debug
        qualifier   log/alias=debug

    !
    ! govax-native extension (Phase 23, internal/rms + internal/console):
    ! DIRECTORY has no reference/eVAX or testdata/dcl/console.dcl counterpart
    ! at all -- see this file's own "govax-native extension" comment at
    ! MOUNT's own definition above for why this file and testdata/dcl/
    ! console.dcl are expected to diverge starting at that point, which this
    ! block continues. No /prompt= on SPEC: an omitted file spec is a
    ! perfectly normal way to run DIRECTORY (it lists the whole current
    ! default directory, "*.*;*"), not a missing required argument -- see
    ! docs/planning/PHASE-23 - Files-11 console cmds.md's subtask 5 and
    ! internal/rms.Session.Directory's own doc comment.
    !
    verb directory

        parameter   spec                 -
                    /type=$file/list
        ! /FULL is the full format wherever /BRIEF, the default format,
        ! stands beside it (VMS 7.1: DIRECTORY/BRIEF/FULL and
        ! DIRECTORY/FULL/BRIEF are both full, testdata/dcl211's C10 and
        ! C11).
        qualifier   brief
        qualifier   full
        qualifier   file
        qualifier   size                 -
                    /type=$string/default=USED
        ! /DATE[=(keyword[,...])]: which dates are shown, CREATED alone by
        ! default (docs/planning/PHASE-139 - file selection qualifiers.md,
        ! C.4).
        qualifier   date                 -
                    /type=$string/list/default=""
        qualifier   owner
        qualifier   protection
        qualifier   versions             -
                    /type=$integer
        ! /COLUMNS=n: the files to a line (the DCL Dictionary; VMS 7.1's
        ! DIRECTORY/COLUMNS=1/SIZE, testdata/rms200's C02).
        qualifier   columns              -
                    /type=$integer
        qualifier   heading
        qualifier   trailing
        qualifier   total
        ! /GRAND_TOTAL: the grand total line alone, every directory's
        ! files counted.
        qualifier   grand_total
        ! /SECURITY and /ACL (docs/planning/PHASE-93 - file protection.md,
        ! subtask 12): the owner and protection with each file's ACEs, and
        ! the ACEs alone.
        qualifier   security
        qualifier   acl
        ! /OUTPUT alone is SYS$OUTPUT; /OUTPUT= with no file, NULFIL
        ! (the Dictionary; VMS 7.3, testdata/msg157's D03 and B01).
        qualifier   output               -
                    /type=$file               -
                    /default=""
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files found are taken.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified

    !
    ! govax-native extension (Phase 23, internal/rms + internal/console):
    ! DELETE has no reference/eVAX or testdata/dcl/console.dcl counterpart at
    ! all -- see this file's own "govax-native extension" comment at MOUNT's
    ! own definition above for why this file and testdata/dcl/console.dcl are
    ! expected to diverge starting at that point, which this block
    ! continues. Unlike DIRECTORY's SPEC, DELETE's SPEC carries /prompt=:
    ! ods2's own cmdDelete declares MinArgs=1 (there is no sensible "delete
    ! everything in the current directory" default the way a bare DIRECTORY
    ! has one), so a bare DELETE with nothing typed after it is a missing
    ! required argument. The further rule that the spec name a version
    ! (";3", ";*", or the latest as ";0" or ";", never left out) is
    ! enforced by internal/rms.Session.Delete itself, not by this grammar --
    ! see docs/planning/PHASE-23 - Files-11 console cmds.md's subtask 6. SPEC is
    ! a list, as VMS's DELETE filespec[,...]; internal/dclcmd's Delete splits
    ! plus signs too.
    !
    verb delete

        parameter   spec               -
                    /type=$file/list          -
                    /prompt="File specification"
        qualifier   log
        ! /ERASE (Phase 194): each file's blocks written over as it's
        ! deleted, whatever the file's and the volume's erase settings.
        qualifier   erase
        ! DELETE/QUEUE (Phase 98): a stopped queue and its jobs.
        qualifier   queue/syntax=delete_queue
        ! DELETE/CHARACTERISTIC (Phase 158): a queue characteristic.
        qualifier   characteristic/syntax=delete_characteristic
        ! DELETE/FORM (Phase 161): a form no queue or job uses.
        qualifier   form/syntax=delete_form
        ! DELETE/INTRUSION_RECORD (Phase 184): a break-in database
        ! record.
        qualifier   intrusion_record/syntax=delete_intrusion_record
        ! DELETE/ENTRY=(n,...) [queue] (Phase 98, subtask 7): jobs.
        qualifier   entry/syntax=delete_entry -
                    /type=$string/list
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files found are taken.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    !
    ! govax-native extension (Phase 23, internal/rms + internal/console):
    ! PURGE has no reference/eVAX or testdata/dcl/console.dcl counterpart at
    ! all -- see this file's own "govax-native extension" comment at MOUNT's
    ! own definition above. Like DIRECTORY's SPEC (and unlike DELETE's),
    ! PURGE's SPEC carries no /prompt=: a bare PURGE has a sensible default
    ! ("*.*", the whole current default directory), matching ods2's own
    ! cmdPurge. LIMIT is likewise optional -- absent, internal/rms.Session.
    ! Purge's caller (dispatch.go's own PURGE binding) defaults it to 1,
    ! the same "keep only the single most recent version" default ods2's
    ! own cmdPurge uses -- see docs/planning/PHASE-23 - Files-11 console
    ! cmds.md's subtask 7.
    !
    ! DUMP shows a volume file in hexadecimal, by block (/BLOCKS, the
    ! default) or by record (/RECORDS), each with an optional range,
    ! (START=n,END=n,COUNT=n) (docs/PHASE-51). /OUTPUT writes the dump to
    ! a file, by default the file's name with the type .DMP. /WIDTH, 80 or
    ! 132, is the form's width, by default the terminal's (Phase 178).
    verb dump

        parameter   spec                -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   blocks/nonegatable  -
                    /type=$string/default=ALL
        qualifier   records/nonegatable -
                    /type=$string/default=ALL
        qualifier   output              -
                    /type=$file/default=""
        qualifier   width/nonegatable   -
                    /type=$integer
        ! /HEADER: the file's header first, interpreted unless
        ! /NOFORMATTED; /FILE_HEADER: each block that is a file header
        ! interpreted (docs/planning/PHASE-202 - image and incremental
        ! backup.md, subtask 17; internal/dclcmd/dumpheader.go).
        qualifier   header
        qualifier   file_header
        qualifier   formatted
        ! By block or by record, not both: VMS 7.1 names /RECORDS,
        ! whichever was typed first (testdata/dcl211b's K03 and K04).
        disallow    records and blocks

    !
    ! docs/planning/PHASE-69 - backup save sets.md: BACKUP lists, restores,
    ! compares, and saves VMS save sets (internal/dclcmd/backup.go). As in VMS's
    ! BACKUP, where a qualifier stands says what it is about (the System
    ! Management Utilities Reference Manual, 7.2): after the verb, a command
    ! qualifier; after INPUT, an input save-set or input file-selection
    ! qualifier; after OUTPUT, an output save-set or output file qualifier.
    ! /SAVE_SET, /CRC, /BY_OWNER, and govax's /HOST may follow either. OUTPUT
    ! has no /prompt=, since /LIST alone needs none; the handler asks for it
    ! otherwise. Which combinations of the input qualifiers (one date kind)
    ! and of the output's (one of /NEW_VERSION, /OVERLAY, /REPLACE) may be
    ! given together is checked there too: a DISALLOW is the entry's alone.
    !
    type backup_ignore
        keyword nobackup
        keyword interlock
        ! A tape's labels, which a disk save set hasn't (Phase 196,
        ! Decision 6): accepted, changing nothing.
        keyword label_processing
        ! A tape's accessibility character (testdata/inc202's Q01):
        ! accepted, changing nothing.
        keyword accessibility

    verb backup

        ! BACKUP/LIST/JOURNAL lists the journal, with no input
        ! (docs/planning/PHASE-202 - image and incremental backup.md,
        ! subtask 6).
        parameter   input               -
                    /type=$file/list          -
                    /prompt="From"/unless=journal
        qualifier   host/parameter=input
        qualifier   save_set/parameter=input
        qualifier   crc/parameter=input
        qualifier   select/parameter=input  -
                    /type=$string/list
        qualifier   exclude/parameter=input -
                    /type=$string/list
        qualifier   since/parameter=input   -
                    /type=$string
        qualifier   before/parameter=input  -
                    /type=$string
        qualifier   by_owner/parameter=input -
                    /type=$uic/default=""
        qualifier   backup/parameter=input
        qualifier   created/parameter=input
        qualifier   expired/parameter=input
        qualifier   modified/parameter=input
        ! The tape qualifiers, which change nothing on a disk save set
        ! (docs/planning/PHASE-196 - save sets from elsewhere.md,
        ! Decision 6), on the input and the output alike.
        qualifier   label/parameter=input   -
                    /type=$string/list
        qualifier   rewind/parameter=input

        parameter   output              -
                    /type=$file
        qualifier   host/parameter=output
        qualifier   save_set/parameter=output
        qualifier   crc/parameter=output
        qualifier   block_size/parameter=output -
                    /type=$integer
        qualifier   group_size/parameter=output -
                    /type=$integer
        qualifier   comment/parameter=output -
                    /type=$string
        qualifier   by_owner/parameter=output -
                    /type=$uic/default=""
        ! /OWNER_UIC, the output's /BY_OWNER by its later name, and
        ! /TRUNCATE, a restored sequential file's allocation its used
        ! blocks (docs/planning/PHASE-202 - image and incremental
        ! backup.md, subtask 13; VMS 7.1 took both: Q01).
        qualifier   owner_uic/parameter=output -
                    /type=$uic/default=""
        qualifier   truncate/parameter=output
        qualifier   new_version/parameter=output
        qualifier   overlay/parameter=output
        qualifier   replace/parameter=output
        qualifier   protection/parameter=output -
                    /type=$protection
        qualifier   label/parameter=output  -
                    /type=$string/list
        qualifier   rewind/parameter=output
        qualifier   density/parameter=output -
                    /type=$string
        qualifier   tape_expiration/parameter=output -
                    /type=$string
        qualifier   media_format/parameter=output -
                    /type=$string
        qualifier   initialize/parameter=output
        qualifier   exact_order/parameter=output

        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   full
        qualifier   brief
        qualifier   log
        qualifier   compare
        qualifier   ignore              -
                    /type=backup_ignore/list
        ! /RECORD: a save sets each file's backup date (docs/planning/
        ! PHASE-139 - file selection qualifiers.md, subtask 9d).
        qualifier   record
        ! /VERIFY: a save or a restore compares what it wrote afterwards
        ! (docs/planning/PHASE-196 - save sets from elsewhere.md,
        ! Decision 3); on a listing it changes nothing.
        qualifier   verify
        ! /INTERCHANGE: a save or a restore leaves out what another system
        ! might not take, the files' ACLs (Phase 196)
        qualifier   interchange
        ! /COMMENT may follow the verb as well as the output (testdata/
        ! bck196's F20, the BLISS-32 kit's command).
        qualifier   comment             -
                    /type=$string
        ! A tape's operator assistance: accepted, changing nothing.
        qualifier   assist
        ! /INITIALIZE (the default) or /NOINITIALIZE: an image restore's
        ! output initialized from the save set or from its own home block
        ! (docs/planning/PHASE-202 - image and incremental backup.md,
        ! subtask 9); another operation takes it and changes nothing, as
        ! VMS 7.1's did (testdata/inc202's E01).
        qualifier   initialize
        ! /RELEASE_TAPE is BADQUAL on a disk save set, /BUFFER_COUNT
        ! BUFFQUAL (Decision 6); the handler reports them.
        qualifier   release_tape
        qualifier   buffer_count        -
                    /type=$integer
        ! /CONFIRM: a save asks about each file it would take; /DELETE:
        ! a save deletes the files it saved, once the save set is written
        ! (docs/planning/PHASE-202 - image and incremental backup.md,
        ! subtask 4). DCL refuses /DELETE with /RECORD, and either with
        ! /COMPARE, naming the first in this order, as VMS 7.1's did
        ! (testdata/inc202's D01 and E01).
        qualifier   confirm
        qualifier   delete
        ! /FAST: VMS's BACKUP scans the index file rather than the
        ! directories; the files saved and their order are the same
        ! (testdata/inc202's F01), and so govax takes it and changes
        ! nothing, in a restore too, as VMS 7.1 did.
        qualifier   fast
        ! /IMAGE: the whole volume, its every file and its parameters
        ! (docs/planning/PHASE-202 - image and incremental backup.md,
        ! subtask 8).
        qualifier   image
        ! /INCREMENTAL: a restore lays an incremental save set over a
        ! volume, its output a device alone (docs/planning/PHASE-202 -
        ! image and incremental backup.md, subtask 10).
        qualifier   incremental
        ! /PHYSICAL: a disk's logical blocks, without regard to its
        ! files, each specification a device alone (subtask 12).
        qualifier   physical
        ! /JOURNAL[=file]: a save records the save set and each file it
        ! saves in the journal, BACKUP.BJL by default; /LIST with no
        ! input lists the journal (subtask 6).
        qualifier   journal             -
                    /type=$file                 -
                    /default=""
        ! /SELECT, /EXCLUDE, /SINCE, and /BEFORE after the verb, as
        ! VMS 7.1 took them on a journal's listing, which has no input
        ! (testdata/inc202's J01); after the verb they stand for the
        ! input's, as DCL's positional qualifiers do.
        qualifier   select              -
                    /type=$string/list
        qualifier   exclude             -
                    /type=$string/list
        qualifier   since               -
                    /type=$string
        qualifier   before              -
                    /type=$string
        ! The qualifiers VMS 7.1 takes that a later VMS's manual gives
        ! (testdata/inc202's Q01): /TRUNCATE and /OWNER_UIC after the
        ! verb stand for the output's; /ALIAS and /FILES_SELECTED are
        ! accepted, changing nothing; /VOLUME is refused by BACKUP
        ! (BADQUAL on a listing, a disk volume set's not yet supported).
        qualifier   truncate
        qualifier   owner_uic           -
                    /type=$uic/default=""
        qualifier   alias
        qualifier   files_selected
        qualifier   volume              -
                    /type=$integer
        disallow    compare and (record or delete)
        disallow    delete and record

    verb purge

        ! $file: DCL checks a directory's brackets (Phase 113, subtask 13c).
        parameter   spec                -
                    /type=$file
        ! /KEEP=n, VMS's name (govax's was ods2's /LIMIT until Phase 113,
        ! subtask 11).
        qualifier   keep                -
                    /type=$integer
        qualifier   log
        ! /ERASE (Phase 194): each version's blocks written over as it's
        ! deleted.
        qualifier   erase
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files found are taken.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    !
    ! govax-native extension (Phase 23, internal/rms + internal/console):
    ! TYPE has no reference/eVAX or testdata/dcl/console.dcl counterpart at
    ! all -- see this file's own "govax-native extension" comment at MOUNT's
    ! own definition above. Like DELETE's SPEC (and unlike DIRECTORY's/
    ! PURGE's), TYPE's SPEC carries /prompt=: ods2's own cmdType declares
    ! MinArgs=1 (there is no sensible "type everything" default the way a
    ! bare DIRECTORY/PURGE has one). The further rule that the resolved
    ! spec match exactly one file (never a wildcard-matched several) is
    ! enforced by internal/rms.Session.Type itself, not by this grammar --
    ! see docs/planning/PHASE-23 - Files-11 console cmds.md's subtask 8.
    !
    ! /PAGE shows the file a screenful at a time, waiting for RETURN
    ! between screens (internal/dclcmd/page.go).
    !
    ! SPEC may be a host file or a volume file, by internal/rms/location.go's
    ! rules; /HOST forces the host. TYPE has one parameter, so /HOST is the
    ! verb's own qualifier: TYPE/HOST X and TYPE X/HOST mean the same.
    !
    ! EDIT/SUM is VMS's SUMSLP, a batch editor: one input file updated by
    ! files of SLP edit commands (docs/planning/PHASE-117 - SUMSLP.md;
    ! internal/dclcmd/sumslp.go, internal/sumslp). /UPDATE is the file's
    ! alone (after the verb, %DCL-W-IVQLOC); /LISTING, /OUTPUT, and /HEADER
    ! may go after the verb or the file, as VMS 7.1's (testdata/sum117's C06,
    ! C07). The file has no prompt: a missing one is %DCL-W-INSFPRM.
    syntax edit_sum
        parameter   input               -
                    /type=$file/single
        qualifier   update              -
                    /parameter=input            -
                    /type=$file/list/default=""
        qualifier   listing/type=$file/default=""
        qualifier   output/type=$file/default=""
        qualifier   header

    ! EDIT/EDT is VMS's EDT editor, run as a Go package (internal/edt,
    ! internal/dclcmd/edt.go; docs/planning/PHASE-166 - EDT plan and
    ! core.md): the DCL Dictionary's qualifiers, one file (a list is
    ! NOLIST). /READONLY, the host editor's old name for /READ_ONLY, is
    ! still taken by DCL's four-letter rule (dcl's fourLetterMatch).
    syntax edit_edt
        parameter   spec                -
                    /type=$file/single          -
                    /prompt="File"
        qualifier   command/type=$file/default=""
        qualifier   create
        qualifier   journal/type=$file/default=""
        qualifier   output/type=$file/default=""
        qualifier   read_only
        qualifier   recover

    ! EDIT/HOST is govax's own: an editor on the host on a copy of the file
    ! (internal/dclcmd/edit.go), the file found by RMS's rules, a host file
    ! or a volume's.
    syntax edit_host
        parameter   spec                -
                    /type=$file/single          -
                    /prompt="File"
        qualifier   read_only

    ! A bare EDIT runs the editor vax.editor.default names, EDT or HOST
    ! (Decision 14), with EDT's qualifiers, which the host editor refuses
    ! but for /READ_ONLY. /SUM is SUMSLP (above); /SLP is govax's own name
    ! for it, the one older VMS versions used (on VMS 7.1 EDIT/SLP runs
    ! another utility).
    verb edit

        parameter   spec                -
                    /type=$file/single          -
                    /prompt="File"
        qualifier   edt/syntax=edit_edt
        qualifier   host/syntax=edit_host
        qualifier   command/type=$file/default=""
        qualifier   create
        qualifier   journal/type=$file/default=""
        qualifier   output/type=$file/default=""
        qualifier   read_only
        qualifier   recover
        qualifier   sum/syntax=edit_sum
        qualifier   slp/syntax=edit_sum

    !
    ! DIFFERENCES compares two files record by record (docs/planning/PHASE-116
    ! - DIFFERENCES.md; internal/dclcmd/differences.go, internal/diff). With
    ! one file, the second is its next lower version. /CHANGE_BAR is each
    ! file's alone (after the verb, %DCL-W-IVQLOC); the numbers and keyword
    ! lists are read by the command, so its messages are VMS's.
    !
    verb differences
        parameter   master              -
                    /type=$file                 -
                    /prompt="File 1"
        qualifier   change_bar          -
                    /parameter=master           -
                    /type=$any/list/default=""
        parameter   revision            -
                    /type=$file                 -
                    /prompt="File 2"/optional
        qualifier   change_bar          -
                    /parameter=revision         -
                    /type=$any/list/default=""
        qualifier   comment_delimiter/type=$any/list/default=""
        qualifier   ignore/type=$any/list
        qualifier   match/type=$any
        qualifier   maximum_differences/type=$any
        qualifier   merged/type=$any/default=""
        qualifier   mode/type=$any/list
        qualifier   number
        qualifier   output/type=$string/default=""
        qualifier   parallel/type=$any/default=""
        qualifier   separated/type=$any/list/default=""
        qualifier   slp
        qualifier   width/type=$any
        qualifier   window/type=$any

    ! SEARCH (docs/planning/PHASE-139 - file selection qualifiers.md,
    ! subtask 10; internal/dclcmd/search.go): the lines of files that
    ! hold strings.
    ! SHOW INTRUSION/TYPE's keywords (docs/planning/PHASE-184 - web
    ! terminal milestone.md).
    type intrusion_types
        keyword all
        keyword suspect
        keyword intruder

    type search_match
        keyword and
        keyword or
        keyword nor
        keyword nand
        keyword eqv
        keyword xor

    type search_format
        keyword text
        keyword passall
        keyword dump
        keyword noff
        keyword nonulls

    verb search

        parameter   files               -
                    /type=$file/list            -
                    /prompt="File"
        parameter   strings             -
                    /type=$string/list          -
                    /prompt="String"
        qualifier   exact
        qualifier   match/nonegatable   -
                    /type=search_match
        qualifier   heading
        qualifier   numbers
        qualifier   window              -
                    /type=$string/list/default=""
        qualifier   remaining
        qualifier   output              -
                    /type=$string/default=""
        qualifier   log
        qualifier   warnings
        qualifier   format/nonegatable  -
                    /type=search_format
        ! The file selection qualifiers: which of the files found are
        ! searched.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    ! TYPE is SYS$SYSTEM:TYPE.EXE, a PL/I program over DCLSHR.EXE
    ! (docs/planning/PHASE-154 - native TYPE.md), while that is there,
    ! host files included, which it reads with govax's HFSRTL
    ! (docs/planning/PHASE-156 - host file system library.md); govax's
    ! TYPE in Go (internal/dclcmd's type.go) when it isn't.
    verb type/image=SYS$SYSTEM:TYPE.EXE

        parameter   spec                -
                    /type=$file/list          -
                    /prompt="File specification"
        qualifier   page
        qualifier   host
        ! /OUTPUT=file writes the text to a file (its name by default
        ! TYPE.LIS), /NOOUTPUT nowhere; /OUTPUT with no file is
        ! SYS$OUTPUT.
        qualifier   output              -
                    /type=$file/default=""
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files found are taken.
        qualifier   exclude -
                    /type=$string/list
        ! /SINCE and /BEFORE are times DCL reads (docs/planning/PHASE-154 -
        ! native TYPE.md, D.10): TYPE.EXE is given the absolute time, and
        ! a value that isn't one is CLI-W-IVATIME before TYPE runs.
        qualifier   since -
                    /type=$datetime/default=TODAY
        qualifier   before -
                    /type=$datetime/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    !
    ! govax-native extension (Phase 23, internal/dcl + internal/rms
    ! + internal/console): COPY has no reference/eVAX or testdata/dcl/
    ! console.dcl counterpart at all -- see this file's own "govax-native
    ! extension" comment at MOUNT's own definition above. Unlike every
    ! other verb in this block, SOURCE and DESTINATION each carry their
    ! own private HOST qualifier (via /parameter=, internal/dcl's
    ! new parameter-scoped-qualifier feature added for exactly this --
    ! docs/planning/PHASE-23 - Files-11 console cmds.md's subtask 2) rather than
    ! one qualifier shared across the whole command line -- see
    ! docs/planning/PHASE-23 - Files-11 console cmds.md's "COPY direction and
    ! the /HOST qualifier" design section for why: either argument can
    ! independently name a host path instead of a location on a mounted volume
    ! ("COPY foo.txt/HOST BAR.TXT" is host-to-
    ! container; "COPY FOO.TXT bar.txt/HOST" is container-to-host).
    ! Subtask 9 implemented the direction logic and /HOST itself,
    ! single-match-only; subtask 10 adds the remaining qualifiers below,
    ! plus lifting that restriction for a wildcarded SOURCE copying onto
    ! a directory destination (either a container directory or an
    ! existing host directory) -- see docs/planning/PHASE-23 - Files-11 console
    ! cmds.md's "COPY qualifier parity" design section and its own subtask 10
    ! progress-
    ! log entry for exactly which direction(s) each one applies to
    ! (most only affect a host destination; only /BINARY, /QUIET,
    ! /VERBOSE, and /TEST carry over to a volume destination). /CRLF and
    ! /LF are mutually exclusive, enforced here via DISALLOW rather than
    ! in Go code, the same mechanism SHOW BREAK's own READ/WRITE
    ! restriction above already uses.
    !
    ! APPEND (docs/planning/PHASE-139 - file selection qualifiers.md,
    ! subtask 12; internal/dclcmd/append.go): files' records added to the
    ! end of another.
    verb append

        parameter   inputs              -
                    /type=$file/list            -
                    /prompt="From"
        parameter   output              -
                    /type=$file                 -
                    /prompt="To"
        qualifier   new_version
        qualifier   log
        ! The file selection qualifiers: which of the input files found
        ! are appended.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    verb copy

        ! The prompts are VMS's: _From: and _To: (VMS 7.3,
        ! testdata/msg157's D08).
        parameter   source              -
                    /type=$file                 -
                    /prompt="From"
        qualifier   host                -
                    /parameter=source

        parameter   destination         -
                    /type=$file                 -
                    /prompt="To"
        qualifier   host                -
                    /parameter=destination

        qualifier   binary
        qualifier   quiet
        qualifier   verbose
        qualifier   test
        qualifier   time
        qualifier   ignore
        qualifier   dirs
        qualifier   stream
        qualifier   vfc
        qualifier   log
        ! /PROTECTION is merged into what a volume output would otherwise
        ! get (docs/planning/PHASE-93 - file protection.md, subtask 11b).
        qualifier   protection          -
                    /type=$protection
        qualifier   crlf
        qualifier   lf
        ! /CONTIGUOUS (Phase 113's probe round 2): the output in one run of
        ! blocks on a volume, or the copy fails at its open.
        qualifier   contiguous
        ! /ALLOCATION=n: the output is made with n blocks, if the input
        ! has fewer.
        qualifier   allocation          -
                    /type=$integer
        ! /[NO]CONCATENATE: several inputs to an output naming one file
        ! make one file (the default) or one each (docs/planning/PHASE-139 -
        ! file selection qualifiers.md, C.1).
        qualifier   concatenate
        ! govax's (docs/PHASE-86; rms/copyformat.go): what a host file is to be
        ! on the volume, named as in FDL's RECORD section, since a host file
        ! can't say what records it holds.
        qualifier   record_format       -
                    /type=$string
        qualifier   record_size         -
                    /type=$integer
        qualifier   carriage_control    -
                    /type=$string
        qualifier   control_field_size  -
                    /type=$integer
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the input files are taken.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm
        disallow    crlf and lf

    !
    ! govax-native extension (docs/planning/PHASE-27 - MACRO32 objects.md
    ! subtask 10, internal/console + internal/asm + internal/rms): MACRO
    ! assembles a MACRO-32 source file into a VAX object module. SOURCE carries
    ! its own HOST qualifier, the same parameter-scoped one COPY uses; without
    ! it, the file-name rules in internal/rms/location.go decide whether SOURCE
    ! is a host file or a file on a mounted volume. OBJECT is VMS MACRO's own
    ! /[NO]OBJECT[=file]: with no value (the empty default), or no
    ! qualifier at all, the object is the source's name with type OBJ.
    ! LIBRARY (docs/planning/PHASE-28 - MACRO32 macros.md subtask 9) names macro
    ! libraries to search ahead of STARLET.MLB. It is positional (Phase 113,
    ! subtask 5): after an element with no value it makes that element a
    ! library, VMS's "PROG+LIB/LIBRARY"; with a value, after the verb or an
    ! element, it names the libraries itself, govax's older form.
    ! LIST (docs/planning/PHASE-29 - MACRO 32 listings.md subtask 5) is VMS
    ! MACRO's /[NO]LIST[=file]: off unless given, and with no value (the empty
    ! default) the listing is the source's name with type LIS. SHOW (subtask 7)
    ! is VMS MACRO's /SHOW=(option,...) and /NOSHOW=(option,...), the listing
    ! options set for the whole listing. CROSS_REFERENCE (subtask 9) is VMS
    ! MACRO's /[NO]CROSS_REFERENCE[=(option,...)]: the listing's cross
    ! reference, of SYMBOLS and MACROS unless options say which. ENABLE and
    ! DISABLE (subtask 11) are VMS MACRO's /ENABLE=(function,...) and
    ! /DISABLE=(function,...), .ENABLE's functions at the start, and DEBUG
    ! is /[NO]DEBUG[=(ALL|SYMBOLS|TRACEBACK|NONE)]. UPDATE (Phase 117,
    ! subtask 8) is VMS MACRO's /[NO]UPDATE[=(file,...)]: SUMSLP's update
    ! files applied to the source it follows (internal/sumslp); after the
    ! verb it is %DCL-W-IVQLOC, as VMS 7.1's (testdata/sum117's M11), which
    ! the handler says. OBJECT and LIST are positional, as VMS's are: after
    ! an element they are its assembly's alone (M04).
    !
    verb macro

        parameter   source              -
                    /type=$file/list          -
                    /joinable                   -
                    /prompt="Source"
        qualifier   host                -
                    /parameter=source

        qualifier   object              -
                    /parameter=source           -
                    /placement=positional       -
                    /type=$string               -
                    /default=""
        qualifier   library             -
                    /parameter=source           -
                    /placement=positional       -
                    /type=$string/list          -
                    /default=""
        qualifier   list                -
                    /parameter=source           -
                    /placement=positional       -
                    /type=$string               -
                    /default=""
        qualifier   show                -
                    /type=$string/list
        qualifier   cross_reference     -
                    /type=$string/list          -
                    /default=""
        qualifier   enable              -
                    /type=$string/list
        qualifier   disable             -
                    /type=$string/list
        qualifier   debug               -
                    /type=$string/list          -
                    /default=""
        qualifier   update              -
                    /parameter=source           -
                    /placement=positional       -
                    /type=$string/list          -
                    /default=""

    !
    ! MESSAGE (docs/planning/PHASE-214 - message utility.md, subtask 4;
    ! internal/dclcmd + internal/message): VMS's Message utility. It
    ! compiles message source files into one object module, which LINK
    ! makes a message section of. SOURCE is a list, and its files are one
    ! compilation whether plus signs or commas separate them. A name with no
    ! type has the type MSG. /HOST says the sources are host files.
    !
    ! OBJECT and LIST are VMS's /[NO]OBJECT[=file] and /[NO]LIST[=file]: an
    ! object module unless /NOOBJECT, a listing only when asked, each named
    ! for the first source unless a file is given. SYMBOLS and TEXT are
    ! /[NO]SYMBOLS and /[NO]TEXT, which leave the global symbols or the
    ! message section out of the module. FILE_NAME is /FILE_NAME=file: the
    ! module holds a pointer to that message file in place of the text, so
    ! it may not be given with /TEXT (VMS 7.1's %DCL-W-CONFLICT,
    ! testdata/msg214's C05). VAX is accepted and does nothing, as on a
    ! VAX.
    !
    verb message

        parameter   source              -
                    /type=$file/list          -
                    /joinable                   -
                    /prompt="File"
        qualifier   host                -
                    /parameter=source

        qualifier   object              -
                    /type=$string               -
                    /default=""
        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   symbols
        qualifier   text
        qualifier   file_name           -
                    /type=$string
        qualifier   vax/nonegatable

        disallow    file_name and text

    !
    ! govax-native extension (docs/planning/PHASE-74 - FORTRAN plan.md, Decision
    ! 18; internal/console + internal/fortran + internal/rms): FORTRAN
    ! compiles FORTRAN source files into object modules, the compiler's
    ! MACRO-32 assembled in the same command (docs/planning/PHASE-138 -
    ! FORTRAN object by default.md). SOURCES is a comma-separated list,
    ! each compiled to its own object, and its /HOST applies to each, as
    ! LINK's does to its objects. OBJECT is /[NO]OBJECT[=file]: with no
    ! value (the empty default), or no qualifier at all, the object is the
    ! source's name with type OBJ, and /NOOBJECT writes none. MACRO is
    ! /[NO]MACRO[=file], the MACRO-32 source written too, only when asked
    ! (or by /DEBUG with SYMBOLS, which the debugger reads): with no value,
    ! the source's name with type MAR. EXTEND_SOURCE and
    ! D_LINES are VAX FORTRAN's /[NO]EXTEND_SOURCE (statements to column
    ! 132) and /[NO]D_LINES (compile the debugging lines), and
    ! CONTINUATIONS is /CONTINUATIONS=n, the most continuation lines a
    ! statement may have (0 to 99; 19 when not given). I4 is /[NO]I4:
    ! INTEGER and LOGICAL with no length are 4 bytes, or with /NOI4 2.
    ! G_FLOATING is /[NO]G_FLOATING: REAL*8 is D_floating, or with
    ! /G_FLOATING G_floating. ALIGN is /ALIGN[=value] or /NOALIGN, how
    ! structures and common blocks are laid out (docs/PHASE-82): no value
    ! is ALL, a value is ALL, NONE, a rule, or class=rule, and a list of
    ! them is in parentheses. OPTIMIZE is /[NO]OPTIMIZE: run the optimizer's
    ! passes (docs/PHASE-84), which the command does unless told not to. LIST is
    ! /[NO]LIST[=file], a listing (docs/PHASE-85; empty default: the source's name
    ! with type LIS), and SHOW is /[NO]SHOW[=(keyword,...)], what it holds, and CROSS_REFERENCE
    ! is /[NO]CROSS_REFERENCE, where each name is mentioned. CHECK is /[NO]CHECK[=(keyword,...)], what the
    ! compiled code looks out for (sema.Checks), and WARNINGS is /[NO]WARNINGS[=(keyword,...)], what
    ! the compiler says beyond errors (diag.Warnings), and STANDARD is /[NO]STANDARD[=(keyword,...)], what
    ! to flag as an extension to FORTRAN-77 (sema.Conformance), DEBUG is /[NO]DEBUG[=(keyword,...)], what
    ! MACRO is to write for the debugger (fortran.Debug), and F77 is /[NO]F77, FORTRAN-66's reading
    ! of what FORTRAN-77 changed, and RECURSIVE is /[NO]RECURSIVE, every
    ! subprogram recursive, as if each said RECURSIVE (docs/PHASE-89). F90 is
    ! /[NO]F90, Fortran 90's reading of the texts it and VAX FORTRAN read
    ! differently (docs/PHASE-99, Decision 2; the default is the source's form:
    ! free form /F90, fixed /NOF90), and SOURCE_FORM is /SOURCE_FORM=FREE or
    ! FIXED, the form of the files named whatever their types say (Decision 3).
    ! MODULE is /MODULE=directory, where module files (NAME.F90$MOD) are
    ! written and looked for first, and MODULE_PATH is /MODULE_PATH=(dir,...),
    ! the directories looked in last (docs/PHASE-106, subtask 5).
    ! Elements joined by + are one compilation
    ! (docs/PHASE-83, subtask 3), and LIBRARY is positional, as LINK's: the
    ! element is a text library that compilation's INCLUDE '(module)'
    ! statements search ("FORTRAN PROG+MYLIB/LIBRARY").
    !
    type fortran_source_form
        keyword free
        keyword fixed

    verb fortran

        parameter   sources             -
                    /type=$string/list          -
                    /joinable                   -
                    /prompt="File"
        qualifier   host                -
                    /parameter=sources
        qualifier   library             -
                    /parameter=sources          -
                    /placement=positional

        qualifier   macro               -
                    /type=$string               -
                    /default=""
        qualifier   extend_source
        qualifier   d_lines
        qualifier   i4
        qualifier   f77
        qualifier   recursive
        qualifier   f90
        qualifier   source_form         -
                    /type=fortran_source_form
        qualifier   g_floating
        qualifier   align               -
                    /type=$any/list             -
                    /default=""
        qualifier   optimize
        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   show                -
                    /type=$any/list             -
                    /default=""
        qualifier   cross_reference
        qualifier   check               -
                    /type=$any/list             -
                    /default=""
        qualifier   warnings            -
                    /type=$any/list             -
                    /default=""
        qualifier   standard            -
                    /type=$any/list             -
                    /default=""
        qualifier   debug               -
                    /type=$any/list             -
                    /default=""
        qualifier   object              -
                    /type=$string               -
                    /default=""
        qualifier   continuations       -
                    /type=$integer
        qualifier   module              -
                    /type=$string
        qualifier   module_path         -
                    /type=$string/list

    !
    ! govax-native extension (docs/planning/PHASE-119 - PLI support.md,
    ! Decision 17; internal/console + internal/pli + internal/rms): PLI
    ! compiles PL/I source programs into MACRO-32 source files, which MACRO
    ! assembles. SOURCES is a comma-separated list, each element its own
    ! compilation, and its /HOST applies to each. Elements joined by + are
    ! one compilation, read as one text, and LIBRARY is positional, as
    ! FORTRAN's: the element is a text library that compilation's
    ! %INCLUDE module; statements search. OBJECT is /[NO]OBJECT[=file]:
    ! the compiler's MACRO assembled in the same command, as VAX-11 PL/I's
    ! default (docs/planning/PHASE-132 - PLI compiler usability.md,
    ! Decision 3); with no value (the empty default), or no qualifier at
    ! all, the object is the source's name with type OBJ, and /NOOBJECT
    ! writes none. MACRO is /[NO]MACRO[=file], the MACRO-32 source written
    ! too, only when asked: with no value, the source's name with type MAR.
    ! VARIANT is /VARIANT[=string], the value the preprocessor's
    ! VARIANT() returns (empty by default; a quoted value keeps its case).
    ! G_FLOAT is /[NO]G_FLOAT, Table 8-3's formats: FLOAT of 25 to 53
    ! bits is D_floating, or with /G_FLOAT G_floating, and only /G_FLOAT
    ! allows H_floating (Phase 123). OPTIMIZE is /[NO]OPTIMIZE: run the
    ! optimizer's passes (docs/planning/PHASE-131 - PLI optimizer.md),
    ! which the command does unless told not to. LIST is /[NO]LIST[=file]:
    ! the listing (internal/pli/listing), by default the source's name with
    ! type LIS; with neither /LIST nor /NOLIST a batch job makes one, as the
    ! 1983 manual's 3.2 says. SHOW is /SHOW[=(option,...)], Table 3-1's
    ! options: what the listing holds, and with NOTERMINAL, no messages on
    ! SYS$OUTPUT (docs/planning/PHASE-132 - PLI compiler usability.md).
    ! CROSS_REFERENCE is /[NO]CROSS_REFERENCE: each block's cross reference
    ! in the listing, implying /LIST and /SHOW=MAP. CHECK is
    ! /[NO]CHECK[=(ALL,NONE,[NO]BOUNDS)]: subscripts and SUBSTR's arguments
    ! checked when the program runs, a failure ERROR with ONCODE
    ! PLI$_SUBRANGEn, SUBSTR2, or SUBSTR3. WARNINGS is /[NO]WARNINGS:
    ! /NOWARNINGS keeps warnings off SYS$OUTPUT. ERROR_LIMIT is
    ! /[NO]ERROR_LIMIT[=n]: the compilation stops after n errors and
    ! warnings (100; /NOERROR_LIMIT 1000). MACHINE_CODE is
    ! /[NO]MACHINE_CODE[=AFTER|BEFORE|INTERSPERSED]: the code in the
    ! listing, implying /LIST. DEBUG is /[NO]DEBUG[=(option,...)], FORTRAN's
    ! keywords: with SYMBOLS, MACRO's debugger records and the compiler's
    ! table for the debugger, the MACRO file written too.
    ! Each later qualifier arrives with the phase that needs it.
    !
    verb pli

        parameter   sources             -
                    /type=$string/list          -
                    /joinable                   -
                    /prompt="File"
        qualifier   host                -
                    /parameter=sources
        qualifier   library             -
                    /parameter=sources          -
                    /placement=positional

        qualifier   macro               -
                    /type=$string               -
                    /default=""
        qualifier   variant             -
                    /type=$string               -
                    /default=""
        qualifier   g_float
        qualifier   optimize
        qualifier   object              -
                    /type=$string               -
                    /default=""
        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   show                -
                    /type=$any/list             -
                    /default=""
        qualifier   cross_reference
        qualifier   check               -
                    /type=$any/list             -
                    /default=""
        qualifier   warnings
        qualifier   error_limit         -
                    /type=$string               -
                    /default=""
        qualifier   machine_code        -
                    /type=$string               -
                    /default=""
        qualifier   debug               -
                    /type=$any/list             -
                    /default=""

    !
    ! govax-native extension (docs/planning/PHASE-30 - LINK.md, internal/console
    ! + internal/link): LINK links object modules into a VMS executable
    ! image. OBJECTS is a comma-separated list, and its /HOST applies to
    ! each, as MACRO's does to its source. EXECUTABLE is VMS LINK's own
    ! /[NO]EXECUTABLE[=file] (empty default: the first object's name with
    ! type EXE), and TRACEBACK is on unless /NOTRACEBACK. DEBUG is
    ! /[NO]DEBUG (docs/planning/PHASE-29 - MACRO 32 listings.md, subtask 16):
    ! the objects' debugger records go into the image too; its value, VMS's
    ! user-written debugger module, is refused. /NOSYSLIB
    ! skips IMAGELIB.OLB and STARLET.OLB, as VMS LINK's does. MAP is
    ! /[NO]MAP[=file] (empty default: the first object's name with type
    ! MAP), and /BRIEF makes the map brief, /FULL full (docs/PHASE-68,
    ! subtask 8; the two conflict). LIBRARY, INCLUDE,
    ! SELECTIVE_SEARCH, and OPTIONS are positional: each belongs to the
    ! file it follows ("LINK MAIN,MYLIB/LIBRARY,PROG/OPTIONS").
    ! SHAREABLE is /SHAREABLE[=file] (docs/PHASE-68, subtask 5): a
    ! shareable image, named by its value or as EXECUTABLE says.
    ! SYMBOL_TABLE is /SYMBOL_TABLE[=file] (subtask 6): the image's
    ! global symbol table as an object module file, NAME.STB by default.
    ! USERLIBRARY is /[NO]USERLIBRARY[=(table,...)] (subtask 12): the
    ! tables (PROCESS, GROUP, SYSTEM, ALL, NONE) whose LNK$LIBRARY names
    ! name default user libraries; ALL when it's left out.
    !
    verb link

        parameter   objects             -
                    /type=$file/list          -
                    /prompt="Object"
        qualifier   host                -
                    /parameter=objects
        qualifier   library             -
                    /parameter=objects          -
                    /placement=positional
        qualifier   include             -
                    /parameter=objects          -
                    /placement=positional       -
                    /type=$string/list
        qualifier   selective_search    -
                    /parameter=objects          -
                    /placement=positional
        qualifier   options             -
                    /parameter=objects          -
                    /placement=positional

        qualifier   executable          -
                    /type=$string               -
                    /default=""
        qualifier   shareable           -
                    /type=$string               -
                    /default=""
        qualifier   symbol_table        -
                    /type=$string               -
                    /default=""
        qualifier   traceback
        qualifier   debug               -
                    /type=$string               -
                    /default=""
        qualifier   syslib
        qualifier   map                 -
                    /type=$string               -
                    /default=""
        qualifier   brief
        qualifier   full
        qualifier   userlibrary         -
                    /type=$string/list          -
                    /default=""

    !
    ! docs/planning/PHASE-38 - ANALYZE OBJ.md (internal/anl,
    ! internal/dclcmd/analyze.go): ANALYZE/OBJECT describes object files as
    ! VMS's ANALYZE does. Each kind of analysis is a qualifier that switches to
    ! its own syntax: /OBJECT here, /IMAGE below. FILES may
    ! be host files or volume files (HOST forces the host). OUTPUT is
    ! /OUTPUT[=file] (empty default: NAME.ANL beside the input); without
    ! it the report goes to the console. DBG, EOM, GSD, LNK, MHD, TBT,
    ! and TIR limit the records shown; INCLUDE names modules of an object
    ! library (empty default: every module).
    !
    syntax analyze_object
        parameter   files               -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   host                -
                    /parameter=files
        qualifier   output              -
                    /type=$string               -
                    /default=""
        qualifier   dbg
        qualifier   eom
        qualifier   gsd
        qualifier   lnk
        qualifier   mhd
        qualifier   tbt
        qualifier   tir
        qualifier   include             -
                    /type=$string/list          -
                    /default=""

    !
    ! docs/planning/PHASE-40 - ANALYZE IMAGE.md: ANALYZE/IMAGE describes image
    ! files. FILES and HOST are as ANALYZE/OBJECT's; OUTPUT's empty default is
    ! NAME.ANI beside the input. HEADER limits the report to the image header;
    ! FIXUP_SECTION asks for the fixup section with it (both, without
    ! either).
    !
    syntax analyze_image
        parameter   files               -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   host                -
                    /parameter=files
        qualifier   output              -
                    /type=$string               -
                    /default=""
        qualifier   header
        qualifier   fixup_section

    !
    ! Phase 88: ANALYZE/RMS_FILE describes RMS files. OUTPUT's empty default
    ! is SYS$OUTPUT, or NAME.FDL beside the input with /FDL. CHECK is the
    ! report without another's name; FDL, STATISTICS, and SUMMARY each
    ! choose theirs.
    !
    syntax analyze_rms_file
        parameter   files               -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   host                -
                    /parameter=files
        qualifier   output              -
                    /type=$string               -
                    /default=""
        qualifier   check
        qualifier   fdl
        qualifier   statistics
        qualifier   summary

    !
    ! Phase 163: ANALYZE/DISK_STRUCTURE checks a mounted volume's structure
    ! (Console.AnalyzeDiskStructure, internal/anldisk). DEVICE is the
    ! device; OUTPUT sends the messages to a file (empty default:
    ! SYS$OUTPUT), LIST adds the index file's listing (empty default:
    ! SYS$OUTPUT).
    !
    syntax analyze_disk_structure
        parameter   device              -
                    /type=$name                 -
                    /prompt="Device"
        qualifier   output              -
                    /type=$string               -
                    /default=""
        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   repair
        qualifier   confirm
        qualifier   usage               -
                    /type=$string               -
                    /default=""
        qualifier   homeblocks
        qualifier   read_check
        qualifier   record_attributes

    verb analyze
        qualifier object/syntax=analyze_object
        qualifier image/syntax=analyze_image
        qualifier rms_file/syntax=analyze_rms_file
        qualifier disk_structure/syntax=analyze_disk_structure

    !
    ! govax-native extension (docs/planning/PHASE-28 - MACRO32 macros.md subtask
    ! 7, internal/console + internal/lbr): LIBRARY creates, changes, extracts
    ! from, and lists macro (.MLB) and object (.OLB) libraries, in the style of
    ! VMS's LIBRARIAN. LIBRARY and INPUTS each carry their own HOST qualifier,
    ! as COPY's parameters do. With input files and no operation named,
    ! they replace modules of the same names (LIBRARIAN's default
    ! /REPLACE). DELETE and EXTRACT take module names, which may hold * and
    ! %. LIST is /LIST[=file] (empty default: the console). MACRO, OBJECT,
    ! SHARE (a shareable image symbol table library, whose inputs are
    ! shareable images: docs/PHASE-68, subtask 12), or TEXT (a text library,
    ! a module per input file: docs/PHASE-83, subtask 3), or HELP (a help
    ! library, a module per level-1 key: docs/PHASE-90, subtask 3) picks a new library's
    ! type; SQUEEZE is on unless /NOSQUEEZE. MODULE is positional, the
    ! module's name for the text file it follows, by default the file's name.
    ! CREATE may take (BLOCKS:n,GLOBALS:n,HISTORY:n,KEYSIZE:n,MODULES:n).
    ! HISTORY lists the library's update history with LIST, and DATA is
    ! /DATA=REDUCE or /DATA=EXPAND (docs/PHASE-90, subtask 11e). ONLY
    ! names the modules LIST lists, which may hold * and %.
    !
    verb library

        parameter   library             -
                    /type=$file               -
                    /prompt="Library"
        qualifier   host                -
                    /parameter=library

        parameter   inputs              -
                    /type=$file/list
        qualifier   host                -
                    /parameter=inputs
        qualifier   module              -
                    /parameter=inputs           -
                    /placement=positional       -
                    /type=$string

        qualifier   create              -
                    /type=$string/list          -
                    /default=""
        qualifier   insert
        qualifier   replace
        qualifier   delete              -
                    /type=$string/list
        qualifier   extract             -
                    /type=$string/list
        qualifier   output              -
                    /type=$string
        qualifier   list                -
                    /type=$string               -
                    /default=""
        qualifier   only                -
                    /type=$string/list
        qualifier   full
        qualifier   names
        qualifier   width               -
                    /type=$integer
        qualifier   macro
        qualifier   object
        qualifier   squeeze
        qualifier   selective_search
        qualifier   log
        qualifier   share
        qualifier   text
        qualifier   help
        qualifier   history
        qualifier   data                -
                    /type=$string
        disallow    macro and share
        disallow    object and share
        disallow    text and macro
        disallow    text and object
        disallow    text and share
        disallow    help and macro
        disallow    help and object
        disallow    help and share
        disallow    help and text

    !
    ! govax-native extension (docs/planning/PHASE-22 - ODS2.md subtask 18,
    ! internal/rms + internal/console): RENAME is VMS DCL's RENAME -- renames or
    ! moves files on a mounted volume, never across volumes. INPUTS is a comma-
    ! separated list whose device and directory carry over from one item
    ! to the next; OUTPUT's missing fields come from each input file's own
    ! name, and "*" in its name, type, or version means the input's. /LOG
    ! reports each file renamed. NEW_VERSION is on unless /NONEW_VERSION:
    ! without it, a file keeps its version even when the input named none.
    !
    verb rename

        parameter   inputs              -
                    /type=$file/list          -
                    /prompt="From"
        parameter   output              -
                    /type=$file               -
                    /prompt="To"

        qualifier   log
        qualifier   new_version
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the input files are taken.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    !
    ! docs/planning/PHASE-37 - DCL grammar.md: the console's former fixed
    ! commands, which until then dispatch.go's fixedCommands table matched by
    ! their first four characters and parsed by hand. Their old spellings are
    ! verbs or aliases here, so each still works, and an exact spelling wins
    ! over an abbreviation (S is STEP, D is DEPOSIT). An $expression is a
    ! console expression, evaluated by the handler (expr.go).
    !
    ! CANCEL cancels the wakeups scheduled for a process ($CANWAK), RUN
    ! (Process)'s /DELAY, /SCHEDULE, and /INTERVAL among them
    ! (docs/planning/PHASE-174 - RUN process.md, Decision 8): by name, or
    ! by its hexadecimal PID with /IDENTIFICATION, the current process
    ! with neither. The debugger's CANCEL commands are debug.dcl's.
    verb cancel
        qualifier   identification      -
                    /type=$string
        parameter   process_name        -
                    /type=$string

    ! STOP deletes a process (and its subprocesses): by name, or by its
    ! hexadecimal PID with /IDENTIFICATION, as SHOW PROCESS names one.
    ! With neither, it ends every command procedure (docs/PHASE-50,
    ! subtask 18). /IMAGE ends the process's image instead, and
    ! /EXIT[=mode] (the default) or /NOEXIT says which exit handlers run
    ! before the deletion (docs/PHASE-51).
    verb stop
        qualifier   identification      -
                    /type=$string
        qualifier   image/nonegatable
        qualifier   exit                -
                    /type=$string/default=EXECUTIVE_MODE
        parameter   process_name        -
                    /type=$string
        ! STOP/QUEUE (Phase 98): a queue, or with /MANAGER its manager.
        qualifier   queue/syntax=stop_queue

    ! The queue commands (docs/planning/PHASE-98 - batch queues.md,
    ! Decision 10; internal/dclcmd/queues.go and showqueue.go): batch
    ! queues and their manager. INITIALIZE/QUEUE, START/QUEUE, STOP/QUEUE,
    ! SET QUEUE, DELETE/QUEUE, and SHOW QUEUE are each a syntax of its
    ! own, reached by /QUEUE (or SET's and SHOW's QUEUE keyword), and
    ! /MANAGER switches START's, STOP's, and SHOW's to the manager's. The
    ! queue's attributes are the same qualifiers in INITIALIZE/QUEUE,
    ! START/QUEUE, and SET QUEUE. A qualifier VMS has that govax doesn't
    ! keep is DCL's IVQUAL (Decision 1).
    !
    ! A printer queue (docs/planning/PHASE-161 - print queues.md, subtask
    ! 8) is INITIALIZE/QUEUE without /BATCH: its printer (/ON), /DEFAULT,
    ! /SEPARATE, its forms, and the rest. A batch queue's job limit,
    ! working set, and CPU times on a printer queue, and a printer queue's
    ! options on a batch queue, are DCL's CONFLICT, as VMS 7.1's were
    ! (A.4's Q15, Q16, Q20); START/QUEUE and SET QUEUE can't know the
    ! queue's kind, and the queue manager removes them (JBC$_ITMREMOVED).
    ! SET QUEUE has no /ON, /LIBRARY, or /PROCESSOR, as VMS 7.1's hasn't.
    type queue_device
        keyword printer
        keyword server
        keyword terminal

    syntax initialize_queue
        parameter   queue_name          -
                    /type=$string               -
                    /prompt="Queue name"
        qualifier   batch
        qualifier   start
        qualifier   job_limit/type=$integer
        qualifier   base_priority/type=$integer
        qualifier   owner_uic/type=$uic
        qualifier   protection/type=$protection
        qualifier   wsdefault/type=$integer
        qualifier   wsquota/type=$integer
        qualifier   wsextent/type=$integer
        qualifier   cpudefault/type=$string
        qualifier   cpumaximum/type=$string
        qualifier   retain/type=$string
        qualifier   description/type=$string
        qualifier   characteristics/type=$string/list
        qualifier   on/type=$string
        qualifier   library/type=$string/nonegatable
        qualifier   processor/type=$string/nonegatable
        qualifier   default/type=$string/list
        qualifier   separate/type=$string/list
        qualifier   form_mounted/type=$string
        qualifier   record_blocking
        qualifier   schedule/type=$string/list
        qualifier   block_limit/type=$string/list
        qualifier   enable_generic
        ! /GENERIC[=(queue,...)] (Phase 161): a generic printer queue,
        ! whose jobs go to the queues named, or with none to any printer
        ! queue /ENABLE_GENERIC; it has no device or printer options.
        qualifier   generic/type=$string/list/optional_value
        ! /DEVICE[=PRINTER | SERVER | TERMINAL]: an execution queue for a
        ! device, which without /BATCH is what the queue is. Every such
        ! queue of govax's is a printer queue, whatever the keyword.
        ! VMS 7.1's queue manager refused /BATCH/DEVICE (JBC$_INCQUETYP)
        ! and took /NOBATCH/NODEVICE (testdata/dcl211b's K17 and K18).
        qualifier   device/type=queue_device/optional_value
        disallow    (cpudefault or cpumaximum or job_limit or wsdefault or wsextent or wsquota) and not batch
        disallow    (default or on or separate or form_mounted or library or processor or record_blocking or schedule or block_limit or enable_generic) and generic
        disallow    (default or separate or form_mounted or library or processor or record_blocking or schedule or block_limit or enable_generic) and batch

    verb start
        qualifier   queue/syntax=start_queue

    syntax start_queue
        parameter   queue_name          -
                    /type=$string               -
                    /prompt="Queue name"
        qualifier   manager/syntax=start_queue_manager
        qualifier   job_limit/type=$integer
        qualifier   base_priority/type=$integer
        qualifier   owner_uic/type=$uic
        qualifier   protection/type=$protection
        qualifier   wsdefault/type=$integer
        qualifier   wsquota/type=$integer
        qualifier   wsextent/type=$integer
        qualifier   cpudefault/type=$string
        qualifier   cpumaximum/type=$string
        qualifier   retain/type=$string
        qualifier   description/type=$string
        qualifier   characteristics/type=$string/list
        qualifier   on/type=$string
        qualifier   library/type=$string/nonegatable
        qualifier   processor/type=$string/nonegatable
        qualifier   default/type=$string/list
        qualifier   separate/type=$string/list
        qualifier   form_mounted/type=$string
        qualifier   record_blocking
        qualifier   schedule/type=$string/list
        qualifier   block_limit/type=$string/list
        qualifier   enable_generic
        qualifier   generic/type=$string/list/optional_value

    ! START/QUEUE/MANAGER [directory]: the directory is recorded and
    ! shown; the database is the host file (Decision 3).
    syntax start_queue_manager
        parameter   directory           -
                    /type=$string

    syntax stop_queue
        parameter   queue_name          -
                    /type=$string               -
                    /prompt="Queue name"
        qualifier   next
        qualifier   reset
        qualifier   manager/syntax=stop_queue_manager
        qualifier   entry/type=$integer
        ! /REQUEUE[=queue]/ENTRY=n [/HOLD] (subtask 10): the executing
        ! job stopped and requeued, to its own queue or the one named; a
        ! batch queue's needs /ENTRY, and /REQUEUE goes with neither /NEXT
        ! nor /RESET, which the handler checks (the empty default, which
        ! lets /REQUEUE go without a value, makes it present to a
        ! disallow).
        qualifier   requeue/type=$string/default=""
        qualifier   hold
        ! /ABORT (Phase 161, subtask 8): the job the printer queue is
        ! printing ended, JBC$_NOSUCHJOB when it prints none.
        qualifier   abort
        disallow    any2(next, reset, entry)
        disallow    any2(next, reset, hold)
        disallow    any2(next, reset, abort)
        disallow    abort and (requeue or hold)

    syntax stop_queue_manager
        qualifier   cluster

    syntax delete_queue
        parameter   queue_name          -
                    /type=$string               -
                    /prompt="Queue name"

    ! The queue characteristics (Phase 158; internal/dclcmd's
    ! characteristics.go): a number from 0 to 127 and the name it is
    ! given, a queue's /CHARACTERISTICS, and SHOW QUEUE/CHARACTERISTICS.
    syntax define_characteristic
        parameter   name                -
                    /type=$string               -
                    /prompt="Characteristic name"
        parameter   number              -
                    /type=$string               -
                    /prompt="Characteristic number"

    ! The forms (Phase 161, subtask 8; internal/dclcmd's forms.go): a
    ! name and a number from 0 to 9999, a page's length, width, and
    ! margins, its stock, and what a long line does. /SETUP and
    ! /PAGE_SETUP name device control modules, which govax hasn't
    ! (Decision 1).
    syntax define_form
        parameter   name                -
                    /type=$string               -
                    /prompt="Form name"
        parameter   number              -
                    /type=$string               -
                    /prompt="Form number"
        qualifier   description/type=$string
        qualifier   length/type=$integer
        qualifier   width/type=$integer
        qualifier   margin/type=$string/list
        qualifier   stock/type=$string
        qualifier   truncate
        qualifier   wrap
        qualifier   sheet_feed
        qualifier   setup/type=$string/list
        qualifier   page_setup/type=$string/list

    syntax delete_form
        parameter   name                -
                    /type=$string               -
                    /prompt="Form name"
        qualifier   log

    ! DELETE/INTRUSION_RECORD source (docs/planning/PHASE-184 - web
    ! terminal milestone.md, Decision 2): internal/dclcmd/intrusion.go.
    syntax delete_intrusion_record
        parameter   source              -
                    /type=$string               -
                    /prompt="Source"

    syntax delete_characteristic
        parameter   name                -
                    /type=$string               -
                    /prompt="Characteristic name"
        qualifier   log

    syntax show_queue_characteristics
        parameter   name                -
                    /type=$string

    syntax set_queue
        parameter   queue_name          -
                    /type=$string               -
                    /prompt="Queue name"
        qualifier   job_limit/type=$integer
        qualifier   base_priority/type=$integer
        qualifier   owner_uic/type=$uic
        qualifier   protection/type=$protection
        qualifier   wsdefault/type=$integer
        qualifier   wsquota/type=$integer
        qualifier   wsextent/type=$integer
        qualifier   cpudefault/type=$string
        qualifier   cpumaximum/type=$string
        qualifier   retain/type=$string
        qualifier   description/type=$string
        qualifier   characteristics/type=$string/list
        qualifier   default/type=$string/list
        qualifier   separate/type=$string/list
        qualifier   form_mounted/type=$string
        qualifier   record_blocking
        qualifier   schedule/type=$string/list
        qualifier   block_limit/type=$string/list
        qualifier   enable_generic

    ! SHOW QUEUE [name]: VMS 7.1's has no /USER_NAME (the probe's A.4).
    syntax show_queue
        parameter   queue_name          -
                    /type=$string
        qualifier   batch
        qualifier   all_jobs
        qualifier   full
        qualifier   brief
        qualifier   summary
        qualifier   by_job_status       -
                    /type=$string/list
        qualifier   manager/syntax=show_queue_manager
        qualifier   characteristics/syntax=show_queue_characteristics
        ! /DEVICE[=PRINTER] and /GENERIC (Phase 161): the printer queues,
        ! and the generic ones; /FORM the forms.
        qualifier   device/type=$string/default=PRINTER
        qualifier   generic
        ! /OUTPUT[=file] writes the display to a file; /NOOUTPUT
        ! displays nothing.
        qualifier   output              -
                    /type=$string/default=""
        qualifier   form/syntax=show_queue_form

    ! SHOW QUEUE/FORM [name] [/FULL] (Phase 161, subtask 8): the forms.
    syntax show_queue_form
        parameter   name                -
                    /type=$string
        qualifier   full
        qualifier   brief

    syntax show_queue_manager
        qualifier   full

    ! The job commands (docs/planning/PHASE-98 - batch queues.md, subtask
    ! 7; internal/dclcmd/jobs.go): SUBMIT enters a job, SET ENTRY changes
    ! one, DELETE/ENTRY deletes one, SHOW ENTRY shows them. SUBMIT's files
    ! are a list, "," between jobs' files and "+" within one, which VMS
    ! takes alike: every file is one job's.
    ! VAULT (docs/planning/PHASE-204 - tape vault.md, Decision 11):
    ! govax's own verb, not a VMS command, for the user's reels and disks
    ! in the vault (internal/dclcmd/vaultcmd.go). SHOW lists them, CREATE
    ! makes and initializes a reel, DELETE deletes one not in a drive.
    ! SHOW/USER of another user and SHOW/ALL need OPER.
    type vault_actions
        keyword     show                /syntax=vault_show
        keyword     create              /syntax=vault_create
        keyword     delete              /syntax=vault_delete

    verb vault
        parameter   action              -
                    /type=vault_actions -
                    /prompt="Action"

        syntax      vault_show
            parameter   label           -
                        /type=$name
            qualifier   user            -
                        /type=$any
            qualifier   all
            disallow    any2(user, all)

        syntax      vault_create
            parameter   label           -
                        /type=$name     -
                        /prompt="Label"
            qualifier   log

        syntax      vault_delete
            parameter   label           -
                        /type=$name     -
                        /prompt="Label"
            qualifier   log

    ! SYNCHRONIZE [job-name] [/ENTRY=n] [/QUEUE=name] (Phase 98, subtask 8;
    ! internal/dclshell/dclsync.go): wait for a job to end, its status the
    ! command's.
    ! REPLY [message] (docs/planning/PHASE-150 - operators and users.md,
    ! Decision 6): /ALL, /USERNAME, and /TERMINAL broadcast the message to
    ! users' terminals (internal/corevms/reply.go); /BELL, /URGENT, and
    ! /SHUTDOWN mark it; /NOTIFY, the default, tells the sender who was
    ! reached. /WAIT and /NODE are accepted and change nothing on one node.
    ! /URGENT and /SHUTDOWN together are DCL-W-CONFLICT, naming SHUTDOWN, as
    ! VMS V7.1's REPLY/ALL/URGENT/SHUTDOWN was (testdata/mu151, case O08).
    ! /INITIALIZE_TAPE=n and /BLANK_TAPE=n answer a tape ACP's request for
    ! a volume of a set (Phase 200, internal/corevms/tapevolume.go).
    verb reply
        parameter   text                -
                    /type=$string
        qualifier   all
        qualifier   username            -
                    /type=$any/list/optional_value
        qualifier   terminal            -
                    /type=$any/list
        qualifier   bell
        qualifier   urgent
        qualifier   shutdown
        qualifier   notify              -
                    /present
        qualifier   wait
        qualifier   node                -
                    /type=$any/list/default=""
        qualifier   enable              -
                    /type=$any/list/optional_value
        qualifier   disable             -
                    /type=$any/list/optional_value
        qualifier   temporary
        qualifier   status
        qualifier   to/type=$integer
        qualifier   abort/type=$integer
        qualifier   pending/type=$integer
        qualifier   initialize_tape/type=$integer
        qualifier   blank_tape/type=$integer
        qualifier   log
        disallow any2(all, username, terminal)
        disallow any2(to, abort, pending, initialize_tape, blank_tape)
        disallow any2(enable, disable)
        disallow shutdown and urgent

    verb request
        parameter   text                -
                    /type=$string       -
                    /prompt="Message"
        qualifier   reply
        qualifier   to                  -
                    /type=$any/list

    verb synchronize
        parameter   job_name            -
                    /type=$string
        qualifier   entry/type=$integer
        qualifier   queue/type=$string

    verb submit
        parameter   files               -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   queue/type=$string
        qualifier   after/type=$string
        qualifier   user/type=$string
        qualifier   parameters/type=$string/list
        qualifier   hold
        qualifier   log_file/type=$string/default=""
        qualifier   name/type=$string
        qualifier   keep
        qualifier   printer/type=$string/default=""
        qualifier   notify
        qualifier   priority/type=$integer
        qualifier   cputime/type=$string
        qualifier   wsdefault/type=$integer
        qualifier   wsquota/type=$integer
        qualifier   wsextent/type=$integer
        qualifier   restart
        qualifier   retain/type=$string
        qualifier   note/type=$string
        qualifier   identify
        qualifier   delete
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files the job runs.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    ! PRINT file[,...] (docs/planning/PHASE-161 - print queues.md,
    ! subtask 9; internal/dclcmd/print.go): a print job of the files on
    ! /QUEUE's queue (/DEVICE is the same), SYS$PRINT by default. The file
    ! options are positional: after a file they are its own, before the
    ! files every file's. /REMOTE (DECnet) is DCL's CONFLICT, as VMS
    ! 7.1's was without a network (A.4's J39).
    type print_pages
        keyword all
        keyword one

    verb print
        parameter   files               -
                    /type=$file/list          -
                    /prompt="File"
        qualifier   burst/type=print_pages/optional_value -
                    /parameter=files            -
                    /placement=positional
        qualifier   copies/type=$integer -
                    /parameter=files            -
                    /placement=positional
        qualifier   delete -
                    /parameter=files            -
                    /placement=positional
        qualifier   feed -
                    /parameter=files            -
                    /placement=positional
        qualifier   flag/type=print_pages/optional_value -
                    /parameter=files            -
                    /placement=positional
        qualifier   header -
                    /parameter=files            -
                    /placement=positional
        qualifier   pages/type=$string/list -
                    /parameter=files            -
                    /placement=positional
        qualifier   passall -
                    /parameter=files            -
                    /placement=positional
        qualifier   setup/type=$string/list -
                    /parameter=files            -
                    /placement=positional
        qualifier   space -
                    /parameter=files            -
                    /placement=positional
        qualifier   trailer/type=print_pages/optional_value -
                    /parameter=files            -
                    /placement=positional
        qualifier   queue/type=$string
        qualifier   device/type=$string
        qualifier   after/type=$string
        qualifier   user/type=$string
        qualifier   parameters/type=$string/list
        qualifier   hold
        qualifier   name/type=$string
        qualifier   notify
        qualifier   priority/type=$integer
        qualifier   note/type=$string
        qualifier   identify
        qualifier   characteristics/type=$string/list
        qualifier   form/type=$string
        qualifier   job_count/type=$integer
        qualifier   lowercase
        qualifier   operator/type=$string
        qualifier   restart
        qualifier   retain/type=$string/optional_value
        qualifier   remote
        disallow    remote
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files the job prints.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        qualifier   confirm

    ! SET ENTRY n: a job's options. /REQUEUE moves a job not executing to
    ! another queue. A print job's options are PRINT's (Phase 161,
    ! subtask 9), not positional.
    syntax set_entry
        parameter   entry               -
                    /type=$string/list          -
                    /prompt="Entry"
        qualifier   hold
        qualifier   release
        qualifier   after/type=$string
        qualifier   parameters/type=$string/list
        qualifier   name/type=$string
        qualifier   priority/type=$integer
        qualifier   note/type=$string
        qualifier   log_file/type=$string
        qualifier   cputime/type=$string
        qualifier   requeue/type=$string
        qualifier   burst/type=print_pages/optional_value
        qualifier   copies/type=$integer
        qualifier   delete
        qualifier   feed
        qualifier   flag/type=print_pages/optional_value
        qualifier   header
        qualifier   pages/type=$string/list
        qualifier   passall
        qualifier   setup/type=$string/list
        qualifier   space
        qualifier   trailer/type=print_pages/optional_value
        qualifier   characteristics/type=$string/list
        qualifier   form/type=$string
        qualifier   job_count/type=$integer
        qualifier   lowercase
        qualifier   operator/type=$string
        qualifier   restart
        qualifier   retain/type=$string/optional_value

    ! DELETE/ENTRY=(n,...) [queue]: the entries, in queue if it is given.
    ! /LOG names each entry deleted.
    syntax delete_entry
        parameter   queue_name          -
                    /type=$string
        qualifier   entry/type=$string/list
        qualifier   log

    ! SHOW ENTRY [n,...]: jobs by number, or the user's.
    syntax show_entry
        parameter   entry               -
                    /type=$string/list
        qualifier   full
        qualifier   brief
        qualifier   user_name/type=$string

    ! INSTALL subcommand [file] (docs/planning/PHASE-94 - privileges.md,
    ! Decision 9; internal/dclcmd/install.go): the known file list. ADD
    ! (CREATE) makes an image known, with privileges of its own by
    ! /PRIVILEGED; REMOVE (DELETE) forgets it; LIST shows the list or one
    ! entry. ADD's other qualifiers are recorded and shown. ADD and REMOVE
    ! need CMKRNL.
    type install_types
        keyword     add                 /syntax=install_add/nonegatable
        keyword     create              /syntax=install_add/nonegatable
        keyword     remove              /syntax=install_remove/nonegatable
        keyword     delete              /syntax=install_remove/nonegatable
        keyword     list                /syntax=install_list/nonegatable

    verb install
        parameter   subcommand          -
                    /type=install_types         -
                    /prompt="Subcommand"

    syntax install_add
        parameter   file                -
                    /type=$string               -
                    /prompt="File"
        qualifier   privileged          -
                    /type=$any/list
        qualifier   open
        qualifier   header_resident
        qualifier   shared
        qualifier   protected
        qualifier   writeable
        qualifier   accounting
        qualifier   execute_only
        qualifier   resident
        qualifier   purge

    syntax install_remove
        parameter   file                -
                    /type=$string               -
                    /prompt="File"

    syntax install_list
        parameter   file                -
                    /type=$string
        qualifier   full/nonegatable

    ! TIME runs a command and reports how long it took; with none, it
    ! prints the time of day.
    verb time
        parameter   command             -
                    /type=$rest_of_line

    ! HELP's topic words are the help library's to match, so they're the
    ! rest of the line ("HELP SHOW SYMBOL/ALL"), and its qualifiers come
    ! right after the verb ("HELP/NOPROMPT COPY /LOG" asks about /LOG).
    ! The qualifiers are VMS's (docs/PHASE-90, subtask 6); SEARCH, EXACT,
    ! HIGHLIGHT, WRAP, MESSAGE, and PAGE=SAVE are taken and refused, for a
    ! later phase.
    verb help
        qualifier   prompt
        qualifier   instructions
        qualifier   liblist
        qualifier   library             -
                    /type=$string
        qualifier   userlibrary         -
                    /type=$string/list          -
                    /default=""
        qualifier   output              -
                    /type=$string               -
                    /default=""
        qualifier   page                -
                    /type=$string/list          -
                    /default=""
        qualifier   search              -
                    /type=$string               -
                    /default=""
        qualifier   exact
        qualifier   highlight           -
                    /type=$string               -
                    /default=""
        qualifier   wrap
        qualifier   message
        parameter   topic               -
                    /type=$rest_of_line

    ! IF expression [THEN [$] command], DCL's IF (docs/PHASE-50, subtask
    ! 12): the handler reads the expression and finds THEN. Without THEN,
    ! the IF starts a block of THEN, ELSE, and ENDIF lines.
    verb if
        parameter   text                -
                    /type=$rest_of_line
    verb then
        parameter   command             -
                    /type=$rest_of_line
    verb else
        parameter   command             -
                    /type=$rest_of_line
    verb endif

    ! GOTO and GOSUB go to a label in a command procedure, and RETURN
    ! comes back from a GOSUB (subtasks 11 and 13).
    verb goto
        parameter   label               -
                    /type=$rest_of_line
    verb gosub
        parameter   label               -
                    /type=$rest_of_line
    verb return
        parameter   status              -
                    /type=$rest_of_line

    ! CALL[/OUTPUT=file] label [p1 ... p8] runs a subroutine of the same
    ! procedure, from its "label: SUBROUTINE" to its ENDSUBROUTINE, at a
    ! new command level. The handler reads the label and the parameters
    ! as @ reads its file and parameters.
    verb call
        qualifier   output              -
                    /type=$string
        parameter   text                -
                    /type=$rest_of_line
    verb subroutine
    verb endsubroutine

    ! DECK makes the records after it data, "$" or not, up to its end of
    ! file indicator: an EOD command, or /DOLLARS's string. EOD ends a
    ! run of data lines (subtask 16; internal/dclshell/dclinput.go).
    verb deck
        qualifier   dollars             -
                    /type=$string/nonegatable   -
                    /default=""
    verb eod

    ! DCL's file I/O (subtask 17; internal/dclshell/dclfile.go). OPEN
    ! opens a file and gives it a logical name, READ and WRITE read and
    ! write its records, and CLOSE closes it; SYS$INPUT, SYS$OUTPUT,
    ! SYS$ERROR, and SYS$COMMAND need no OPEN. /SHARE's keyword (READ or
    ! WRITE, WRITE when there is none) and each /ERROR and /END_OF_FILE
    ! label are read by the handlers. WRITE's data, after its qualifiers,
    ! is the rest of the line: expressions separated by commas. READ's
    ! /KEY, /INDEX, /MATCH, and /DELETE are for indexed files (Phase 88),
    ! /MATCH's keyword read by the handler. INQUIRE
    ! asks the terminal for a symbol's value; its prompt is the rest of
    ! the line too.
    verb open
        qualifier   read
        qualifier   write
        qualifier   append
        qualifier   share               -
                    /type=$string/nonegatable   -
                    /default=""
        qualifier   error               -
                    /type=$string/nonegatable
        parameter   logical_name        -
                    /type=$string
        parameter   filespec            -
                    /type=$file
        qualifier   host                -
                    /parameter=filespec

    verb close
        qualifier   error               -
                    /type=$string/nonegatable
        qualifier   log
        parameter   logical_name        -
                    /type=$string

    verb read
        qualifier   end_of_file         -
                    /type=$string/nonegatable
        qualifier   error               -
                    /type=$string/nonegatable
        qualifier   prompt              -
                    /type=$string/nonegatable
        qualifier   lock
        qualifier   time_out            -
                    /type=$number
        qualifier   key                 -
                    /type=$string/nonegatable
        qualifier   index               -
                    /type=$string/nonegatable
        qualifier   match               -
                    /type=$string/nonegatable
        qualifier   delete/nonegatable
        parameter   logical_name        -
                    /type=$string
        parameter   symbol              -
                    /type=$string

    verb write
        qualifier   error               -
                    /type=$string/nonegatable
        qualifier   symbol/nonegatable
        qualifier   update/nonegatable
        parameter   logical_name        -
                    /type=$string
        parameter   data                -
                    /type=$rest_of_line

    verb inquire
        qualifier   global/nonegatable
        qualifier   local/nonegatable
        qualifier   punctuation
        parameter   symbol              -
                    /type=$string
        parameter   prompt              -
                    /type=$rest_of_line

    ! RECALL puts a command from the recall buffer back to be the next
    ! command line, or lists the buffer, empties it, or reads or writes it
    ! to a file (internal/dclshell's recall.go). The specifier is a number
    ! (1 the newest) or the start of a command; /ALL takes one too.
    verb recall
        parameter   command             -
                    /type=$rest_of_line
        qualifier   all/nonegatable
        qualifier   page
        qualifier   erase/nonegatable
        qualifier   input               -
                    /type=$file/nonegatable
        qualifier   output              -
                    /type=$file/nonegatable
        disallow    (input or output) and (all or page)
        disallow    command and (erase or input or output or page)

    ! RUN activates a VMS image. /NOINIT and /INIT override whether each
    ! shareable image's LIB$INITIALIZE runs; /DEBUG (/STEP, /BREAK) runs
    ! it under the debugger, stopped at its first instruction, and /NODEBUG
    ! doesn't (with neither, an image linked /DEBUG starts the debugger);
    ! /NOEXECUTE loads without running.
    !
    ! Any of RUN (Process)'s qualifiers, from /ACCOUNTING on, makes RUN
    ! create a process to run the image instead (docs/planning/PHASE-174 -
    ! RUN process.md; internal/dclshell/runprocess.go): detached with
    ! /DETACHED or /UIC, a subprocess otherwise. /DEBUG is then taken and
    ! ignored, as VMS 7.1 took it.
    verb run
        parameter   file                -
                    /type=$file               -
                    /prompt="File"            -
                    /label=p1
        qualifier   host                -
                    /parameter=file
        qualifier   init
        qualifier   debug
        qualifier   step/alias=debug
        qualifier   break/alias=debug
        qualifier   execute
        qualifier   accounting
        qualifier   ast_limit/nonegatable          /type=$integer
        qualifier   authorize
        qualifier   buffer_limit/nonegatable       /type=$integer
        qualifier   delay/nonegatable              /type=$deltatime
        qualifier   detached
        qualifier   dump
        qualifier   enqueue_limit/nonegatable      /type=$integer
        qualifier   error/nonegatable              /type=$string
        qualifier   extent/nonegatable             /type=$integer
        qualifier   file_limit/nonegatable         /type=$integer
        qualifier   input/nonegatable              /type=$string
        qualifier   interval/nonegatable           /type=$deltatime
        qualifier   io_buffered/nonegatable        /type=$integer
        qualifier   io_direct/nonegatable          /type=$integer
        qualifier   job_table_quota/nonegatable    /type=$integer
        qualifier   mailbox/nonegatable            /type=$integer
        qualifier   maximum_working_set/nonegatable /type=$integer
        qualifier   on/nonegatable                 /type=$string
        qualifier   output/nonegatable             /type=$string
        qualifier   page_file/nonegatable          /type=$integer
        qualifier   priority/nonegatable           /type=$integer
        qualifier   privileges/nonegatable         /type=$any/list
        qualifier   process_name/nonegatable       /type=$string
        qualifier   queue_limit/nonegatable        /type=$integer
        qualifier   resource_wait
        qualifier   schedule/nonegatable           /type=$string
        qualifier   service_failure
        qualifier   subprocess_limit/nonegatable   /type=$integer
        qualifier   swapping
        qualifier   time_limit/nonegatable         /type=$deltatime
        qualifier   trusted
        qualifier   uic/nonegatable                /type=$uic
        qualifier   working_set/nonegatable        /type=$integer
    verb r/alias=run

    ! SPAWN [command] makes a subprocess running the subprocess CLI, as
    ! LIB$SPAWN does, and waits for it unless /NOWAIT. SPAWN/HOST runs the
    ! command as a program on the host instead (spawnhost.go). /NOTIFY
    ! (Phase 150, Decision 12) tells a /NOWAIT subprocess's end.
    verb spawn
        qualifier   wait
        qualifier   notify
        qualifier   input               -
                    /type=$string
        qualifier   output              -
                    /type=$string
        qualifier   process             -
                    /type=$string
        qualifier   prompt              -
                    /type=$string
        qualifier   symbols
        qualifier   logical_names
        qualifier   log
        qualifier   host/nonegatable
        parameter   command             -
                    /type=$rest_of_line

    ! ATTACH [process-name] or ATTACH/IDENTIFICATION=pid gives the
    ! terminal to another process of the job that waits for it (a SPAWN's
    ! parent, or a process that gave it away by ATTACH), and waits until
    ! it comes back, as DCL's ATTACH does.
    verb attach
        qualifier   identification      -
                    /type=$string
        parameter   process             -
                    /type=$string

    ! ASM [file] assembles a file with the console's assembler, or with
    ! no file enters interactive assembler mode. A host file name with
    ! lowercase letters or a "/" must be quoted, as everywhere in DCL.
    ! The console accepts ASM only until the microkernel is in place (it
    ! is how STARTUP.COM loads kernel.asm); after that it is the debugger's
    ! command (debug.dcl).
    verb asm
        parameter   file                -
                    /type=$string
    verb assemble/alias=asm

    ! "@file [p1 ... p8]" runs a command procedure. DCL reads it before
    ! any verb, as the console's dispatcher does (internal/console/
    ! procedure.go): it has no verb here. INCLUDE, eVAX's version of it, is
    ! gone (docs/planning/PHASE-50 - DCL command procedures.md).

    ! SET keyword ...: the keyword picks the syntax.
    ! docs/planning/PHASE-42 - debugger package.md moved the machine's keywords
    ! (BREAK, STEP, TRACE, PSL, MODE, PTE, VM, BASE, ...) to the debugger's SET;
    ! VERBOSE takes NO, the rest don't. (SET name=value, the console's old
    ! symbol and register assignment, gave way to DCL's assignments,
    ! docs/PHASE-50.) SET AUDIT's events (the DCL Dictionary's SET AUDIT): each
    ! keyword as typed, with its value, goes to internal/corevms/audit.go, which
    ! reads the values.
    type audit_events
        keyword all/nonegatable
        keyword access/nonegatable/type=$any/list
        keyword acl/nonegatable
        keyword audit/nonegatable/type=$any/list
        keyword authorization/nonegatable
        keyword breakin/nonegatable/type=$any/list
        keyword connection/nonegatable
        keyword create/nonegatable
        keyword deaccess/nonegatable
        keyword delete/nonegatable
        keyword identifier/nonegatable
        keyword install/nonegatable
        keyword logfailure/nonegatable/type=$any/list
        keyword login/nonegatable/type=$any/list
        keyword logout/nonegatable/type=$any/list
        keyword mount/nonegatable
        keyword ncp/nonegatable
        keyword privilege/nonegatable/type=$any/list
        keyword process/nonegatable/type=$any/list
        keyword sysgen/nonegatable
        keyword time/nonegatable

    type set_types
        keyword     radix               /syntax=set_radix/nonegatable
        keyword     debug               /syntax=set_debug/nonegatable
        keyword     dbg                 /syntax=set_debug/nonegatable
        keyword     verbose             /syntax=set_verbose
        keyword     verify              /syntax=set_verify/value
        keyword     prefix              /syntax=set_prefix
        keyword     default             /syntax=set_default/nonegatable
        keyword     prompt              /syntax=set_prompt/nonegatable/value
        keyword     on                  /syntax=set_on
        keyword     control             /syntax=set_control/value
        keyword     command             /syntax=set_command/nonegatable
        keyword     quantum             /syntax=set_quantum/nonegatable
        keyword     working_set         /syntax=set_working_set/nonegatable
        keyword     editor              /syntax=set_editor/nonegatable
        ! PROTECTION and PROCESS (docs/planning/PHASE-93 - file
        ! protection.md, subtask 5): SET PROTECTION=(code)/DEFAULT, the
        ! process's default file protection, and SET PROCESS/PRIVILEGES.
        keyword     protection          /syntax=set_protection/nonegatable/value
        ! AUDIT (docs/planning/PHASE-192 - device security.md, Decision
        ! 9): the security alarms and audits, internal/dclcmd/audit.go.
        keyword     audit               /syntax=set_audit/nonegatable
        keyword     process             /syntax=set_process/nonegatable
        ! TERMINAL (docs/planning/PHASE-94 - privileges.md, subtask 6): a
        ! terminal's characteristics, /PERMANENT with LOG_IO or PHY_IO.
        keyword     terminal            /syntax=set_terminal/nonegatable
        ! PRINTER (docs/planning/PHASE-161 - print queues.md, subtask 6): a
        ! line printer's characteristics, with OPER.
        keyword     printer             /syntax=set_printer/nonegatable
        ! MAGTAPE (docs/planning/PHASE-202 - image and incremental
        ! backup.md, subtask 20): a foreign tape positioned, marked,
        ! rewound, or unloaded, internal/dclcmd's setmagtape.go.
        keyword     magtape             /syntax=set_magtape/nonegatable
        ! SECURITY, FILE, and ACL (docs/planning/PHASE-93 - file
        ! protection.md, subtask 11): a file's owner, protection, and ACL,
        ! and VMS's obsolete forms of the same changes.
        keyword     security            /syntax=set_security/nonegatable
        keyword     file                /syntax=set_file/nonegatable
        keyword     directory           /syntax=set_directory/nonegatable
        ! VOLUME (docs/planning/PHASE-194 - SET VOLUME.md): a mounted
        ! volume's home block and the mount's state, internal/dclcmd's
        ! setvolume.go.
        keyword     volume              /syntax=set_volume/nonegatable
        keyword     acl                 /syntax=set_acl/nonegatable
        ! QUEUE (docs/planning/PHASE-98 - batch queues.md): a batch
        ! queue's attributes.
        keyword     queue               /syntax=set_queue/nonegatable
        ! ENTRY (docs/planning/PHASE-98 - batch queues.md, subtask 7): a
        ! job's options, held or released.
        keyword     entry               /syntax=set_entry/nonegatable
        ! RESTART_VALUE (subtask 10): SET RESTART_VALUE=string, the label
        ! a batch job's restart goes on from.
        keyword     restart_value       /syntax=set_restart_value/nonegatable/value
        ! BROADCAST (docs/planning/PHASE-150 - operators and users.md,
        ! Decision 5): SET BROADCAST=(class[,...]), the classes of broadcast
        ! the terminal shows.
        keyword     broadcast           /syntax=set_broadcast/nonegatable/value
        keyword     logins              /syntax=set_logins/nonegatable
        ! MESSAGE (docs/planning/PHASE-214 - message utility.md): the
        ! process message file, and which fields of a message the
        ! process is shown, internal/dclcmd's setmessage.go.
        keyword     message             /syntax=set_message/nonegatable
        ! PASSWORD (docs/planning/PHASE-151 - multiuser close-out.md,
        ! subtask 4): the user's own password, asked for at the terminal.
        keyword     password            /syntax=set_password/nonegatable
        ! UIC (docs/planning/PHASE-199 - ANSI tape volumes.md): the
        ! process's UIC, with CMKRNL; VMS's obsolete command, which 7.1
        ! still has.
        keyword     uic                 /syntax=set_uic/nonegatable


    verb set
        parameter   what                -
                    /type=set_types             -
                    /prompt="What"

    ! SET QUANTUM value
    syntax set_quantum
           parameter   count               -
                       /type=$integer              -
                       /prompt="Quantum"
  
    ! SET WORKING_SET [/LIMIT=n] [/QUOTA=n] [/EXTENT=n] [/[NO]ADJUST]
    ! [/[NO]LOG]: the process's own working set values, within what it
    ! was authorized (docs/PHASE-63, subtask 9).
    syntax set_logins
        qualifier   interactive/nonegatable -
                    /type=$any/optional_value

    ! SET MESSAGE [file] [/DELETE] [/[NO]FACILITY] [/[NO]SEVERITY]
    ! [/[NO]IDENTIFICATION] [/[NO]TEXT]: the process message file, and
    ! the fields of a message that the process is shown. Each field
    ! qualifier changes its own field and keeps the others
    ! (internal/dclcmd's setmessage.go).
    syntax set_message
        parameter   file                -
                    /type=$file
        qualifier   delete/nonegatable
        qualifier   facility
        qualifier   severity
        qualifier   identification
        qualifier   text

    syntax set_working_set
        qualifier   limit/nonegatable   -
                    /type=$integer
        qualifier   quota/nonegatable   -
                    /type=$integer
        qualifier   extent/nonegatable  -
                    /type=$integer
        qualifier   adjust
        qualifier   log

    ! SET PROTECTION[=(code)]/DEFAULT: the code merged into the process's
    ! default file protection, which a new file gets when nothing else
    ! gives it one (internal/dclcmd/protection.go). Without /DEFAULT, SET
    ! PROTECTION[=(code)] file changes a file's protection, VMS's obsolete
    ! form (internal/dclcmd/security.go); with no code, the file gets the
    ! process's default protection.
    syntax set_audit
        qualifier   alarm/nonegatable
        qualifier   audit/nonegatable
        qualifier   enable/nonegatable  -
                    /type=audit_events/list
        qualifier   disable/nonegatable -
                    /type=audit_events/list
        qualifier   class/nonegatable   -
                    /type=$any

    syntax set_protection
        parameter   code                -
                    /type=$protection
        parameter   file                -
                    /type=$string
        qualifier   default/nonegatable
        qualifier   device/nonegatable

    ! SET SECURITY file: a file's profile changed, one specification
    ! (wildcards allowed; a list is DCL's NOLIST, as on VMS 7.1), with
    ! control access (internal/dclcmd/security.go). /PROTECTION merges a
    ! code into the file's; /OWNER names a UIC or an identifier; /DEFAULT
    ! gives the process's default protection and UIC and keeps only the
    ! protected ACEs; /LIKE=NAME=file copies another file's protection and
    ! ACL (and with /COPY_ATTRIBUTE=OWNER its owner); /ACL adds entries,
    ! and with /AFTER, /REPLACE, or /DELETE[=ALL] places, replaces, or
    ! deletes them. The file selection qualifiers choose among the files.
    syntax set_security
        parameter   file                -
                    /type=$string/single        -
                    /prompt="Object"
        qualifier   protection/nonegatable  -
                    /type=$protection
        qualifier   owner/nonegatable   -
                    /type=$uic
        qualifier   default/nonegatable
        qualifier   like/nonegatable    -
                    /type=$any/list
        qualifier   copy_attribute/nonegatable -
                    /type=$any/list
        qualifier   acl/nonegatable     -
                    /type=$acl/default=""
        qualifier   after/nonegatable   -
                    /type=$acl
        qualifier   replace/nonegatable -
                    /type=$acl
        qualifier   delete/nonegatable  -
                    /type=$any/default=""
        qualifier   log
        qualifier   class/nonegatable   -
                    /type=$any
        ! /PROFILE=TEMPLATE[=name]: with /CLASS=SECURITY_CLASS, the
        ! class's template changed (docs/planning/PHASE-192 - device
        ! security.md, Decision 3; internal/dclcmd/classsecurity.go).
        qualifier   profile/nonegatable -
                    /type=$any/list/default=""
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md): which of the files are changed.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm

    ! SET FILE/ATTRIBUTES=(keyword:value,...) (docs/planning/PHASE-196 -
    ! save sets from elsewhere.md): the record attributes in a file's
    ! header, as the DCL Dictionary's table names them. A number is a
    ! string that SET checks itself (VMS 7.1's SET-E-SYNTAX for
    ! LRL:70000); ORG, RAT, and RFM take keywords, which DCL checks
    ! (IVKEYW for RFM:XYZ, testdata/bck196's A02).
    type file_attributes
        keyword bks/nonegatable/type=$string/required
        keyword deq/nonegatable/type=$string/required
        keyword ebk/nonegatable/type=$string/required
        keyword ffb/nonegatable/type=$string/required
        keyword fsz/nonegatable/type=$string/required
        keyword gbc/nonegatable/type=$string/required
        keyword hbk/nonegatable/type=$string/required
        keyword lrl/nonegatable/type=$string/required
        keyword mrs/nonegatable/type=$string/required
        keyword org/nonegatable/type=file_organizations/required
        keyword rat/nonegatable/type=file_record_attributes/list/required
        keyword rfm/nonegatable/type=file_record_formats/required
        keyword vrs/nonegatable/type=$string/required

    type file_organizations
        keyword idx
        keyword rel
        keyword seq

    type file_record_attributes
        keyword blk
        keyword cr
        keyword ftn
        keyword msb
        keyword none
        keyword prn

    type file_record_formats
        keyword fix
        keyword stm
        keyword stmcr
        keyword stmlf
        keyword udf
        keyword var
        keyword vfc

    ! SET FILE file[,...]: VMS's obsolete forms, /PROTECTION[=(code)] (no
    ! code is the process's default protection) and /OWNER_UIC[=uic] (no
    ! UIC is the process's), on SET SECURITY's code.
    syntax set_file
        parameter   files               -
                    /type=$string/list          -
                    /prompt="File"
        qualifier   protection/nonegatable  -
                    /type=$protection/default=""
        qualifier   owner_uic/nonegatable   -
                    /type=$uic/default=""
        qualifier   log
        ! /ATTRIBUTES=(keyword:value,...): the record attributes
        ! (file_attributes), /ATTRIBUTE as VMS's examples write it.
        qualifier   attributes/nonegatable -
                    /type=file_attributes/list
        ! /EXPIRATION_DATE=date sets each file's expiration date, and
        ! /NOEXPIRATION_DATE takes it away (docs/planning/PHASE-139 -
        ! file selection qualifiers.md, subtask 9d). SET FILE has no
        ! /EXPIRED, so /EXPIRED abbreviates this one, a value missing
        ! (VMS 7.1's %DCL-W-VALREQ).
        qualifier   expiration_date -
                    /type=$string
        ! /VERSION_LIMIT[=n]: each file's own version limit (0 none, no
        ! value 32767, as SET DIRECTORY's).
        qualifier   version_limit/nonegatable -
                    /type=$string/default=""
        ! /[NO]ERASE_ON_DELETE (Phase 194): the file's erase
        ! characteristic, which has DELETE and PURGE erase its blocks.
        qualifier   erase_on_delete
        ! The file selection qualifiers (docs/planning/PHASE-139 - file
        ! selection qualifiers.md), all but /EXPIRED, as the DCL
        ! Dictionary gives SET FILE: which of the files are changed.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   created
        qualifier   modified
        ! /CONFIRM: each file selected is asked about first.
        qualifier   confirm
        ! /NOBACKUP: BACKUP saves the file's header, not its data;
        ! /BACKUP takes that away. The DCL Dictionary's SET FILE has
        ! /CREATED and /MODIFIED as its dates, and /[NO]BACKUP as this
        ! (docs/planning/PHASE-202 - image and incremental backup.md,
        ! subtask 6).
        qualifier   backup
        ! /REMOVE: each file's directory entry taken away, the file left;
        ! /ENTER=alias: the file entered under another name, as the DCL
        ! Dictionary gives them (subtask 19). VMS's DCL refuses them
        ! together (unconfirmed), and each with a change to the file.
        qualifier   remove/nonegatable
        qualifier   enter/nonegatable   -
                    /type=$file
        disallow    remove and enter
        disallow    (remove or enter) and (protection or owner_uic or attributes or expiration_date or version_limit or erase_on_delete or backup)

    ! SET VOLUME (docs/planning/PHASE-194 - SET VOLUME.md): the
    ! qualifiers VMS 7.1 VAX's SET VOLUME took (testdata/vol194's A01
    ! and S00), WRITETHROUGH among them though HELP doesn't list it.
    ! Each value is checked by internal/dclcmd/setvolume.go, as SET's own
    ! SYNTAX and VALERR say a bad one.
    syntax set_volume
        parameter   devices             -
                    /type=$string/list          -
                    /prompt="Device"
        qualifier   accessed/nonegatable -
                    /type=$string/default=""
        qualifier   data_check -
                    /type=$any/list/default=""
        qualifier   erase_on_delete
        qualifier   extension/nonegatable -
                    /type=$string/default=""
        qualifier   file_protection/nonegatable -
                    /type=$protection
        qualifier   highwater_marking
        qualifier   label/nonegatable -
                    /type=$string
        qualifier   log
        qualifier   mount_verification
        qualifier   owner_uic/nonegatable -
                    /type=$uic/default=""
        qualifier   protection/nonegatable -
                    /type=$protection
        qualifier   rebuild/nonegatable -
                    /type=$any/default=""
        qualifier   retention/nonegatable -
                    /type=$string/list
        qualifier   subsystem
        qualifier   unload
        qualifier   user_name/nonegatable -
                    /type=$string/default=""
        qualifier   windows/nonegatable -
                    /type=$string/default=""
        qualifier   writethrough

    ! SET DIRECTORY (docs/planning/PHASE-139 - file selection
    ! qualifiers.md, subtask 11; internal/dclcmd/setdir.go): a
    ! directory's default version limit and owner.
    syntax set_directory
        parameter   directories         -
                    /type=$string/list          -
                    /prompt="Directory"
        qualifier   version_limit/nonegatable -
                    /type=$string/default=""
        qualifier   owner_uic/nonegatable -
                    /type=$uic/default=""
        qualifier   log
        ! The file selection qualifiers: which of the directories found
        ! are changed.
        qualifier   exclude -
                    /type=$string/list
        qualifier   since -
                    /type=$string/default=TODAY
        qualifier   before -
                    /type=$string/default=TODAY
        qualifier   by_owner -
                    /type=$uic/default=""
        qualifier   backup
        qualifier   created
        qualifier   expired
        qualifier   modified
        ! /CONFIRM: each directory selected is asked about first.
        qualifier   confirm

    ! SET ACL/ACL=(ace[,...]) file: VMS's obsolete form of SET
    ! SECURITY/ACL, with its /AFTER, /REPLACE, /DELETE, /LIKE, and /DEFAULT.
    syntax set_acl
        parameter   file                -
                    /type=$string/single        -
                    /prompt="Object"
        qualifier   acl/nonegatable     -
                    /type=$acl/default=""
        qualifier   after/nonegatable   -
                    /type=$acl
        qualifier   replace/nonegatable -
                    /type=$acl
        qualifier   delete/nonegatable  -
                    /type=$any/default=""
        qualifier   like/nonegatable    -
                    /type=$any/list
        qualifier   default/nonegatable
        qualifier   log

    ! SET PROCESS/PRIVILEGES=(name[,...]): privileges enabled, or with NO
    ! before a name disabled, for the process, as $SETPRV makes them
    ! permanent (internal/dclcmd/privileges.go). SET PROCESS [name]
    ! [/IDENTIFICATION=pid] /PRIORITY=n, /SUSPEND, /RESUME: another
    ! process changed as $SETPRI, $SUSPND, and $RESUME change it, by their
    ! rule, GROUP or WORLD (internal/dclcmd/setprocess.go,
    ! docs/planning/PHASE-94 - privileges.md, subtask 8). SET
    ! PROCESS/NAME=name: the process's own name, as $SETPRN gives it
    ! (docs/planning/PHASE-144 - interactive processes.md, Decision 10).
    syntax set_process
        parameter   process_name            -
                    /type=$string
        qualifier   privileges/nonegatable  -
                    /type=$any/list
        qualifier   identification/nonegatable -
                    /type=$string
        qualifier   priority/nonegatable    -
                    /type=$integer
        qualifier   suspend/nonegatable
        qualifier   resume/nonegatable
        qualifier   name/nonegatable        -
                    /type=$string
        disallow    suspend and resume

    ! SET TERMINAL [device]: the terminal's characteristics the qualifiers
    ! name, the rest unchanged (internal/dclcmd/terminal.go); the device is
    ! SYS$COMMAND's when none is given. /PERMANENT needs LOG_IO or PHY_IO.
    ! Each characteristic's qualifier is a bit of the terminal's
    ! characteristics (dclcmd.TerminalSwitches); UPPERCASE, HARDCOPY, and
    ! OVERSTRIKE are LOWERCASE's, SCOPE's, and INSERT's opposites.
    ! /INQUIRE asks the terminal its type and its window's size;
    ! /INQUIRE=OLD takes 80 by 24 instead, as VMS before V6.2 did.
    type terminal_inquire
        keyword old

    syntax set_terminal
        parameter   device              -
                    /type=$string
        qualifier   width/nonegatable   -
                    /type=$integer
        qualifier   page/nonegatable    -
                    /type=$integer
        qualifier   device_type/nonegatable -
                    /type=$any
        qualifier   inquire/nonegatable -
                    /type=terminal_inquire/optional_value
        qualifier   permanent
        qualifier   advanced_video
        qualifier   altypeahd
        qualifier   ansi_crt
        qualifier   application_keypad
        qualifier   block_mode
        qualifier   brdcstmbx
        qualifier   broadcast
        qualifier   dec_crt
        qualifier   dec_crt2
        qualifier   disconnect
        qualifier   dma
        qualifier   echo
        qualifier   edit_mode
        qualifier   eight_bit
        qualifier   escape
        qualifier   form
        qualifier   hangup
        qualifier   hardcopy/nonegatable
        qualifier   hostsync
        qualifier   insert
        qualifier   line_editing
        qualifier   local_echo
        qualifier   lowercase
        qualifier   modem
        qualifier   overstrike/nonegatable
        qualifier   pasthru
        qualifier   printer_port
        qualifier   readsync
        qualifier   regis
        qualifier   scope
        qualifier   sixel_graphics
        qualifier   tab
        qualifier   ttsync
        qualifier   type_ahead
        qualifier   uppercase/nonegatable
        qualifier   wrap

    ! SET PRINTER device: the printer's characteristics the qualifiers
    ! name, the rest unchanged (internal/dclcmd/printer.go). Each
    ! characteristic's qualifier is a bit of its DEVDEPEND
    ! (dclcmd.PrinterSwitches); UPPERCASE is LOWERCASE's opposite, and
    ! LP11, LA11, LA180, and UNKNOWN set the printer's type. VMS 7.1's has
    ! no /POLLED, and neither has govax's. /LOG is taken, and says
    ! nothing (unconfirmed).
    syntax set_printer
        parameter   device              -
                    /type=$string/prompt="Printer"
        qualifier   width/nonegatable   -
                    /type=$integer
        qualifier   page/nonegatable    -
                    /type=$integer
        qualifier   cr
        qualifier   fallback
        qualifier   ff
        qualifier   lowercase
        qualifier   passall
        qualifier   printall
        qualifier   tab
        qualifier   truncate
        qualifier   uppercase
        qualifier   wrap
        qualifier   lp11/nonegatable
        qualifier   la11/nonegatable
        qualifier   la180/nonegatable
        qualifier   unknown/nonegatable
        qualifier   log
        disallow    any2(lp11, la11, la180, unknown)

    ! SET MAGTAPE device (docs/planning/PHASE-202 - image and
    ! incremental backup.md, subtask 20): the qualifiers VMS 7.1's SET
    ! MAGTAPE took (testdata/mag202), /FAST_SKIP not among them (Q01's
    ! IVQUAL). /SKIP takes one keyword, its count optional (FILES with
    ! none was accepted, K04); BLOCKS and RECORDS are the keywords'
    ! names, since VMS took BLOCKS:1 as well as BLOCK:2, and a keyword is
    ! matched by its abbreviations only. The values are checked by
    ! setmagtape.go, as SET's INVQUAVAL says a bad one. /RETENSION goes
    ! with /REWIND or /UNLOAD (Q01's CONFLICT).
    type magtape_skip
        keyword blocks/nonegatable/type=$string
        keyword end_of_tape/nonegatable
        keyword files/nonegatable/type=$string
        keyword records/nonegatable/type=$string

    type magtape_media
        keyword compaction

    syntax set_magtape
        parameter   device              -
                    /type=$string/prompt="Device"
        qualifier   density/nonegatable -
                    /type=$string
        qualifier   end_of_file/nonegatable
        qualifier   log
        qualifier   logsoft
        qualifier   media_format/nonegatable -
                    /type=magtape_media
        qualifier   retension/nonegatable
        qualifier   rewind/nonegatable
        qualifier   skip/nonegatable    -
                    /type=magtape_skip
        qualifier   unload/nonegatable
        disallow    retension and not (rewind or unload)

    ! SET BROADCAST=(class[,...]): each class enabled, or with NO before
    ! it disabled, at the terminal; ALL and NONE all of them, which take
    ! no NO (internal/dclcmd/broadcast.go).
    syntax set_broadcast
        parameter   classes             -
                    /type=$any/list

    ! SET EDITOR [/DEFAULT=EDT|HOST] [/COMMAND="host command"]
    ! [/SCRATCH="host directory"]: the editor a bare EDIT runs, and the
    ! host editor and where it works (internal/dclcmd/edit.go).
    syntax set_editor
        qualifier   default/nonegatable -
                    /type=$any
        qualifier   command/nonegatable -
                    /type=$string
        qualifier   scratch/nonegatable -
                    /type=$string

    ! SET RADIX 8|10|16|HEX|DEC.
    syntax set_radix
        parameter   radix               -
                    /type=$any                  -
                    /prompt="Radix"

    ! SET DEBUG [flag[,flag...]]: a flag with NO clears it; no flags sets
    ! NATIVE.
    syntax set_debug
        parameter   flags               -
                    /type=$any/list/prompt="Flags"

    syntax set_verbose

    ! SET PASSWORD: no parameters or qualifiers; /GENERATE, /SECONDARY,
    ! and /SYSTEM are not provided.
    syntax set_password

    ! SET ON and SET NOON: whether a command procedure acts on its
    ! commands' statuses (docs/PHASE-50, subtask 10).
    syntax set_on
    ! SET [NO]CONTROL[=(T,Y)]: whether Ctrl/Y (and Ctrl/T) do anything
    ! (docs/PHASE-50, subtask 18).
    syntax set_control
        parameter   keywords            -
                    /type=$any/list
    ! SET [NO]VERIFY [=([NO]PROCEDURE, [NO]IMAGE)] and SET [NO]PREFIX
    ! "string": a command procedure's lines shown as they're read, and
    ! the prefix before them (docs/PHASE-50, subtask 15).
    syntax set_verify
        parameter   keywords            -
                    /type=$any/list
    syntax set_prefix
        parameter   text                -
                    /type=$string


    ! SET UIC uic: the process's UIC (internal/dclcmd/setuic.go).
    syntax set_uic
        parameter   uic                 -
                    /type=$uic                  -
                    /prompt="UIC"

    ! SET DEFAULT device:[directory], the default for file names
    ! (docs/planning/PHASE-23 - Files-11 console cmds.md).
    syntax set_default
        parameter   spec                -
                    /type=$file               -
                    /prompt="Directory"

    ! SET PROMPT="text", the console's prompt (and the vax.console.prompt
    ! setting). PROMPT takes its value after "=", so SET PROMPT="X" isn't
    ! an assignment to a symbol named PROMPT.
    ! SET RESTART_VALUE=string (docs/planning/PHASE-98 - batch
    ! queues.md, subtask 10): BATCH$RESTART for a batch job's restart.
    syntax set_restart_value
        parameter   text                -
                    /type=$string               -
                    /prompt="Value"

    ! The text is optional: SET PROMPT with none restores the default
    ! prompt, as the DCL Dictionary says (Phase 177's probe found govax
    ! asking for one).
    syntax set_prompt
        parameter   text                -
                    /type=$string
        ! /PERMANENT, govax's own: the configuration's vax.console.prompt
        ! too, with SYSPRV (dclshell/prompt.go).
        qualifier   permanent

    ! SET COMMAND [file[,...]] (docs/planning/PHASE-142 - DCL API
    ! support.md): adds the verbs of command definition files to the
    ! process's command table, or with /DELETE=(verb,...) deletes verbs
    ! from it, or with /OBJECT makes an object module of a table for a
    ! program. /NOOUTPUT only checks the files; /TABLE and /OUTPUT naming
    ! a file are refused.
    syntax set_command
        parameter   files               -
                    /type=$file/list
        qualifier   replace
        qualifier   object              -
                    /type=$file/optional_value
        qualifier   delete              -
                    /type=$any/list
        qualifier   listing             -
                    /type=$file/optional_value
        qualifier   output              -
                    /type=$file/optional_value
        qualifier   table               -
                    /type=$file/optional_value

end

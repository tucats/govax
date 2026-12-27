!  Copyright (c) 1997-2026 Forest Edge Software
!                See LICENSE for applicable MIT license information.
!
!   DCLRTL grammar definition for the govax debugger (internal/debugger,
!   docs/planning/PHASE-42 - debugger package.md). The debugger has its own command set, modeled on
!   the VMS debugger's, and its own grammar: the VMS command line verbs
!   (DIRECTORY, MACRO, SET DEFAULT, ...) are in console.dcl and aren't
!   available at the "DBG> " prompt.
!
!   Each later subtask of Phase 42 adds its commands here. Verb and
!   syntax ids start at 1, since this grammar is parsed apart from
!   console.dcl's.
!

grammar debugger

    ! EXIT ends the debugger session and returns to the console. QUIT
    ! ends it too; on VMS the difference is that EXIT runs the program's
    ! exit handlers and QUIT doesn't (govax keeps no exit handlers yet,
    ! so for now they are the same).
    verb exit

    verb quit

    ! HELP [topic ...] reads SYS$HELP:DBG$HELP.HLB. A "/" starts a new
    ! word, as in DCL.
    verb help
        parameter   topic                  -
                    /type=$rest_of_line

    ! @file runs the debugger commands in a command file.
    verb include
        parameter   file                   -
                    /type=$string               -
                    /prompt="File"
    verb @/alias=include

    ! GO [address] continues the program (from the address, if one is
    ! given). It runs until a breakpoint, the program's end, or Ctrl-C.
    verb go
        parameter   address                -
                    /type=$expression
    verb execute/alias=go
    verb g/alias=go

    ! CALL[/STEP] routine[(argument,...)] calls a routine under the
    ! debugger. The argument list may follow the routine after a blank,
    ! so it is a parameter of its own too.
    verb call
        qualifier   step/nonegatable
        qualifier   break/alias=step
        qualifier   debug/alias=step
        qualifier   dbg/alias=step
        parameter   routine               -
                    /type=$expression           -
                    /prompt="Routine"
        parameter   arguments             -
                    /type=$expression

    ! ASM [file] assembles a file with the console's assembler, into the
    ! machine's memory, or with no file enters interactive assembler mode
    ! (one statement per line, until END). A host file name with lowercase
    ! letters or a "/" must be quoted, as everywhere in DCL. The assembler
    ! moved here from the console (it works on live code, like DEPOSIT).
    verb asm
        parameter   file                  -
                    /type=$string
    verb assemble/alias=asm

    ! STEP[/qualifiers] [count] takes count steps (one if none is given).
    ! /LINE (the default) and /INSTRUCTION say how far a step goes;
    ! /OVER (the default), /INTO (/IN), and /RETURN say what to do about
    ! calls. /BRANCH and /CALL step to the next instruction of that class.
    ! /SILENT reports nothing, and /SOURCE shows the source line. SET STEP
    ! changes the defaults. Of /INTO, /OVER, and /RETURN the last one
    ! typed wins (internal/debugger reads their order from the line).
    verb step
        qualifier   instruction/nonegatable
        qualifier   line/nonegatable
        qualifier   into/nonegatable
        qualifier   in/alias=into
        qualifier   over/nonegatable
        qualifier   return/nonegatable
        qualifier   branch/nonegatable
        qualifier   call/nonegatable
        qualifier   silent
        qualifier   source
        parameter   count                 -
                    /type=$expression
        disallow    any2(instruction, line)
        disallow    any2(branch, call)
    verb st/alias=step
    verb s/alias=step

    ! SET BREAK [qualifiers] [address[,address...]] [WHEN (cond)] [DO (cmds)]
    ! sets breakpoints. The parameter is the rest of the line, which
    ! internal/debugger takes apart: it holds a list of addresses and the
    ! WHEN and DO clauses. A qualifier picks a kind of breakpoint instead
    ! of an address; at most one may be given. /INSTRUCTION may name the
    ! opcodes (/INSTRUCTION=(MOVB,MOVC3)); with none, every instruction
    ! breaks. /FAULT=code is govax's own (a break when that exception is
    ! about to be delivered).
    type set_types
        keyword     break               /syntax=set_break/nonegatable
        keyword     breakpoint          /syntax=set_break/nonegatable
        keyword     trace               /syntax=set_trace/nonegatable
        keyword     tracepoint          /syntax=set_trace/nonegatable
        keyword     watch               /syntax=set_watch/nonegatable
        keyword     watchpoint          /syntax=set_watch/nonegatable
        keyword     step                /syntax=set_step/nonegatable
        keyword     source              /syntax=set_source/nonegatable
        keyword     mode                /syntax=set_mode/nonegatable
        keyword     radix               /syntax=set_radix/nonegatable
        keyword     language            /syntax=set_language/nonegatable
        keyword     module              /syntax=set_module/nonegatable
        keyword     scope               /syntax=set_scope/nonegatable
        keyword     image               /syntax=set_image/nonegatable
        keyword     psl                 /syntax=set_psl/nonegatable
        keyword     pte                 /syntax=set_pte/nonegatable
        keyword     page                /syntax=set_pte/nonegatable
        keyword     fault               /syntax=set_fault_history/nonegatable
        keyword     history             /syntax=set_fault_history/nonegatable
        keyword     vm                  /syntax=set_vm
        keyword     mapen               /syntax=set_vm
        keyword     base                /syntax=set_base/nonegatable
        keyword     process             /syntax=set_process/nonegatable
        keyword     quantum             /syntax=set_quantum/nonegatable
        keyword     type                /syntax=set_type/nonegatable
        keyword     log                 /syntax=set_log/nonegatable
        keyword     output              /syntax=set_output/nonegatable

    verb set
        parameter   what                  -
                    /type=set_types             -
                    /prompt="What"

        syntax set_break
            qualifier   after             -
                        /type=$integer/nonegatable
            qualifier   temporary/nonegatable
            qualifier   call/nonegatable
            qualifier   branch/nonegatable
            qualifier   line/nonegatable
            qualifier   exception/nonegatable
            qualifier   return/nonegatable
            qualifier   instruction       -
                        /type=$string/list/nonegatable -
                        /default=""
            qualifier   fault             -
                        /type=$string/nonegatable
            parameter   target            -
                        /type=$rest_of_line

        ! SET TRACE [qualifiers] [address[,address...]] [WHEN (cond)] [DO
        ! (cmds)] sets tracepoints: like SET BREAK, but the program goes on
        ! after the report. SET WATCH [/AFTER:n] [/TEMPORARY] location
        ! [WHEN (cond)] [DO (cmds)] stops when what is stored there changes.
        syntax set_trace
            qualifier   after            -
                        /type=$integer/nonegatable
            qualifier   temporary/nonegatable
            qualifier   call/nonegatable
            qualifier   branch/nonegatable
            qualifier   line/nonegatable
            qualifier   return/nonegatable
            qualifier   instruction      -
                        /type=$string/list/nonegatable -
                        /default=""
            parameter   target           -
                        /type=$rest_of_line

        syntax set_watch
            qualifier   after            -
                        /type=$integer/nonegatable
            qualifier   temporary/nonegatable
            parameter   target           -
                        /type=$rest_of_line

        ! SET STEP keyword[,keyword...]: LINE or INSTRUCTION; OVER, INTO
        ! (IN), or RETURN; SILENT or NOSILENT; SOURCE or NOSOURCE.
        syntax set_step
            parameter   words             -
                        /type=$rest_of_line     -
                        /prompt="Step type"

        ! SET LOG file names the session's log (DEBUG.LOG by default);
        ! SET OUTPUT [NO]LOG,[NO]VERIFY,[NO]TERMINAL,[NO]SCREEN_LOG says
        ! whether the session is logged, an @ procedure's lines echoed, and
        ! the output shown at the terminal.
        syntax set_log
            parameter   file            -
                        /type=$rest_of_line     -
                        /prompt="File"

        syntax set_output
            parameter   words           -
                        /type=$rest_of_line     -
                        /prompt="Output"

        ! SET SOURCE[/MODULE=name] dir[,dir...]: the directories searched for
        ! source files, of every module or of one.
        syntax set_source
            qualifier   module          -
                        /type=$string/nonegatable
            parameter   directories       -
                        /type=$rest_of_line     -
                        /prompt="Directories"

        ! SET MODE keyword[,keyword...]: [NO]SYMBOLIC, and [NO]OPERANDS
        ! with an optional =FULL or =BRIEF.
        syntax set_mode
            parameter   words             -
                        /type=$rest_of_line     -
                        /prompt="Mode"

        ! SET MODULE module[,module...] (or /ALL) loads a module's symbols;
        ! govax has them all loaded already, so it only changes what SHOW
        ! MODULE says.
        ! SET SCOPE[/MODULE] location[,location...] makes the list of
        ! places a name is looked up in, and whose registers EXAMINE sees:
        ! a call level's number, a routine's or module's path name, or "\".
        ! SET SCOPE/CURRENT n makes level n of the default list the current
        ! one, until the program goes on (internal/debugger/scope.go).
        syntax set_scope
            qualifier   module/nonegatable
            qualifier   current/nonegatable
            parameter   locations       -
                        /type=$rest_of_line
            disallow    module and current
        syntax set_image
            parameter   name            -
                        /type=$rest_of_line
        syntax set_module
            qualifier   all/nonegatable
            parameter   modules          -
                        /type=$rest_of_line

        ! SET PROCESS [/VISIBLE] [pid|name] makes a process the visible
        ! one, whose registers and memory EXAMINE, DEPOSIT, and SHOW
        ! REGISTERS see; with neither, the console's own (process 1).
        syntax set_process
            qualifier   visible/nonegatable
            parameter   process          -
                        /type=$rest_of_line

        ! SET RADIX [/INPUT|/OUTPUT] DECIMAL|HEXADECIMAL|OCTAL|BINARY. With
        ! neither qualifier it sets both radixes.
        ! SET LANGUAGE language: the language commands are read in, which
        ! decides the radix and what a "." inside a name means
        ! (docs/PHASE-85, subtask 2).
        syntax set_language
            parameter   language          -
                        /type=$rest_of_line     -
                        /prompt="Language"

        syntax set_radix
            qualifier   input/nonegatable
            qualifier   output/nonegatable
            parameter   radix             -
                        /type=$rest_of_line     -
                        /prompt="Radix"


        ! SET TYPE[/OVERRIDE] keyword: the type EXAMINE and DEPOSIT give the
        ! locations no program symbol types, or, with /OVERRIDE, every
        ! location. The keywords are EXAMINE's type qualifiers' names (BYTE,
        ! FLOAT, ASCIC, PACKED:n, ASCII:n, TYPE=(name), ...) and
        ! INSTRUCTION.
        syntax set_type
            qualifier   override/nonegatable
            parameter   keyword          -
                        /type=$rest_of_line     -
                        /prompt="Type"

        ! SET QUANTUM value
         syntax set_quantum
            parameter   count               -
                        /type=$integer              -
                        /prompt="Quantum"

        ! SET PSL field=value[,field=value...] changes fields of the
        ! processor status longword (govax's own).
        syntax set_psl
            parameter   fields           -
                        /type=$rest_of_line     -
                        /prompt="Fields"

        ! SET PTE address [TO address] field=value[,field=value...] changes
        ! page table entries (govax's own); the handler reads the changes.
        syntax set_pte
            parameter   changes          -
                        /type=$rest_of_line     -
                        /prompt="Address"

        syntax set_fault_history
            parameter   count            -
                        /type=$integer          -
                        /prompt="Count"

        ! SET VM and SET NOVM (or SET MAPEN) turn address translation on
        ! and off (govax's own).
        syntax set_vm

        syntax set_base
            parameter   address          -
                        /type=$rest_of_line     -
                        /prompt="Address"

    ! SHOW BREAK lists the breakpoints, and SHOW STEP the defaults STEP
    ! uses.
    type show_types
        keyword     break               /syntax=show_break
        keyword     breakpoint          /syntax=show_break
        keyword     breakpoints         /syntax=show_break
        keyword     trace               /syntax=show_trace
        keyword     instructions        /syntax=show_instructions
        keyword     tracepoints         /syntax=show_trace
        keyword     watch               /syntax=show_watch
        keyword     watchpoints         /syntax=show_watch
        keyword     step                /syntax=show_step
        keyword     log                 /syntax=show_log
        keyword     output              /syntax=show_output
        keyword     source              /syntax=show_source
        keyword     registers           /syntax=show_reg
        keyword     reg                 /syntax=show_reg
        keyword     psl                 /syntax=show_psl
        keyword     cpu_status          /syntax=show_cpu
        keyword     clock               /syntax=show_clock
        keyword     base                /syntax=show_base
        keyword     memory              /syntax=show_memory
        keyword     vm                  /syntax=show_memory
        keyword     string_pool         /syntax=show_string
        keyword     strings             /syntax=show_string
        keyword     tb                  /syntax=show_tb
        keyword     translation_buffer  /syntax=show_tb
        keyword     regions             /syntax=show_regions
        keyword     page                /syntax=show_page
        keyword     pte                 /syntax=show_page
        keyword     scb                 /syntax=show_scb
        keyword     shim                /syntax=show_shim
        keyword     exceptions          /syntax=show_fault
        keyword     faults              /syntax=show_fault
        keyword     calls               /syntax=show_calls
        keyword     call_frames         /syntax=show_calls
        keyword     stack               /syntax=show_stack
        keyword     sp                  /syntax=show_sp
        keyword     isp                 /syntax=show_isp
        keyword     ksp                 /syntax=show_ksp
        keyword     esp                 /syntax=show_esp
        keyword     ssp                 /syntax=show_ssp
        keyword     usp                 /syntax=show_usp
        keyword     mode                /syntax=show_mode
        keyword     radix               /syntax=show_radix
        keyword     image               /syntax=show_image
        keyword     process             /syntax=show_process
        keyword     processes           /syntax=show_process
        keyword     images              /syntax=show_image
        keyword     module              /syntax=show_module
        keyword     modules             /syntax=show_module
        keyword     quantum             /syntax=show_quantum
        keyword     type                /syntax=show_type

        ! SYMBOL is an abbreviation of SYMBOLS; a keyword of each would make
        ! SYM ambiguous.
        keyword     symbols             /syntax=show_symbol
        keyword     scope               /syntax=show_scope
        keyword     language            /syntax=show_language
        keyword     r0
        keyword     r1
        keyword     r2
        keyword     r3
        keyword     r4
        keyword     r5
        keyword     r6
        keyword     r7
        keyword     r8
        keyword     r9
        keyword     r10
        keyword     r11
        keyword     r12
        keyword     r13
        keyword     r14
        keyword     r15
        keyword     ap
        keyword     fp
        keyword     pc
        keyword     p0br
        keyword     p0lr
        keyword     p1br
        keyword     p1lr
        keyword     sbr
        keyword     slr
        keyword     pcbb
        keyword     scbb
        keyword     ipl
        keyword     astlvl
        keyword     sirr
        keyword     sisr
        keyword     iccs
        keyword     nicr
        keyword     icr
        keyword     todr
        keyword     rxcs
        keyword     rxdb
        keyword     txcs
        keyword     txdb
        keyword     tbdr
        keyword     savisp
        keyword     savpc
        keyword     savpsl
        keyword     wcsa
        keyword     wcsb
        keyword     tbia
        keyword     tbis
        keyword     pmr
        keyword     sid
        keyword     tbchk

    verb show
        parameter   what                  -
                    /type=show_types            -
                    /prompt="What"

        syntax show_break

        syntax show_log

        syntax show_output

        syntax show_trace

        syntax show_watch

        syntax show_step

        syntax show_source

        ! What the debugger knows about the program (VMS's own commands).
        ! SHOW IMAGE lists the loaded images, SHOW MODULE the modules of
        ! the program's debug symbols, SHOW SYMBOL the symbols matching a
        ! pattern ("pattern [IN module[,module...]]", read by the handler;
        ! /ALL and /SYSTEM, govax's own, list the machine's symbol table
        ! instead, every symbol or the system symbols, the pattern then
        ! optional),
        ! SHOW SCOPE the call levels names are looked up in, and SHOW
        ! LANGUAGE the language of the current module.
        syntax show_image
            qualifier   full
        syntax show_module
            qualifier   share/nonegatable
            parameter   modules         -
                        /type=$rest_of_line
        syntax show_process
        syntax show_symbol
            qualifier   address
            qualifier   type
            qualifier   all/nonegatable
            qualifier   system/nonegatable
            parameter   pattern          -
                        /type=$rest_of_line
            disallow    all and system
        syntax show_scope
        ! SHOW TYPE[/OVERRIDE] names SET TYPE's type, or the override type.
        syntax show_type
            qualifier   override/nonegatable
        syntax show_language

        ! The commands below show the machine's state; they are govax's own
        ! except SHOW CALLS, SHOW STACK, SHOW MODE, and SHOW RADIX, which
        ! are the VMS debugger's.
        syntax show_reg
        syntax show_psl
        syntax show_cpu
        syntax show_quantum
        syntax show_clock
        syntax show_base
        syntax show_memory
            qualifier   statistics
            qualifier   runtime
            qualifier   full
        syntax show_tb
        syntax show_regions
        syntax show_page
            qualifier   write/nonegatable
            qualifier   read/nonegatable
            parameter   address          -
                        /type=$rest_of_line     -
                        /prompt="Address"
            disallow    read and write
        syntax show_scb
            qualifier   all
        syntax show_shim
        ! SHOW STRING_POOL (STRINGS) shows the console's string pool, and
        ! CANCEL STRINGS empties it (govax's own).
        syntax show_string
        syntax show_fault
        syntax show_mode
        syntax show_radix

        ! SHOW INSTRUCTIONS
        syntax show_instructions
            qualifier   modes
            qualifier   profile
            qualifier   unimplemented
            qualifier   all
            parameter   opcode              -
                        /type=$rest_of_line
            disallow    modes and profile
            disallow    modes and unimplemented
            disallow    modes and all
            disallow    unimplemented and all
            disallow    unimplemented and profile
            disallow    profile and all

        ! SHOW CALLS [count] lists the call frames, a row each; SHOW STACK
        ! [count] describes each in full.
        syntax show_calls
            parameter   count            -
                        /type=$rest_of_line
        syntax show_stack
            parameter   count            -
                        /type=$rest_of_line

        ! SHOW SP, KSP, ESP, SSP, USP, and ISP dump the longwords on a
        ! stack (govax's own): the current one, or a mode's.
        syntax show_sp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all
        syntax show_ksp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all
        syntax show_esp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all
        syntax show_ssp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all
        syntax show_usp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all
        syntax show_isp
            parameter   count            -
                        /type=$rest_of_line
            qualifier   all

    ! CANCEL SOURCE forgets SET SOURCE's directories; /MODULE=name one
    ! module's.
    ! CANCEL BREAK [qualifier] [address[,address...]] removes breakpoints:
    ! at the addresses, of a kind (/CALL, /BRANCH, ...), or all of them
    ! (/ALL).
    type cancel_types
        keyword     break               /syntax=cancel_break
        keyword     breakpoint          /syntax=cancel_break
        keyword     trace               /syntax=cancel_trace
        keyword     tracepoint          /syntax=cancel_trace
        keyword     watch               /syntax=cancel_watch
        keyword     watchpoint          /syntax=cancel_watch
        keyword     source              /syntax=cancel_source
        keyword     radix               /syntax=cancel_radix
        keyword     mode                /syntax=cancel_mode
        keyword     interrupt           /syntax=cancel_interrupt
        keyword     tb                  /syntax=cancel_tb
        keyword     translation_buffer  /syntax=cancel_tb
        keyword     strings             /syntax=cancel_strings
        keyword     symbols             /syntax=cancel_symbol
        keyword     scope               /syntax=cancel_scope
        keyword     type                /syntax=cancel_type

    verb cancel
        parameter   what                  -
                    /type=cancel_types          -
                    /prompt="What"

        syntax cancel_break
            qualifier   all/nonegatable
            qualifier   call/nonegatable
            qualifier   branch/nonegatable
            qualifier   line/nonegatable
            qualifier   exception/nonegatable
            qualifier   return/nonegatable
            qualifier   instruction       -
                        /type=$string/list/nonegatable -
                        /default=""
            qualifier   fault             -
                        /type=$string/nonegatable -
                        /default=""
            parameter   target            -
                        /type=$rest_of_line

        ! CANCEL TRACE and CANCEL WATCH remove tracepoints and watchpoints,
        ! as CANCEL BREAK removes breakpoints.
        syntax cancel_trace
            qualifier   all/nonegatable
            qualifier   call/nonegatable
            qualifier   branch/nonegatable
            qualifier   line/nonegatable
            qualifier   return/nonegatable
            qualifier   instruction      -
                        /type=$string/list/nonegatable -
                        /default=""
            parameter   target           -
                        /type=$rest_of_line

        syntax cancel_watch
            qualifier   all/nonegatable
            parameter   target           -
                        /type=$rest_of_line

        syntax cancel_source
            qualifier   module          -
                        /type=$string/nonegatable

        syntax cancel_radix

        ! CANCEL MODE restores SET MODE's defaults.
        syntax cancel_mode

        ! CANCEL INTERRUPT [/ALL] [number] removes a pending interrupt,
        ! CANCEL TB empties the translation buffer, and CANCEL STRINGS
        ! empties the console's string pool (all govax's own).
        syntax cancel_interrupt
            qualifier   all
            parameter   code             -
                        /type=$rest_of_line
        syntax cancel_tb
        syntax cancel_strings

        ! CANCEL SYMBOL name removes a symbol from the machine's symbol
        ! table (the one ASM and DEPOSIT use); /ALL removes every user
        ! symbol, and /TEMPORARY every one not made /PERMANENT; system
        ! symbols stay (govax's own).
        syntax cancel_symbol
            qualifier   all/nonegatable
            qualifier   temporary/nonegatable
            parameter   name             -
                        /type=$name
            disallow    all and temporary

    ! CANCEL TYPE/OVERRIDE ends SET TYPE/OVERRIDE's type.
        ! CANCEL SCOPE goes back to the default scope list.
        syntax cancel_scope
        syntax cancel_type
            qualifier   override/nonegatable

    ! CLEAR is a govax synonym for CANCEL (the console's old verb).
    verb clear/alias=cancel

    ! EXAMINE[/qualifiers] [location[,location...]] shows what is at each
    ! location. With /INSTRUCTION it is the machine instruction there (a
    ! location may be a range, start:end); /OPERANDS[=FULL] explains
    ! each operand; /CONSTANTS and /SHAREABLE are govax's, naming a
    ! constant and a G^ reference's routine. Without them it is the data:
    ! typed by a type qualifier, else by SET TYPE/OVERRIDE, else by the
    ! program's debug symbols, else by SET TYPE. The type qualifiers are
    ! the integers (/BYTE, /WORD, /LONGWORD, /QUADWORD, /OCTAWORD), the
    ! floating formats (/FLOAT, /D_FLOAT, /G_FLOAT, /H_FLOAT),
    ! /PACKED:digits, the strings (/ASCII[:count], /ASCIC, /ASCIW,
    ! /ASCIZ, /ASCID, with the short names /AC, /AW, /AZ, /AD),
    ! /DATE_TIME, /CONDITION_VALUE, /PSL, /PSW, /TYPE=(name) (the type of
    ! a datum the program defines), and govax's own /PTE (a page table
    ! entry). An integer is shown in the output radix, or /HEXADECIMAL,
    ! /DECIMAL, /OCTAL, /BINARY, or /DEFAULT (the output radix).
    ! /NOSYMBOLIC names each location by its address. The location is
    ! the rest of the line, which internal/debugger takes apart.
    verb examine
        qualifier   source/nonegatable
        qualifier   instruction/nonegatable
        qualifier   operands              -
                    /type=$string               -
                    /default=""
        qualifier   constants/nonegatable
        qualifier   shareable/nonegatable
        qualifier   byte/nonegatable
        qualifier   word/nonegatable
        qualifier   longword/nonegatable
        qualifier   quadword/nonegatable
        qualifier   ascii                 -
                    /type=$string               -
                    /default=""/nonegatable
        qualifier   psl/nonegatable
        qualifier   pte/nonegatable
        qualifier   octaword/nonegatable
        qualifier   float/nonegatable
        qualifier   f_float/alias=float
        qualifier   d_float/nonegatable
        qualifier   g_float/nonegatable
        qualifier   h_float/nonegatable
        qualifier   packed               -
                    /type=$integer/nonegatable
        qualifier   ascic/nonegatable
        qualifier   ac/alias=ascic
        qualifier   asciw/nonegatable
        qualifier   aw/alias=asciw
        qualifier   asciz/nonegatable
        qualifier   az/alias=asciz
        qualifier   ascid/nonegatable
        qualifier   ad/alias=ascid
        qualifier   date_time/nonegatable
        qualifier   condition_value/nonegatable
        qualifier   psw/nonegatable
        qualifier   type                 -
                    /type=$string/list/nonegatable
        qualifier   hexadecimal/nonegatable
        qualifier   decimal/nonegatable
        qualifier   octal/nonegatable
        qualifier   binary/nonegatable
        qualifier   default/nonegatable
        qualifier   symbolic
        parameter   location              -
                    /type=$rest_of_line
        disallow    any2(byte, word, longword, quadword, octaword, psl, psw, pte, instruction, float, d_float, g_float, h_float, packed, ascic, asciw, asciz, ascid, date_time, condition_value, type)
        disallow    any2(hexadecimal, decimal, octal, binary, default)
    verb ex/alias=examine

    ! TYPE [module\]line[:line][,...] shows lines of a module's source, as VMS's does
    ! (testdata/dbg85), of the module the program is in unless one is named.
    verb type
        parameter   lines               -
                    /type=$rest_of_line

    ! DEPOSIT[/type] location = value stores a value (a number in the
    ! input radix, a floating literal, or a quoted string) at a location:
    ! a register or an address. The type is a type qualifier (EXAMINE's,
    ! but for /PSL, /PSW, and /PTE), else SET TYPE/OVERRIDE's, else the
    ! type of the data the location labels, else SET TYPE's, else a
    ! longword. /INSTRUCTION assembles a quoted instruction there.
    verb deposit
        qualifier   byte/nonegatable
        qualifier   word/nonegatable
        qualifier   longword/nonegatable
        qualifier   quadword/nonegatable
        qualifier   ascii                -
                    /type=$string               -
                    /default=""/nonegatable
        qualifier   octaword/nonegatable
        qualifier   float/nonegatable
        qualifier   f_float/alias=float
        qualifier   d_float/nonegatable
        qualifier   g_float/nonegatable
        qualifier   h_float/nonegatable
        qualifier   packed               -
                    /type=$integer/nonegatable
        qualifier   ascic/nonegatable
        qualifier   ac/alias=ascic
        qualifier   asciw/nonegatable
        qualifier   aw/alias=asciw
        qualifier   asciz/nonegatable
        qualifier   az/alias=asciz
        qualifier   ascid/nonegatable
        qualifier   ad/alias=ascid
        qualifier   date_time/nonegatable
        qualifier   condition_value/nonegatable
        qualifier   type                 -
                    /type=$string/list/nonegatable
        qualifier   instruction/nonegatable
        parameter   assignment           -
                    /type=$rest_of_line         -
                    /prompt="Location"
        disallow    any2(byte, word, longword, quadword, octaword, float, d_float, g_float, h_float, packed, ascic, asciw, asciz, ascid, date_time, condition_value, type, instruction)
    verb d/alias=deposit

    ! EVALUATE[/radix] expression shows an expression's value: the
    ! contents of a data label (EVALUATE/ADDRESS shows its address). The
    ! number is in the output radix, or /HEXADECIMAL, /DECIMAL, /OCTAL, or
    ! /BINARY; /CONDITION_VALUE shows the message of the status it is.
    verb evaluate
        qualifier   address/nonegatable
        qualifier   condition_value/nonegatable
        qualifier   hexadecimal/nonegatable
        qualifier   decimal/nonegatable
        qualifier   octal/nonegatable
        qualifier   binary/nonegatable
        parameter   expression           -
                    /type=$rest_of_line         -
                    /prompt="Expression"
        disallow    any2(hexadecimal, decimal, octal, binary)
    verb eval/alias=evaluate

    ! SYMBOLIZE address shows each name the debugger has for an address:
    ! the program's symbols and lines, and then the global symbol table's.
    verb symbolize
        parameter   address              -
                    /type=$rest_of_line         -
                    /prompt="Address"

end

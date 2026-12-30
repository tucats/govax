$!  Copyright (c) 1997-2026 Forest Edge Software
$!                See LICENSE for applicable MIT license information.
$!
$!  STARTUP.COM - govax's startup procedure, SYS$MANAGER:STARTUP.COM on
$!  the system volume (docs/planning/PHASE-87 - system volume.md). govax runs it at
$!  command level 1 when it starts, before any of your commands. It is a
$!  DCL command procedure: each command line starts with "$", and "$!"
$!  starts a comment. A line without a "$" is data, for whatever reads the
$!  procedure's input (here, the debugger).
$!
$!  govax supplies this file, and replaces it with its own newer copy when
$!  it has one, unless you have changed it. Put your own startup commands
$!  in SYS$MANAGER:SYSTARTUP_VMS.COM, which this procedure runs last and
$!  govax never replaces.
$!
$!  The system logical names. govax defines SYS$SYSDEVICE (the system
$!  volume's device), and SYS$SYSROOT, SYS$COMMON, and SYS$SPECIFIC (its
$!  [SYSTEM] directory, as a root: SYS$SYSROOT:[SYSEXE] is the directory
$!  [SYSTEM.SYSEXE]) when it mounts the volume; the rest are defined
$!  here, so they can be changed.
$!  With no system volume (govax started with --system-file none, or a
$!  volume it couldn't mount), there is no SYS$SYSDEVICE, and govax's
$!  built-in files are used instead.
$!
$ system_volume = f$trnlnm("SYS$SYSDEVICE") .nes. ""
$ if system_volume
$ then
$    define/system/executive_mode sys$system  sys$sysroot:[sysexe]
$    define/system/executive_mode sys$manager sys$sysroot:[sysmgr]
$    define/system/executive_mode sys$help    sys$sysroot:[syshlp]
$    define/system/executive_mode sys$library sys$sysroot:[syslib]
$    define/system/executive_mode sys$share   sys$sysroot:[syslib]
$    define/system/executive_mode sys$message sys$sysroot:[sysmsg]
$    define/system/executive_mode sys$sources sys$sysroot:[sources]
$    define/system/executive_mode sys$examples sys$sysroot:[syshlp.examples]
$!
$!   The system's login procedure, which DCL runs first at each login,
$!   before the account's own (SYS$MANAGER:SYLOGIN.COM, a file govax
$!   creates once and never replaces).
$!
$    define/system/executive_mode sys$sylogin "SYS$MANAGER:SYLOGIN"
$ endif
$!
$!  The microkernel. On the system volume it is SYS$SOURCES:KERNEL.ASM
$!  (which includes SSDEF.ASM from beside it), so an edited kernel is the
$!  one that boots. Without one, it is govax's built-in kernel.asm.
$!
$ kernel = """kernel.asm"""
$ if system_volume then kernel = "sys$sources:kernel.asm"
$!
$!  The memory's sizes, all in 512-byte pages. Each is the default here
$!  unless govax's configuration sets its vax.memory.* item (see HELP
$!  CONFIG KEYS), so they can be changed without a STARTUP.COM of your
$!  own. A configured value is read as a DCL integer: decimal, or %X for
$!  hex.
$!
$!  SIZE is physical memory (16384 pages is 8MB). P0, P1, and S0 are the
$!  virtual address regions INITIALIZE/MEMORY maps (0 shares what
$!  physical memory is left among the regions given 0), and KSP, ESP,
$!  SSP, and ISP the kernel, executive, supervisor, and interrupt stacks
$!  (ESP, SSP, and ISP's defaults are INITIALIZE/MEMORY's own). The
$!  supervisor stack is in P1, and the others in S0.
$!
$!  With paging on (vax.sysgen.paging.enable), the regions cost virtual
$!  space rather than memory, and P0, P1, and S0 are 0 unless configured:
$!  INITIALIZE/MEMORY's paging defaults, sized for processes rather than
$!  for memory (see HELP INITIALIZE /MEMORY).
$!
$ memory_size = 16384
$ if f$config("vax.memory.size", "EXISTS") then -
     memory_size = f$integer(f$config("vax.memory.size"))
$ memory_p0 = 16384
$ memory_p1 = 8192
$ memory_s0 = 8192
$ if f$config("vax.sysgen.paging.enable", "BOOLEAN")
$ then
$    memory_p0 = 0
$    memory_p1 = 0
$    memory_s0 = 0
$ endif
$ if f$config("vax.memory.p0", "EXISTS") then -
     memory_p0 = f$integer(f$config("vax.memory.p0"))
$ if f$config("vax.memory.p1", "EXISTS") then -
     memory_p1 = f$integer(f$config("vax.memory.p1"))
$ if f$config("vax.memory.s0", "EXISTS") then -
     memory_s0 = f$integer(f$config("vax.memory.s0"))
$ memory_ksp = 20
$ if f$config("vax.memory.ksp", "EXISTS") then -
     memory_ksp = f$integer(f$config("vax.memory.ksp"))
$ memory_esp = 8
$ if f$config("vax.memory.esp", "EXISTS") then -
     memory_esp = f$integer(f$config("vax.memory.esp"))
$ memory_ssp = 32
$ if f$config("vax.memory.ssp", "EXISTS") then -
     memory_ssp = f$integer(f$config("vax.memory.ssp"))
$ memory_isp = 4
$ if f$config("vax.memory.isp", "EXISTS") then -
     memory_isp = f$integer(f$config("vax.memory.isp"))
$!
$!  Initialize the physical memory. INIT/VAX's page count is an
$!  expression in the console's radix, so ^D marks it decimal.
$!
$ init/vax ^d'memory_size'
$!
$!   Create page tables for the VAX physical memory.
$!   P0 and P1 may together be larger than physical
$!   memory; their pages take memory only when touched.
$!   With paging off, S0 is mapped to physical memory
$!   and must fit in it; with paging on, it may be
$!   larger.
$!
$ initialize/memory /p0='memory_p0' /p1='memory_p1' /s0='memory_s0' -
     /ksp='memory_ksp' /esp='memory_esp' /ssp='memory_ssp' /isp='memory_isp'
$!
$!	Assemble the microkernel.
$!
$! ASM is the console's only until the microkernel is in place; after this,
$! it is a debugger command.
$!
$ asm 'kernel'
$!
$ set quantum 1
$!
$! GO is a debugger command: start the debugger, and give it, as data
$! lines, the commands that run the microkernel's initialization and
$! return to the console.
$!
$ debug
go exe$initialize
exit
$!
$ set debug nouserhalt
$! set debug process
$ set radix dec
$!
$! Create devices
$!
$! The console terminal, under the name TT translates to: TTA0 in
$! single-user govax, OPA0 in a multiuser system.
$! (201588743 is 0C040007 hex: REC, CCL, TRM, AVL, IDV, ODV, a terminal's
$! DEVCHAR; 65540 is [1,4], SYSTEM's UIC, the owner VMS 7.1 showed TTA0:.
$! 402690992 and 2030047232 are DEVDEPEND and DEVDEPEND2: a VT100's
$! characteristics with 24 lines, as a new terminal has them.)
$ console_device = f$trnlnm("TT") - "_" - ":"
$ define/device 'console_device'/devclass=term/devtype=vt100/devbufsiz=80/devchar=201588743/ownuic=65540 -
	/devdepend=402690992/devdepend2=2030047232
$ delete/symbol console_device
$!
$! The null device: writes are discarded and reads are at end of file.
$!
$! (202702849 is 0C150001 hex, the DEVCHAR VMS 7.1 gives NLA0:.)
$ define/device nla0/devclass=mailbox/devtype=null/devchar=202702849/ownuic=65537/devbufsiz=512
$!
$! The line printers: LPA0: always, and LPA1: to LPA7: each when one of
$! its own configuration keys (vax.printer.lpaN.queue, .command, or
$! .banner; HELP CONFIGURATION KEYS) is set. Each is an LP11
$! as VMS 7.1 gave LPA0:, but lower case: 134479875 is 08040003 hex (REC,
$! CCL, AVL, ODV), 1107296418 is 420000A2 hex (66 lines, Formfeed,
$! Truncate, Lowercase), and DEVCHAR2 512 is DEV$M_NNM. Its owner is
$! [1,4], SYSTEM.
$ printer_unit = 0
$ printer_loop:
$    printer_key = "vax.printer.lpa" + f$string(printer_unit) + "."
$    if printer_unit .eq. 0 .or. f$config(printer_key + "queue") .nes. "" .or. -
        f$config(printer_key + "command") .nes. "" .or. -
        f$config(printer_key + "banner") .nes. "" then -
        define/device lpa'printer_unit'/devclass=lp/devtype=lp11/devbufsiz=132 -
            /devchar=134479875/devchar2=512/devdepend=1107296418/ownuic=65540
$    printer_unit = printer_unit + 1
$ if printer_unit .lt. 8 then goto printer_loop
$ delete/symbol printer_unit
$ delete/symbol printer_key
$!
$! The tape drives: MUA0: up to as many as vax.tape.drives says, 4 if
$! it says nothing, none for 0 (HELP CONFIGURATION KEYS). A reel is put
$! in one by SYSMAN's CONTAINER ATTACH, and only a drive defined here, or
$! by DEFINE/DEVICE in SYSTARTUP_VMS.COM, can take one. Each is a TU81,
$! as VMS 7.1 showed simh's MUA0: (testdata/tp197): 205799480 is
$! 0C444038 hex (DIR, SDI, SQD, FOD, AVL, ELG, IDV, ODV), 8737 is 2221
$! hex (CLU, MSCP, NNM, LOC), 1216 is 4C0 hex (1600 bits per inch,
$! Normal-11 format), DEVDEPEND2 260 is 104 hex, VMS's, and the buffer
$! 2048 bytes. Its owner is [1,4], SYSTEM.
$ tape_drives = f$config("vax.tape.drives")
$ if tape_drives .eqs. "" then tape_drives = "4"
$ tape_drives = f$integer(tape_drives)
$ tape_unit = 0
$ tape_loop:
$    if tape_unit .ge. tape_drives then goto tape_done
$    define/device mua'tape_unit'/devclass=tape/devtype=tu81/devbufsiz=2048 -
        /devchar=205799480/devchar2=8737/devdepend=1216/devdepend2=260 -
        /ownuic=65540/medianame=TU81/mediatype=MU
$    tape_unit = tape_unit + 1
$    goto tape_loop
$ tape_done:
$ delete/symbol tape_unit
$ delete/symbol tape_drives
$!
$! TT (the console, TTA0: or OPA0:) and SYS$INPUT/OUTPUT/ERROR/COMMAND
$! (the terminal as process-permanent files, _GOVAX$TTA0:) are predefined.
$!
$! The shareable images govax supplies in SYS$SHARE are installed, as
$! VMS's startup installs its own: an image installed with privileges
$! may use only installed shareable images (WHAT, in SYS$EXAMPLES, uses
$! PLIGRTL and LIBRTL). VMS's run-time libraries come first, with the
$! qualifiers VMS's startup gives each. A site's own shareable image is
$! the site's to install, in SYSTARTUP_VMS.COM. MTHRTL alone has a
$! logical name too, as on VMS, where MTHRTL.EXE is the scalar copy of
$! the library (UVMTHRTL.EXE) and a vector processor's system may define
$! MTHRTL as VMTHRTL instead.
$!
$ if system_volume
$ then
$    if f$search("SYS$SHARE:LIBRTL.EXE") .nes. "" then -
        install add sys$share:librtl/open/header_resident/shared
$    if f$search("SYS$SHARE:LIBRTL2.EXE") .nes. "" then -
        install add sys$share:librtl2/open/header_resident/shared
$    if f$search("SYS$SHARE:MTHRTL.EXE") .eqs. "" then goto no_mthrtl
$    define/system/executive_mode mthrtl sys$share:mthrtl.exe
$    install add sys$share:mthrtl/open/header_resident/shared
$ no_mthrtl:
$    if f$search("SYS$SHARE:LBRSHR.EXE") .nes. "" then -
        install add sys$share:lbrshr/open/header_resident/shared
$    if f$search("SYS$SHARE:SECURESHRP.EXE") .nes. "" then -
        install add sys$share:secureshrp/open/header_resident/shared/protected
$    if f$search("SYS$SHARE:SECURESHR.EXE") .nes. "" then -
        install add sys$share:secureshr/open/header_resident/shared
$    if f$search("SYS$SHARE:MOUNTSHR.EXE") .nes. "" then -
        install add sys$share:mountshr/open/header_resident/shared/protected
$    if f$search("SYS$SHARE:DISMNTSHR.EXE") .nes. "" then -
        install add sys$share:dismntshr/open/header_resident/shared/protected/nopurge
$    if f$search("SYS$SHARE:HFSRTL.EXE") .nes. "" then -
        install add sys$share:hfsrtl/open/header_resident/shared
$    if f$search("SYS$SHARE:DECC$SHR.EXE") .nes. "" then -
        install add sys$share:decc$shr/open/header_resident/shared
$    if f$search("SYS$SHARE:CMA$TIS_SHR.EXE") .nes. "" then -
        install add sys$share:cma$tis_shr/open/header_resident
$    if f$search("SYS$SHARE:FTNRTL.EXE") .nes. "" then -
        install add sys$share:ftnrtl/open/shared/header_resident
$    if f$search("SYS$SHARE:PLIGRTL.EXE") .nes. "" then -
        install add sys$share:pligrtl/open/shared/header_resident
$    if f$search("SYS$SHARE:DCLSHR.EXE") .nes. "" then -
        install add sys$share:dclshr/open/shared/header_resident
$    if f$search("SYS$SHARE:JSONRTL.EXE") .nes. "" then -
        install add sys$share:jsonrtl/open/shared/header_resident
$ endif
$!
$! Last, the site-specific startup: your own commands, in a file govax
$! creates once and never replaces.
$!
$ if system_volume
$ then
$    if f$search("SYS$MANAGER:SYSTARTUP_VMS.COM") .nes. "" then -
        @sys$manager:systartup_vms
$ endif
$!
$! A command left on govax's own command line (the one-shot command) is
$! run once this file is done, as the command interpreter's input after a
$! login command procedure; govax then exits.

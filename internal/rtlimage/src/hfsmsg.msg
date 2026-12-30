	.TITLE	HFSMSG The messages of HFSRTL, the host file library
	.IDENT	'V1.0'
!
! HFSMSG.MSG - the conditions of the HFS$ routines that RMS has no
! condition for, and the text of each. A failure that means what an RMS
! condition means is that RMS condition: RMS$_FNF for a host file that
! is not there. The Message utility compiles this file:
!
!	$ MESSAGE HFSMSG
!
! BUILDHFSRTL.COM links the object module into HFSRTL.EXE, so that a
! program that uses the library has the messages with it: $GETMSG,
! $PUTMSG, and LIB$SIGNAL find the text while the program runs. The
! procedure also links the module alone as SYS$MESSAGE:HFSMSG.EXE, a
! message file. After
!
!	$ SET MESSAGE SYS$MESSAGE:HFSMSG
!
! DCL has the text too, for a status that a program left in $STATUS.
!
! The facility is HFS, number 2046. The Message utility sets the
! customer bit in the condition values of a facility that is not
! DIGITAL's, so the facility field of each value is ^XFFE. Each message
! defines a global symbol, HFS$_ and the message's name, whose value is
! the condition value:
!
!	HFS$_HOSTFILE		^X0FFE8009
!	HFS$_NOTHOSTFILE	^X0FFE8010
!	HFS$_ISDIR		^X0FFE801A
!
! The values must not change: programs are compiled with them. Add a new
! message at the end, so that the numbers of the others stay as they
! are.
!
! HOSTFILE and NOTHOSTFILE are the answers of HFS$IS_HOST_FILE, a
! success and a warning, so that a program can test the low bit of the
! status. ISDIR is a file operation on a host directory.
!
	.FACILITY	HFS,2046 /PREFIX=HFS$_
	.SEVERITY	SUCCESS
HOSTFILE	<file specification is a host file>
	.SEVERITY	WARNING
NOTHOSTFILE	<file specification is not a host file>
	.SEVERITY	ERROR
ISDIR		<file is a directory>
	.END

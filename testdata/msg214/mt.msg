	.TITLE	MSGT Five facilities, and the reserved qualifiers
	.IDENT	'V1.0'
!
! MT.MSG - Phase 214's probe (README.md): several facilities in one
! source, the default prefix, and /SYSTEM and /SHARED, which change the
! bits of a value.
!
	.FACILITY	MSGT,1003
	.SEVERITY	ERROR
FIRST	<first facility, default prefix>
	.FACILITY	MSGU,1004 /PREFIX=MU_
SECOND	<second facility, a severity by qualifier>/ERROR
	.FACILITY	MSGV,1005 /SYSTEM
	.SEVERITY	ERROR
SYS	<a system facility>
	.FACILITY	MSGW,1006 /SHARED
	.SEVERITY	ERROR
SHR	<a shared message>
	.FACILITY	MSGX,1007 /SYSTEM /SHARED /PREFIX=MX_
	.SEVERITY	WARNING
BOTH	<both qualifiers>
	.END

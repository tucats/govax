	.TITLE	FTNMSG The messages of FTNRTL, the FORTRAN run-time library
	.IDENT	'V1.0'
!
! FTNMSG.MSG - the messages of the FOR facility: the conditions that the
! FORTRAN run-time library signals, and the text of each. The Message
! utility compiles this file:
!
!	$ MESSAGE FTNMSG
!
! BUILDFTN.COM links the object module into FTNRTL.EXE, so that a
! program that uses the library has the messages with it. They are also
! among the system's messages, as VMS's FOR messages are: F$MESSAGE
! finds the text of a FOR status when no program is running. govax
! reads them for that from the FTNRTL.EXE that is built into it, so
! this file is the one definition of each.
!
! The facility is FOR, number 24, one of DIGITAL's. The qualifier
! /SYSTEM says so: without it the Message utility sets the customer bit
! in every condition value. Each message defines a global symbol, FOR$_
! and the message's name, whose value is the condition value:
! FOR$_FILNOTFOU is ^X001880EC.
!
! The numbers, names, argument counts, and texts of messages 1 to 255
! are those of VMS 7.1. The numbers have gaps, as VMS's do: a .BASE
! directive gives the number of the message after it. A text's !/
! begins a new line, and !+ passes over an argument that the message
! does not show. The two messages at 262 are secondary messages of VMS.
!
! The messages from 300 are govax's own, for the statements of Fortran
! 90 that VAX FORTRAN did not have. VMS has other messages at some of
! these numbers. Add a new message at the end, so that the numbers of
! the others stay as they are.
!
	.FACILITY	FOR,24 /SYSTEM /PREFIX=FOR$_
	.BASE	1
	.SEVERITY	FATAL
NOTFORSPE	<not a FORTRAN-specific error!/!+!+  user PC !XL>/FAO_COUNT=3
NOTIMP		<not implemented!/!+!+  user PC !XL>/FAO_COUNT=3
	.SEVERITY	WARNING
IGNORED		<ignored requested disposition!/!+!+  user PC !XL>/FAO_COUNT=3
IGNNOTDEL	<ignored requested disposition, file not deleted!/!+!+  user PC !XL>/FAO_COUNT=3
	.BASE	17
	.SEVERITY	FATAL
SYNERRNAM	<syntax error in NAMELIST input at or before "!AS"!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=4
TOOMANVAL	<too many values for NAMELIST variable "!AC"!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=4
INVREFVAR	<invalid reference to variable "!AS" in NAMELIST input!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=4
REWERR		<REWIND error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
DUPFILSPE	<duplicate file specifications!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INPRECTOO	<input record too long!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
BACERR		<BACKSPACE error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
ENDDURREA	<end-of-file during read!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
RECNUMOUT	<record number outside range!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
OPEDEFREQ	<OPEN or DEFINE FILE required for keyed or direct access!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
TOOMANREC	<too many records in I/O statement!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
CLOERR		<CLOSE error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
FILNOTFOU	<file not found!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
OPEFAI		<open failure!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
MIXFILACC	<mixed file access modes!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INVLOGUNI	<invalid logical unit number!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
ENDFILERR	<ENDFILE error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
UNIALROPE	<unit already open!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
SEGRECFOR	<segmented record format error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
ATTACCNON	<attempt to access non-existent record!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INCRECLEN	<inconsistent record length!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
ERRDURWRI	<error during write!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
ERRDURREA	<error during read!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
RECIO_OPE	<recursive I/O operation!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INSVIRMEM	<insufficient virtual memory!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
NO_SUCDEV	<no such device!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
FILNAMSPE	<file name specification error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INCRECTYP	<inconsistent record type!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
KEYVALERR	<keyword value error in OPEN statement!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INCOPECLO	<inconsistent OPEN/CLOSE parameters!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
WRIREAFIL	<write to READONLY file!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INVARGFOR	<invalid argument to FORTRAN Run-Time Library!/!+!+  user PC !XL>/FAO_COUNT=3
INVKEYSPE	<invalid key specification!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INCKEYCHG	<inconsistent key change or duplicate key!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INCFILORG	<inconsistent file organization!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
SPERECLOC	<specified record locked!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
NO_CURREC	<no current record!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
REWRITERR	<REWRITE error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
DELERR		<DELETE error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
UNLERR		<UNLOCK error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
FINERR		<FIND error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.BASE	59
LISIO_SYN	<list-directed I/O syntax error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INFFORLOO	<infinite format loop!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
FORVARMIS	<format/variable-type mismatch!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
SYNERRFOR	<syntax error in format!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.SEVERITY	ERROR
OUTCONERR	<output conversion error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.SEVERITY	FATAL
INPCONERR	<input conversion error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.BASE	66
OUTSTAOVE	<output statement overflows record!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
INPSTAREQ	<input statement requires too much data!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
VFEVALERR	<variable format expression value error!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.BASE	93
ADJARRDIM	<adjustable array dimension error>
INVMATKEY	<invalid key match specifier for key direction!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.SEVERITY	ERROR
FLOCONFAI	<floating point conversion failed!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
	.BASE	262
	.SEVERITY	FATAL
INVTEXREC	<invalid text is "!AS" in record number !UL>/FAO_COUNT=2
INVTEX		<invalid text is "!AS">/FAO_COUNT=1
	.BASE	300
NOTCONFOR	<array shapes do not conform>
ALREADYALLOC	<allocatable array is already allocated>
NOTALLOC	<allocatable array or pointer is not allocated>
BADARRDESC	<argument is not an array descriptor of the dummy argument's rank>
BADDEALLOC	<the pointer's target was not made by ALLOCATE, or is not the whole of it>
BADREPEAT	<REPEAT count negative or result too long>
REAWRIFIL	<read from a file opened ACTION='WRITE'!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
EORDURREA	<end-of-record during read!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
BADADVANCE	<ADVANCE= value is neither YES nor NO!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
NONADVUNIT	<nonadvancing I/O on a unit with keyed access!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
RECTOOSHO	<input record too short for its format, PAD='NO'!/  unit !SL  file !AS!/  user PC !XL>/FAO_COUNT=3
NOTASSOC	<pointer is not associated>
UNALLOCATED	<allocatable array is not allocated>
	.END

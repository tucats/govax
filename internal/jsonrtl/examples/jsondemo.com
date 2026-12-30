$!  JSONDEMO.COM - builds and runs the sample program of the JSON library
$!  in each of its three languages: MACRO-32, Fortran 90, and PL/I.
$!
$!  The three programs are JSONDEMO.MAR, JSONDEMO.F90, and JSONDEMO.PLI,
$!  in the directory this procedure is in,
$!  SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]. Each reads SAMPLE.JSON with
$!  JSON$PARSE_FILE and prints the same report.
$!
$!  The object file and the image, JSONDEMO.OBJ and JSONDEMO.EXE, are made
$!  in your default directory, one language after another, and each is
$!  deleted after its run. Only the version that the procedure made is
$!  deleted, so a JSONDEMO of your own in the directory is left alone. Each program asks for the file SAMPLE; the logical name
$!  SAMPLE, defined here for each run, is the sample file in the
$!  procedure's directory.
$!
$!  P1 names one language, MACRO, FORTRAN, or PLI. With no P1 the procedure
$!  does all three.
$!
$!  Usage: @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO [language]
$!
$ on error then goto failed
$ here = f$environment("PROCEDURE")
$ here = f$parse(here,,,"DEVICE") + f$parse(here,,,"DIRECTORY")
$ language = f$edit(p1,"UPCASE")
$ if language .eqs. "" .or. language .eqs. "MACRO" then call demo "MACRO-32" "MACRO" "MAR"
$ if language .eqs. "" .or. language .eqs. "FORTRAN" then call demo "Fortran 90" "FORTRAN" "F90"
$ if language .eqs. "" .or. language .eqs. "PLI" then call demo "PL/I" "PLI" "PLI"
$ exit
$!
$ failed:
$ exit $status
$!
$!  DEMO name command type - compile JSONDEMO.type with the command, link
$!  it, and run it
$!
$ demo: subroutine
$ on error then exit $status
$ write sys$output ""
$ write sys$output "JSONDEMO in ''p1':"
$ write sys$output ""
$ 'p2' 'here'jsondemo.'p3'
$ link jsondemo
$ define/user_mode sample 'here'sample.json
$ run jsondemo
$ delete jsondemo.obj;0,jsondemo.exe;0
$ endsubroutine

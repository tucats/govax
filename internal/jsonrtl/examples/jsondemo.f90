! JSONDEMO.F90 - a JSON file read with the JSON library, from Fortran
!
! The program reads SAMPLE.JSON, a list of computer systems, and prints
! a report of it. JSONDEMO.MAR and JSONDEMO.PLI are the same program in
! MACRO-32 and PL/I, and the three print the same lines.
!
!     $ FORTRAN JSONDEMO
!     $ LINK JSONDEMO
!     $ RUN JSONDEMO
!
! LINK finds the library, SYS$SHARE:JSONRTL.EXE, by itself.
!
! How the library is called from Fortran:
!
!   - INCLUDE '($JSONDEF)' declares the routines, the type codes
!     (JSON$K_STRING and so on), and the conditions (JSON$_SYNTAX and so
!     on). Every routine is an INTEGER function that returns a VMS
!     condition value: odd for success, even for failure.
!   - An item is an INTEGER variable. JSON$PARSE_FILE stores the whole
!     document's item in it, and JSON$MEMBER and JSON$ELEMENT store the
!     items inside that one. The program never looks at the number.
!   - A string comes back in a CHARACTER variable, filled with blanks.
!     The optional last argument of JSON$STRING receives the string's
!     length, for a program that must tell the string from the blanks.
!   - A key is passed as a constant, 'name'. Blanks at the end of a key
!     count, so a key in a variable is passed as KEY(:LENGTH).
!   - An optional argument is left out by ending the argument list early.
!
program jsondemo
  implicit none
  include '($JSONDEF)'

  integer :: doc, systems, system, disks, disk, item, list
  integer :: sts, n, i, j, k, year, kind, length, line, column, total, used
  integer :: vector(2)
  logical :: clustered
  real(kind=8) :: mips, sum
  character(len=40) :: site, date
  character(len=12) :: name
  character(len=8) :: key
  character(len=80) :: text

  ! Read and parse the file. A name with no type gets the type .JSON.
  ! If the text is not JSON, LINE and COLUMN say where it went wrong.
  sts = json$parse_file('SAMPLE', doc, line, column)
  if (sts == json$_syntax) then
    print '(1x,a,i0,a,i0)', 'SAMPLE.JSON is not JSON at line ', line, ', column ', column
  end if
  call check(sts)

  ! The document is an object. Take two of its members by their keys.
  ! N and K receive the lengths of the strings.
  call check(json$member(doc, 'site', item))
  call check(json$string(item, site, n))
  call check(json$member(doc, 'updated', item))
  call check(json$string(item, date, k))
  print '(1x,4a)', 'Site: ', site(:n), ', updated ', date(:k)

  ! The member "systems" is an array. JSON$COUNT says how many elements
  ! it has, and JSON$ELEMENT gives each one, counted from 1.
  call check(json$member(doc, 'systems', systems))
  call check(json$count(systems, n))
  print '(1x,i0,a)', n, ' systems'
  print '(1x)'

  sum = 0
  do i = 1, n
    call check(json$element(systems, i, system))

    ! Each element is an object. Each value is read by the routine for
    ! its type: a string, an integer, a real number, and a boolean, which
    ! a LOGICAL variable takes as it is.
    call check(json$member(system, 'name', item))
    call check(json$string(item, name))
    call check(json$member(system, 'year', item))
    call check(json$integer(item, year))
    call check(json$member(system, 'mips', item))
    call check(json$real(item, mips))
    call check(json$member(system, 'cluster', item))
    call check(json$boolean(item, clustered))
    sum = sum + mips

    ! The line for this system is built in TEXT. USED is how much of
    ! TEXT is in use.
    write (text, '(a12,2x,i4,2x,f3.1,a)') name, year, mips, ' MIPS  '
    if (clustered) then
      text(31:) = 'in the cluster  disks:'
    else
      text(31:) = 'standalone      disks:'
    end if
    used = 52

    ! An array inside the object. Each name is written straight into the
    ! rest of the line, after a blank.
    call check(json$member(system, 'disks', disks))
    call check(json$count(disks, k))
    do j = 1, k
      call check(json$element(disks, j, disk))
      call check(json$string(disk, text(used+2:), length))
      used = used + 1 + length
    end do
    print '(1x,a)', text(:used)

    ! A member that only some systems have. JSON$_NOMEMBER is a status
    ! that a program expects, so it is tested for and not treated as an
    ! error.
    sts = json$member(system, 'note', item)
    if (sts /= json$_nomember) then
      call check(sts)
      call check(json$string(item, text, length))
      print '(1x,14x,2a)', 'note: ', text(:length)
    end if
  end do

  print '(1x)'
  print '(1x,a,f3.1,a)', 'Total: ', sum, ' MIPS'

  ! A program that does not know an object's keys can ask for them:
  ! JSON$KEY gives the key of member I, JSON$ELEMENT its value, and
  ! JSON$TYPE the type of the value.
  print '(1x)'
  print '(1x,a)', 'The members of the first system:'
  call check(json$element(systems, 1, system))
  call check(json$count(system, n))
  do i = 1, n
    call check(json$key(system, i, key))
    call check(json$element(system, i, item))
    call check(json$type(item, kind))
    print '(1x,2x,a8,1x,a)', key, trim(type_name(kind))
  end do

  ! JSON$PARSE parses a text that the program already has. This one is
  ! an array of integers.
  call check(json$parse('[10, 20, 12]', list))
  call check(json$count(list, n))
  total = 0
  do i = 1, n
    call check(json$element(list, i, item))
    call check(json$integer(item, k))
    total = total + k
  end do
  print '(1x)'
  print '(1x,a,i0)', 'A text in the program: [10, 20, 12] adds up to ', total

  ! A status that is not a success has a message. The library brings its
  ! messages with it: they are in JSONRTL.EXE, so SYS$PUTMSG finds the
  ! text while a program that uses the library runs. Here the document,
  ! which is an object, is asked for an integer. The status is
  ! JSON$_WRONGTYPE. It goes in a message vector, the number of longwords
  ! that follow and then the status, and SYS$PUTMSG displays its message.
  sts = json$integer(doc, k)
  print '(1x)'
  print '(1x,a)', 'A status and its message:'
  vector(1) = 1
  vector(2) = sts
  call sys$putmsg(vector)

  ! JSON$FREE releases a whole document: every item in it, and the
  ! handles to them. It is given the item that the parse returned.
  call check(json$free(list))
  call check(json$free(doc))

contains

  ! CHECK ends the program with a status that is not a success. DCL then
  ! shows the status's message.
  subroutine check(status)
    integer, intent(in) :: status
    if (iand(status, 1) == 0) call sys$exit(%val(status))
  end subroutine check

  ! TYPE_NAME is the name of a type code.
  function type_name(code)
    integer, intent(in) :: code
    character(len=7) :: type_name
    select case (code)
    case (json$k_integer)
      type_name = 'integer'
    case (json$k_string)
      type_name = 'string'
    case (json$k_boolean)
      type_name = 'boolean'
    case (json$k_array)
      type_name = 'array'
    case (json$k_object)
      type_name = 'object'
    case (json$k_null)
      type_name = 'null'
    case (json$k_real)
      type_name = 'real'
    case default
      type_name = 'invalid'
    end select
  end function type_name

end program jsondemo

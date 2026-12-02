! STATE: fcalc's module FCSTATE on the command lines of STATE.DAT: SET's
! settings shown as SAVE writes them; FILE_NAME of names with and without
! a type and a directory; LET and DEF; SAVE (each kind of value written in
! the fewest digits that read back as itself, a literal or, too long for
! a line, zeros() and pieces of rows), read back by TYPE with its heading's
! time masked; RUN, a file of commands read line by line (its status each),
! one too long, one missing; NEST, two files at once, one running already;
! LOG, begun in an empty file (EMPTY makes one: the twins share a
! volume), appended to, closed twice. The command lines are this driver's, not
! fcalc's. PCALC's twin, state.pli, must print the same lines.
program drvstate
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  use fclexer
  use fctree
  use fcsymbols
  use fcfuncs
  use fceval
  use fcnumeric
  use fcstate
  implicit none
  character(len=200) :: line, text
  character(len=60) :: word, arg1, arg2
  character(len=name_length) :: name, params(1)
  type(node), pointer :: p
  type(quantity) :: q
  type(token) :: t
  integer :: ios, n, k, length, status, column

  call start_symbols()
  open (unit=10, file='STATE.DAT', status='OLD', action='READ')
  do
    read (10, '(A)', iostat=ios) line
    if (ios /= 0) exit
    call say('> ' // trim(line))
    word = ' '
    arg1 = ' '
    arg2 = ' '
    read (line, *, iostat=ios) word, arg1, arg2
    select case (trim(word))
    case ('setting')
      call say(trim(setting_line(trim(arg1), .false.)))
      if (arg1 == 'echo') call say(trim(setting_line(trim(arg1), .true.)))
    case ('set')
      read (arg2, *) n
      select case (trim(arg1))
      case ('digits')
        digits = n
      case ('format')
        number_format = n
      case ('angle')
        angle_mode = n
      case ('base')
        number_base = n
      case default
        seed_given = .true.
        seed_number = n
      end select
    case ('file')
      call say(trim(file_name(trim(line(6:)))))
    case ('let')
      call scan_line(trim(line))
      call advance(1)
      if (read_name(name)) then
        call advance(1)
        p => parse_expression()
        if (.not. failed()) then
          q = evaluate(p)
          if (failed()) then
            call release(q)
          else
            call set_variable(trim(name), q)
          end if
        end if
        call free_tree(p)
      end if
    case ('def')
      call scan_line(trim(line))
      call advance(1)
      if (read_name(name)) then
        if (read_name(params(1))) then
          call advance(1)
          column = current_column()
          p => parse_expression()
          if (failed()) then
            call free_tree(p)
          else
            call define_function(trim(name), 1, params, p, trim(line(column:)))
          end if
        end if
      end if
    case ('save')
      call save_state(trim(file_name(trim(arg1))), 1)
    case ('type')
      call show_file(trim(arg1))
    case ('run')
      if (open_input(trim(file_name(trim(arg1))), 1, 1)) then
        call read_all(1)
        call close_input(1)
      end if
    case ('nest')
      if (open_input(trim(file_name(trim(arg1))), 1, 1)) then
        if (open_input(trim(file_name(trim(arg2))), 2, 2)) then
          call read_line(text, length, status, 2)
          call show_line(text, length, status)
          if (open_input(trim(file_name(trim(arg1))), 3, 3)) call close_input(3)
          call close_input(2)
        end if
        call close_input(1)
      end if
    case ('long')
      open (unit=12, file=trim(arg1), status='REPLACE', recl=300, carriagecontrol='LIST')
      write (12, '(A)') 'first'
      write (12, '(A)') repeat('x', 250)
      write (12, '(A)') 'last'
      close (12)
    case ('empty')
      open (unit=12, file=trim(arg1), status='REPLACE', carriagecontrol='LIST')
      close (12)
    case ('log')
      call open_log(trim(file_name(trim(arg1))), 1)
    case ('logoff')
      call close_log(1)
    case ('say')
      call say(trim(line(5:)))
    end select
    call report(trim(line))
    call clear_error()
  end do
  close (10)

  call clear_variables()
  call clear_functions()

contains

  ! READ_ALL reads the file of commands at DEPTH to its end, showing each
  ! line and its status.
  subroutine read_all(depth)
    integer, intent(in) :: depth

    do
      call read_line(text, length, status, depth)
      if (status < 0) exit
      call show_line(text, length, status)
    end do
  end subroutine read_all

  subroutine show_line(text, length, status)
    character(len=*), intent(in) :: text
    integer, intent(in) :: length, status

    if (status == 0) then
      call say(trim(masked(text(:length))) // '  [0]')
    else
      call say('[' // achar(48 + status) // '] too long')
    end if
  end subroutine show_line

  ! SHOW_FILE shows the file NAME's lines, a heading's time masked.
  subroutine show_file(name)
    character(len=*), intent(in) :: name
    character(len=200) :: record

    open (unit=11, file=name, status='OLD', action='READ')
    do
      read (11, '(A)', iostat=ios) record
      if (ios /= 0) exit
      call say(trim(masked(trim(record))))
    end do
    close (11)
  end subroutine show_file

  ! MASKED is TEXT, a heading's time, if it has one of the right form,
  ! replaced by <time>.
  function masked(text) result(r)
    character(len=*), intent(in) :: text
    character(len=200) :: r
    integer :: at, j
    logical :: good

    r = text
    at = index(text, 'saved ')
    if (at > 0) then
      at = at + 6
    else
      at = index(text, 'opened ')
      if (at == 0) return
      at = at + 7
    end if
    if (len(text) - at + 1 /= 19) return
    good = .true.
    do j = 0, 18
      select case (j)
      case (4, 7)
        good = good .and. text(at + j:at + j) == '-'
      case (10)
        good = good .and. text(at + j:at + j) == ' '
      case (13, 16)
        good = good .and. text(at + j:at + j) == ':'
      case default
        good = good .and. index('0123456789', text(at + j:at + j)) > 0
      end select
    end do
    if (good) r = text(1:at - 1) // '<time>'
  end function masked
end program drvstate

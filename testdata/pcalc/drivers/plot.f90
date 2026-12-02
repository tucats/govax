! PLOT: fcalc's module FCPLOT on the command lines of PLOT.DAT: TABLE with
! FOR (steps given and not, a point's errors, every reading error) and of
! vectors, and PLOT with FOR, of vectors against their index, and VERSUS a
! vector (sizes, a Y range, the axes, marks covering one another, points
! with no value, and every error), each as fcalc's main program gives it
! a line; LET name = expr sets a variable, DEF f t = expr defines a
! function of one parameter, SHOW expr shows a value, and DIGITS n sets
! the digits shown. An error or warning is reported with the line shown.
! Values are shown to 15 digits. PCALC's twin, plot.pli, must print the
! same lines.
program drvplot
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  use fclexer
  use fctree
  use fcsymbols
  use fceval
  use fcnumeric
  use fcplot
  implicit none
  character(len=200) :: line
  character(len=name_length) :: name, params(1)
  type(node), pointer :: p
  type(quantity) :: q
  type(token) :: t
  integer :: ios
  character(len=12) :: c

  digits = 15
  call start_symbols()
  open (unit=10, file='PLOT.DAT', status='OLD', action='READ')
  do
    read (10, '(A)', iostat=ios) line
    if (ios /= 0) exit
    call say('> ' // trim(line))
    call scan_line(trim(line))
    t = token_at(position())
    select case (trim(t%text))
    case ('table')
      call table_command(trim(line))
    case ('plot')
      call plot_command(trim(line))
    case ('let')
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
      call advance(1)
      if (read_name(name)) then
        if (read_name(params(1))) then
          call advance(1)
          p => parse_expression()
          if (failed()) then
            call free_tree(p)
          else
            call define_function(trim(name), 1, params, p, '')
          end if
        end if
      end if
    case ('digits')
      call advance(1)
      t = token_at(position())
      digits = nint(t%number)
    case ('show')
      call advance(1)
      p => parse_expression()
      if (.not. failed()) then
        q = evaluate(p)
        if (.not. failed()) call show_quantity(q, '')
        call release(q)
      end if
      call free_tree(p)
    end select
    call report(trim(line))
    call clear_error()
  end do
  close (10)

  call clear_variables()
  call clear_functions()
  write (c, '(I12)') arrays_in_use()
  call say('arrays in use ' // trim(adjustl(c)))
  write (c, '(I12)') nodes_in_use()
  call say('nodes in use ' // trim(adjustl(c)))
end program drvplot

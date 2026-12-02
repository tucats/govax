! EVAL: fcalc's module FCEVAL on the commands of EVAL.DAT, one a line, its
! fields separated by |: e, an expression evaluated and shown; s, a
! variable set to an expression's value; f, a function defined (its name,
! its count of parameters, their names, and its expression); a, a
! variable's elements assigned (its name, the indexes as a call, and the
! value's expression); w, an expression evaluated with a name standing for
! a value; k, a name asked about as a built-in function. Errors are
! reported with the expression shown. Then the variables and functions
! are cleared, and the arrays and nodes left in use counted, none. Values
! are shown to 15 digits. PCALC's twin, eval.pli, must print the same
! lines.
program drveval
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  use fctree
  use fcsymbols
  use fceval
  implicit none
  character(len=200) :: line
  character(len=200) :: fields(12)
  character(len=name_length) :: params(max_params)
  type(node), pointer :: p, lhs
  type(quantity) :: q, x
  type(value) :: v
  integer :: nf, ios, k, count
  character(len=12) :: t

  digits = 15
  call start_symbols()
  open (unit=10, file='EVAL.DAT', status='OLD', action='READ')
  do
    read (10, '(A)', iostat=ios) line
    if (ios /= 0) exit
    call split(trim(line))
    call say('> ' // trim(line))

    select case (fields(1))
    case ('e')
      p => parsed(fields(2))
      if (.not. failed()) then
        q = evaluate(p)
        if (.not. failed()) call show_quantity(q, 'ans')
        call release(q)
      end if
      call free_tree(p)
      call report(trim(fields(2)))

    case ('s')
      p => parsed(fields(3))
      if (.not. failed()) then
        q = evaluate(p)
        if (failed()) then
          call release(q)
        else
          call set_variable(trim(fields(2)), q)
        end if
      end if
      call free_tree(p)
      call report(trim(fields(3)))

    case ('f')
      read (fields(3), *) count
      do k = 1, count
        params(k) = fields(3 + k)
      end do
      p => parsed(fields(4 + count))
      if (failed()) then
        call free_tree(p)
      else
        call define_function(trim(fields(2)), count, params(1:count), p, trim(fields(4 + count)))
      end if
      call report(trim(fields(4 + count)))

    case ('a')
      lhs => parsed(fields(3))
      p => parsed(fields(4))
      if (.not. failed()) then
        q = evaluate(p)
        if (.not. failed()) then
          if (find_variable(trim(fields(2)), x)) then
            if (assign_into(x, lhs, q)) then
              call set_variable(trim(fields(2)), x)
            else
              call release(x)
            end if
          end if
        end if
        call release(q)
      end if
      call free_tree(lhs)
      call free_tree(p)
      call report(trim(fields(3)))

    case ('w')
      p => parsed(fields(3))
      q = evaluate(p)
      call free_tree(p)
      v = q%s
      call release(q)
      p => parsed(fields(4))
      if (.not. failed()) then
        q = evaluate_with(p, trim(fields(2)), v)
        if (.not. failed()) call show_quantity(q, 'ans')
        call release(q)
      end if
      call free_tree(p)
      call report(trim(fields(4)))

    case ('k')
      if (known_function(trim(fields(2)))) then
        call say(trim(fields(2)) // ' is known')
      else
        call say(trim(fields(2)) // ' is not known')
      end if
    end select
    call clear_error()
  end do
  close (10)

  call clear_variables()
  call clear_functions()
  write (t, '(I12)') arrays_in_use()
  call say('arrays in use ' // trim(adjustl(t)))
  write (t, '(I12)') nodes_in_use()
  call say('nodes in use ' // trim(adjustl(t)))

contains

  ! SPLIT puts the fields of TEXT, separated by |, in FIELDS(1:NF).
  subroutine split(text)
    character(len=*), intent(in) :: text
    integer :: start, bar

    nf = 0
    start = 1
    do
      bar = index(text(start:), '|')
      nf = nf + 1
      if (bar == 0) then
        fields(nf) = text(start:)
        exit
      end if
      fields(nf) = text(start:start + bar - 2)
      start = start + bar
    end do
  end subroutine split

  ! PARSED is the tree of TEXT.
  function parsed(text) result(p)
    character(len=*), intent(in) :: text
    type(node), pointer :: p

    call scan_line(trim(text))
    p => parse_expression()
  end function parsed
end program drveval

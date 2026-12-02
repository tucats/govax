! SYMBOLS: fcalc's module FCSYMBOLS: variables set in an order that makes
! the tree deep, replaced, found, and removed (a leaf, an entry of one
! child, an entry of two), listed and visited in name order; the constants;
! functions defined, redefined, found, removed, listed, and visited; and the
! arrays and nodes left once every table is cleared. PCALC's twin,
! symbols.pli, must print the same lines.
program drvsymbols
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  use fctree
  use fcsymbols
  implicit none
  interface
    subroutine show_var(name, q)
      use fcarrays, only: quantity
      character(len=*), intent(in) :: name
      type(quantity), intent(in) :: q
    end subroutine show_var
    subroutine show_fn(head, text)
      character(len=*), intent(in) :: head, text
    end subroutine show_fn
  end interface
  character(len=4), parameter :: names(10) = (/ 'm   ', 'c   ', 't   ', 'a   ', 'z   ', &
    'd   ', 'b   ', 'x   ', 'q   ', 'arr ' /)
  character(len=5), parameter :: constants(6) = (/ 'pi   ', 'e    ', 'i    ', 'eps  ', 'huge ', 'nope ' /)
  type(quantity) :: q
  type(value) :: v
  type(node), pointer :: body
  type(function_entry), pointer :: f
  character(len=name_length) :: params(max_params)
  integer :: k
  real(rk) :: x

  call start_symbols()
  do k = 1, 9
    x = k
    call set_variable(trim(names(k)), real_quantity(x))
  end do
  q = new_array(2, 2)
  q%e(1, 1) = (1.0_rk, 0.0_rk)
  q%e(2, 1) = (2.0_rk, 0.0_rk)
  q%e(1, 2) = (3.0_rk, 0.0_rk)
  q%e(2, 2) = (4.0_rk, 1.0_rk)
  call set_variable('arr', q)
  call list_variables()

  if (find_variable('c', q)) call show_quantity(q, 'found c')
  call release(q)
  if (.not. find_variable('nosuch', q)) call say('no nosuch')
  call release(q)
  if (holds_array('arr')) call say('arr holds an array')
  if (.not. holds_array('c')) call say('c holds no array')
  call set_variable('c', real_quantity(100.0_rk))
  ! b is a leaf, t has one child, m (the root) and c two.
  if (remove_variable('b')) call say('removed b')
  if (remove_variable('t')) call say('removed t')
  if (remove_variable('m')) call say('removed m')
  if (remove_variable('c')) call say('removed c')
  call say('after removals')
  call list_variables()
  if (.not. remove_variable('nosuch')) call say('nosuch was never there')
  call each_variable(show_var)

  do k = 1, 6
    if (constant_value(trim(constants(k)), v)) then
      call say(trim(constants(k)) // ' = ' // trim(format_value(v)))
    else
      call say(trim(constants(k)) // ' is no constant')
    end if
    if (is_constant(trim(constants(k)))) call say('  is_constant')
  end do

  params = ' '
  params(1) = 'x'
  call define('f', 1, params, 'x * 2 + 1')
  params(2) = 'y'
  call define('g', 2, params, 'x ^ y')
  call define('h', 0, params, '42')
  params(1) = 'n'
  call define('f', 1, params, 'n - 1')
  call define('b', 1, params, 'n')
  call define('k', 1, params, 'n + n')
  call list_functions()
  f => find_function('g')
  if (associated(f)) call say('found ' // trim(heading(f)) // ' with ' // trim(f%text))
  if (.not. associated(find_function('nosuch'))) call say('no function nosuch')
  if (remove_function('f')) call say('removed f')
  if (remove_function('g')) call say('removed g')
  if (.not. remove_function('nosuch')) call say('nosuch was no function')
  call each_function(show_fn)

  call clear_variables()
  call clear_functions()
  call list_variables()
  call list_functions()
  call counts()

contains

  subroutine define(name, count, params, text)
    character(len=*), intent(in) :: name, text
    integer, intent(in) :: count
    character(len=*), intent(in) :: params(:)

    call scan_line(text)
    body => parse_expression()
    call define_function(name, count, params, body, text)
  end subroutine define

  subroutine counts()
    character(len=12) :: a, b

    write (a, '(I12)') arrays_in_use()
    write (b, '(I12)') nodes_in_use()
    call say('arrays ' // trim(adjustl(a)) // ' nodes ' // trim(adjustl(b)))
  end subroutine counts
end program drvsymbols

subroutine show_var(name, q)
  use fcmessages, only: say
  use fcarrays, only: quantity, list_quantity
  character(len=*), intent(in) :: name
  type(quantity), intent(in) :: q

  call say('visit ' // name)
  call list_quantity(name, q)
end subroutine show_var

subroutine show_fn(head, text)
  use fcmessages, only: say
  character(len=*), intent(in) :: head, text

  call say('visit ' // head // ' = ' // text)
end subroutine show_fn

! FUNCS: fcalc's module FCFUNCS: every built-in function on a table of
! values, the angle functions in each angle mode, the two-argument
! functions on pairs, and the list functions on lists, each call a line of
! FUNCS.DAT (its function's name, the angle mode, the count of arguments,
! and their places in the table); then the factorial and the table's own
! questions. Written by genfuncs.py with its twin, funcs.pli.
program drvfuncs
  use fckinds
  use fcmessages
  use fcvalues
  use fcfuncs
  implicit none
  integer, parameter :: nv = 20
  integer, parameter :: pr(nv) = (/ 0, 1, -1, 2, 1, -1, 3, 27, 1, 100, 1, 2, -1, 0, 7, 180, -45, 1, -7, 1 /)
  integer, parameter :: qr(nv) = (/ 1, 1, 1, 1, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 3, 1, 1, 1, 2, 3 /)
  integer, parameter :: ex(nv) = (/ 0, 0, 0, 0, 0, 0, 0, 0, -9, 0, 200, 0, 0, 0, 0, 0, 0, 16, 0, 0 /)
  integer, parameter :: pim(nv) = (/ 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 1, 1, 0, 0, 0, 0, 0, -1 /)
  integer, parameter :: qim(nv) = (/ 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 1, 1, 1, 1, 1, 3 /)
  type(value) :: a(nv), r, args(10)
  real(rk) :: x, y, p
  integer :: i, k, mode, n, at(10), ios
  character(len=12) :: name

  do i = 1, nv
    x = pr(i)
    x = x / qr(i)
    p = 1
    do k = 1, abs(ex(i))
      p = p * 10
    end do
    if (ex(i) < 0) then
      x = x / p
    else
      x = x * p
    end if
    y = pim(i)
    y = y / qim(i)
    a(i) = complex_value(x, y)
  end do

  open (unit=10, file='FUNCS.DAT', status='OLD', action='READ')
  do
    read (10, *, iostat=ios) name, mode, n, (at(k), k = 1, n)
    if (ios /= 0) exit
    angle_mode = mode
    do k = 1, n
      args(k) = a(at(k))
    end do
    r = apply_builtin(builtin_index(trim(name)), args(1:n))
    call show(trim(name), mode, n, at, r)
  end do
  close (10)

  angle_mode = a_radians
  do k = 1, nv
    at(1) = k
    call show('!', 1, 1, at, factorial_value(a(k)))
  end do
  call table('sqrt')
  call table('rand')
  call table('if')
  call table('hypot')
  call table('mean')
  call table('nosuch')
  call table('SQRT')
  call table('')

contains

  subroutine show(name, mode, n, at, v)
    character(len=*), intent(in) :: name
    integer, intent(in) :: mode, n, at(:)
    type(value), intent(in) :: v
    character(len=40) :: head
    integer :: k

    write (head, '(I1, 10I3)') mode, (at(k), k = 1, n)
    if (v%err /= 0) then
      call say(name // ' ' // trim(head) // ' error ' // trim(error_ident(v%err)))
    else
      call say(name // ' ' // trim(head) // ' ' // trim(format_value(v)))
    end if
  end subroutine show

  subroutine table(name)
    character(len=*), intent(in) :: name
    character(len=40) :: t
    integer :: id

    id = builtin_index(name)
    write (t, '(I4)') id
    if (id > 0) then
      write (t, '(I4, 3L2)') id, takes_list(id), arity_ok(id, 0), arity_ok(id, 2)
    end if
    call say('table ' // name // ' ' // trim(t))
  end subroutine table
end program drvfuncs

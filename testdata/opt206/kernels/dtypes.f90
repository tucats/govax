! Values of a derived type handed about by small functions, as a calculator's
! are: a function's value of a derived type assigned to a variable, to an
! array's element, and to another function's own value; components read and
! stored; an error code carried along. Every number is a whole one, so the
! arithmetic is exact in any floating format.
module values
  implicit none
  integer, parameter :: rk = kind(1.0d0)

  type value
    complex(rk) :: z
    integer :: err
  end type value

  type quantity
    integer :: rows
    integer :: cols
    type(value) :: s
    integer :: mark(6)
  end type quantity

contains

  function make(x, y) result(v)
    real(rk), intent(in) :: x, y
    type(value) :: v

    v%z = cmplx(x, y, rk)
    v%err = 0
  end function make

  function failed(code) result(v)
    integer, intent(in) :: code
    type(value) :: v

    v%z = (0.0_rk, 0.0_rk)
    v%err = code
  end function failed

  ! REDUCE is the whole number X brought into 0 to 9972.
  real(rk) function reduce(x)
    real(rk), intent(in) :: x

    reduce = x - 9973.0_rk * aint(x / 9973.0_rk)
    if (reduce < 0) reduce = reduce + 9973.0_rk
  end function reduce

  function add(a, b) result(v)
    type(value), intent(in) :: a, b
    type(value) :: v

    if (a%err /= 0) then
      v = a
      return
    end if
    if (b%err /= 0) then
      v = b
      return
    end if
    v = make(reduce(real(a%z, rk) + real(b%z, rk)), reduce(aimag(a%z) + aimag(b%z)))
  end function add

  function mul(a, b) result(v)
    type(value), intent(in) :: a, b
    type(value) :: v
    real(rk) :: ar, ai, br, bi

    if (a%err /= 0) then
      v = a
      return
    end if
    if (b%err /= 0) then
      v = b
      return
    end if
    ar = real(a%z, rk)
    ai = aimag(a%z)
    br = real(b%z, rk)
    bi = aimag(b%z)
    v = make(reduce(ar * br - ai * bi), reduce(ar * bi + ai * br))
  end function mul

  function scalar(v) result(q)
    type(value), intent(in) :: v
    type(quantity) :: q

    q%rows = 1
    q%cols = 1
    q%s = v
    q%mark = 0
  end function scalar

  function real_quantity(x) result(q)
    real(rk), intent(in) :: x
    type(quantity) :: q

    q = scalar(make(x, 0.0_rk))
  end function real_quantity

  logical function is_real(v)
    type(value), intent(in) :: v

    is_real = aimag(v%z) == 0
  end function is_real

end module values

program dtypes
  use values
  implicit none
  type(value) :: acc, step, t
  type(quantity) :: q, held(8)
  integer :: i, k, reals, errs, total

  acc = make(1.0_rk, 2.0_rk)
  step = make(3.0_rk, 5.0_rk)
  reals = 0
  errs = 0
  do k = 1, 8
    held(k) = real_quantity(real(k, rk))
  end do

  do i = 1, 3000
    t = mul(acc, step)
    acc = add(t, make(real(i, rk), 1.0_rk))
    if (mod(i, 7) == 0) acc = make(real(acc%z, rk), 0.0_rk)
    if (is_real(acc)) reals = reals + 1
    q = scalar(acc)
    held(mod(i, 8) + 1) = q
    if (mod(i, 500) == 0) then
      t = add(acc, failed(i))
      if (t%err /= 0) errs = errs + 1
      q = real_quantity(real(i, rk))
      q%mark(3) = i
      held(1) = q
    end if
  end do

  total = 0
  do k = 1, 8
    total = total + int(real(held(k)%s%z, rk)) + int(aimag(held(k)%s%z)) &
      + held(k)%rows + held(k)%cols + held(k)%mark(3)
  end do

  write (*, '(1x, a, 2i8)') 'acc   ', int(real(acc%z, rk)), int(aimag(acc%z))
  write (*, '(1x, a, 2i8)') 'counts', reals, errs
  write (*, '(1x, a, i8)') 'held  ', total
end program dtypes

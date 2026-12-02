! ARRAYS: fcalc's module FCARRAYS: arrays made from elements (a scalar from
! one, an overflow from one too large), copies and releases counted, truth,
! elements by index, the largest magnitude, and the display: a matrix's
! columns lined up, a tiny part beside a large one shown as zero, a row too
! wide for a line in groups of columns, and LIST's one long line. PCALC's
! twin, arrays.pli, must print the same lines.
program drvarrays
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  implicit none
  type(quantity) :: a, b, c, d, e, f
  complex(rk), allocatable :: z(:, :)
  real(rk) :: x, y
  integer :: i, j

  ! A 2 by 3 matrix of whole numbers, 10 i + j.
  allocate (z(2, 3))
  do j = 1, 3
    do i = 1, 2
      x = 10 * i + j
      z(i, j) = cmplx(x, 0.0_rk, rk)
    end do
  end do
  a = array_of(z)
  deallocate (z)
  call show_quantity(a, 'a')
  call list_quantity('a', a)
  call counts()

  ! A 3 by 3 complex matrix, one part 1e-20 beside the rest.
  allocate (z(3, 3))
  do j = 1, 3
    do i = 1, 3
      x = i
      y = j
      x = x / 3
      y = -y * 1000
      if (i == 2 .and. j == 2) y = 1.0e-20_rk
      z(i, j) = cmplx(x, y, rk)
    end do
  end do
  b = array_of(z)
  deallocate (z)
  call show_quantity(b, 'b')
  call show_quantity(b, '')
  call list_quantity('b', b)
  call say('largest ' // trim(format_real(largest_magnitude(b))))
  call say('element 5 ' // trim(format_value(element_at(b, 5))))
  call say('element (3,1) ' // trim(format_value(element(b, 3, 1))))

  ! A row of 40 numbers too wide for a line.
  allocate (z(1, 40))
  do j = 1, 40
    x = j
    x = x * 1234567.891_rk
    z(1, j) = cmplx(x, 0.0_rk, rk)
  end do
  c = array_of(z)
  deallocate (z)
  call show_quantity(c, 'c')
  call list_quantity('c', c)
  if (is_vector(c)) call say('c is a vector')

  ! One element is a scalar; one too large an overflow.
  allocate (z(1, 1))
  z(1, 1) = cmplx(7.0_rk, 0.0_rk, rk)
  d = array_of(z)
  call show_quantity(d, 'd')
  z(1, 1) = cmplx(2.0e300_rk, 0.0_rk, rk)
  e = array_of(z)
  deallocate (z)
  call say('e error ' // trim(error_ident(quantity_error(e))))
  allocate (z(2, 1))
  z(1, 1) = cmplx(1.0_rk, 0.0_rk, rk)
  z(2, 1) = cmplx(2.0e300_rk, 0.0_rk, rk)
  e = array_of(z)
  deallocate (z)
  call say('e error ' // trim(error_ident(quantity_error(e))))
  call counts()

  ! Copies, truth, and too large an array.
  f = duplicate(a)
  call counts()
  if (quantity_truth(f)) call say('f is true')
  if (same_shape(a, f)) call say('a and f have one shape')
  call release(f)
  f = new_array(200, 100)
  call say('f error ' // trim(error_ident(quantity_error(f))))
  call release(a)
  call release(b)
  call release(c)
  call counts()

contains

  subroutine counts()
    character(len=12) :: t

    write (t, '(I12)') arrays_in_use()
    call say('arrays in use ' // trim(adjustl(t)))
  end subroutine counts
end program drvarrays

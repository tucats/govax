! MATRIX: fcalc's modules FCMATRIX and FCPOLY: every matrix function, the
! matrix product, the solves, and the powers on matrices of whole numbers,
! fractions, complex numbers, and parts outside the safe band, each call a
! line of MATRIX.DAT (written by genmatrix.py) and its arguments' lines;
! then the arrays left in use, none. Values are shown to 15 digits, so a
! last bit that differs shows. PCALC's twin, matrix.pli, must print the
! same lines.
program drvmatrix
  use fckinds
  use fcmessages
  use fcvalues
  use fcarrays
  use fcmatrix
  implicit none
  integer, parameter :: nv = 31
  integer, parameter :: pr(nv) = (/ 0, 1, -1, 2, 3, 4, 5, 1, -2, 1, 2, 0, 1, 1, 7, 10, 1, -3, 6, 8, &
      9, 1, 1, -4, 1, -6, 11, -1, 3, -2, -11 /)
  integer, parameter :: qr(nv) = (/ 1, 1, 1, 1, 1, 1, 1, 3, 7, 1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 1, &
      1, 10, 1, 1, 1, 1, 1, 2, 2, 1, 1 /)
  integer, parameter :: ex(nv) = (/ 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, -150, 150, 0, 0, 0, 0, 0, 0, &
      0, 0, 20, 0, 300, 0, 0, 0, 0, 0, 0 /)
  integer, parameter :: pim(nv) = (/ 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, -1, 1, 0, 0, 0, 0, 0, 0, 0, 0, &
      0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0 /)
  integer, parameter :: qim(nv) = (/ 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, &
      1, 1, 1, 1, 1, 1, 1, 3, 1, 1, 1 /)
  complex(rk) :: a(nv)
  complex(rk), allocatable :: z(:, :)
  type(quantity) :: args(3), q
  real(rk) :: x, y, p
  integer :: i, j, k, n, m, c, at(30), ios, id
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
    a(i) = cmplx(x, y, rk)
  end do
  digits = 15

  open (unit=10, file='MATRIX.DAT', status='OLD', action='READ')
  do
    read (10, *, iostat=ios) name, n
    if (ios /= 0) exit
    do k = 1, n
      read (10, *) m, c, (at(i), i = 1, m * c)
      allocate (z(m, c))
      do j = 1, c
        do i = 1, m
          z(i, j) = a(at((j - 1) * m + i))
        end do
      end do
      args(k) = array_of(z)
      deallocate (z)
    end do

    select case (trim(name))
    case ('ctrans')
      q = transposed(args(1), .true.)
    case ('mul')
      q = matrix_product(args(1), args(2))
    case ('solve')
      q = solve(args(1), args(2))
    case ('rdiv')
      q = right_divide(args(1), args(2))
    case ('pow')
      q = matrix_power(args(1), args(2))
    case default
      id = matrix_index(trim(name))
      if (id == 0) then
        call say(trim(name) // ' is no matrix function')
        q = failure(e_nofunc)
      else if (.not. matrix_arity_ok(id, n)) then
        call say(trim(name) // ' takes another count of arguments')
        q = failure(e_argcount)
      else
        q = apply_matrix(id, args(1:n))
      end if
    end select

    if (quantity_error(q) /= 0) then
      call say(trim(name) // ' error ' // trim(error_ident(quantity_error(q))))
    else
      call show_quantity(q, trim(name))
    end if
    call release(q)
    do k = 1, n
      call release(args(k))
    end do
  end do
  close (10)

  write (name, '(I4)') arrays_in_use()
  call say('arrays in use ' // trim(adjustl(name)))
end program drvmatrix

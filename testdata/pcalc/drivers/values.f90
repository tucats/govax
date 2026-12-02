! VALUES: fcalc's module FCVALUES (and FCMESSAGES) on a table of values,
! every operator, comparison, and function between each pair, and every
! display setting; PCALC's twin, values.pli, must print the same lines.
! Each value is a ratio of whole numbers times a power of ten, computed
! by the same operations in both, so the two hold the same bits.
program drvvalues
  use fckinds
  use fcmessages
  use fcvalues
  implicit none
  integer, parameter :: n = 12
  integer, parameter :: pr(n) = (/ 2, -1, 3, -8, 1, 1, 1, 1, 0, 0, 1, 123456789 /)
  integer, parameter :: qr(n) = (/ 1, 2, 1, 1, 10, 5, 1, 1, 1, 1, 3, 1000 /)
  integer, parameter :: pim(n) = (/ 0, 0, 4, 0, 0, 0, 0, 0, 0, -1, 0, 0 /)
  integer, parameter :: ex(n) = (/ 0, 0, 0, 0, 0, 0, 300, -200, 0, 0, 0, 0 /)
  integer, parameter :: digs(4) = (/ 1, 4, 12, 15 /)
  integer, parameter :: bases(3) = (/ 16, 8, 2 /)
  type(value) :: a(n), r
  real(rk) :: x, p
  integer :: i, j, k, f, d
  character(len=6) :: tag

  do i = 1, n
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
    a(i) = complex_value(x, real(pim(i), rk))
  end do

  do i = 1, n
    do j = 1, n
      call show('+', i, j, a(i) + a(j))
      call show('-', i, j, a(i) - a(j))
      call show('*', i, j, a(i) * a(j))
      call show('/', i, j, a(i) / a(j))
      call show('^', i, j, a(i) ** a(j))
      call show('mod', i, j, v_mod(a(i), a(j)))
      do k = 1, 6
        write (tag, '(A,I1)') 'cmp', k
        call show(trim(tag), i, j, v_compare(a(i), a(j), k))
      end do
    end do
  end do

  do i = 1, n
    call show('neg', i, 0, -a(i))
    call show('abs', i, 0, v_abs(a(i)))
    call show('fact', i, 0, v_factorial(a(i)))
    call show('exp', i, 0, exp_value(a(i)))
    if (truth(a(i))) call show('log', i, 0, log_value(a(i)))
  end do

  do f = 1, 4
    number_format = f
    do d = 1, 4
      digits = digs(d)
      do i = 1, n
        call say('format ' // char(48 + f) // ' digits ' // char(48 + d) // ' ' // trim(format_value(a(i))))
      end do
    end do
  end do
  number_format = f_auto
  digits = 12

  do k = 1, 3
    number_base = bases(k)
    do i = 1, n
      call say('base ' // trim(format_value(a(i))))
    end do
  end do
  number_base = 10

  call fail(e_undefined, 3, 'xyz')
  call fail(e_divzero, 5)
  call report()
  call fail(e_nofile, 2, 'x.fcalc')
  call report('shown line')
  call also(i_infile, '3 of setup.fcalc')
  call fail(w_inaccurate, 0, '1e-5')
  if (error_is_warning()) call say('a warning')
  call say(error_ident(error_code()))
  call clear_error()
  if (.not. failed()) call say('no error')
  do k = 1, 30
    call say_part('0123456789')
  end do
  call say_end()
contains

  subroutine show(op, i, j, v)
    character(len=*), intent(in) :: op
    integer, intent(in) :: i, j
    type(value), intent(in) :: v
    character(len=20) :: head

    write (head, '(A,1X,I2,1X,I2,A)') op, i, j, ' ='
    if (v%err /= 0) then
      call say(trim(head) // ' error ' // trim(error_ident(v%err)))
    else
      call say(trim(head) // ' ' // trim(format_value(v)))
    end if
  end subroutine show
end program drvvalues

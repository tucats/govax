! DIGFOR: 200 values from -300 to +300 decades, each written by ES at 12,
! 15, 16, and 17 significant digits, as fcalc writes a value (FCVALUES)
! and SAVE's shortest round trip (FCSTATE), then 100 by F40.d. DIGPLI computes the same
! values by the same operations, so the same bits, and writes them by
! PL/I's E format: the digits must agree.
program digfor
  implicit none
  integer, parameter :: rk = selected_real_kind(15, 300)
  real(rk) :: x, y, p
  integer :: k, e, j

  do k = 1, 200
    e = mod(k * 37, 601) - 300
    x = k * 7919 + 1
    y = k + 3
    x = x / y
    p = 1
    do j = 1, abs(e)
      p = p * 10
    end do
    if (e < 0) then
      x = x / p
    else
      x = x * p
    end if
    if (mod(k, 2) == 0) x = -x
    write (*, '(1X,ES26.11E3,ES26.14E3,ES26.15E3,ES26.16E3)') x, x, x, x
  end do

  ! Then 100 values from 1e-5 to 1e14, as fcalc's FIXED display writes
  ! them (F40.d), at 6 and 12 places, each line marked F.
  do k = 1, 100
    e = mod(k * 7, 20) - 5
    x = k * 7919 + 1
    y = k + 3
    x = x / y
    p = 1
    do j = 1, abs(e)
      p = p * 10
    end do
    if (e < 0) then
      x = x / p
    else
      x = x * p
    end if
    if (mod(k, 2) == 0) x = -x
    write (*, '(1X,A,F40.6,F40.12)') 'F', x, x
  end do
end program digfor

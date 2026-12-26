! Whole arrays and their sections: the loops the compiler writes for an
! array assignment, WHERE, a section assigned from one that overlaps it, and
! the array functions SUM, DOT_PRODUCT, MAXVAL, MINVAL, and COUNT, then a
! matrix's rows and columns as sections.
program arrayops
  implicit none
  integer, parameter :: n = 200
  integer :: a(n), b(n), c(n), m(20, 20), t(20, 20)
  integer :: i, k, total, trace

  a = (/ (mod(i * 17, 101), i = 1, n) /)
  b = (/ (mod(i * 29, 89), i = 1, n) /)
  total = 0
  do k = 1, 60
    c = a + 2 * b - k
    where (c < 0) c = -c
    a(2:n) = mod(a(1:n - 1) + c(2:n), 1009)
    a(1) = mod(sum(c(1:n:2)), 1009)
    total = total + dot_product(a(1:50), b(151:200)) + maxval(c) - minval(a) + count(c > 100)
    total = mod(total, 1000003)
  end do
  write (*, '(1x, a, 3i10)') 'vectors', total, a(1), a(n)

  do i = 1, 20
    m(i, :) = (/ (mod(i * k, 7), k = 1, 20) /)
  end do
  do k = 1, 40
    t = m
    do i = 2, 19
      t(i, 2:19) = mod(m(i - 1, 2:19) + m(i + 1, 2:19) + m(i, 1:18) + m(i, 3:20) + k, 11)
    end do
    m = t
    m(:, 1) = m(:, 19)
    m(:, 20) = m(:, 2)
  end do
  trace = 0
  do i = 1, 20
    trace = trace + m(i, i)
  end do
  write (*, '(1x, a, 3i10)') 'matrix ', sum(m), trace, maxval(m(10, :))
end program arrayops

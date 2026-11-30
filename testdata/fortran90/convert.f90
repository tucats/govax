! CONVERT - unformatted records in IEEE's forms under CONVERT= (Phase 114), with kinds:
! values of each kind written big-endian and little-endian to a direct-access file whose
! RECL= comes from INQUIRE (IOLENGTH=), each record read back as bytes through a unit with
! no conversion; an array section's elements converted one by one; a sequential file of
! every kind read back, an allocatable array among them, with BACKSPACE; and INQUIRE's
! answer.
!
! CONVERT= isn't Fortran 90's (the HP Fortran manual's 12.6.9 has it), but gfortran has
! LITTLE_ENDIAN and BIG_ENDIAN too, and both write IEEE's S and T: a VAX's F and D values
! become the bytes gfortran writes for the same numbers, and every value here is exact in
! all of them. compare.py builds it -std=gnu.
!
! A derived type's object is written as its bytes, unconverted, as VMS's FORTRAN run-time
! library writes a RECORD (it doesn't know the fields), where gfortran converts each
! component: so it is only read back here, which both do the same.
module kinds
  implicit none
  integer, parameter :: i1 = selected_int_kind(2), i2 = selected_int_kind(4)
  integer, parameter :: sp = kind(1.0), dp = kind(1.0d0)
  type pair
    sequence
    integer :: count
    real(dp) :: total
  end type pair
end module kinds

program convert
  use kinds
  implicit none
  integer(i1) :: bytes(24)
  integer(i2) :: h
  integer :: length, k
  real(sp) :: x, row(6)
  real(dp) :: d
  real(dp), allocatable :: many(:)
  character(len=13) :: answer
  type(pair) :: p

  ! One record's length, in RECL='s own units, from the items it will hold.
  inquire (iolength=length) 258_i2, -2, 1.5_sp, -2.25_dp, 5_i1
  call show('BIG_ENDIAN')
  call show('LITTLE_ENDIAN')

  ! A section's elements, every other one, each converted as it goes into the record.
  row = (/ 1.0, 2.0, 3.0, 4.0, 5.0, 6.0 /)
  inquire (iolength=length) row(1:5:2)
  open (1, file='cv.dat', status='replace', form='unformatted', access='direct', &
        recl=length, convert='BIG_ENDIAN')
  write (1, rec=1) row(1:5:2)
  close (1)
  open (1, file='cv.dat', status='old', form='unformatted', access='direct', recl=length)
  read (1, rec=1) bytes(1:12)
  write (6, '(1x,a,12(1x,z2.2))') 'Section ', bytes(1:12)
  close (1, status='delete')

  ! A sequential file under BIG_ENDIAN, read back as written: scalars of each kind, an
  ! allocatable array, a derived type's object; INQUIRE answers the conversion.
  allocate (many(4))
  many = (/ (0.5_dp * k, k = 1, 4) /)
  open (2, file='cv2.dat', status='replace', form='unformatted', convert='BIG_ENDIAN')
  inquire (2, convert=answer)
  write (6, '(1x,a,a)') 'Unit 2: ', trim(answer)
  write (2) 7_i2, 1024.125_sp, -0.375_dp
  write (2) many
  write (2) pair(3, 4.5_dp)
  rewind 2
  read (2) h, x, d
  write (6, '(1x,a,i5,f10.3,f8.3)') 'Scalars:', h, x, d
  many = 0
  read (2) many
  write (6, '(1x,a,4f6.2)') 'Array:  ', many
  read (2) p
  write (6, '(1x,a,i3,f6.2)') 'Object: ', p%count, p%total
  backspace 2
  backspace 2
  read (2) many(1:2)
  write (6, '(1x,a,2f6.2)') 'Again:  ', many(1:2)
  close (2, status='delete')

contains

  ! Writes the record under one conversion and shows its bytes: the integers' in the
  ! conversion's byte order, the reals in IEEE S and T, the byte as it is.
  subroutine show(name)
    character(len=*), intent(in) :: name
    integer(i2) :: h2
    integer :: n2
    real(sp) :: x2
    real(dp) :: d2
    integer(i1) :: b2

    open (1, file='cv.dat', status='replace', form='unformatted', access='direct', &
          recl=length, convert=name)
    write (1, rec=1) 258_i2, -2, 1.5_sp, -2.25_dp, 5_i1
    read (1, rec=1) h2, n2, x2, d2, b2
    close (1)
    open (1, file='cv.dat', status='old', form='unformatted', access='direct', recl=length)
    read (1, rec=1) bytes(1:19)
    close (1, status='delete')
    write (6, '(1x,a)') name
    write (6, '(1x,a,2(1x,z2.2),2x,4(1x,z2.2))') '  Integers', bytes(1:6)
    write (6, '(1x,a,4(1x,z2.2),2x,8(1x,z2.2))') '  Reals   ', bytes(7:18)
    write (6, '(1x,a,1x,z2.2)') '  Byte    ', bytes(19)
    write (6, '(1x,a,i5,i3,f5.1,f6.2,i2)') '  Read back', h2, n2, x2, d2, b2
  end subroutine show

end program convert

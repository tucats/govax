// Package mthtest supports the tests of the mathematics library, which are
// those of internal/mthrtl/mthfn and internal/mthrtl. Only tests import it.
//
// It has three kinds of helpers:
//
//   - Reference functions, such as [ReferenceExp] and [ReferenceSinCos],
//     compute a function with far more bits than any VAX format has. They use
//     simple methods that differ from those of mthfn, so that an error in one
//     is not repeated in the other. Keep them independent.
//   - [RandomValue] returns random arguments of a floating format, within the
//     range that [FormatExponents] reports.
//   - [ExpectRounded] rounds a reference to a format and fails the test if the
//     result of the function is a different value.
package mthtest

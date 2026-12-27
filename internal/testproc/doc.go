// Package testproc runs a Go test in a process of its own, so that it can run in
// parallel with tests that it would otherwise disturb. It is for tests only.
//
// # The problem
//
// Go runs all the tests of a package in one process. A test that calls t.Chdir,
// t.Setenv, or settings.Set changes that process for every test that runs beside
// it, so it cannot call t.Parallel. The tests of internal/console are numerous
// and slow, and most of them must run in parallel.
//
// # Isolated tests
//
// [Isolate] solves the problem. In the test process, it marks the test as
// parallel and runs the same test binary again as a child process that runs only
// that test. It then reports the result of the child as its own. In the child,
// the body of the test runs alone, so its changes affect nothing else. A test
// calls Isolate as its first statement:
//
//	func TestSomething(t *testing.T) {
//		if testproc.Isolate(t) {
//			return
//		}
//		... the test, which may call t.Chdir, t.Setenv, settings.Set ...
//	}
//
// Isolate also works at the top of a function that t.Run calls, and the child
// then runs only that subtest. Isolate never starts a process from within a
// child, so a test and its subtests can both call it.
//
// If the subtests of a test call Isolate, the test itself must call [Parallel]
// in place of t.Parallel. Go refuses t.Chdir and t.Setenv in a test whose parent
// called t.Parallel, and the parent also runs in the child.
//
// # Shared results
//
// Processes cannot share a Go variable. Several tests often need the same
// expensive result, such as the output of a long probe. [Shared] calculates such
// a result once for each go test run and stores it in a directory that every
// process can read. The package under test must call [Main] from its TestMain
// function, because Main creates the directory. Without Main, Shared keeps the
// result only within one process.
//
// # Practical consequences
//
// The use of child processes has the following consequences:
//
//   - A test cannot depend on a variable that another test set, because the two
//     can be in different processes.
//   - The go command does not see the files that a child reads. After you change
//     test data, run the tests with -count=1, or go test can report an old
//     result from its cache.
//   - A child receives slightly less time than its parent has left, so that a
//     test that hangs reports its own stack.
//
// [UnpadDay] is a separate helper for tests that compare VMS output. It removes
// the blank with which VMS pads a day of one digit.
package testproc

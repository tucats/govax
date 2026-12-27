// Package consoletest supplies helpers for tests that drive a console from outside
// internal/console. It is for tests only, and no part of the govax program imports
// it.
//
// A test in another package often needs a working govax: a machine with memory, a
// command grammar, and perhaps a system volume. The package offers two:
//
//   - [New] returns a console whose memory is ready to run programs. It has no system
//     volume and no microkernel. It is fast, and suits a test that calls the console
//     directly.
//   - [NewSystem] returns a [System], which starts as the govax program does. It
//     creates a system volume in a temporary directory, mounts it on DUA0, and runs
//     STARTUP.COM. DCL commands then work as they do at the $ prompt.
//
// A test gives commands to a System and checks their output:
//
//	s := consoletest.NewSystem(t, nil)
//	s.WriteText("[SYSTEM]HELLO.TXT", "Hello")
//	got := s.Run("TYPE DUA0:[SYSTEM]HELLO.TXT")
//
// [System.Run] returns what the command wrote, including an error message.
// [System.Quietly] runs commands that must write nothing. The second argument of
// NewSystem can edit the command grammar, for a test that adds a verb.
//
// The files of the package are the following:
//
//   - consoletest.go contains New, and functions that find repository files, load
//     grammars, and look up help text.
//   - system.go contains System.
//   - debugmode.go installs the debugger and enters its command mode.
//   - images.go contains [SameSections], which compares an image that a build procedure
//     produced with the committed image.
//
// The package imports internal/console and internal/debugger, so a test file in
// package console itself cannot import it. Such a test uses the helpers in
// helpers_test.go there, or belongs to the external package console_test. For tests
// with several users, see internal/multitest.
package consoletest

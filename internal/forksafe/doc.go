// Package forksafe keeps the connections a listener accepts out of the
// child processes govax starts.
//
// # The fault it prevents
//
// A process that starts another (fork, then exec) gives the child a copy
// of every file descriptor it has open; the ones marked close-on-exec are
// closed in the child when its program starts. Go marks every descriptor
// it opens that way. On Linux the mark is made by the call that makes the
// descriptor, so no child can get one without it. macOS has no such call
// for a connection accepted from a listener: Go accepts the connection
// and marks it in a second step, and takes no lock against a fork
// between the two (its comment in internal/poll says why). A child
// started in that moment inherits the connection, unmarked, and so does
// everything the child starts.
//
// govax accepts connections (SSH and web logins) and starts host programs
// (an editor for EDIT, a print command, a browser in the tests), each for
// a different user as likely as not. A connection inherited by a child
// stays open for as long as the child lives, whatever govax does with its
// own copy: when govax closes it (a logout, a refused login, a connection
// past the limit), the far end isn't told until the child ends. And the
// child holds an open descriptor of another user's connection.
//
// It is rare, since the moment is a few instructions long, but a busy
// host makes it longer: it was found as tests that waited for a server's
// close and saw it only when a "sleep 5" started beside them ended
// (docs/planning/PHASE-208 - flaky tests.md, subtask 3).
//
// # The cure
//
// [Listener] returns a listener whose Accept accepts and marks the
// connection while holding syscall.ForkLock for reading, as Go itself
// does where it makes a socket. A fork takes that lock for writing, so
// none can come between the two steps. The listener is not blocked while
// the lock is held: the accept is tried only when the listener has a
// connection waiting, and returns at once.
//
// On other systems Listener returns the listener it was given.
//
// sshline's and webline's servers wrap whatever listener they are given
// to serve, so every connection govax accepts is covered, the tests'
// too. A listener of a test's own whose connections the test expects to
// see closed wraps it likewise.
//
// A leaf: it imports nothing of govax (TestLeaf).
package forksafe

//go:build !darwin

package forksafe

import "net"

// Listener returns l: on this system a connection is marked
// close-on-exec by the call that accepts it (or, on Windows, is never
// inherited unless asked for), so no child process can inherit one.
func Listener(l net.Listener) net.Listener { return l }

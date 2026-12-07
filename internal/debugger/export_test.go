package debugger

// UseSysDebug puts d in the state a SYSDEBUG session has, the machine's
// commands taken, without opening a session: for the tests that give
// the machine's commands to a debugger directly (newTestConsole and the
// others), as SYSDEBUG's session would.
func UseSysDebug(d *Debugger) { d.sysDebug = true }

// MachineCommands is classes.go's list of the machine's commands.
func MachineCommands() map[string][]string { return machineCommands }

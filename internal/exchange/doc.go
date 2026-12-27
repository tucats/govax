// Package exchange builds the disk volume that carries files between the host
// and a VMS system during a probe run, and copies the results off it
// afterwards.
//
// # Probes and the exchange volume
//
// A probe is a script that runs on a real VMS system to record how VMS
// behaves, so that govax can be compared with it. Most probes need files on
// the VMS system (command procedures, programs, data), and most produce files
// that must come back. The VMS system is often a simulator that shares nothing
// with the host except the disk images in its drives. The exchange is such an
// image: a host file that holds an ODS-2 volume, the disk format of VMS. Each
// probe has a directory on it with the name of the probe.
//
// A run uses the package in this order:
//
//	Build    host files --> run.dsk, one directory for each probe
//	         the simulator starts, VMS mounts the volume, the probes run,
//	         VMS dismounts it, the simulator releases the file
//	Collect  run.dsk --> host files, once for each probe
//
// The caller must not call [Collect] while the simulator has the image open.
//
// The callers are the "govax probe" command (cmd/govax/proberun.go) and
// internal/multitest, which runs the same probes on govax. The package knows
// nothing about scripts or connections. Those are in internal/termscript.
//
// # Files on the volume
//
// The package reads and writes the volume through internal/rms, with a mount
// table of its own, as the govax commands MOUNT, COPY, and CREATE/DIRECTORY
// do. A text file is stored as variable-length records, which is how VMS
// stores text. A file marked Binary in its [Send] or [Fetch] is copied byte
// for byte.
//
// Every directory and file gives the world read, write, execute, and delete
// access. A probe may log in to several accounts, and all of them must be able
// to use the files.
//
// # Error handling
//
// [Build] replaces an existing image, and removes an incomplete one when it
// fails. Collect continues after a file that it cannot copy and returns all
// the errors joined together, because the output of a long run should not be
// lost for one missing file. A file that the probe never made is reported as
// [ErrNotOnVolume].
//
// For more, see docs/SCRIPTING.md (the sections on probes) and
// docs/planning/PHASE-178 - running probes.md.
package exchange

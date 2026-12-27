// Package security implements the VMS protection rule, which decides what
// access a process has to a protected object.
//
// The rule has two inputs. The [Credentials] describe who is asking. The
// [Profile] describes the object by its owner, its protection code, and its
// access control list. The result is a [Decision]. Files, directories,
// volumes, devices, mailboxes, global sections, common event flag clusters,
// queues, and logical name tables are all protected by this one rule. Each
// caller decides which access its operation needs.
//
// The package is plain Go. It knows nothing of processes, files, or emulated
// memory, so RMS (internal/rms), the system services (internal/corevms), the
// queue database (internal/jobqueue), and the tests can all use it. It does
// not decide whether a process may use a privileged service. That is the
// privilege gate in internal/corevms (privrules.go).
//
// # Credentials
//
// A process is identified by its UIC (user identification code), a group
// number and a member number, written in octal as [group,member]. SYSTEM is
// [1,4]. A process may also hold rights identifiers, which are named 32-bit
// values that an access control list can name. An example is INTERACTIVE,
// which the system grants to every interactive process. Four privileges
// affect protection: BYPASS, SYSPRV, GRPPRV, and READALL.
//
// # Protection codes
//
// The code is a 16-bit mask of four 4-bit fields, one for each category of
// user:
//
//	bits  0-3   SYSTEM   processes in a system group (group number up to
//	                     the SYSGEN parameter MAXSYSGROUP, usually octal
//	                     10), with SYSPRV, with GRPPRV in the owner's
//	                     group, or (for a file) owning the file's volume
//	bits  4-7   OWNER    the process whose UIC is the owner's
//	bits  8-11  GROUP    processes in the owner's UIC group
//	bits 12-15  WORLD    every process
//
// Within a field, bit 0 is read, bit 1 is write, bit 2 is execute, and bit 3
// is delete. For a device, bit 2 is physical I/O and bit 3 is logical I/O. A
// bit that is set denies the access, so a mask of 0 allows everything.
//
// A process belongs to every category it qualifies for, and it has each
// access that any of its categories allows. For example, a file protected
// (S:E,O:D,G:R,W:W) can be opened for read and write by a process in the
// owner's group, because that process is in GROUP and in WORLD.
//
// # Access control lists
//
// An access control list (ACL) is a list of access control entries (ACEs).
// Only identifier ACEs affect access. Each one names one or more identifiers
// and the access that a holder of all of them has.
//
// # The check
//
//  1. The ACL is searched for the first identifier ACE whose identifiers the
//     process holds. That ACE decides, and the search stops. If it does not
//     allow the access, only the SYSTEM and OWNER fields of the protection
//     code, or a privilege, can still allow it. An ACE with the DEFAULT
//     option is ignored, because it is only a pattern for files created in a
//     directory.
//  2. If no ACE decided, each field of the protection code is tested for the
//     categories the process belongs to.
//  3. Privileges are tested last. BYPASS allows everything. READALL allows a
//     request for read alone, even if an ACE denied it. It adds nothing to a
//     request for read and write. SYSPRV and GRPPRV act only through the
//     SYSTEM category.
//
// An object owned by [0,0] has no protection code check. Every process has
// every access to it except control. If its ACL has an identifier ACE, only
// the ACL or a privilege allows access.
//
// Control access is the right to change the protection and the ACL of an
// object. A protection code never grants it. A process has control access in
// any of these cases:
//
//   - It is the owner.
//   - It is in the SYSTEM category, and the owner is not [0,0].
//   - An ACE grants it CONTROL.
//   - It holds BYPASS.
//
// Changing the owner of a file requires more. See [CanChangeOwner].
//
// # Files
//
//   - check.go has the rule itself, [Check] and [Evaluate].
//   - access.go has the kinds of access, and protection.go the text of a
//     protection code.
//   - uic.go, uicparse.go, and credentials.go describe the process.
//   - acl.go converts ACEs to and from the binary form that VMS programs use,
//     and acetext.go to and from text. acledit.go edits an ACL for
//     $CHANGE_ACL and $SET_SECURITY.
//   - queue.go applies the rule to queues and jobs, whose accesses are read,
//     submit, manage, and delete.
//   - thirdparty.go checks access for a user other than the caller, for
//     $CHKPRO and $CHECK_ACCESS.
//
// # Testing
//
// TestProbeMatrix replays a table of accesses recorded on VMS 7.1
// (testdata/prot93). testdata/sec49 has an earlier probe. A change to the
// rule must agree with both. SET DEBUG PROTECTION writes a trace line for
// each decision. A rule that neither the manual nor a probe settles is marked
// "unconfirmed" where it is decided.
//
// The rule is described in section 4.3 and Figure 4-1 of the OpenVMS VAX
// Guide to System Security (VMS 6.0). See also
// "docs/planning/PHASE-93 - file protection.md" and docs/SECURITY.md.
package security

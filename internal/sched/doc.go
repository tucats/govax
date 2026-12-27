// Package sched implements the rules by which VMS shares one processor among
// many processes.
//
// The package is plain Go with no dependency on the CPU or on VMS, so the rules
// can be tested alone. It runs nothing itself. Its caller, internal/corevms,
// reports what happened (instructions were executed, a process started to wait,
// an event ended a wait) and asks which process runs next. The caller then
// switches the registers of the processor. internal/cpu provides the hook that
// makes this happen between two instructions.
//
// # Background
//
// Only one process at a time runs on a VAX with one processor. It is the
// current process. Every other process is either computable, which means that it
// waits only for the processor, or waiting for something else, such as an event
// flag, a wakeup, or a resource. [State] names these conditions and uses the
// numbers that VMS uses, because $GETJPI and SHOW SYSTEM report them.
//
// The rules come from *VAX/VMS Internals and Data Structures* (Kenah and Bate,
// version 3.3 edition), chapter 10, "Scheduling":
//
//   - Each process has a base priority and a current priority, from 0 to 31. A
//     higher number is more important. Priorities 0 to 15 are normal, and 16 to
//     31 are real-time (section 10.1.2).
//   - Computable processes wait in one queue for each priority, first in, first
//     out. The process at the head of the highest queue that is not empty runs
//     next (section 10.3.3).
//   - When the event that a normal process waits for happens, its current
//     priority is raised. The amount depends on the kind of event, which is a
//     [Class] (Table 10-3). The new priority is never above 15 and never below
//     the old one. Real-time processes are never raised (section 10.2.4).
//   - Each time a normal process above its base priority is chosen to run, its
//     current priority first drops by one. A process that keeps computing
//     therefore returns to its base priority (section 10.3.3, step 3).
//   - A normal process runs until it waits, until a computable process of
//     higher or equal priority preempts it, or until it uses up its quantum, a
//     fixed number of instructions. It then goes to the back of the queue for
//     its priority, so processes of equal priority take turns. A real-time
//     process has no quantum end (sections 10.1.2.1, 10.1.2.2, and 10.1.2.4).
//
// The effect is that a process that waits for a person at a terminal responds
// quickly, while processes that only compute use the remaining time.
//
// # The Scheduler
//
// [Scheduler] holds the state of every process. A process is named by a
// [Handle], which the caller chooses. govax uses process IDs. The main
// operations are as follows:
//
//   - Add and Remove, when a process is created or deleted.
//   - Wait and Ready, when a process starts to wait or its wait ends.
//   - Charge, which counts the instructions that the current process executed.
//     The engine reports them in batches. QuantumLeft states how large the next
//     batch can be.
//   - RescheduleRequested, which reports whether the processor should be given
//     to another process.
//   - Reschedule, which chooses the next process. It returns false when no
//     process is computable, and the processor is then idle.
//   - Choose, which makes a particular process current, for example when the
//     console takes the processor back.
//
// The files are scheduler.go (the Scheduler), state.go (states and resources),
// and boost.go (the classes of events).
//
// # Differences from VMS
//
// The package omits the following parts of VMS scheduling:
//
//   - Swapping. No process is moved out of memory, so the states COMO, LEFO,
//     HIBO, and SUSPO are defined but never used.
//   - The page fault waits. A fault in govax completes inside the instruction
//     that caused it.
//   - IOTA, the extra time that VMS charges a process for each wait.
//
// # Rules for maintainers
//
// A Scheduler has no locks, because one goroutine runs every process. A new
// kind of wait needs a State or a [Resource]. The code that ends the wait must
// call Ready with the Class that Table 10-3 assigns to the event. Do not use a
// class only because its number seems suitable.
//
// # Testing and further reading
//
// scheduler_test.go covers each rule, and TestFigure10_2 replays the example of
// Figure 10-2 in the book. Section 7.5 of docs/VAX-VMS-INTERNALS.md describes how
// govax uses the package. The design is in docs/planning/PHASE-43 -
// processes.md and docs/planning/PHASE-44 - scheduler.md.
package sched

package dclcmd

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// A printer queue's qualifiers (docs/planning/PHASE-161 - print
// queues.md, subtask 8), in INITIALIZE/QUEUE, START/QUEUE, and SET QUEUE:
//
//	/ON=device              the queue's printer, kept as given ("LPA0:")
//	/DEFAULT=(option,...)   FEED, NOFEED, FLAG[=ALL|ONE], BURST[=...],
//	                        TRAILER[=...], each with its NO, FORM=form
//	/SEPARATE=(option,...)  FLAG, BURST, TRAILER, each with its NO
//	/FORM_MOUNTED=form      the form mounted
//	/[NO]RECORD_BLOCKING    /SCHEDULE=[NO]SIZE    /BLOCK_LIMIT=([min,]max)
//	/[NO]ENABLE_GENERIC     /PROCESSOR=PRTSMB     /LIBRARY
//	/GENERIC[=(queue,...)]  a generic queue's printer queues (subtask 15)
//
// govax has no device control library (Decision 1): /LIBRARY=name, a
// /SEPARATE=RESET=(module), and a /PROCESSOR other than PRTSMB are
// JBC$_NOTSUPPORTED. A keyword /DEFAULT or /SEPARATE doesn't have is DCL's
// IVKEYW (unconfirmed: the probe gave none).

// notSupported is a qualifier naming what govax doesn't have.
func notSupported() error { return queueCondition(vmsdef.Symbols["JBC$_NOTSUPPORTED"]) }

// printerAttribute reads one of a printer queue's qualifiers; nil for a
// qualifier that isn't one.
func printerAttribute(q QueueQualifier) (corevms.QueueSet, error) {
	switch q.Name {
	case "ON":
		device := strings.ToUpper(strings.TrimSpace(q.Value))

		return func(j *jobqueue.Queue) { j.Device = device }, nil
	case "LIBRARY":
		if strings.TrimSpace(q.Value) != "" {
			return nil, notSupported()
		}

		return nil, nil
	case "PROCESSOR":
		if !strings.EqualFold(strings.TrimSpace(q.Value), jobqueue.Processor) {
			return nil, notSupported()
		}

		return func(j *jobqueue.Queue) { j.Processor = jobqueue.Processor }, nil
	case "FORM_MOUNTED":
		form := strings.ToUpper(strings.TrimSpace(q.Value))

		return func(j *jobqueue.Queue) { j.Form = form }, nil
	case "RECORD_BLOCKING":
		off := q.Negated

		return func(j *jobqueue.Queue) { j.NoRecordBlocking = off }, nil
	case "ENABLE_GENERIC":
		off := q.Negated

		return func(j *jobqueue.Queue) { j.NoEnableGeneric = off }, nil
	case "GENERIC":
		// A generic queue's printer queues (InitializeQueue makes the
		// queue generic): none for any printer queue /ENABLE_GENERIC.
		var names []string

		if !q.Negated {
			for _, v := range listOrValue(q) {
				if v = strings.ToUpper(strings.TrimSpace(v)); v != "" {
					names = append(names, v)
				}
			}
		}

		return func(j *jobqueue.Queue) { j.Generic = names }, nil
	case "SCHEDULE":
		return queueSchedule(q)
	case "BLOCK_LIMIT":
		return queueBlockLimit(q)
	case "DEFAULT":
		return queueDefaults(q)
	case "SEPARATE":
		return queueSeparate(q)
	}

	return nil, nil
}

// queueSchedule reads /SCHEDULE=[NO]SIZE.
func queueSchedule(q QueueQualifier) (corevms.QueueSet, error) {
	var noSize bool

	for _, v := range listOrValue(q) {
		switch w := strings.ToUpper(v); {
		case w != "" && strings.HasPrefix("SIZE", w):
			noSize = false
		case len(w) > 2 && strings.HasPrefix("NOSIZE", w):
			noSize = true
		default:
			return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, v)
		}
	}

	return func(j *jobqueue.Queue) { j.NoSizeSchedule = noSize }, nil
}

// queueBlockLimit reads /BLOCK_LIMIT=([lowlim,]uplim) (the DCL
// Dictionary's form; ("",n) leaves out the least): /NOBLOCK_LIMIT is no
// limit.
func queueBlockLimit(q QueueQualifier) (corevms.QueueSet, error) {
	if q.Negated {
		return func(j *jobqueue.Queue) { j.BlockMinimum, j.BlockMaximum = 0, 0 }, nil
	}

	values := listOrValue(q)
	if len(values) == 0 || len(values) > 2 {
		return nil, invalidQueueValue(q.Value, q.Name)
	}

	numbers := make([]int, len(values))

	for i, v := range values {
		v = strings.Trim(strings.TrimSpace(v), `"`)
		if v == "" {
			continue
		}

		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, invalidQueueValue(values[i], q.Name)
		}

		numbers[i] = n
	}

	lo, hi := 0, numbers[0]
	if len(numbers) == 2 {
		lo, hi = numbers[0], numbers[1]
	}

	return func(j *jobqueue.Queue) { j.BlockMinimum, j.BlockMaximum = lo, hi }, nil
}

// listOrValue is a list qualifier's elements, its parentheses taken off.
func listOrValue(q QueueQualifier) []string {
	values := q.List
	if len(values) == 0 && q.Value != "" {
		values = []string{q.Value}
	}

	out := make([]string, 0, len(values))

	for _, v := range values {
		v = strings.TrimSpace(strings.Trim(strings.TrimSpace(v), "()"))
		if v != "" {
			out = append(out, v)
		}
	}

	return out
}

// keywordValue splits "KEY=VALUE" (or "KEY:VALUE"), the key upcased.
func keywordValue(v string) (string, string) {
	i := strings.IndexAny(v, "=:")
	if i < 0 {
		return strings.ToUpper(strings.TrimSpace(v)), ""
	}

	return strings.ToUpper(strings.TrimSpace(v[:i])), strings.TrimSpace(v[i+1:])
}

// pageOption matches a flag-page keyword, abbreviated as DCL allows, with
// or without its NO: which of FLAG, BURST, and TRAILER, and whether
// negated.
func pageOption(key string) (name string, negated, ok bool) {
	if neg, found := strings.CutPrefix(key, "NO"); found && neg != "" {
		if n, _, ok := pageOption(neg); ok {
			return n, true, true
		}
	}

	for _, n := range []string{"FLAG", "BURST", "TRAILER"} {
		if key != "" && strings.HasPrefix(n, key) {
			return n, false, true
		}
	}

	return "", false, false
}

// pagesValue reads FLAG's value: none or ALL is every file, ONE the
// first.
func pagesValue(v string) (jobqueue.Pages, bool) {
	switch w := strings.ToUpper(v); {
	case w == "" || strings.HasPrefix("ALL", w):
		return jobqueue.PagesAll, true
	case strings.HasPrefix("ONE", w):
		return jobqueue.PagesOne, true
	}

	return 0, false
}

// queueDefaults reads /DEFAULT=(option,...): the options it names
// changed, the others kept; /NODEFAULT is FEED and no pages.
func queueDefaults(q QueueQualifier) (corevms.QueueSet, error) {
	if q.Negated {
		return func(j *jobqueue.Queue) { j.Defaults = jobqueue.Defaults{} }, nil
	}

	var sets []func(*jobqueue.Queue)

	for _, v := range listOrValue(q) {
		key, value := keywordValue(v)

		if name, negated, ok := pageOption(key); ok {
			p := jobqueue.PagesDefault

			if !negated {
				var good bool
				if p, good = pagesValue(value); !good {
					return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, value)
				}
			}

			sets = append(sets, func(j *jobqueue.Queue) {
				switch name {
				case "FLAG":
					j.Defaults.Flag = p
				case "BURST":
					j.Defaults.Burst = p
				default:
					j.Defaults.Trailer = p
				}
			})

			continue
		}

		switch {
		case key != "" && strings.HasPrefix("FEED", key):
			sets = append(sets, func(j *jobqueue.Queue) { j.Defaults.NoFeed = false })
		case len(key) > 2 && strings.HasPrefix("NOFEED", key):
			sets = append(sets, func(j *jobqueue.Queue) { j.Defaults.NoFeed = true })
		case len(key) > 1 && strings.HasPrefix("FORM", key) && value != "":
			form := strings.ToUpper(value)
			sets = append(sets, func(j *jobqueue.Queue) { j.DefaultForm = form })
		default:
			return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, v)
		}
	}

	return func(j *jobqueue.Queue) {
		for _, s := range sets {
			s(j)
		}
	}, nil
}

// queueSeparate reads /SEPARATE=(option,...): the job pages it names on
// or off, the others kept; /NOSEPARATE none. RESET=(module) names a
// device control module, JBC$_NOTSUPPORTED.
func queueSeparate(q QueueQualifier) (corevms.QueueSet, error) {
	if q.Negated {
		return func(j *jobqueue.Queue) { j.Separate = jobqueue.Separate{} }, nil
	}

	var sets []func(*jobqueue.Queue)

	for _, v := range listOrValue(q) {
		key, value := keywordValue(v)

		if len(key) > 1 && strings.HasPrefix("RESET", key) {
			if value != "" {
				return nil, notSupported()
			}

			continue
		}

		name, negated, ok := pageOption(key)
		if !ok || value != "" {
			return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, v)
		}

		on := !negated

		sets = append(sets, func(j *jobqueue.Queue) {
			switch name {
			case "FLAG":
				j.Separate.Flag = on
			case "BURST":
				j.Separate.Burst = on
			default:
				j.Separate.Trailer = on
			}
		})
	}

	return func(j *jobqueue.Queue) {
		for _, s := range sets {
			s(j)
		}
	}, nil
}

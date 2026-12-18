package corevms

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// SET AUDIT and SHOW AUDIT's settings: which events raise security alarms
// and which audits (docs/planning/PHASE-192 - device security.md,
// Decision 9). govax keeps every event keyword VMS 7.1 takes, so that
// SHOW AUDIT shows what was set, and raises alarms for the ones that
// concern it (devaccess.go's device access, a mailbox made and deleted,
// a volume mounted, the listeners' break-ins, SET AUDIT itself). It keeps
// no audit journal: /AUDIT's settings are kept and shown, and nothing
// is recorded.
//
// Each process's events are the System's: SET AUDIT applies to the
// whole system, as on VMS, and its settings outlive a boot in
// SYS$MANAGER:VMS$AUDIT_SERVER.DAT (auditfile.go).

// auditFlags are the events that are on or off, in the order an alarm's
// "Alarm flags:" line lists them: ACL, MOUNT, AUTHORIZATION as VMS 7.1
// listed them (testdata/dev192's H08); the others' places are
// unconfirmed.
var auditFlags = []string{"ACL", "CONNECTION", "INSTALL", "MOUNT", "NCP", "SYSGEN", "TIME", "AUTHORIZATION", "IDENTIFIER"}

// auditFlagNames are SHOW AUDIT's names of the flags: ACL and
// Authorization as VMS 7.1 showed them (S00); the others unconfirmed.
var auditFlagNames = map[string]string{
	"ACL": "ACL", "CONNECTION": "Connection", "INSTALL": "Install", "MOUNT": "Mount", "NCP": "NCP",
	"SYSGEN": "Sysgen", "TIME": "Time", "AUTHORIZATION": "Authorization", "IDENTIFIER": "Identifier",
}

// auditOption is an event that takes keywords of its own: its keyword,
// its name on an alarm's "Alarm flags:" lines and SHOW AUDIT's, and its
// keywords in the order both list them.
type auditOption struct {
	keyword, alarmName, showName string
	values                       []string
}

// loginClasses are LOGIN's, LOGFAILURE's, and LOGOUT's keywords: VMS
// 7.1's order for the seven it showed (S00), SERVER last
// (unconfirmed).
var loginClasses = []string{"BATCH", "DIALUP", "LOCAL", "REMOTE", "NETWORK", "SUBPROCESS", "DETACHED", "SERVER"}

// auditOptions are the events with keywords, in SHOW AUDIT's order:
// Audit, Breakin, and Logfailure as VMS 7.1 showed them (S00); the
// others' places unconfirmed.
var auditOptions = []auditOption{
	{"AUDIT", "AUDIT", "Audit", []string{"ILLFORMED"}},
	{"BREAKIN", "BREAKIN", "Breakin", []string{"DIALUP", "LOCAL", "REMOTE", "NETWORK", "DETACHED"}},
	{"LOGIN", "LOGIN", "Login", loginClasses},
	{"LOGFAILURE", "LOGFAIL", "Logfailure", loginClasses},
	{"LOGOUT", "LOGOUT", "Logout", loginClasses},
	{"PRIVILEGE", "PRIVILEGE", "Privilege", []string{"SUCCESS", "FAILURE"}},
	{"PROCESS", "PROCESS", "Process", []string{"CREPRC", "DELPRC", "SCHDWK", "CANWAK", "WAKE", "SUSPND",
		"RESUME", "GRANTID", "REVOKID", "GETJPI", "FORCEX", "SETPRI"}},
}

// auditClasses are /CLASS's classes (the DCL Dictionary's SET AUDIT), in
// the order SHOW AUDIT lists their events (unconfirmed).
var auditClasses = []string{"CAPABILITY", "COMMON_EVENT_CLUSTER", "DEVICE", "FILE", "GROUP_GLOBAL_SECTION",
	"LOGICAL_NAME_TABLE", "QUEUE", "RESOURCE_DOMAIN", "SECURITY_CLASS", "SYSTEM_GLOBAL_SECTION", "VOLUME"}

// accessConditions are ACCESS's conditions, in the order SHOW AUDIT
// lists them (unconfirmed: VMS 7.1 showed only Failure).
var accessConditions = []string{"BYPASS", "FAILURE", "GRPPRV", "READALL", "SUCCESS", "SYSPRV"}

// classAccesses are each class's kinds of access, in SHOW AUDIT's order:
// DEVICE's as VMS 7.1 listed them for ACCESS=FAILURE with none named
// (H02); the others the Guide to System Security's, in its order
// (unconfirmed).
var classAccesses = map[string][]string{
	"DEVICE": {"READ", "WRITE", "PHYSICAL", "LOGICAL", "CONTROL"},
	"FILE":   {"READ", "WRITE", "EXECUTE", "DELETE", "CONTROL"},
	"QUEUE":  {"READ", "SUBMIT", "MANAGE", "DELETE", "CONTROL"},
	"VOLUME": {"READ", "WRITE", "CREATE", "DELETE", "CONTROL"},
}

// otherEvents are a class's events that aren't access: SHOW AUDIT's
// "Other:" line, in its order (H05).
var otherEvents = []string{"CREATE", "DEACCESS", "DELETE"}

// accessesOf is class's kinds of access.
func accessesOf(class string) []string {
	if a, ok := classAccesses[class]; ok {
		return a
	}

	return []string{"READ", "WRITE", "EXECUTE", "DELETE", "CONTROL"}
}

// classEvents are a class's events: for each access condition, the
// kinds of access it is enabled for, and the other events.
type classEvents struct {
	access map[string]map[string]bool
	other  map[string]bool
}

// empty reports whether no event of the class is enabled.
func (c *classEvents) empty() bool {
	for _, a := range c.access {
		if len(a) > 0 {
			return false
		}
	}

	return len(c.other) == 0
}

// auditEvents are the events enabled for alarms, or for audits.
type auditEvents struct {
	flags   map[string]bool
	options map[string]map[string]bool
	classes map[string]*classEvents
}

// newAuditEvents is a set with nothing enabled.
func newAuditEvents() *auditEvents {
	return &auditEvents{flags: map[string]bool{}, options: map[string]map[string]bool{}, classes: map[string]*classEvents{}}
}

// shippedAuditEvents is VMS 7.1's set as shipped, alarms and audits
// alike (testdata/dev192's S00): ACL, AUTHORIZATION, AUDIT=ILLFORMED,
// BREAKIN=(DIALUP,LOCAL,REMOTE,NETWORK,DETACHED), and
// LOGFAILURE=(BATCH,DIALUP,LOCAL,REMOTE,NETWORK,SUBPROCESS,DETACHED).
func shippedAuditEvents() *auditEvents {
	e := newAuditEvents()
	e.flags["ACL"], e.flags["AUTHORIZATION"] = true, true
	e.setOption("AUDIT", "ILLFORMED", true)

	for _, v := range []string{"DIALUP", "LOCAL", "REMOTE", "NETWORK", "DETACHED"} {
		e.setOption("BREAKIN", v, true)
	}

	for _, v := range loginClasses[:7] {
		e.setOption("LOGFAILURE", v, true)
	}

	return e
}

// clone is a copy of e.
func (e *auditEvents) clone() *auditEvents {
	c := newAuditEvents()

	for k, v := range e.flags {
		c.flags[k] = v
	}

	for k, vs := range e.options {
		for v := range vs {
			c.setOption(k, v, true)
		}
	}

	for name, ce := range e.classes {
		for cond, accesses := range ce.access {
			for a := range accesses {
				c.setAccess(name, cond, a, true)
			}
		}

		for o := range ce.other {
			c.setOther(name, o, true)
		}
	}

	return c
}

func (e *auditEvents) setOption(option, value string, on bool) {
	if e.options[option] == nil {
		e.options[option] = map[string]bool{}
	}

	if on {
		e.options[option][value] = true
	} else {
		delete(e.options[option], value)
	}
}

func (e *auditEvents) class(name string) *classEvents {
	c := e.classes[name]
	if c == nil {
		c = &classEvents{access: map[string]map[string]bool{}, other: map[string]bool{}}
		e.classes[name] = c
	}

	return c
}

func (e *auditEvents) setAccess(class, condition, access string, on bool) {
	c := e.class(class)
	if c.access[condition] == nil {
		c.access[condition] = map[string]bool{}
	}

	if on {
		c.access[condition][access] = true
	} else {
		delete(c.access[condition], access)
	}
}

func (e *auditEvents) setOther(class, event string, on bool) {
	if on {
		e.class(class).other[event] = true
	} else {
		delete(e.class(class).other, event)
	}
}

// Flag reports whether the event flag is enabled.
func (e *auditEvents) Flag(name string) bool { return e.flags[name] }

// Option reports whether the option event is enabled for value.
func (e *auditEvents) Option(option, value string) bool { return e.options[option][value] }

// Access reports whether access events of class are enabled for the
// condition and the kind of access.
func (e *auditEvents) Access(class, condition, access string) bool {
	c := e.classes[class]

	return c != nil && c.access[condition][access]
}

// Other reports whether class's other event (CREATE, DEACCESS, DELETE)
// is enabled.
func (e *auditEvents) Other(class, event string) bool {
	c := e.classes[class]

	return c != nil && c.other[event]
}

// matchKeyword is the one of names that word names, whole or by an
// unambiguous abbreviation; "" if none or several.
func matchKeyword(word string, names []string) string {
	word = strings.ToUpper(word)
	found := ""

	for _, n := range names {
		switch {
		case n == word:
			return n
		case strings.HasPrefix(n, word):
			if found != "" {
				return ""
			}

			found = n
		}
	}

	return found
}

// splitAuditList is a keyword's value's items: the parentheses taken off
// and the items split at commas of their own depth.
func splitAuditList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		value = value[1 : len(value)-1]
	}

	var (
		items []string
		depth int
		start int
	)

	for i, c := range value {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				items = append(items, strings.TrimSpace(value[start:i]))
				start = i + 1
			}
		}
	}

	if rest := strings.TrimSpace(value[start:]); rest != "" || len(items) > 0 {
		items = append(items, rest)
	}

	return items
}

// auditKeywords are /ENABLE's and /DISABLE's keywords.
var auditKeywords = func() []string {
	k := []string{"ALL", "ACCESS", "CREATE", "DEACCESS", "DELETE"}
	k = append(k, auditFlags...)

	for _, o := range auditOptions {
		k = append(k, o.keyword)
	}

	return k
}()

// cutKeyword splits an item into its keyword and its value, which
// follows the first "=" or ":" (DCL takes either after a keyword).
func cutKeyword(item string) (name, value string, hasValue bool) {
	if i := strings.IndexAny(item, "=:"); i >= 0 {
		return item[:i], item[i+1:], true
	}

	return item, "", false
}

// badKeyword is CLI's %CLI-W-IVKEYW for word.
func badKeyword(word string) error {
	return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, strings.ToUpper(strings.TrimSpace(word)))
}

// apply enables (on) or disables the events items name, /CLASS being
// class (FILE if none), each item a keyword with its value if any
// ("MOUNT", "ACCESS=(FAILURE:READ,SUCCESS)", "BREAKIN=DIALUP"). A keyword
// or value it doesn't know is %CLI-W-IVKEYW, and nothing is changed.
// *Unconfirmed:* an option keyword without a value (BREAKIN alone) is
// all of its keywords; PRIVILEGE's privileges after a ":" are taken and
// not kept, only its conditions.
func (e *auditEvents) apply(items []string, class string, on bool) error {
	work := e.clone()

	for _, item := range items {
		name, value, hasValue := cutKeyword(item)

		keyword := matchKeyword(strings.TrimSpace(name), auditKeywords)
		if keyword == "" {
			return badKeyword(name)
		}

		if err := work.applyOne(keyword, value, hasValue, class, on); err != nil {
			return err
		}
	}

	*e = *work

	return nil
}

func (e *auditEvents) applyOne(keyword, value string, hasValue bool, class string, on bool) error {
	switch keyword {
	case "ALL":
		// Every system event and FILE's access (the DCL Dictionary).
		for _, f := range auditFlags {
			e.setFlag(f, on)
		}

		for _, o := range auditOptions {
			for _, v := range o.values {
				e.setOption(o.keyword, v, on)
			}
		}

		for _, cond := range accessConditions {
			for _, a := range accessesOf("FILE") {
				e.setAccess("FILE", cond, a, on)
			}
		}

	case "ACCESS":
		return e.applyAccess(value, class, on)

	case "CREATE", "DEACCESS", "DELETE":
		e.setOther(class, keyword, on)

	default:
		if slices.Contains(auditFlags, keyword) {
			e.setFlag(keyword, on)

			return nil
		}

		i := slices.IndexFunc(auditOptions, func(o auditOption) bool { return o.keyword == keyword })
		o := auditOptions[i]

		values := o.values
		if hasValue {
			values = nil

			for _, item := range splitAuditList(value) {
				word, _, _ := strings.Cut(item, ":")
				if keyword == "PRIVILEGE" && matchKeyword(word, o.values) == "" && !strings.EqualFold(word, "ALL") {
					continue // a privilege of the condition before it
				}

				if strings.EqualFold(word, "ALL") {
					values = append(values, o.values...)

					continue
				}

				v := matchKeyword(word, o.values)
				if v == "" {
					return badKeyword(word)
				}

				values = append(values, v)
			}
		}

		for _, v := range values {
			e.setOption(keyword, v, on)
		}
	}

	return nil
}

func (e *auditEvents) setFlag(name string, on bool) {
	if on {
		e.flags[name] = true
	} else {
		delete(e.flags, name)
	}
}

// applyAccess is ACCESS=(condition[:access[,...]][,...]) for class: an
// item that is a condition begins one, and the accesses after it, up to
// the next, are its; a condition with none is every kind of access. ALL
// as a condition is every condition, as an access every access.
func (e *auditEvents) applyAccess(value, class string, on bool) error {
	accesses := accessesOf(class)

	type pair struct {
		conditions []string
		accesses   []string
	}

	var pairs []*pair

	for _, item := range splitAuditList(value) {
		word, rest, hasAccess := strings.Cut(item, ":")

		cond := matchKeyword(word, append([]string{"ALL"}, accessConditions...))

		switch {
		case cond != "":
			p := &pair{conditions: []string{cond}}
			if cond == "ALL" {
				p.conditions = accessConditions
			}

			pairs = append(pairs, p)

			if hasAccess {
				word = rest
			} else {
				continue
			}
		case len(pairs) == 0:
			return badKeyword(word)
		}

		if strings.EqualFold(word, "ALL") {
			pairs[len(pairs)-1].accesses = append(pairs[len(pairs)-1].accesses, accesses...)

			continue
		}

		a := matchKeyword(word, accesses)
		if a == "" {
			return badKeyword(word)
		}

		pairs[len(pairs)-1].accesses = append(pairs[len(pairs)-1].accesses, a)
	}

	if len(pairs) == 0 {
		return badKeyword("ACCESS")
	}

	for _, p := range pairs {
		list := p.accesses
		if len(list) == 0 {
			list = accesses
		}

		for _, cond := range p.conditions {
			for _, a := range list {
				e.setAccess(class, cond, a, on)
			}
		}
	}

	return nil
}

// showLines are SHOW AUDIT's lines for e, after its heading: the flags,
// then the options, then each class's events (S00, H02, H05).
func (e *auditEvents) showLines() []string {
	var lines []string

	for _, f := range auditFlags {
		if e.flags[f] {
			lines = append(lines, "  "+auditFlagNames[f])
		}
	}

	for _, o := range auditOptions {
		var vs []string

		for _, v := range o.values {
			if e.options[o.keyword][v] {
				vs = append(vs, strings.ToLower(v))
			}
		}

		if len(vs) > 0 {
			lines = append(lines, fmt.Sprintf("  %-15s%s", o.showName+":", strings.Join(vs, ",")))
		}
	}

	for _, name := range auditClasses {
		c := e.classes[name]
		if c == nil || c.empty() {
			continue
		}

		lines = append(lines, "  "+name+" access:")

		for _, cond := range accessConditions {
			var as []string

			for _, a := range accessesOf(name) {
				if c.access[cond][a] {
					as = append(as, strings.ToLower(a))
				}
			}

			if len(as) > 0 {
				label := cond[:1] + strings.ToLower(cond[1:]) + ":"
				lines = append(lines, fmt.Sprintf("    %-13s%s", label, strings.Join(as, ",")))
			}
		}

		var others []string

		for _, o := range otherEvents {
			if c.other[o] {
				others = append(others, strings.ToLower(o))
			}
		}

		if len(others) > 0 {
			lines = append(lines, fmt.Sprintf("    %-13s%s", "Other:", strings.Join(others, ",")))
		}
	}

	return lines
}

// flagLines are an alarm's "Alarm flags:" values: the flags on one line,
// then each option as "NAME: (VALUES)", AUDIT's last, a value list too
// long for its line going on to the next after a comma, as VMS 7.1 broke
// LOGFAIL's (H08: BREAKIN, LOGFAIL, AUDIT; the other options' places and
// the width, 56, are unconfirmed).
func (e *auditEvents) flagLines() []string {
	var (
		lines []string
		flags []string
	)

	for _, f := range auditFlags {
		if e.flags[f] {
			flags = append(flags, f)
		}
	}

	if len(flags) > 0 {
		lines = append(lines, strings.Join(flags, ","))
	}

	// AUDIT, first in SHOW AUDIT's order, is last here.
	options := append(append([]auditOption(nil), auditOptions[1:]...), auditOptions[0])

	for _, o := range options {
		var vs []string

		for _, v := range o.values {
			if e.options[o.keyword][v] {
				vs = append(vs, v)
			}
		}

		if len(vs) > 0 {
			lines = append(lines, alarmList(o.alarmName, vs)...)
		}
	}

	return lines
}

// classFlagLines are a class's events in SET AUDIT's alarm for them
// ("Alarm flags:" after "Object class name:"): each condition's kinds of
// access as "FAILURE: (READ,WRITE,...)", then "OTHER: (CREATE,...)", or
// "none" with none enabled (VMS 7.1, H02, H04, H05).
func (e *auditEvents) classFlagLines(class string) []string {
	var lines []string

	c := e.classes[class]
	if c != nil {
		for _, cond := range accessConditions {
			var as []string

			for _, a := range accessesOf(class) {
				if c.access[cond][a] {
					as = append(as, a)
				}
			}

			if len(as) > 0 {
				lines = append(lines, alarmList(cond, as)...)
			}
		}

		var others []string

		for _, o := range otherEvents {
			if c.other[o] {
				others = append(others, o)
			}
		}

		if len(others) > 0 {
			lines = append(lines, alarmList("OTHER", others)...)
		}
	}

	if len(lines) == 0 {
		return []string{"none"}
	}

	return lines
}

// alarmList is "NAME: (V1,V2,...)" in an alarm's flags, a list too long
// for its line going on to the next after a comma.
func alarmList(name string, vs []string) []string {
	const width = 56

	var lines []string

	line := name + ": ("

	for i, v := range vs {
		piece := v
		if i < len(vs)-1 {
			piece += ","
		} else {
			piece += ")"
		}

		if len(line)+len(piece) > width && !strings.HasSuffix(line, "(") {
			lines = append(lines, line)
			line = ""
		}

		line += piece
	}

	return append(lines, line)
}

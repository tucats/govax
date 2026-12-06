package corevms

// The announcement (docs/planning/PHASE-147 - SSH.md, Decision 6).
//
// VMS shows SYS$ANNOUNCE's text at a terminal before it asks for the
// username: a notice for anyone about to log in. A multiuser govax's SSH
// listener shows it at the same moment, as the SSH banner, which a client
// displays before it asks for the password. The listener's goroutines may
// not translate a logical name, so the system loop, which may, keeps the
// text here for them (dclshell's refreshAnnouncement), and they read it.

// SetAnnouncement makes text the announcement, "" for none. The machine's.
func (sys *System) SetAnnouncement(text string) { sys.announcement.Store(&text) }

// Announcement is the announcement's text, "" for none. Any goroutine may
// call it.
func (sys *System) Announcement() string {
	if p := sys.announcement.Load(); p != nil {
		return *p
	}

	return ""
}

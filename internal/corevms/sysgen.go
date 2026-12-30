package corevms

// The system parameters (docs/planning/PHASE-62 - VMS paging.md, Decision 11).
//
// On VMS, the system manager tunes the system with SYSGEN, the System
// Generation utility: a few hundred named parameters (MINWSCNT,
// PQL_DWSQUOTA, ...) that the executive reads. govax has no SYSGEN
// command. Its parameters come from the configuration, as the
// vax.sysgen.* keys, each named for the VMS parameter in lowercase, so
// that someone who knows SYSGEN recognizes them: vax.sysgen.pql_dwsquota
// is PQL_DWSQUOTA. A few settings VMS has no parameter for (whether
// paging is on at all) are govax's own, under vax.sysgen.paging.
//
// The console reads the keys (internal/machine's sysgen.go) into a Sysgen
// and gives it to each new System (SetSysgen). Values that start a
// process off, its working set sizes and its job's paging file quota, are
// copied into the process when it's created, so a later change for one
// process (SET WORKING_SET, a quota list) changes only that process.

import (
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/uaf"
)

// DefaultMinWSCount is MINWSCNT's default: the smallest working set a
// process may have, and the least $ADJWSL can shrink one to.
const DefaultMinWSCount = 20

// DefaultGrowLimit is GROWLIM's default (the phase doc's Decision 11):
// past its quota, a working set takes a new page into an available entry
// only while the free page list holds more than this many pages.
const DefaultGrowLimit = 63

// DefaultTBSkipWSL is TBSKIPWSL's default, the book's value: how many
// pages still valid in the translation buffer a working set's
// replacement scan passes over before it takes the next page whatever
// its state.
const DefaultTBSkipWSL = 8

// DefaultMPWHiLimit and DefaultMPWLoLimit are MPW_HILIMIT's and
// MPW_LOLIMIT's defaults: the modified page writer starts when the
// modified page list holds more than the first, and writes it down to a
// cluster below the first (VMS 7.1's rule, testdata/pg64's round 2),
// never below the second; writing for the reclaimer goes down to the
// second (mpw.go). They're SYSGEN's defaults on a
// VAX (docs/planning/PHASE-64 - page file.md, finding 2; Phase 62's Decision 11
// had taken 120, a VAX's AUTOGEN value, for the second).
const (
	DefaultMPWHiLimit = 500
	DefaultMPWLoLimit = 32
)

// DefaultFreeLimit and DefaultFreeGoal are FREELIM's and FREEGOAL's
// defaults (the phase doc's Decision 11): when an allocation leaves the
// free page list with fewer than the first, the reclaimer works to bring
// it back up to the second (reclaim.go).
const (
	DefaultFreeLimit = 32
	DefaultFreeGoal  = 200
)

// DefaultPFCDefault is PFCDEFAULT's default, SYSGEN's (the phase doc's
// question 2): with paging on, the most pages a hard fault reads at once
// when the page's section names no cluster size of its own
// (cluster.go). MaxPFCDefault is the parameter's largest value.
const (
	DefaultPFCDefault = 32
	MaxPFCDefault     = 127
)

// Sysgen holds the system parameters a System runs with.
type Sysgen struct {
	// Paging is whether VMS paging is on (vax.sysgen.paging.enable, or
	// VMINIT's /[NO]PAGING): working sets, the free and modified page
	// lists, and a page file. It's chosen when VMINIT builds the page
	// tables, and lasts until the next VMINIT.
	Paging bool

	// PQL holds the PQL_Dxxx parameters the configuration set, by quota
	// name ("WSDEFAULT", "WSQUOTA", "WSEXTENT", "PGFLQUOTA"): the values
	// $CREPRC gives a quota its list doesn't name, in place of
	// quotaRules' own defaults. A quota that isn't here keeps its
	// default. They're also laid over a logging-in process's account
	// values (LoginQuotas).
	PQL map[string]uint32

	// MinWSCount is MINWSCNT.
	MinWSCount uint32

	// GrowLimit is GROWLIM, and TBSkipWSL is TBSKIPWSL (0 turns the TB
	// check off): two of the rules working set replacement follows
	// (workingset.go).
	GrowLimit uint32
	TBSkipWSL uint32

	// MPWHiLimit is MPW_HILIMIT and MPWLoLimit MPW_LOLIMIT: the modified
	// page writer's thresholds (mpw.go).
	MPWHiLimit uint32
	MPWLoLimit uint32

	// FreeLimit is FREELIM and FreeGoal FREEGOAL: the reclaimer's
	// thresholds (reclaim.go).
	FreeLimit uint32
	FreeGoal  uint32

	// PageFileName is vax.sysgen.paging.file, the page file's name (a
	// volume file's specification, or a host path, in quotes when it
	// could be taken for either; "" for no page file), and PageFileSize
	// vax.sysgen.paging.size, its size in blocks when it's created
	// (pagefile.go).
	PageFileName string
	PageFileSize uint32

	// PageFileDefer is vax.sysgen.paging.defer: true leaves the page file
	// unopened until the pager first needs it, instead of installing it
	// when the system starts (InstallPageFile).
	PageFileDefer bool

	// MPWWriteCluster is MPW_WRTCLUSTER: the most pages the modified page
	// writer writes to the page file at once.
	MPWWriteCluster uint32

	// GlobalSections is GBLSECTIONS, GlobalPages GBLPAGES, and
	// GlobalPageFile GBLPAGFIL: the limits on global sections (gblsec.go).
	GlobalSections uint32
	GlobalPages    uint32
	GlobalPageFile uint32

	// PFCDefault is PFCDEFAULT: the read cluster's size for a page whose
	// section gave none (cluster.go). 0 and 1 read only the page faulted.
	PFCDefault uint32

	// VirtualPageCount is VIRTUALPAGECNT: with paging on, how many pages
	// a new process's P0 and P1 may have together, the entries of its
	// table area (creprc.go's newSpaceSizes). 0 until VMINIT sets its
	// default, /P0 plus /P1, when the configuration names none.
	VirtualPageCount uint32

	// FileProtection is RMS_FILEPROT: the default protection a process
	// gets at login (Process.DefaultProtection), a mask whose set bits
	// deny. MaxSysGroup is MAXSYSGROUP: the highest UIC group that is a
	// system group (Process.MaxSysGroup). docs/planning/PHASE-93 - file
	// protection.md, Decision 3.
	FileProtection uint16
	MaxSysGroup    uint32

	// LGIBrkLim is LGI_BRK_LIM, LGIBrkTmo LGI_BRK_TMO, LGIHidTim
	// LGI_HID_TIM (both in seconds), and LGIRetryLim LGI_RETRY_LIM: the
	// break-in rules of a multiuser system's SSH listener
	// (docs/planning/PHASE-147 - SSH.md, Decision 5). A source of
	// failed logins that fails more than LGIBrkLim times, each failure
	// keeping its record LGIBrkTmo longer, is refused for LGIHidTim times
	// 1 to 1.5; a connection has LGIRetryLim tries.
	LGIBrkLim   uint32
	LGIBrkTmo   uint32
	LGIHidTim   uint32
	LGIRetryLim uint32

	// LGIRetryTmo is LGI_RETRY_TMO and LGIPwdTmo LGI_PWD_TMO, in seconds
	// (docs/planning/PHASE-180 - web login dialog.md, Decision 5). The
	// web terminal's login dialog waits LGIRetryTmo for an answer to each
	// prompt, and after a failed try for the Return that begins the next,
	// as VMS 7.1 did (testdata/web180b). LGI_PWD_TMO times VMS's system
	// password, which govax doesn't have: F$GETSYI reports it.
	LGIRetryTmo uint32
	LGIPwdTmo   uint32

	// LGIBrkDisuser is LGI_BRK_DISUSER (docs/planning/PHASE-184 - web
	// terminal milestone.md, Decision 2): when true, an account whose
	// failures at a listener make its source an intruder is disabled
	// (DISUSER), as the Guide to System Security's 5.7.9 has it. False
	// by default, as on VMS.
	LGIBrkDisuser bool
}

// The LGI_ parameters' defaults: the Guide to System Security's
// (section 5.7) for LGI_BRK_LIM, LGI_BRK_TMO, LGI_RETRY_LIM, and
// LGI_RETRY_TMO. LGI_HID_TIM's and LGI_PWD_TMO's are unconfirmed: the
// guide gives none.
const (
	DefaultLGIBrkLim   = 5
	DefaultLGIBrkTmo   = 300
	DefaultLGIHidTim   = 300
	DefaultLGIRetryLim = 3
	DefaultLGIRetryTmo = 20
	DefaultLGIPwdTmo   = 30
)

// DefaultFileProtection is RMS_FILEPROT's default, %XFA00:
// (S:RWED,O:RWED,G:RE,W), the default protection every account in Phase
// 93's probe started with.
const DefaultFileProtection = 0xFA00

// DefaultSysgen returns the parameters with no key set.
func DefaultSysgen() Sysgen {
	return Sysgen{
		MinWSCount: DefaultMinWSCount, GrowLimit: DefaultGrowLimit, TBSkipWSL: DefaultTBSkipWSL,
		MPWHiLimit: DefaultMPWHiLimit, MPWLoLimit: DefaultMPWLoLimit,
		FreeLimit: DefaultFreeLimit, FreeGoal: DefaultFreeGoal,
		PageFileSize: DefaultPageFileSize, MPWWriteCluster: DefaultMPWWriteCluster,
		GlobalSections: DefaultGlobalSectionLimit, GlobalPages: DefaultGlobalPageLimit,
		GlobalPageFile: DefaultGlobalPageFileLimit, PFCDefault: DefaultPFCDefault,
		FileProtection: DefaultFileProtection, MaxSysGroup: security.DefaultMaxSysGroup,
		LGIBrkLim: DefaultLGIBrkLim, LGIBrkTmo: DefaultLGIBrkTmo, LGIHidTim: DefaultLGIHidTim,
		LGIRetryLim: DefaultLGIRetryLim, LGIRetryTmo: DefaultLGIRetryTmo, LGIPwdTmo: DefaultLGIPwdTmo,
	}
}

// SetSysgen gives the System its parameters. The console calls it for
// each new System, before process 1 is made.
func (sys *System) SetSysgen(sg Sysgen) {
	sys.Sysgen = sg
	sys.installReclaimer()

	g := sys.Sections
	g.SectionLimit, g.PageLimit, g.PageFileLimit = int(sg.GlobalSections), int(sg.GlobalPages), int(sg.GlobalPageFile)
}

// pqlDefault returns the default $CREPRC gives rule's quota: the
// configured PQL_Dxxx parameter if there is one, else the rule's own. A
// nil Sysgen has none configured.
func (sg *Sysgen) pqlDefault(rule *quotaRule) uint32 {
	if sg != nil {
		if v, ok := sg.PQL[rule.name]; ok {
			return v
		}
	}

	return rule.def
}

// SystemAccount is the SYSTEM account's quotas, a new authorization
// file's (uaf.SystemRecord, docs/planning/PHASE-95 - authentication.md,
// Decision 3): process 1's, as it has always had them. Its working set
// values and ASTLM are SYSTEM's as $GETJPI reported them on a VMS 7.1 run
// (testdata/mp/probe1/vax); the rest are the nominal ones in the range
// VMS's SYSTEM account has.
func SystemAccount() uaf.Quotas {
	return uaf.SystemRecord().Quotas
}

// LoginQuotas gives p, a process logging in as an account with the quotas
// acct and the master process of its own job, the quotas govax's
// processes have: its working set sizes, ASTLM, BIOLM, DIOLM, and CPU
// time limit, and its job's PRCLM, BYTLM, FILLM, PGFLQUOTA, TQELM, ENQLM, and JTQUOTA; and
// its default file protection (RMS_FILEPROT) and MAXSYSGROUP. A PQL_Dxxx
// parameter the configuration set replaces the account's value
// (docs/planning/PHASE-62, Decision 11; Phase 95's Decision 3 keeps it).
// The working-set default can't exceed the quota, the limit starts at the
// default, the quota and extent are the ones the process is authorized
// for (WSAuth, WSAuthExt), and the smallest working set is MINWSCNT.
//
// An account's working-set value that is below the system's minimum
// (PQL_MWSDEFAULT, PQL_MWSQUOTA, PQL_MWSEXTENT: quotaRules) is raised to
// it, as $CREPRC raises a quota below its minimum. VMS 7.1's login gave
// an account of WSDEFAULT 256, WSQUOTA 512, and WSEXTENT 1024 the
// minimums 512, 1024, and 16400 (testdata/run174, T01). A configured
// PQL_Dxxx is used as it is: govax has no PQL_Mxxx keys, and the key is
// how an operator or a test gives a login a small working set.
func (sg *Sysgen) LoginQuotas(p *Process, acct uaf.Quotas) {
	pick := func(name string, v uint32) uint32 {
		if c, ok := sg.PQL[name]; ok {
			return c
		}

		return v
	}

	// workingSet is pick for a working-set value, the account's raised
	// to the minimum.
	workingSet := func(name string, v uint32) uint32 {
		if c, ok := sg.PQL[name]; ok {
			return c
		}

		return max(v, quotaMinimum(name))
	}

	p.WSQuota = workingSet("WSQUOTA", acct.WSQUOTA)
	p.WSDefault = min(workingSet("WSDEFAULT", acct.WSDEFAULT), p.WSQuota)
	p.WSExtent = workingSet("WSEXTENT", acct.WSEXTENT)
	p.WSLimit = p.WSDefault
	p.WSAuth, p.WSAuthExt = p.WSQuota, p.WSExtent
	p.MinWSCount = sg.MinWSCount
	p.DefaultProtection = sg.FileProtection
	p.MaxSysGroup = sg.MaxSysGroup
	p.ASTLimit, p.BufferedIOLimit, p.DirectIOLimit = acct.ASTLM, acct.BIOLM, acct.DIOLM

	// The account's CPU time limit (AUTHORIZE's /CPUTIME, 0 for none) is
	// the process's CPULM, past which it is ended (batch.go's
	// checkCPULimit).
	p.CPULimit = acct.CPUTIME

	if j := p.Job; j != nil {
		j.SubprocessLimit = acct.PRCLM
		j.Pooled = PooledQuotas{
			BYTLM: acct.BYTLM, FILLM: acct.FILLM, PGFLQUOTA: pick("PGFLQUOTA", acct.PGFLQUOTA),
			TQELM: acct.TQELM, ENQLM: acct.ENQLM, JTQUOTA: acct.JTQUOTA,
		}
	}
}

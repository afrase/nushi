package model

import "time"

// Limit is how much of an account limit is used in one window of time, as
// an agent reported it (ADR 0183). What the agent didn't say is left empty.
type Limit struct {
	Agent string
	// ID is the limit, as the agent names it. An account can have several,
	// each with windows of its own: the plan's, one model's, a feature's.
	ID string
	// Name is what to call it; "" for the plan's own limit.
	Name string
	// Kind is the window, as the agent names it ("five_hour", "primary").
	// "" is the limit as a whole: the agent told no window.
	Kind string
	// Window is how long the window is; 0 when not told.
	Window time.Duration
	// Status is the agent's word on it: LimitAllowed, LimitWarning or
	// LimitRejected; "" when it says none.
	Status string
	// Utilization is how much of it is used, 0 to 1; nil when not told.
	Utilization *float64
	ResetsAt    time.Time // zero when not told
	Seen        time.Time // when the agent reported it
}

// Limit's Status, in Claude's words.
const (
	LimitAllowed  = "allowed"
	LimitWarning  = "allowed_warning"
	LimitRejected = "rejected"
)

// LimitLevel is how close a limit is to stopping the user.
type LimitLevel int

const (
	LimitUnknown LimitLevel = iota // the agent told neither a status nor a figure
	LimitOK
	LimitNear
	LimitReached
)

// NearLimit is how much of a limit is used when it counts as near. An
// agent's own warning can come before it: Claude warns early of a window
// that is being used up fast, and Codex gives no warning at all.
const NearLimit = 0.8

// Level is how close the limit was when it was seen. Once its window has
// reset (Reset), it says nothing of the window after it.
func (l Limit) Level() LimitLevel {
	switch u := l.Utilization; {
	case l.Status == LimitRejected, u != nil && *u >= 1:
		return LimitReached
	case l.Status == LimitWarning, u != nil && *u >= NearLimit:
		return LimitNear
	case l.Status == LimitAllowed, u != nil:
		return LimitOK
	}
	return LimitUnknown
}

// Reset says the window the limit was seen in is over by now.
func (l Limit) Reset(now time.Time) bool {
	return !l.ResetsAt.IsZero() && !l.ResetsAt.After(now)
}

// StaleAt is when the limit stops being how things stand: as its window
// resets, or a tenth of the window after it was seen, at least 15 minutes
// and at most 6 hours, and 30 minutes when its length isn't known. One that
// is reached or nearly so stays that until its reset, as what is used of a
// window only grows.
func (l Limit) StaleAt() time.Time {
	if !l.ResetsAt.IsZero() && (l.Status == LimitRejected || l.Utilization != nil && *l.Utilization >= NearLimit) {
		return l.ResetsAt
	}
	age := 30 * time.Minute
	if l.Window > 0 {
		age = min(max(l.Window/10, 15*time.Minute), 6*time.Hour)
	}
	at := l.Seen.Add(age)
	if !l.ResetsAt.IsZero() && l.ResetsAt.Before(at) {
		return l.ResetsAt
	}
	return at
}

// LimitsState is how an agent's account limits were last read.
type LimitsState int

const (
	LimitsUnread      LimitsState = iota // not since the daemon started
	LimitsRead                           // as the account has them
	LimitsSignedOut                      // the agent has no login
	LimitsNone                           // the login has no plan's limits: an API key, another provider
	LimitsUnsupported                    // the agent's CLI is too old to say
	LimitsNoChat                         // only the agent of an awake chat can say, and none is awake
	LimitsFailed                         // the last read failed: what is known is from before it
)

// LimitsReport is what an agent said of its account's limits, by itself or
// when it was asked.
type LimitsReport struct {
	Agent string
	// State is LimitsRead, LimitsSignedOut, LimitsNone or
	// LimitsUnsupported.
	State LimitsState
	// Login tells one login from another. It is a digest the agent's
	// adapter makes, which stays in memory; "" when not told.
	Login string
	// Since is when the agent's process learned of that login. A process
	// keeps the login it started with, so of two the later one has the
	// login that counts.
	Since time.Time
	// Whole says Limits are all the account has; else they are only those
	// the agent had news of.
	Whole bool
	// Age is how old Limits may already be as they come.
	Age    time.Duration
	Limits []Limit // Agent and Seen are left to who takes the report
}

// AccountLimits is what is known of an agent's account limits.
type AccountLimits struct {
	Agent string
	State LimitsState
	// Refreshing says the agent is being asked now.
	Refreshing bool
	Limits     []Limit
}

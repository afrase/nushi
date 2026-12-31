package usage

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// account is what is known of one agent's account limits (ADR 0183): the
// last row of each window and whose login they are. Service.limitsMu
// guards it.
type account struct {
	rows  []model.Limit
	state model.LimitsState
	// login is whose the rows are (LimitsReport.Login, or signedOut), and
	// since the latest start of a process on it. It is "" for rows read
	// back from the database, which doesn't keep it: the first login told
	// is taken for theirs, until the first whole read replaces them.
	login  string
	since  time.Time
	behind bool // the rows aren't all of the login's
}

// signedOut is account.login while the agent has none. No digest is this.
const signedOut = "signed out"

// take merges r into what is known, asked being when its agent was asked
// (now, when it spoke by itself). It says whether it did: a process that
// started before the login there is now speaks of an account that is gone.
func (a *account) take(r model.LimitsReport, asked, now time.Time) bool {
	if r.State == model.LimitsNone || r.State == model.LimitsUnsupported {
		// One project's settings can give its chats an API key, and an
		// older CLI still tells of a limit with a turn: the rows stay.
		a.state = r.State
		return true
	}
	login := r.Login
	if r.State == model.LimitsSignedOut {
		login = signedOut
	}
	if login != "" && login != a.login {
		if r.Since.Before(a.since) {
			return false
		}
		if a.login != "" {
			a.rows, a.behind = nil, true
		}
		a.login = login
	}
	if r.Since.After(a.since) {
		a.since = r.Since
	}
	a.state = r.State
	a.behind = a.behind && !r.Whole
	if r.State == model.LimitsSignedOut {
		a.rows, a.behind = nil, false
		return true
	}
	a.rows = merged(a.rows, r, asked, now)
	return true
}

// merged is rows with r's in their place: in place of all of them when r
// is whole, else of the windows it names.
//
// What is used of a window only grows until it resets, so a row that says
// more of the same window than r can be the newer of the two. It stays when
// r may be from before it: an answer on its way as the agent told of a
// limit reached, an answer from the agent's own cache, or an older figure
// that another of the agent's processes tells again. A whole report after
// it is believed, as a provider can give a used limit back.
//
// What a report that isn't whole leaves out isn't known, not gone
// (completed). So a limit reached as a whole stays until the agent has
// another word on the limit: a figure alone, which Codex tells with each
// response, takes nothing back.
func merged(rows []model.Limit, r model.LimitsReport, asked, now time.Time) []model.Limit {
	var before time.Time // rows seen after it may be newer than r
	if r.Whole {
		before = asked.Add(-r.Age)
	}
	type key struct{ id, kind string }
	told, spoken := map[key]bool{}, map[string]bool{}
	var out []model.Limit
	for _, l := range r.Limits {
		if told[key{l.ID, l.Kind}] {
			continue
		}
		told[key{l.ID, l.Kind}], spoken[l.ID] = true, spoken[l.ID] || l.Status != ""
		l.Agent, l.Seen = r.Agent, now
		if !r.Whole {
			l = completed(l, rows, now)
		}
		i := slices.IndexFunc(rows, func(k model.Limit) bool { return k.ID == l.ID && k.Kind == l.Kind })
		if i >= 0 {
			k := rows[i]
			same := sameWindow(k, l, now)
			switch {
			case l.Reset(now) && !k.Reset(now), // of the window before
				same && used(k) > used(l) && (used(l) < 0 || k.Seen.After(before)):
				l = k
			case same && l.Status == "" && used(l) >= used(k)-usedSlack:
				l.Status = k.Status // an early warning, which a figure alone doesn't take back
			}
		}
		out = append(out, l)
	}
	if !r.Whole {
		for _, k := range rows {
			if !told[key{k.ID, k.Kind}] && (k.Kind != "" || !spoken[k.ID]) {
				out = append(out, k)
			}
		}
	}
	// "Allowed", of no window, is no limit to show.
	out = slices.DeleteFunc(out, func(l model.Limit) bool { return l.Kind == "" && l.Level() < model.LimitNear })
	slices.SortStableFunc(out, func(a, b model.Limit) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Window, b.Window), cmp.Compare(a.Kind, b.Kind))
	})
	return out
}

// completed is l with what its agent left out as rows have it: how long the
// window is, when it ends, and what the limit is called, for which its id
// may stand in, and which another window of it says too.
func completed(l model.Limit, rows []model.Limit, now time.Time) model.Limit {
	for _, k := range rows {
		if k.ID != l.ID {
			continue
		}
		if l.ID != "" && l.Name == l.ID {
			l.Name = cmp.Or(k.Name, l.Name)
		}
		if k.Kind == l.Kind {
			l.Window = cmp.Or(l.Window, k.Window)
			if l.ResetsAt.IsZero() && !k.Reset(now) {
				l.ResetsAt = k.ResetsAt
			}
		}
	}
	return l
}

// resetSlack is how far apart two reports of one reset can be, and
// usedSlack how far a rounded figure can be below the one before it.
const (
	resetSlack = time.Minute
	usedSlack  = 0.01
)

// sameWindow says next is of the window kept was seen in, which goes on: it
// says the same reset, or none.
func sameWindow(kept, next model.Limit, now time.Time) bool {
	if kept.ResetsAt.IsZero() || kept.Reset(now) {
		return false
	}
	return next.ResetsAt.IsZero() || kept.ResetsAt.Sub(next.ResetsAt).Abs() <= resetSlack
}

// used is how much of a limit is used, to put two reports of it in order:
// all of it when it stops the user, and -1 when the agent told no figure
// and no warning.
func used(l model.Limit) float64 {
	switch {
	case l.Status == model.LimitRejected:
		return 1
	case l.Utilization != nil:
		return *l.Utilization
	case l.Status == model.LimitWarning:
		return model.NearLimit
	}
	return -1
}

// current are the rows to show. A login without a plan's limits shows only
// those still current: the chats of another project may have them.
func (a *account) current(now time.Time) []model.Limit {
	out := slices.Clone(a.rows)
	if a.state == model.LimitsNone {
		out = slices.DeleteFunc(out, func(l model.Limit) bool { return !now.Before(l.StaleAt()) })
	}
	return out
}

// allLimits are the current rows of every agent, for the usage report.
func (s *Service) allLimits() []model.Limit {
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	now := time.Now()
	var out []model.Limit
	for _, agent := range slices.Sorted(maps.Keys(s.accounts)) {
		out = append(out, s.accounts[agent].current(now)...)
	}
	return out
}

// Limits takes what an agent said of its account's limits by itself
// (chats.Meter): it is called under a chat's lock and doesn't wait.
func (s *Service) Limits(r model.LimitsReport) {
	now := time.Now()
	s.limitsMu.Lock()
	defer s.limitsMu.Unlock()
	if a := s.accountLocked(r.Agent); a.take(r, now, now) {
		s.keepLocked(r.Agent, a)
	}
}

// accountLocked is agent's account, a new one when nothing is known of it.
func (s *Service) accountLocked(agent string) *account {
	a := s.accounts[agent]
	if a == nil {
		a = &account{}
		s.accounts[agent] = a
	}
	return a
}

// keepLocked has the writer store agent's rows as they are now. It is
// queued under the lock, so the last of two changes is stored last.
func (s *Service) keepLocked(agent string, a *account) {
	s.queue(job{limits: &agentLimits{agent: agent, rows: a.rows}})
}

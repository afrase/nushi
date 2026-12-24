package model

import (
	"maps"
	"slices"
)

// Clone is s sharing nothing with it: a record kept, changed or handed
// out can't be changed through another copy's slice, map or pointer. The
// elements of its slices and maps, and what its pointers point to, hold
// no references of their own but for TakenOut's files, so one level of
// copying is all of it
// (TestCloneSharesNothing walks the type to keep it so).
func (s ChatRecord) Clone() ChatRecord {
	s.Earlier = slices.Clone(s.Earlier)
	s.Worktree = copyOf(s.Worktree)
	s.EarlierWorktrees = slices.Clone(s.EarlierWorktrees)
	s.RelatedWorktrees = slices.Clone(s.RelatedWorktrees)
	s.Throwaway = slices.Clone(s.Throwaway)
	s.Issue = copyOf(s.Issue)
	s.GitHub = copyOf(s.GitHub)
	s.Pulls = slices.Clone(s.Pulls)
	s.NoPulls = slices.Clone(s.NoPulls)
	s.Pull = copyOf(s.Pull)
	s.Pushed = slices.Clone(s.Pushed)
	s.Picks = maps.Clone(s.Picks)
	s.Pins = slices.Clone(s.Pins)
	s.TakenOut = slices.Clone(s.TakenOut)
	for i := range s.TakenOut {
		s.TakenOut[i].Files = slices.Clone(s.TakenOut[i].Files)
	}
	s.SideOf = copyOf(s.SideOf)
	s.Side = copyOf(s.Side)
	s.SidePicks = maps.Clone(s.SidePicks)
	s.Took = copyOf(s.Took)
	s.Unfinished = slices.Clone(s.Unfinished)
	s.Last = copyOf(s.Last)
	return s
}

// copyOf is a new copy of what p points to; nil for nil.
func copyOf[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

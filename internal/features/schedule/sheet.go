package schedule

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// The sheet's refusals, in the words it shows.
var (
	errDeleteDream = errors.New("Memory consolidation can't be deleted. Turn it off instead.") //nolint:revive // two sentences shown to the user as they are
	errQueued      = errors.New("It starts after the current turn.")                           //nolint:revive // a sentence shown to the user as it is
	errNoStopper   = errors.New("a scheduled run can't be stopped here")
	errDreaming    = errors.New("The consolidation is running. Change it when it ends.") //nolint:revive // a sentence shown to the user as it is
)

// dreamingNow says the dream runs, for the sheet's writes, called with
// step held: a dream starts only under step (a tick, Dream now) and ends
// after its last commit, so a write that finds none lands outside the
// dream's commits. One that went in would be taken back by Undo last
// consolidation with the dream's own change.
func (s *Service) dreamingNow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dreaming != nil
}

// Save writes schedule e.File from its sheet (spec 10.4): the file must
// be there already, since the sheet makes none. Name is one line and not
// empty (dream.md keeps the name its file has, since the sheet shows
// dreamName for it), When must read, Late and OnceADay are dropped for dream.md (the
// dream always runs late, and keeps its own rules), OnceADay nil keeps
// the file's line, and Task is the text sent at each run, the dream's
// rules for dream.md. A file that doesn't read is written whole, so the sheet
// can mend it. The write goes through Home.Write, under the home's lock,
// and is read back as SetOn's is: committed "Schedules changed", with
// notBefore set when its when or on changed, and no notice. It answers
// the schedule's row as it reads now. It is refused while the dream runs
// (dreamingNow).
//
// With checkOnly it reads e.When alone and answers the row with its
// Words, or with Problem the plain sentence of why it doesn't read; it
// writes nothing and needs the assistant on no more than a parse does.
func (s *Service) Save(ctx context.Context, e model.ScheduleEdit, checkOnly bool) (model.Schedule, error) {
	if checkOnly {
		return checkWhen(e), nil
	}
	s.step.Lock()
	defer s.step.Unlock()
	switch {
	case !s.ticking():
		return model.Schedule{}, errOff
	case s.dreamingNow():
		return model.Schedule{}, errDreaming
	}
	files, err := s.home.Schedules()
	if err != nil {
		return model.Schedule{}, fmt.Errorf("read schedules: %w", err)
	}
	old, ok := files[e.File]
	if !ok {
		return model.Schedule{}, errNoSchedule
	}
	was, werr := schedulefile.Parse(old) // one that doesn't read has nothing to keep
	if e.OnceADay == nil {
		e.OnceADay = &was.OnceADay
	}
	if e.File == dreamFile && werr == nil && was.Name != "" {
		e.Name = was.Name // the sheet shows dreamName; the file keeps its own line
	}
	data, err := edited(e)
	if err != nil {
		return model.Schedule{}, err
	}
	if err := s.home.Write(e.File, data); err != nil {
		return model.Schedule{}, fmt.Errorf("write schedules/%s: %w", e.File, err)
	}
	s.readBack(ctx, e.File)
	now, loc := s.now(), s.clock.Zone()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rowLocked(e.File, now, loc), nil
}

// checkWhen is the row e would give for its when alone.
func checkWhen(e model.ScheduleEdit) model.Schedule {
	dream := e.File == dreamFile
	sc := model.Schedule{File: e.File, Name: e.Name, When: e.When, On: e.On, Late: e.Late, Dream: dream}
	sc.OnceADay = e.OnceADay != nil && *e.OnceADay && !dream
	w, err := schedulefile.ParseWhen(e.When)
	if err != nil {
		sc.Problem = err.Error()
		return sc
	}
	sc.Words = w.Words()
	return sc
}

// edited is the file e makes, or why it can't be written: its name or
// its when, in the words the sheet shows. What it writes reads back as
// written, so a save never leaves a file the scheduler can't read.
func edited(e model.ScheduleEdit) ([]byte, error) {
	if strings.TrimSpace(e.Name) == "" {
		return nil, schedulefile.ReadError("The name is empty.")
	}
	w, err := schedulefile.ParseWhen(e.When)
	if err != nil {
		return nil, err
	}
	dream := e.File == dreamFile
	f := schedulefile.File{
		Name: e.Name, WhenText: e.When, When: w, On: e.On, Task: e.Task,
		Late: e.Late && !dream, OnceADay: e.OnceADay != nil && *e.OnceADay && !dream,
	}
	data := f.Bytes()
	if _, err := schedulefile.Parse(data); err != nil {
		return nil, err
	}
	return data, nil
}

// Delete removes a prompt schedule's file from its sheet, through
// Home.Remove under the home's lock; the "Schedules changed" commit that
// follows keeps it in the home's history. A run of it going now goes on
// in the chat. The dream is refused: it is turned off instead. So is any
// delete while the dream runs (dreamingNow).
func (s *Service) Delete(ctx context.Context, file string) error {
	if file == dreamFile {
		return errDeleteDream
	}
	s.step.Lock()
	defer s.step.Unlock()
	switch {
	case !s.ticking():
		return errOff
	case s.dreamingNow():
		return errDreaming
	}
	files, err := s.home.Schedules()
	if err != nil {
		return fmt.Errorf("read schedules: %w", err)
	}
	if _, ok := files[file]; !ok {
		return errNoSchedule
	}
	if err := s.home.Remove(file); err != nil {
		return fmt.Errorf("remove schedules/%s: %w", file, err)
	}
	s.mu.Lock()
	delete(s.claims, file)
	delete(s.held, file)
	s.mu.Unlock()
	s.readBack(ctx, file)
	return nil
}

// Stop stops file's run going now, from its sheet. The dream is
// cancelled as Turn off cancels it: its run ends "the dream was
// stopped", and its day files' offsets don't move, so the next dream
// takes them again. A prompt run whose turn has started is stopped
// through the chat's StopRun, which stops only while that run is the
// chat's turn, so a run that ended a moment before answers the chat's
// refusal and no other turn is stopped. A run still queued behind
// another turn is refused with words saying so.
//
// It takes no step lock: the chat's stop ends a turn, and that turn's
// end reads schedules/ under it.
func (s *Service) Stop(ctx context.Context, file string) error {
	if !s.ticking() {
		return errOff
	}
	s.mu.Lock()
	if file == dreamFile {
		d := s.dreaming
		s.mu.Unlock()
		if d == nil {
			return errors.New("the consolidation isn't running")
		}
		d.cancel()
		return nil
	}
	var going model.ScheduleRun
	var chatID string
	found := false
	for _, r := range s.live {
		if r.rec.File == file {
			going, chatID, found = *r.rec, r.chatID, true
			break
		}
	}
	stopper, name := s.stopper, nameOf(file, s.files[file])
	s.mu.Unlock()
	switch {
	case !found:
		return fmt.Errorf("%s isn't running", name)
	case going.Started.IsZero():
		return errQueued
	case stopper == nil:
		return errNoStopper
	}
	return stopper.StopRun(ctx, chatID, going.Name, going.Due)
}

package schedule

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/schedulefile"
)

// The app's calls' refusals, in the words it shows.
var (
	errOff        = errors.New("the assistant is off")
	errNoSchedule = errors.New("there is no such schedule")
	errNoChat     = errors.New("the assistant's chat isn't there")
)

// List is every schedule as the app shows it, by file name: its words,
// its next slot, its last run that ended (a missed one included, which
// the app offers Run now for) and the run going now. With the assistant
// on it reads schedules/ first, as a tick would.
func (s *Service) List() ([]model.Schedule, error) {
	s.step.Lock()
	defer s.step.Unlock()
	if s.ticking() {
		s.keepNotices(s.read(s.ctx, s.now()))
	}
	now, loc := s.now(), s.clock.Zone()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Schedule, 0, len(s.files))
	for _, file := range slices.Sorted(maps.Keys(s.files)) {
		out = append(out, s.rowLocked(file, now, loc))
	}
	return out, nil
}

// rowLocked is file's row as the app shows it, from the last read.
func (s *Service) rowLocked(file string, now time.Time, loc *time.Location) model.Schedule {
	e := s.files[file]
	sc := model.Schedule{File: file, Name: nameOf(file, e), Dream: file == dreamFile, Added: s.state.Schedules[file].Added}
	if e.err != nil {
		sc.Problem = problem(file, e.err)
	} else {
		sc.When, sc.Words, sc.On, sc.Late = e.file.WhenText, e.file.When.Words(), e.file.On, e.file.Late
		sc.OnceADay = onceADay(file, e.file)
		if sc.On {
			sc.Next, sc.NextEnd = s.nextLocked(file, e.file, now, loc)
		}
	}
	sc.Last, sc.Running = s.lastLocked(file)
	return sc
}

// lastLocked is file's newest run that ended and its run going now, as
// copies.
func (s *Service) lastLocked(file string) (last, running *model.ScheduleRun) {
	for _, r := range slices.Backward(s.runs) {
		if r.File != file {
			continue
		}
		c := *r
		switch {
		case r.Ended.IsZero() && running == nil:
			running = &c
		case !r.Ended.IsZero() && last == nil:
			last = &c
		}
	}
	return last, running
}

// problem is a schedule's row's words for a file that doesn't read.
func problem(file string, err error) string {
	return "Can't read schedules/" + file + ": " + err.Error()
}

// SetOn writes a schedule's on line from its row's switch, under the
// home's lock. As any edit, it sets notBefore to now, so a slot already
// past doesn't fire at once; unlike the agent's, it adds no notice. It
// is refused while the dream runs (dreamingNow).
func (s *Service) SetOn(ctx context.Context, file string, on bool) error {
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
	data, ok := files[file]
	if !ok {
		return errNoSchedule
	}
	f, err := schedulefile.Parse(data)
	if err != nil {
		return errors.New(problem(file, err))
	}
	if f.On == on {
		return nil
	}
	f.On = on
	if err := s.home.Write(file, f.Bytes()); err != nil {
		return fmt.Errorf("write schedules/%s: %w", file, err)
	}
	s.readBack(ctx, file)
	return nil
}

// readBack reads schedules/ after the app wrote or removed file, as a
// tick would: the change is committed and sets notBefore to now, the
// time of the write. It earns no notice, since it was the user's own; what else changed
// keeps the notices a tick would give it.
func (s *Service) readBack(ctx context.Context, file string) {
	var others []change
	for _, c := range s.readOwn(ctx, s.now(), file) {
		if c.file != file {
			others = append(others, c)
		}
	}
	s.keepNotices(others)
}

// RunNow runs a schedule at once, whatever its slots and its on line:
// the Run now beside a missed run, or the dream's Dream now, which takes
// today's day file too. A slot due now counts as handled, so no catch-up
// runs it a second time.
func (s *Service) RunNow(ctx context.Context, file string) error {
	s.step.Lock()
	defer s.step.Unlock()
	if !s.ticking() {
		return errOff
	}
	now := s.now()
	s.keepNotices(s.read(ctx, now))
	s.mu.Lock()
	e, ok := s.files[file]
	s.mu.Unlock()
	switch {
	case !ok:
		return errNoSchedule
	case e.err != nil:
		return errors.New(problem(file, e.err))
	}
	chatID, ok := s.home.Active()
	if !ok {
		return errNoChat
	}
	if file == dreamFile {
		return s.dreamNow(chatID, e.file.Name, now) //nolint:contextcheck // the dream outlives the call: it runs on the service's own context, which Close ends
	}
	s.mu.Lock()
	live := s.liveLocked(file)
	delete(s.claims, file)
	s.mu.Unlock()
	switch {
	case live:
		return fmt.Errorf("%s is still running", e.file.Name)
	case s.chat.Resting():
		return errors.New("Nushi is restarting: run it again once it's back")
	}
	return s.fire(ctx, now, chatID, file, e.file, now)
}

// dreamNow is the dream's Run now.
func (s *Service) dreamNow(chatID, name string, now time.Time) error {
	s.mu.Lock()
	dreaming := s.dreaming != nil
	s.mu.Unlock()
	if dreaming {
		return errors.New("the dream is running already")
	}
	if !s.dreamer.Dreamable(true) {
		s.mu.Lock()
		s.handleLocked(dreamFile, now)
		s.logRunLocked(dreamFile, name, now, now, model.OutcomeNothing, "")
		s.mu.Unlock()
		s.changed()
		return nil
	}
	s.startDream(chatID, name, now, now, true)
	return nil
}

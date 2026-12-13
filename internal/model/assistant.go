package model

import "time"

// Assistant is the assistant as it stands (ADR 0168): whether it is on,
// its chat, the agent kind it runs on and its home folder. Problem is why
// the last Turn on failed, in plain words ("" when it didn't): git
// missing, a home that can't be written.
type Assistant struct {
	On                           bool
	ChatID, Agent, Home, Problem string
}

// Schedule is one file of the home's schedules/ folder as the scheduler
// last read it. File is its name there and its id ("morning-prep.md");
// dream.md is the dream (Dream). When is the file's when as written,
// Words the same in the app's words ("Weekdays, sometime 08:00 to
// 10:00"). Problem is why the file doesn't read ("Can't read
// schedules/x.md: ..."): such a schedule never runs until fixed.
type Schedule struct {
	File, Name, When, Words string
	On, Dream               bool
	// Late says a slot that could not run on time runs once at the first
	// chance after it: the file's "late: run" line. The dream runs late
	// whatever its file says.
	Late    bool
	Problem string
	// Added is when the scheduler first saw the file. Next is its next
	// slot, and NextEnd that slot's window's end for "sometime" (zero
	// otherwise); both zero when it has none (off, a problem, a once
	// that ran).
	Added, Next, NextEnd time.Time
	// Last is its last run that ended; Running the run going now. Either
	// is nil when there is none.
	Last, Running *ScheduleRun
}

// ScheduleRun is one run of a schedule, as runs.json keeps it. Due is the
// slot it was for; Started when its prompt started its turn (zero while
// it waits in the queue, and for a run that never started); Ended when it
// ended (zero while it runs). Note is the reason or the agent's error;
// Report a dream's last reply.
type ScheduleRun struct {
	ID, File, Name      string
	Due, Started, Ended time.Time
	Outcome             RunOutcome
	Note, Report        string
}

// RunOutcome is how a schedule's run ended; "" while it runs. They are
// wire values (ScheduleRun.outcome): never renamed.
type RunOutcome string

// The outcomes of a run.
const (
	OutcomeDone        RunOutcome = "done"        // the turn ended and something was said
	OutcomeQuiet       RunOutcome = "quiet"       // it answered only <nushi-quiet/>
	OutcomeMissed      RunOutcome = "missed"      // its slot passed beyond grace (Note says why)
	OutcomeSkipped     RunOutcome = "skipped"     // not fired: its previous run still running or queued
	OutcomeRefused     RunOutcome = "refused"     // the daemon was restarting
	OutcomeWaiting     RunOutcome = "waiting"     // it waits for the user: a permission or a question
	OutcomeStalled     RunOutcome = "stalled"     // no update for so long that it stopped holding a restart
	OutcomeInterrupted RunOutcome = "interrupted" // the daemon ended mid-run; never fired again on its own
	OutcomeFailed      RunOutcome = "failed"      // the agent's error ended it (Note)
	OutcomeNothing     RunOutcome = "nothing"     // a dream that found nothing to dream
)

// ScheduledEnd is how a scheduled prompt's turn ended, sent once on the
// channel chats' PromptScheduled returns: the chat's verdict, whether it
// stayed quiet, and, with TurnFailed or a turn that never ran, why.
type ScheduledEnd struct {
	End     TurnEnd
	Quiet   bool
	Failure string
}

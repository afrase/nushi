package model

import (
	"errors"
	"time"
)

// ErrSwitchSideChat refuses the assistant's agent switch while a side
// chat of its chat is open: it runs on the agent the switch stops. The
// chats give it; the assistant tells it from the other refusals, since
// only the user's closing the side chat frees the chat of it.
var ErrSwitchSideChat = errors.New("a side chat of the assistant is open; close it, then switch its agent")

// Assistant is the assistant as it stands (ADR 0168): whether it is on,
// its chat, the agent kind it runs on and its home folder. Problem is why
// the last Turn on failed, in plain words ("" when it didn't): git
// missing, a home that can't be written.
type Assistant struct {
	On                           bool
	ChatID, Agent, Home, Problem string
	// OffersOff says the home's options.json says "offers": false, as it
	// last read well: the agent puts no offers in its replies and no
	// missed-run notice is posted.
	OffersOff bool
	// OffersProblem is why options.json doesn't read now ("Can't read
	// options.json: ..."); "" when it reads. OffersOff keeps its last
	// good value meanwhile.
	OffersProblem string
	// AgentNext is the agent the chat switches to once it is free (a turn
	// ends, a side chat closes); "" for none.
	AgentNext string
	// AgentNextSideChat says AgentNext waits on an open side chat of the
	// chat, which only closing it frees (a focus chat can stay open for
	// days); false while it waits on a turn, a queued message or the
	// dream, or none waits.
	AgentNextSideChat bool
	// AgentProblem is why the switch the settings file asked for didn't
	// happen; "" once it does, or the file names the agent in force.
	AgentProblem string
}

// ScheduleEdit is a schedule as the app's sheet saves it: File is the
// schedule's file in schedules/ (the sheet makes none), the rest its
// header's lines and its task, the text sent at each run (dream.md's:
// the user's dream rules). OnceADay nil keeps the file's once a day
// line: an app before API 178 sends none.
type ScheduleEdit struct {
	File, Name, When, Task string
	On, Late               bool
	OnceADay               *bool
}

// Dream is one dream run, however many turns it took (a run takes 3 day
// files a turn), as the Memory page shows it.
type Dream struct {
	// Run is the run's id. Commit is its last turn's commit, Before the
	// commit before its first: the run's change is the diff between.
	Run, Commit, Before string
	Started, Ended      time.Time
	// Report is its turns' reports, joined.
	Report string
	// Days are the day files it took, by date ("2026-12-13").
	Days []string
	// Files are the files it changed, chat/ left out, with their lines:
	// filled for the newest run only.
	Files []DreamFile
	// Added and Removed count its changed lines over every tracked file
	// but chat/, and TrackedBefore those files' lines before it.
	Added, Removed, TrackedBefore int
	// ChatChanged says it changed a file of chat/ beyond Nushi's own
	// appends: some chat/ file at Before is not a byte prefix of the same
	// file at Commit.
	ChatChanged bool
	// NewRules says it is the first run after dream.md's rules changed.
	NewRules bool
	// Undone is when Undo stepped it back; zero while it is in place.
	Undone time.Time
	// Restored is the folder an Undo that clashed put the files from
	// before the run in ("restored/2026-12-14-3f9a0c1e"); "" when none.
	Restored string
	// Kept are the files the run added that changed since, which its
	// Undo left in place ("memory/garden.md"): only in Undo's answer.
	Kept []string
	// NoUndo says Undo was refused for it: it is shared and only added
	// files, which stay. It isn't offered again.
	NoUndo bool
}

// DreamFile is one file a dream run changed, with the diff's lines: at
// most 200 a run, each cut to 400 bytes. More counts the lines left out.
type DreamFile struct {
	Path           string
	Added, Removed []string
	More           int
}

// Dreams are the dream runs, newest first, and Next, the Run the next
// Undo steps back ("" when none can be).
type Dreams struct {
	List []Dream
	Next string
}

// RestoreWhat is what Restore brings back as it was before a dream run.
// They are wire values (RestoreAssistantFileRequest.what): never renamed.
type RestoreWhat string

// What Restore brings back.
const (
	RestoreDream RestoreWhat = "dream" // schedules/dream.md
	RestoreChat  RestoreWhat = "chat"  // the day files of chat/
)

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
	Late bool
	// OnceADay says a slot is skipped when the schedule already ran that
	// day: the file's "once a day: true" line. Always false for the
	// dream, which keeps its own rules.
	OnceADay bool
	Problem  string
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
// Acted says the turn made a tool call: it may have done something, so
// a failed one is never tried again. Unqueued says the user took the
// message out of the queue (Unqueue, Send now): it never ran, and is
// never tried again either.
type ScheduledEnd struct {
	End      TurnEnd
	Quiet    bool
	Acted    bool
	Unqueued bool
	Failure  string
}

// Note is a document the assistant wrote for the user in its home's
// notes/ folder (meeting notes, a page that tracks something), as
// Today's Notes lists it. Path is its path in the home, "/"-separated
// ("notes/1-1-ben.md"); Title its first heading, or an HTML page's
// <title>, "" when it has none; Changed when it last changed.
type Note struct {
	Path, Title string
	Changed     time.Time
}

// Notes are the newest notes, newest change first, and Total, how many
// files notes/ holds (up to the most a listing looks at).
type Notes struct {
	List  []Note
	Total int
}

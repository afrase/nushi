package assistant

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/afrase/nushi/internal/model"
)

// MoveHome puts the home where it should be as the daemon starts (move.go),
// before anything of the assistant runs: no session, schedule, dream,
// check or roll, whether it is on or off. Then it settles the chat: a
// record whose folder isn't the home in effect moves there in a fresh
// session (a copied data folder's too), and the chat gets one line about
// a move, a home at both places, a move that can't happen yet or one
// held partway. An error is a crash a test's hook made; the home in
// effect is set either way.
func (s *Service) MoveHome(ctx context.Context) error {
	s.homeMu.Lock()
	out, m, err := s.moveLocked()
	if err != nil {
		out = s.fallbackLocked(err)
	}
	s.home.Store(&out.home)
	s.history = nil // opened again on the home in effect
	s.homeMu.Unlock()
	if err != nil {
		return err
	}
	s.settle(ctx, out, m)
	return nil
}

// fallbackLocked is the home in effect after a move that ended on err:
// the old place while it is whole, else held. Under the home lock.
func (s *Service) fallbackLocked(err error) moveOutcome {
	slog.Warn("the assistant's home didn't move", "err", err)
	old := s.path(homeDir)
	if (isFolder(old) || linkedFolder(old)) && !linksTo(old, s.target) {
		return moveOutcome{home: homeIn{path: old}, kind: notMoved, why: shortErr(err)}
	}
	text := fmt.Sprintf("The assistant's home is partway through its move to %s: %s. The assistant is paused until Nushi's next start finishes it.",
		s.shown(s.target), shortErr(err))
	return moveOutcome{home: homeIn{path: s.target, held: text}, kind: held, why: shortErr(err)}
}

// settle settles the chat after the start's move (out, m): the history
// opened on a moved home (its config names the work tree), the record
// checked, and the lines said.
func (s *Service) settle(ctx context.Context, out moveOutcome, m *mover) {
	moved := m != nil && m.ms.Moved != nil
	if moved && !s.held() {
		s.homeMu.Lock()
		if _, err := s.historyLocked(ctx); err != nil {
			slog.Warn("the assistant's history wasn't opened on its new place", "err", err)
		}
		s.homeMu.Unlock()
	}
	chat := s.current().Chat
	if chat == "" {
		chat, _, _ = s.chats.AssistantChat()
	}
	if chat != "" && !s.held() {
		s.rehome(chat)
	}
	if m == nil {
		return
	}
	note0 := m.ms.Note
	if moved && chat != "" {
		from, to := s.shown(m.ms.Moved.From), s.shown(m.ms.Moved.To)
		text := fmt.Sprintf("The assistant's home folder moved to %s, from %s. Its chat goes on in a fresh session there.", to, from)
		if linksTo(m.ms.Moved.From, m.ms.Moved.To) {
			text += " The old place now leads to the new one."
		}
		s.say(chat, text)
	}
	if moved {
		m.ms.Moved = nil
	}
	line, note := lineFor(out, m.home, m.nushiShown)
	switch {
	case note == "":
		m.ms.Note = ""
	case note != m.ms.Note && chat != "":
		s.say(chat, line)
		m.ms.Note = note
	}
	if moved || m.ms.Note != note0 {
		if err := m.save(); err != nil {
			slog.Warn("the home's move wasn't kept as settled", "err", err)
		}
	}
}

// say adds text to the chat as a notice of the home, unless the chat's
// last notice of the home says it already (a start that stopped before
// it kept the line as said).
func (s *Service) say(chat, text string) {
	last := ""
	if _, err := s.chats.Transcript(chat, "", func(it model.Item) bool {
		return it.Kind == model.Notice && it.Status == model.NoticeAssistantHome
	}, func(it model.Item) bool { last = it.Text; return false }); err == nil && last == text {
		return
	}
	if err := s.chats.AddNotice(chat, model.NoticeAssistantHome, text); err != nil {
		slog.Warn("the line about the assistant's home wasn't added", "err", err)
	}
}

// rehome moves chat's record to the home in effect when its folder isn't
// it, as a roll: chat/ written up to the last turn, AGENTS.md written
// with it, the pending roll done, then the record moved with no session
// (chats' Rehome), so the next prompt opens a fresh one there. In that
// order, so a crash in between does it all again at the next start.
func (s *Service) rehome(chat string) {
	rec, err := s.chats.Transcript(chat, "", func(model.Item) bool { return false }, func(model.Item) bool { return false })
	if err != nil {
		slog.Warn("the assistant's chat wasn't read", "err", err)
		return
	}
	home := s.homePath()
	if filepath.Clean(rec.Folder) == filepath.Clean(home) {
		return
	}
	s.work.add(func() { s.catchUp(chat, "", "", s.now()) })
	s.work.settle()
	s.homeMu.Lock()
	err = s.writeAgentsLocked()
	s.homeMu.Unlock()
	if err != nil {
		slog.Warn("the assistant's AGENTS.md wasn't written for its new place", "err", err)
	}
	if s.current().Chat == chat {
		if err := s.update(func(st *state) { rollDone(st, nil) }); err != nil {
			slog.Warn("the assistant's roll wasn't kept as done", "err", err)
		}
	}
	if err := s.chats.Rehome(chat, home); err != nil {
		slog.Warn("the assistant's chat didn't move to its home", "err", err)
		return
	}
	slog.Info("assistant chat moved to its home", "chat", chat, "from", rec.Folder, "to", home)
}

// takingUp says Turn on finds a home at its place that no history of
// Nushi's knows (one that outlived a removed data folder, or a
// reinstall): its files stay, and takeUp counts its day files as
// dreamed.
func (s *Service) takingUp() bool {
	if exists(s.path(storeDir)) {
		return false
	}
	home, err := s.homeFor()
	return err == nil && holdsHome(home)
}

// takeUp counts the taken-up home's day files as dreamed as they stand,
// so the first dream doesn't take in again what an earlier one did, and
// says so in chat.
func (s *Service) takeUp(chat string) {
	days, err := s.dreamDays(true)
	if err != nil {
		slog.Warn("the taken-up home's day files weren't read", "err", err)
	}
	if err := s.update(func(st *state) {
		for _, d := range days {
			if st.Dreamed == nil {
				st.Dreamed = map[string]int64{}
			}
			st.Dreamed[d.name] = d.to
		}
	}); err != nil {
		slog.Warn("the taken-up home's day files weren't kept as dreamed", "err", err)
	}
	s.say(chat, fmt.Sprintf("The assistant took up the home already at %s: its memory, notes and schedules stay, and the dream starts from what is said from now on.",
		s.shown(s.homePath())))
}

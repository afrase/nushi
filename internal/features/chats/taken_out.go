package chats

import (
	"slices"

	"github.com/afrase/nushi/internal/model"
)

// maxTakenOut is how many messages a chat's record keeps in TakenOut, the
// latest ones.
const maxTakenOut = 100

// takenOut is what only Nushi knows of the messages that a rewind takes out
// of the chat, for the undo that brings them back: their files, and who sent
// them. The agent's history hasn't that. was is the record's list so far, have
// what the chat showed, and items its transcript now, where a message that
// came back gets its own again.
func takenOut(was []model.TakenMessage, have []model.Item, e model.HistoryTold, items []model.Item) []model.TakenMessage {
	var out []model.TakenMessage
	for _, m := range was {
		i := slices.IndexFunc(items, func(it model.Item) bool { return it.ID == m.ID })
		if i < 0 {
			out = append(out, m)
			continue
		}
		items[i].Files, items[i].Steered, items[i].Scheduled = slices.Clone(m.Files), m.Steered, m.Scheduled
		if m.FromChat != (model.FromChat{}) {
			items[i].FromChat = &m.FromChat
		}
	}
	for _, it := range have {
		if it.Kind != model.UserMessage || !slices.Contains(e.Gone, it.ID) {
			continue
		}
		if len(it.Files) == 0 && !it.Steered && it.Scheduled == "" && it.FromChat == nil {
			continue
		}
		m := model.TakenMessage{ID: it.ID, Files: slices.Clone(it.Files), Steered: it.Steered, Scheduled: it.Scheduled}
		if it.FromChat != nil {
			m.FromChat = *it.FromChat
		}
		out = append(out, m)
	}
	return out[max(0, len(out)-maxTakenOut):]
}

// adoptTakenOut is the list for a new chat made from the one that has it, with
// uploads of its own (adoptUploads).
func (s *Service) adoptTakenOut(chatID string, taken []model.TakenMessage) []model.TakenMessage {
	taken = slices.Clone(taken)
	items := make([]model.Item, len(taken))
	for i, m := range taken {
		items[i].Files = m.Files
	}
	s.adoptUploads(chatID, items)
	for i, it := range items {
		taken[i].Files = it.Files
	}
	return taken
}

//go:build unix

package deshi

import (
	"context"
	"errors"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// errPoint is why a chat doesn't go back to an item: another program has
// just taken it back, or its step isn't done.
var errPoint = errors.New("the chat can't go back there any more. It is shown as it is now")

// rewound shows the line of a rewind, which a rewind to it undoes. A turn
// that was open there is over, and nothing says how.
func (v *view) rewound(n int64, b harness.Rewound) {
	v.waited(false)
	v.lines = nil // the history keeps the last options, also of a turn that was taken back
	if !v.over {
		v.over, v.how, v.why = true, "", nil
	}
	text := "Rewound. Files are not changed back"
	if b.Undo {
		text = "Rewind undone"
	}
	id := v.id("w", n)
	v.at[id] = n
	v.tell(model.NoticeTold{Item: model.Item{ID: id, Kind: model.Notice, Status: model.NoticeRewound, Text: text, Rewindable: true, Unfinished: v.unfinished()}})
}

// unfinished says that the last turn isn't done: it failed, or a rewind went
// back into it.
func (v *view) unfinished() bool {
	switch v.how {
	case "", "failed", "interrupted":
		return v.turn != 0 // else none began
	default:
		return false
	}
}

// Rewind goes back in session id to just before the message that item shows,
// or to just after the step of the agent's that it is of, and undoes the
// rewind if it shows one (chats' Rewinder). The chat is told its history
// before Rewind returns.
func (a *Agent) Rewind(ctx context.Context, id acp.SessionID, item string) error {
	s, err := a.session(id)
	if err != nil {
		return err
	}
	return said(s.rewind(ctx, item))
}

func (s *session) rewind(ctx context.Context, item string) error {
	s.turns.Lock() // a Stop may still be ending what ran
	defer s.turns.Unlock()
	s.show.Lock() // what comes of it is shown below, once
	defer s.show.Unlock()
	at, ok := s.view.at[item]
	err := harness.ErrPoint
	if ok {
		_, err = s.chat.Rewind(ctx, at)
	}
	switch {
	case errors.Is(err, harness.ErrPoint):
		err = errPoint
	case err != nil:
		return err
	}
	return errors.Join(err, s.history(context.WithoutCancel(ctx)))
}

// gone gives the items that the chat had and that aren't in its history, have,
// any more. The whole log, to event last, has them.
func (s *session) gone(ctx context.Context, have []model.Item, last int64) ([]string, error) {
	stands := map[string]bool{}
	for _, it := range have {
		stands[it.ID] = true
	}
	var ids []string
	v := newView(func(e model.AgentEvent) {
		id := ""
		switch e := e.(type) { //nolint:gochecksumtype // the others are no items
		case model.MessagePiece:
			id = e.ID
		case model.CallChanged:
			id = e.Item.ID
		case model.NoticeTold:
			id = e.Item.ID
		case model.PlanSet: // also of one that only changed an item: that id is nobody's
			id = e.ID
		}
		if id != "" && !stands[id] {
			stands[id] = true // once
			ids = append(ids, id)
		}
	})
	for e, err := range s.chat.Events(ctx, 1) {
		if err != nil {
			return nil, err
		}
		if e.N > 0 {
			v.take(e)
		}
		if e.N >= last {
			break
		}
	}
	return ids, nil
}

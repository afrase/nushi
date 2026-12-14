package api

import (
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// fakeNotes are AssistantNotes that record the limits they are asked for.
type fakeNotes struct {
	notes  model.Notes
	err    error
	limits []int
}

func (f *fakeNotes) Notes(limit int) (model.Notes, error) {
	f.limits = append(f.limits, limit)
	return f.notes, f.err
}

// ListAssistantNotes answers the notes as the service lists them, with
// the limit asked for; a service's error refuses the call, and a daemon
// without the service answers Unimplemented.
func TestListAssistantNotes(t *testing.T) {
	at := time.Date(2026, 12, 14, 8, 30, 0, 0, time.UTC)
	n := &fakeNotes{notes: model.Notes{Total: 3, List: []model.Note{
		{Path: "notes/seed-order.md", Title: "Seed order", Changed: at},
		{Path: "notes/beds.html", Changed: at.Add(-time.Hour)},
	}}}
	s := &server{Services{AssistantNotes: n}}
	ctx := t.Context()
	got, err := s.ListAssistantNotes(ctx, connect.NewRequest(&nushiv1.ListAssistantNotesRequest{Limit: 6}))
	if err != nil {
		t.Fatal(err)
	}
	m := got.Msg
	if m.GetTotal() != 3 || len(m.GetNotes()) != 2 || len(n.limits) != 1 || n.limits[0] != 6 {
		t.Fatalf("got %v, asked %v", m, n.limits)
	}
	first := m.GetNotes()[0]
	if first.GetPath() != "notes/seed-order.md" || first.GetTitle() != "Seed order" || first.GetChanged() != at.UnixMilli() {
		t.Errorf("first: %v", first)
	}

	n.err = errors.New("the home can't be read")
	if _, err := s.ListAssistantNotes(ctx, connect.NewRequest(&nushiv1.ListAssistantNotesRequest{})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("a service's error: %v, want FailedPrecondition", err)
	}

	none := &server{Services{Assistant: &fakeAssistant{}}}
	if _, err := none.ListAssistantNotes(ctx, connect.NewRequest(&nushiv1.ListAssistantNotesRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("without the service: %v, want Unimplemented", err)
	}
}

// A paired device is refused the notes before the service is asked: the
// phone has no Notes.
func TestListAssistantNotesFromADevice(t *testing.T) {
	n := &fakeNotes{}
	c := asDevice(t, ForDevices(Services{Assistant: &fakeAssistant{}, AssistantNotes: n}), "d2")
	_, err := c.ListAssistantNotes(t.Context(), connect.NewRequest(&nushiv1.ListAssistantNotesRequest{}))
	if connect.CodeOf(err) != connect.CodePermissionDenied || len(n.limits) != 0 {
		t.Errorf("from a device: %v, asked %v", err, n.limits)
	}
}

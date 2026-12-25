package deshi

import (
	"context"
	"errors"

	"github.com/afrase/nushi/internal/model"
)

// Host stands for the library, which doesn't build on Windows.
type Host struct{}

// Ready says why no chat can start.
func (*Host) Ready() error { return errors.New("Runs on macOS and Linux only so far") }

// UseNushi does nothing, as no chat starts.
func (*Host) UseNushi(Tools, Wishes) {}

// LookUp does nothing for the same reason.
func (*Host) LookUp() {}

// Prompts are nothing, too.
func (*Host) Prompts() (deshis, nushis string) { return "", "" }

// Its connections can't be used either.

func (h *Host) Connections() ([]model.Connection, error) { return nil, h.Ready() }

func (h *Host) SaveConnection(model.Connection, []byte, bool) (model.Connection, error) {
	return model.Connection{}, h.Ready()
}

func (h *Host) DeleteConnection(string) error { return h.Ready() }

func (h *Host) TestConnection(context.Context, string) (model.ConnectionTest, error) {
	return model.ConnectionTest{}, h.Ready()
}

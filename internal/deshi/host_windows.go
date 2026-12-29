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

// Close has nothing to end.
func (*Host) Close() {}

// UseTrust and TrustsFolder have nothing to ask or to allow.
func (*Host) UseTrust(Truster) {}

func (*Host) TrustsFolder(string) bool { return true }

// Runs is nothing, as no server is started.
func (Trust) Runs(string) ([]model.FolderRun, string, error) { return nil, "", nil }

func (Trust) Key(string) string { return "" }

// LookUp does nothing for the same reason.
func (*Host) LookUp() {}

// The shared catalog is part of the same Unix-only library.
func (*Host) RefreshPrices(context.Context) {}

func (*Host) Estimate(string, int64, int64, int64, int64) (float64, bool) { return 0, false }

// SkillsChanged has no chat to tell.
func (*Host) SkillsChanged() {}

// Prompts are nothing, too.
func (*Host) Prompts() (deshis, nushis string) { return "", "" }

// Its connections can't be used either.

func (h *Host) Connections() ([]model.Connection, error) { return nil, h.Ready() }

func (h *Host) SaveConnection(model.Connection, []byte, bool) (model.Connection, error) {
	return model.Connection{}, h.Ready()
}

func (h *Host) DeleteConnection(string) error { return h.Ready() }

func (h *Host) SignInChatGPT(context.Context, string) (model.Connection, string, error) {
	return model.Connection{}, "", h.Ready()
}

func (h *Host) SignOutChatGPT(context.Context, string) error { return h.Ready() }

func (h *Host) TestConnection(context.Context, string) (model.ConnectionTest, error) {
	return model.ConnectionTest{}, h.Ready()
}

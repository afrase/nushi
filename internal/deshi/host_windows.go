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

// RefreshPrices does nothing without the Unix-only catalog.
func (*Host) RefreshPrices(context.Context) {}

func (*Host) Estimate(string, int64, int64, int64, int64) (float64, bool) { return 0, false }

// Complete has no model to ask.
func (h *Host) Complete(context.Context, string, string, string) (string, error) {
	return "", h.Ready()
}

// SavedModels are of an agent that doesn't run here.
func (*Host) SavedModels() (model.SavedModels, error) { return model.SavedModels{}, nil }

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

// PreviewGlobals has no Deshi library to read from.
func (h *Host) PreviewGlobals() ([]string, string, string) { return nil, "", h.Ready().Error() }

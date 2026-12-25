package deshi

import "github.com/afrase/nushi/internal/model"

// Truster is Nushi's trust card, as the Host asks it (trust.Service).
type Truster interface {
	// Check returns what folder has agent run that nobody trusted, and the
	// key that Trust remembers it under.
	Check(agent, folder string) ([]model.FolderRun, string, error)
	Trust(agent, folder, key string) error
}

// Trust is deshi's side of the trust card (ADR 0023): the servers in a
// project's .mcp.json. Its AGENTS.md goes to the model, as every agent's does.
type Trust struct{ Host *Host }

// Trusted is false: deshi keeps no trust of its own, so a folder is trusted
// by its card alone.
func (Trust) Trusted(string, []string) (bool, error) { return false, nil }

// HoldsBack says that a chat in a folder nobody trusted starts all the same,
// without what the card shows (Host.projectServers), so it needs nobody to
// ask first.
func (Trust) HoldsBack() bool { return true }

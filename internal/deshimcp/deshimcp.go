// Package deshimcp shows and changes the MCP servers deshi uses, through the
// library that runs its chats in the daemon (internal/deshi's Host; ADR 0173):
// yours, in mcp.json in deshi's folder, and a project's, in the nearest
// .mcp.json from the chat's folder up to the top of its repository. Of two with
// one name the project's counts.
//
// A project's servers are used only once its trust card was accepted
// (deshi.Trust). The switch of yours is "enabled" in your file; that of a
// project's is your own choice for the project, in your file too, so the
// shared one never changes for it. Open chats use a change from their next
// message on.
//
// The library doesn't build on Windows, where every call says so.
package deshimcp

import (
	"context"

	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/model"
)

// Deshi is deshi's MCP config.
type Deshi struct {
	Host *deshi.Host
	// Open shows the user a sign-in page, in the browser.
	Open func(ctx context.Context, page string) error
}

// Shape is yours and the project's, each with a switch (mcp.Config).
func (Deshi) Shape() model.MCPShape {
	return model.MCPShape{Scopes: []string{"user", "project"}, Switch: true, UserSwitch: model.SwitchEverywhere}
}

// ChecksInFolder is false: a check runs your programs in an empty folder and a
// project's only once it is trusted, so it needs no gate of its own.
func (Deshi) ChecksInFolder() bool { return false }

// ChecksByScope is true: a check says whose each server is.
func (Deshi) ChecksByScope() bool { return true }

// ChatsFollow is true: open chats read the files again with each message.
func (Deshi) ChatsFollow() bool { return true }

// Project is folder: no chat has to be told of a change.
func (Deshi) Project(folder string) string { return folder }

// NameError is nil for every name: the library says itself, when a server is
// saved, what a name may be, and one with a bad name can still be removed.
func (Deshi) NameError(string) error { return nil }

// TrustsFolder says whether the project's servers in folder are used: they
// were trusted as they are, or there are none.
func (d Deshi) TrustsFolder(folder string) bool { return d.Host.TrustsFolder(folder) }

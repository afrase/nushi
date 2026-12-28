//go:build unix

package deshi

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/browser"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/plaintext"
)

// This file is all that Nushi's side of Deshi knows of ChatGPT: a connection that uses
// the ChatGPT plan of the user in place of a key. The library signs in and has the
// tokens. No token ever comes here.

// SignInChatGPT has the user sign in to ChatGPT in their browser, for a connection that
// is made if there is none of that name. It waits until the browser is done, ctx ends
// it. The connection then says who is signed in, and problem what is wrong with that
// all the same, if anything.
func (h *Host) SignInChatGPT(ctx context.Context, name string) (c model.Connection, problem string, err error) {
	lib, err := h.harness()
	if err != nil {
		return model.Connection{}, "", err
	}
	open := h.openPage
	if open == nil {
		open = browser.Open
	}
	problem, err = signedIn(lib.SignInChatGPT(ctx, name, func(address string) error { return open(ctx, address) }))
	switch {
	case err != nil && ctx.Err() != nil:
		return model.Connection{}, "", ctx.Err()
	case err != nil:
		return model.Connection{}, "", errors.New(sentence(plaintext.Line(err.Error(), maxWords)))
	}
	defer h.relist()
	all, err := lib.Connections()
	i := slices.IndexFunc(all, func(o harness.Connection) bool { return o.Name == name })
	if i < 0 {
		return model.Connection{}, "", errors.Join(errors.New("This connection is gone"), err)
	}
	return shown(lib, all[i]), problem, nil // err is another one's
}

// signedIn tells a sign-in that left a connection from one that did nothing.
func signedIn(err error) (problem string, failed error) {
	switch {
	case errors.Is(err, harness.ErrNotKept):
		return "You are signed in, but only until Nushi's daemon stops: the system's key store didn't take the sign-in.", nil
	case errors.Is(err, harness.ErrChatGPTNoPlan):
		return "", nil // the connection says so itself
	}
	return "", err
}

// SignOutChatGPT ends the sign-in of a connection, at OpenAI too. The connection stays.
func (h *Host) SignOutChatGPT(ctx context.Context, name string) error {
	lib, err := h.harness()
	if err != nil {
		return err
	}
	end := h.change(name)
	defer end()
	defer h.relist()
	if err := lib.SignOutChatGPT(ctx, name); err != nil {
		return errors.New(sentence(plaintext.Line(err.Error(), maxWords)))
	}
	return nil
}

// onPlan is who is signed in for a connection, nil for one with a key.
func onPlan(lib *harness.Harness, c harness.Connection) *model.ChatGPT {
	if c.Account != harness.AccountChatGPT {
		return nil
	}
	now, err := lib.ChatGPT(c.Name)
	if err != nil {
		slog.Warn("who is signed in to ChatGPT can't be read", "agent", "deshi", "connection", c.Name, "err", err)
	}
	return &model.ChatGPT{SignedIn: now.SignedIn, Email: now.Email, NoPlan: now.NoPlan, UsagePage: harness.ChatGPTUsage}
}

// manageUsage opens the page where the user sees and limits what Deshi takes of the
// plan. OpenAI wants it wherever a plan is used, and says how to name it.
func manageUsage() model.Option { return model.ToPage("Manage usage", harness.ChatGPTUsage) }

// planNote is what the menu of models says while the chat is on a plan.
func planNote(c harness.Connection) model.OptionNote {
	if c.Account != harness.AccountChatGPT {
		return model.OptionNote{}
	}
	return model.OptionNote{Text: "Using ChatGPT plan", Page: manageUsage()}
}

// atPlanLimit says that the plan has no more for now. The library gives an Error no
// field for it, only this page in its words.
func atPlanLimit(e *harness.Error) bool {
	return e != nil && e.Kind == harness.KindNoMoney && strings.Contains(e.Message, harness.ChatGPTUsage)
}

// ofConnection is where the library's words name the connection, which the row or the
// chat that shows them does already.
var ofConnection = regexp.MustCompile(` (?:of|for) the connection "[^"]*"`)

// planWords are the library's own for a failure over a plan or its sign-in, which say
// all there is, "" for any other. Those for a key would be wrong before them.
func planWords(e *harness.Error) string {
	switch e.Kind {
	case harness.KindNoKey, harness.KindKeyRefused, harness.KindNotAllowed, harness.KindNoMoney:
	default:
		return ""
	}
	if !strings.Contains(e.Message, "ChatGPT") {
		return ""
	}
	words := strings.TrimSuffix(e.Message, ". See "+harness.ChatGPTUsage) // it has a button
	return plaintext.Line(ofConnection.ReplaceAllString(words, ""), maxWords)
}

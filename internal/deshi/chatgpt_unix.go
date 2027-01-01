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

const planLimitCode = "subscription_sharing_usage_limit_exceeded"

// atPlanLimit uses OpenAI's code for both HTTP and streamed failures. Keep
// the usage link as a fallback for records without a code.
func atPlanLimit(e *harness.Error) bool {
	if e == nil || e.Kind != harness.KindNoMoney {
		return false
	}
	return e.Code == planLimitCode || e.Code == "" && strings.HasSuffix(e.Message, ". See "+harness.ChatGPTUsage)
}

// limitWords keeps OpenAI's explanation when there is one. Deshi v0.4.3
// substituted its own message for every such refusal, even in the saved log.
func limitWords(e *harness.Error) string {
	const report = "ChatGPT reported a usage limit for Deshi"
	words := strings.TrimSuffix(e.Message, " See "+harness.ChatGPTUsage)
	words = strings.TrimSpace(plaintext.Line(words, maxWords))
	switch strings.TrimSuffix(words, ".") {
	case "", report, planLimitCode, "your ChatGPT plan's limit is reached",
		"your ChatGPT plan's limit is reached, or the one that you set for Deshi":
		if e.RetryAfter <= 0 {
			return report + ". Check your plan and app limits."
		}
		words = report
	default:
		if !strings.HasPrefix(words, report) {
			words = report + ": " + words
		}
	}
	// A saved notice can outlive the wait. This isn't a countdown or a reset time.
	if e.RetryAfter > 0 {
		words = strings.TrimSuffix(words, ".") + ". OpenAI suggested waiting " + e.RetryAfter.String() + " before retrying."
	}
	return words
}

// ofConnection is where the library's words name the connection, which the row or the
// chat that shows them does already.
var ofConnection = regexp.MustCompile(` (?:of|for) the connection "[^"]*"`)

// planWords are the library's own for a failure over a plan or its sign-in, which say
// all there is, "" for any other. Those for a key would be wrong before them.
func planWords(e *harness.Error) string {
	if atPlanLimit(e) {
		return limitWords(e)
	}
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

package chats

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// agy 1.5.25 signed out offers its four methods, none with _meta: Nushi
// offers its two browser logins alone, never its API key's or Agent
// Platform's, which would sign in only the process asked.
func TestAntigravityWantsItsBrowserLogins(t *testing.T) {
	f := newSignInFake()
	testcheck.NoErr(t, json.Unmarshal([]byte(`[
		{"id":"oauth-personal","name":"Log in with Google","description":"Log in with your Google account"},
		{"id":"oauth-business","name":"Log in with Gemini Enterprise","description":"Log in with your Gemini Enterprise account"},
		{"id":"gemini-api-key","name":"Gemini API key","description":"Use an API key with Gemini Developer API"},
		{"id":"agent-platform","name":"Gemini Enterprise Agent Platform","description":"Use Gemini Enterprise Agent Platform (formerly Vertex AI) with Application Default Credentials"}
	]`), &f.methods))
	svc := newService(t, []Kind{f.kindFor(antigravity.NoSignIn...)}, Options{})
	_, err := svc.Start(t.Context(), "", t.TempDir(), false)
	in, ok := errors.AsType[*SignInError](err)
	if !ok {
		t.Fatalf("Start = %v", err)
	}
	want := []model.Option{
		{ID: "oauth-personal", Name: "Log in with Google", Description: "Log in with your Google account"},
		{ID: "oauth-business", Name: "Log in with Gemini Enterprise", Description: "Log in with your Gemini Enterprise account"},
	}
	if !slices.Equal(in.Methods, want) {
		t.Errorf("methods %+v, want %+v", in.Methods, want)
	}
}

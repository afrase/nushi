package e2e

import (
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// agyLogins says in carries agy's two browser logins alone: never its
// API key's or Agent Platform's, which would sign in only Nushi's own
// process.
func agyLogins(in *nushiv1.AgentSignIn) bool {
	return in != nil && in.Agent == "agysignin" && len(in.Methods) == 2 &&
		in.Methods[0].Id == "oauth-personal" && in.Methods[1].Id == "oauth-business"
}

// A signed-out agy (every session request, session/list too, is
// Authentication required): a new chat, the Sessions list and a reopen
// after a restart each say how to sign in; once signed in through its
// browser login, the chat starts, and reopens after the restart.
func TestAnAntigravitySignedOut(t *testing.T) {
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	a := open(t, d)
	folder := t.TempDir()
	_, err := a.c.StartChat(t.Context(), connect.NewRequest(&nushiv1.StartChatRequest{Agent: "agysignin", Folder: folder}))
	if ce, in := signInErr(t, err); ce.Code() != connect.CodeFailedPrecondition || !agyLogins(in) {
		t.Fatalf("StartChat: %v, sign-in %v", ce, in)
	}
	_, err = a.c.ListAgentSessions(t.Context(), connect.NewRequest(&nushiv1.ListAgentSessionsRequest{Agent: "agysignin"}))
	if ce, in := signInErr(t, err); ce == nil || ce.Code() != connect.CodeFailedPrecondition || !agyLogins(in) {
		t.Fatalf("ListAgentSessions: %v, sign-in %v", err, in)
	}

	for _, m := range []string{"gemini-api-key", "agent-platform"} {
		if _, err := a.c.SignInAgent(t.Context(), connect.NewRequest(&nushiv1.SignInAgentRequest{Agent: "agysignin", MethodId: m})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("SignInAgent with %s: %v", m, err)
		}
	}
	d.agyIn.Finish <- nil
	must(a.c.SignInAgent(t.Context(), connect.NewRequest(&nushiv1.SignInAgentRequest{Agent: "agysignin", MethodId: "oauth-personal"})))
	if m := <-d.agyIn.Begun; m != "oauth-personal" {
		t.Errorf("signed in with %q", m)
	}
	id := a.start(&nushiv1.StartChatRequest{Agent: "agysignin", Folder: folder})
	a.say(id, "one")
	if got := must(a.c.ListAgentSessions(t.Context(), connect.NewRequest(&nushiv1.ListAgentSessionsRequest{Agent: "agysignin"}))); !got.CanList {
		t.Errorf("signed in, the list: %v", got)
	}

	d.agyIn.SignOut()
	a = d.reopen(t)
	until(t, "the reopen to fail", func() bool { return a.get(id).Status.ReopenFailed })
	items := a.get(id).Items
	if o := items[len(items)-1].Options; len(o) != 2 || o[0].Id != "oauth-personal" || o[1].Id != "oauth-business" {
		t.Fatalf("notice %v", items[len(items)-1])
	}
	d.agyIn.Finish <- nil
	must(a.c.SignInAgent(t.Context(), connect.NewRequest(&nushiv1.SignInAgentRequest{Agent: "agysignin", MethodId: "oauth-business"})))
	must(a.c.ReopenChat(t.Context(), connect.NewRequest(&nushiv1.ReopenChatRequest{ChatId: id})))
	a.say(id, "two")
	if items := a.get(id).Items; items[len(items)-1].Text != "You said: two" {
		t.Errorf("last item %v", items[len(items)-1])
	}
}

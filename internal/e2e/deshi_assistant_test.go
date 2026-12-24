//go:build unix

package e2e

import (
	"strings"
	"testing"

	"github.com/afrase/deshi/fake"
)

// A refused key says nothing against the assistant's session: the chat keeps
// it, with all that was said, and the message isn't sent again by itself.
func TestTheAssistantKeepsDeshisSessionWithARefusedKey(t *testing.T) {
	refusal := fake.HTTPError{Status: 401, Body: `{"type":"error","error":{"type":"authentication_error","message":"no such key"}}`}
	b := newBakery(t, fake.Reply{fake.Text("Kneaded.")}, refusal, refusal, // twice: the key goes as a bearer token too
		fake.Reply{fake.Text("Baked.")})
	as := turnOnIn(t, b.d, "deshi")
	as.a.say(as.chat, "Knead it")
	session := as.session()
	as.a.say(as.chat, "Bake it")
	if last := b.find(as.chat, "The turn failed"); !strings.Contains(last.Text, "refused the key") {
		t.Errorf("the failure is %v", last)
	}
	as.a.say(as.chat, "Try now")
	if sent := b.model(); !strings.Contains(sent, "Knead it") || strings.Count(sent, "Bake it") != 1 {
		t.Errorf("the model got %s", sent)
	}
	if got := as.session(); got != session || len(as.earlier()) != 0 {
		t.Errorf("the session is %s, was %s, earlier %v", got, session, as.earlier())
	}
}

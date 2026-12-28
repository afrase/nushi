package otherchats

import (
	"fmt"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/plaintext"
)

// The bounds of a refusal's list of models or efforts, and of each of the
// agent's words in it, in bytes.
const (
	maxOffered = 40
	maxOffer   = 120
	maxRefusal = 200
)

// pickRefusedError is a chat not started because its agent (its title) can't
// go on the model or effort asked for: the calling agent sees which it
// offers, the log only that it was refused (tools.Logged), as those are
// the agent's words.
type pickRefusedError struct {
	agent string
	*model.PickError
}

func (pickRefusedError) Logged() string {
	return "the new chat's agent can't start on the model or effort asked for"
}

func (e pickRefusedError) Error() string { return "No chat was started: " + e.words() }

// words is why, for a chat that isn't being started too (chats_update).
func (e pickRefusedError) words() string {
	what, whose := "model", e.agent
	if e.Effort {
		what = "effort"
		if on := plaintext.Line(e.Model, maxOffer); on != "" {
			whose += " on " + on
		}
	}
	var said string
	switch e.Why {
	case model.PickNoOption:
		return fmt.Sprintf("%s offers no choice of %s. Leave %[2]s out.", whose, what)
	case model.PickNeeded:
		said = fmt.Sprintf("no model is picked for %s. Name one as model.", e.agent)
		if len(e.Offered) == 0 { // its servers were never asked
			return fmt.Sprintf("no model is picked for %s, and it knows of none. Ask the user to pick one in a chat with it.", e.agent)
		}
	case model.PickNotOffered:
		said = fmt.Sprintf("%s doesn't offer that %s.", whose, what)
	case model.PickAmbiguous:
		return fmt.Sprintf("%s has more than one %s of that name. Use one of these ids: %s.", whose, what, offered(e.Offered))
	case model.PickRefused:
		said = fmt.Sprintf("%s didn't go on that %s", whose, what)
		if e.Err != nil {
			said += " (" + plaintext.Line(strings.Join(strings.Fields(e.Err.Error()), " "), maxRefusal) + ")"
		}
		said += "."
	}
	said = fmt.Sprintf("%s It offers: %s.", said, offered(e.Offered))
	if !e.Effort && len(e.Offered) > maxOffered {
		said += " " + agentsTool + " has them all."
	}
	return said
}

// offered lists values by id, each with the name the agent shows it under
// where that says more; the first maxOffered of them.
func offered(values []model.ConfigValue) string {
	var out []string
	for i, v := range values {
		if i == maxOffered {
			out = append(out, fmt.Sprintf("and %d more", len(values)-i))
			break
		}
		id, name := plaintext.Line(v.Value, maxOffer), plaintext.Line(v.Name, maxOffer)
		if name != "" && !strings.EqualFold(name, id) {
			id += " (" + name + ")"
		}
		out = append(out, id)
	}
	return strings.Join(out, "; ")
}

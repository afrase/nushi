//go:build unix

package deshi

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/plaintext"
)

// shortly is why a request to the model is tried again, for the mark that
// counts down to it ("Overloaded, trying again in 8 s").
func shortly(kind harness.ErrorKind) string {
	switch kind {
	case harness.KindRateLimit:
		return "Too many requests"
	case harness.KindOverloaded:
		return "Overloaded"
	case harness.KindServerError:
		return "The server failed"
	case harness.KindBroken:
		return "The connection broke"
	case harness.KindUnreachable:
		return "No connection to the server"
	case harness.KindRefused:
		return "The server refused the request"
	case harness.KindNotFound:
		return "The server has no such model or address"
	case harness.KindTooBig:
		return "The chat was too long for the model"
	case harness.KindNoSummary:
		return "The model wrote no summary"
	default:
		return "The request failed"
	}
}

// failures say why a turn failed; the server's own words follow where they
// can help.
var failures = map[harness.ErrorKind]string{
	harness.KindNoKey:       "the connection has no key",
	harness.KindKeyStore:    "the system's key store didn't give the key",
	harness.KindKeyRefused:  "the server refused the key",
	harness.KindNoMoney:     "the account's credit or its spending limit is used up",
	harness.KindNotAllowed:  "the key may not do this",
	harness.KindNotFound:    "the server has no such model or address",
	harness.KindTooBig:      "the chat is too long for the model",
	harness.KindRefused:     "the server found something wrong in the request",
	harness.KindRateLimit:   "too many requests for now",
	harness.KindOverloaded:  "the server is overloaded",
	harness.KindServerError: "the server failed",
	harness.KindBroken:      "the connection broke in the middle of a reply",
	harness.KindUnreachable: "the server can't be reached",
	harness.KindCertificate: "the server's certificate is bad",
	harness.KindNoSummary:   "the model wrote no summary",
	harness.KindNoAnswer:    "the model wrote no answer",
	harness.KindInterrupted: "the turn ended before the reply did",
	harness.KindNotWritten:  "the chat couldn't be written to the disk",
	harness.KindInternal:    "Deshi had a fault of its own",
}

// atConnection says that a failure is mended where the connection is set up:
// it is over the key, the address or the API.
func atConnection(e *harness.Error) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case harness.KindNoKey, harness.KindKeyStore, harness.KindKeyRefused, harness.KindNotAllowed, harness.KindNotFound,
		harness.KindUnreachable, harness.KindCertificate:
		return true
	default:
		return refusedAPI(e)
	}
}

// apiNames are the APIs as the user reads them.
var apiNames = map[harness.API]string{harness.APIResponses: "Responses", harness.APIMessages: "Messages", harness.APIChat: "Chat Completions"}

func apiName(name string) string { return cmp.Or(apiNames[harness.API(name)], name) }

// refusals are how the library ends the server's words when no API is left to ask
// the model over: it names those that were tried, or the one that the user chose.
// An Error has no field for it.
var refusals = regexp.MustCompile(` ?\((?:it was asked over ([a-z, ]+), and the API can be chosen for the model or the connection|the API ([a-z]+) is chosen for it)\)$`)

func refusedAPI(e *harness.Error) bool { return refusals.MatchString(e.Message) }

// aboutAPI takes that end off the words of a server, and says it as Nushi does.
func aboutAPI(message string) (said, hint string) {
	m := refusals.FindStringSubmatch(message)
	if m == nil {
		return message, ""
	}
	said = strings.TrimSuffix(message, m[0])
	if m[2] != "" {
		return said, "You chose " + apiName(m[2]) + " for it. Choose another API or Automatic under Model providers."
	}
	tried := strings.Split(m[1], ", ")
	for i, name := range tried {
		tried[i] = apiName(name)
	}
	all := tried[len(tried)-1]
	if first := tried[:len(tried)-1]; len(first) > 0 {
		all = strings.Join(first, ", ") + " and " + all
	}
	return said, "Tried " + all + ". If you know which API the server has for this model, choose it under Model providers."
}

// mendedAt leads to where the user mends a failure, if anywhere.
func mendedAt(e *harness.Error) []model.Option {
	switch {
	case atPlanLimit(e):
		return []model.Option{manageUsage()}
	case atConnection(e):
		return model.ToConnections()
	}
	return nil
}

// mendableError is such a failure as a chat reads one (chats.Mendable).
type mendableError struct {
	error
	at []model.Option
}

func (e mendableError) MendedAt() []model.Option { return e.at }

func (e mendableError) Unwrap() error { return e.error }

// mendable is err, which says e, with where e is mended.
func mendable(err error, e *harness.Error) error {
	if at := mendedAt(e); at != nil {
		return mendableError{err, at}
	}
	return err
}

// messageError is why a message is refused for what is in it (chats.AtMessage).
type messageError struct{ error }

func (messageError) AtMessage() {}

func (e messageError) Unwrap() error { return e.error }

// maxWords is how much of a server's words is shown.
const maxWords = 500

// failure is e in plain words. The library has taken the key out of the
// server's.
func failure(e *harness.Error) string {
	if e == nil {
		return "Deshi gave no reason"
	}
	if words := planWords(e); words != "" {
		return words
	}
	words := cmp.Or(failures[e.Kind], string(e.Kind))
	if e.Kind == harness.KindNoKey { // the library's own words, which name the connection or the variable
		return cmp.Or(plaintext.Line(e.Message, maxWords), words)
	}
	message, hint := aboutAPI(e.Message)
	words = withDetail(words, message)
	if hint != "" {
		words = strings.TrimSuffix(words, ".") + ". " + hint
	}
	return words
}

// withDetail appends the cleaned, shortened message unless it is empty.
func withDetail(words, message string) string {
	if said := plaintext.Line(message, maxWords); said != "" {
		return words + ": " + said
	}
	return words
}

// notRefreshed is the fallback message when a provider check returns KindBroken.
const notRefreshed = "Couldn't refresh the model list"

// checkFailure explains why a provider check failed. Deshi can return
// KindBroken for an incomplete list even when the network works.
func checkFailure(e *harness.Error) string {
	if e.Kind == harness.KindBroken {
		return withDetail(notRefreshed, e.Message)
	}
	return sentence(failure(e))
}

// failed is a turn's failure as a chat reads one (chats.ErrorWords and
// failedUsage): its words, and the tokens the turn used all the same.
func failed(words string, u harness.Usage) error {
	data, err := json.Marshal(struct {
		Message string     `json:"message"`
		Usage   *acp.Usage `json:"usage"`
	}{words, usage(u)})
	if err != nil {
		return errors.New(words)
	}
	return &acp.Error{Code: acp.ErrorCodeInternalError, Message: words, Data: data}
}

// usage is the tokens of a turn as a prompt's answer has them.
func usage(u harness.Usage) *acp.Usage {
	count := func(n int64) uint64 { return uint64(max(n, 0)) }
	read, write, thought := count(u.CacheRead), count(u.CacheWrite), count(u.Thinking)
	in, out := count(u.Input), count(u.Output)
	return &acp.Usage{InputTokens: in, OutputTokens: out, TotalTokens: in + out + read + write,
		CachedReadTokens: &read, CachedWriteTokens: &write, ThoughtTokens: &thought}
}

// add is a turn's tokens with one more request's.
func add(sum harness.Usage, u *harness.Usage) harness.Usage {
	if u != nil {
		sum.Input += u.Input
		sum.CacheRead += u.CacheRead
		sum.CacheWrite += u.CacheWrite
		sum.Output += u.Output
		sum.Thinking += u.Thinking
	}
	return sum
}

// InUseError means that another program works in the chat now. Nothing was
// sent: the message can go once that one is done.
type InUseError struct{ busy *harness.BusyError }

func (e *InUseError) Error() string { return e.busy.Error() }

func (e *InUseError) Unwrap() error { return e.busy }

// InUse is the program that works in the chat, and, if it only left a
// command running there, the start of that.
func (e *InUseError) InUse() (program, command string) {
	return cmp.Or(e.busy.Program, "another program"), e.busy.Command
}

// unsentError is why a message never got into the chat (chats.Unsent).
type unsentError struct{ error }

func (unsentError) Unsent() {}

func (e unsentError) Unwrap() error { return e.error }

// tooLongError is the failure of a turn whose chat may be too long for the
// model (chats' TooLong).
type tooLongError struct{ error }

func (tooLongError) TooLong() {}

func (e tooLongError) Unwrap() error { return e.error }

// said is an error of the library as Nushi's chats read one.
func said(err error) error {
	if b, ok := errors.AsType[*harness.BusyError](err); ok {
		return &InUseError{b}
	}
	if e, ok := errors.AsType[*harness.Error](err); ok {
		err = mendable(errors.New(failure(e)), e)
	}
	return err
}

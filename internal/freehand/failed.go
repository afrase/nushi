package freehand

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/secrets"
)

// failedMax bounds the reason of a failed turn, a service's own words.
const failedMax = 2000

// whyFailed is a prompt's err with Freehand's reason for it: ACP is told
// only "The Freehand turn failed or reached a usage limit.", while the
// session's .state/meta.json has the words Freehand's own screens show
// ("… answered HTTP 400: …"). Only when the turn wrote that file (before
// is what it held before the prompt): an earlier turn's reason stays there
// until the next one ends.
func (b *bridge) whyFailed(sid string, before []byte, err error) error {
	e, ok := errors.AsType[*acp.Error](err)
	if !ok || e.Code != acp.ErrorCodeInternalError {
		return err
	}
	now := b.readMeta(sid)
	var meta struct {
		Status string `json:"status"`
		Why    string `json:"finish_summary"`
	}
	if bytes.Equal(now, before) || json.Unmarshal(now, &meta) != nil {
		return err
	}
	switch meta.Status {
	case "error", "stopped_usage_limit", "stopped_max_cost":
	default:
		return err
	}
	why := reason(meta.Why)
	if why == "" {
		return err
	}
	return &acp.Error{Code: e.Code, Message: why}
}

// reason is why Freehand failed as the chat shows it: a service's words
// are in it, so what looks like a key is masked, and it is cut to
// failedMax.
func reason(why string) string {
	why = strings.TrimSpace(secrets.MaskText(why))
	if r := []rune(why); len(r) > failedMax {
		return string(r[:failedMax]) + "…"
	}
	return why
}

//go:build unix

package deshimcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// shown is a server's entry as Nushi's form writes one, by the kind that the library
// takes it for: with "type" "http" for an address, which the file may leave out,
// and "stdio" for a program that has a url too, which the page would else take for
// an address. All else is as it was.
func shown(raw json.RawMessage, remote bool) string {
	var entry map[string]json.RawMessage
	if json.Unmarshal(raw, &entry) != nil || entry == nil {
		return string(raw)
	}
	if none(entry["type"]) {
		switch {
		case remote:
			entry["type"] = json.RawMessage(`"http"`)
		case !none(entry["url"]):
			entry["type"] = json.RawMessage(`"stdio"`)
		}
	}
	return string(asJSON(entry))
}

// none says whether a field isn't there, or is there with nothing in it.
func none(value json.RawMessage) bool {
	return value == nil || slices.Contains([]string{"null", `""`}, string(value))
}

// inOrderOf gives the JSON of to with its keys in the order that from has them,
// and new ones after those, so that an edit changes no more of a file that
// others read than it has to. What is no object comes back as it is.
func inOrderOf(from, to json.RawMessage) json.RawMessage {
	was, order := object(from)
	now, added := object(to)
	if was == nil || now == nil {
		return to
	}
	var b bytes.Buffer
	for _, key := range slices.Concat(order, added) {
		value, ok := now[key]
		if !ok {
			continue
		}
		delete(now, key) // each once
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.Write(asJSON(key))
		b.WriteByte(':')
		b.Write(inOrderOf(was[key], value))
	}
	return slices.Concat([]byte("{"), b.Bytes(), []byte("}"))
}

// asJSON writes v with its &, < and > as they are.
func asJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) //nolint:errchkjson // texts and what was read as JSON
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// object is a JSON object's values by key, and its keys in order; nil for what
// is none.
func object(raw json.RawMessage) (values map[string]json.RawMessage, order []string) {
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	_, _ = dec.Token() // the opening brace of what decoded above
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		var value json.RawMessage
		if err != nil || !ok || dec.Decode(&value) != nil {
			return nil, nil
		}
		order = append(order, name)
	}
	return values, order
}

// accountError is why a sign-in or a sign-out failed. A server's own words may
// be in it, which the log leaves out.
type accountError struct{ text, logged string }

func (e *accountError) Error() string { return e.text }

// Logged is the error in fixed words, for the log.
func (e *accountError) Logged() string { return e.logged }

// errNoServer is for a server that somebody took out meanwhile.
var errNoServer = errors.New("This server is gone")

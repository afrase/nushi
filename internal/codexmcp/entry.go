package codexmcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// fields is what Nushi reads of a server's config to check it: the keys
// Codex starts it by, and "type" (Nushi's word).
type fields struct {
	Type        *string           `json:"type"`
	Command     *string           `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	URL         *string           `json:"url"`
	Headers     map[string]string `json:"headers"`
	HTTPHeaders map[string]string `json:"http_headers"`
}

// order is the order of the keys Codex's own add writes, then the rest a
// server's table has; any other key follows, by name.
var order = []string{"command", "args", "env", "env_vars", "cwd", "url", "bearer_token_env_var", "http_headers", "env_http_headers"}

// entryOf is config, from Nushi's form, as Codex's entry, a JSON object
// Codex's writer turns into the server's table: "type" dropped (Codex
// reads none: a command is stdio, a URL streamable HTTP), "headers" as
// "http_headers", a null key left out as unset, keys in its add's order,
// every other key as it came, numbers as written. What Codex couldn't
// use, or would take otherwise than meant, is refused (check); Codex
// refuses the rest itself when it writes.
func entryOf(config string) (json.RawMessage, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(config), &keys); err != nil || keys == nil {
		return nil, errors.New("the config isn't a JSON object")
	}
	var f fields
	if err := json.Unmarshal([]byte(config), &f); err != nil {
		return nil, errors.New("a key of the config has the wrong type: args is a list of text, env and headers objects of text")
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	delete(keys, "type")
	if h, ok := keys["headers"]; ok {
		keys["http_headers"] = h
		delete(keys, "headers")
	}
	for k, v := range keys {
		if string(bytes.TrimSpace(v)) == "null" {
			delete(keys, k)
		}
	}
	rest := slices.DeleteFunc(slices.Sorted(maps.Keys(keys)), func(k string) bool { return slices.Contains(order, k) })
	var b bytes.Buffer
	b.WriteByte('{')
	for _, k := range append(slices.Clone(order), rest...) {
		v, ok := keys[k]
		if !ok {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(k) // a string always encodes
		b.Write(name)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// check refuses what Codex couldn't use, or would take otherwise than
// meant: SSE, which it doesn't speak; both or neither of a command and a
// URL ("url is not supported for stdio"); a key of the other kind; both
// "headers" and "http_headers"; NUL, which no command or environment
// holds; and a pair name no process or request could carry.
func (f fields) check() error {
	t := deref(f.Type)
	command, url := f.Command != nil, f.URL != nil
	switch {
	case t == "sse":
		return errors.New("Codex doesn't speak SSE: pick HTTP")
	case t != "" && t != "stdio" && t != "http":
		return fmt.Errorf("Codex has no %q transport: give a command or an HTTP URL", t)
	case command && url:
		return errors.New("Codex needs a command or a URL, not both")
	case !command && !url:
		return errors.New("Codex needs a command or a URL")
	case t == "http" && !url, t == "stdio" && !command:
		return errors.New("the type doesn't match: a command is stdio, a URL http")
	case command && strings.TrimSpace(*f.Command) == "":
		return errors.New("a command is needed")
	case url && !strings.HasPrefix(*f.URL, "http://") && !strings.HasPrefix(*f.URL, "https://"):
		return errors.New("the URL must start with http:// or https://")
	case f.Headers != nil && f.HTTPHeaders != nil:
		return errors.New("give headers or http_headers, not both")
	case url && (len(f.Env) > 0 || len(f.Args) > 0):
		return errors.New("a URL's server takes headers, not args or env")
	case command && len(f.Headers)+len(f.HTTPHeaders) > 0:
		return errors.New("a command's server takes env, not headers")
	}
	words := append([]string{deref(f.Command) + deref(f.URL)}, f.Args...)
	if slices.ContainsFunc(words, func(w string) bool { return strings.ContainsRune(w, 0) }) {
		return errors.New("the command, its args or the URL hold a NUL")
	}
	if err := checkPairs("env", f.Env); err != nil {
		return err
	}
	if err := checkPairs("header", f.Headers); err != nil {
		return err
	}
	return checkPairs("header", f.HTTPHeaders)
}

// checkPairs refuses an env or header name that is empty or holds "="
// (no environment carries one), NUL, and for a header a line end or a
// name that isn't one word.
func checkPairs(kind string, pairs map[string]string) error {
	for _, k := range slices.Sorted(maps.Keys(pairs)) {
		v := pairs[k]
		switch {
		case k == "" || strings.ContainsAny(k, "=\x00"):
			return fmt.Errorf("%s names can't be empty or hold = or NUL", kind)
		case strings.ContainsRune(v, 0):
			return fmt.Errorf("the value of %s %s holds a NUL", kind, k)
		case kind == "header" && (strings.ContainsAny(k+v, "\r\n") || strings.ContainsAny(k, ": ")):
			return fmt.Errorf("header %q can't hold a line end, and its name no : or space", k)
		}
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

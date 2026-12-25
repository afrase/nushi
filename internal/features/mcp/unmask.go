package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// unmasked is config with what is still masked as it was shown (Mask
// values, or a URL, command, arguments or helper sent back exactly as
// masked) taken from old. Hidden values go back only into a config that is
// then old exactly: after any other change (another URL, type, argument,
// header, env var…) they must be typed again, so an edit can't hand a
// stored secret to something else.
func unmasked(config, old string) (string, error) {
	cfg, err := decode(config)
	if err != nil {
		return "", err
	}
	was, _ := decode(old)
	shown, _ := decode(masked(old))
	var kept []string // the hidden values put back, by their keys
	for _, key := range append([]string{"url", "command", "args"}, wholeSecrets...) {
		if cfg[key] != nil && reflect.DeepEqual(cfg[key], shown[key]) && !reflect.DeepEqual(shown[key], was[key]) {
			cfg[key], kept = was[key], append(kept, key)
		}
		if b, _ := json.Marshal(cfg[key]); strings.Contains(string(b), Mask) { //nolint:errchkjson // decoded from JSON, so it encodes
			return "", stillHidden(key)
		}
	}
	for _, key := range objects { // masked whole
		if cfg[key] == Mask && shown[key] == Mask {
			cfg[key], kept = was[key], append(kept, key)
		}
	}
	for _, key := range valueSecrets {
		m, prev := cfg.object(key), was.object(key)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if m[k] != Mask {
				continue
			}
			p, ok := prev[k]
			if !ok {
				return "", fmt.Errorf("%s %s has no value", strings.TrimSuffix(key, "s"), k)
			}
			m[k], kept = p, append(kept, key+"."+k)
		}
	}
	k, err := keptOAuthURLs(cfg, was, shown)
	if err != nil {
		return "", err
	}
	kept = append(kept, k...)
	for _, key := range oauthSecrets {
		if o := cfg.object("oauth"); o[key] == Mask {
			p, ok := was.object("oauth")[key]
			if !ok {
				return "", errors.New("the OAuth client secret has no value")
			}
			o[key], kept = p, append(kept, "oauth."+key)
		}
	}
	if len(kept) > 0 && !reflect.DeepEqual(cfg, was) {
		return "", typeAgain(kept)
	}
	if key := hiddenIn(cfg); key != "" { // "Bearer ••••", or dots where nothing was
		return "", stillHidden(key)
	}
	return encoded(cfg)
}

// encoded is cfg as JSON with its &, < and > as they are: a project's file is
// there for people to read, and shows a changed line for each that isn't.
func encoded(cfg serverConfig) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(cfg)
	return strings.TrimSuffix(b.String(), "\n"), err
}

// hiddenIn is the key of a value of cfg that has Mask in it, as
// "headers.Authorization", or "" for none. Saved, the dots would take a
// secret's place, and look like one.
func hiddenIn(cfg serverConfig) string {
	for _, key := range slices.Sorted(maps.Keys(cfg)) {
		if in := cfg.object(key); in != nil {
			if k := hiddenIn(in); k != "" {
				return key + "." + k
			}
		} else if b, _ := json.Marshal(cfg[key]); strings.Contains(string(b), Mask) { //nolint:errchkjson // decoded from JSON, so it encodes
			return key
		}
	}
	return ""
}

func stillHidden(key string) error { return fmt.Errorf("type the hidden parts of %s again", key) }

// typeAgain is the refusal of an edit that changed a server whose hidden
// values ([keys], as "headers.Authorization") were sent back masked: each
// is named, and one of oauth's, which the app's form doesn't show, is
// typed again in Edit as JSON.
func typeAgain(keys []string) error {
	what := "value of " + keys[0]
	if n := len(keys); n > 1 {
		what = "values of " + strings.Join(keys[:n-1], ", ") + " and " + keys[n-1]
	}
	where := ""
	if slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "oauth.") }) {
		where = ", in Edit as JSON"
	}
	return fmt.Errorf("the server changed: type the hidden %s (shown as %s) again%s", what, Mask, where)
}

// keptOAuthURLs puts back into cfg's oauth block each URL sent back
// exactly as shown (masked) from was, and gives the keys it put back; one
// still holding Mask otherwise must be typed again.
func keptOAuthURLs(cfg, was, shown serverConfig) (kept []string, err error) {
	o := cfg.object("oauth")
	if o == nil {
		return nil, nil
	}
	prev, shownO := was.object("oauth"), shown.object("oauth")
	for _, key := range oauthURLs {
		if o[key] != nil && o[key] == shownO[key] && shownO[key] != prev[key] {
			o[key], kept = prev[key], append(kept, "oauth."+key)
		}
		if v, _ := o.text(key); strings.Contains(v, Mask) {
			return nil, stillHidden("oauth." + key)
		}
	}
	return kept, nil
}

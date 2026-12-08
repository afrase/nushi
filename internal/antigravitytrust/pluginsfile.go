package antigravitytrust

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

// pluginsConfig is what a plugins file says: the plugin folders it
// names, and the files it inherits.
type pluginsConfig struct{ Entries, Inherits []pluginsEntry }

// pluginsEntry is one of them: a folder of plugins, or a file inherited.
type pluginsEntry struct{ Path string }

// The keys a plugins file may have, as agy's json_configs.md and its
// schema name them: the ones the card follows, and "exclude",
// "include_only" ("includeOnly" in the schema's JSON form), which only
// narrow what an entry loads, so the card, showing all of it, can leave
// them unread.
var (
	topKeys   = []string{"entries", "inherits", "exclude"}
	entryKeys = []string{"path", "include_only", "includeOnly", "exclude"}
)

// plugins reads a plugins file as agy does, comments and trailing commas
// allowed, and strictly: agy 1.5.26 took "ENTRIES" and "Path" in any case,
// the last of a repeated key and ignored unknown keys (as Go's
// encoding/json does), and another version or reader may not. So the card
// reads only a file whose meaning doesn't hang on that: an error says
// why, and the file then asks every time, never taken as naming nothing.
// A key that differs from a known one only in case, a repeated key, an
// unknown key and a value of the wrong type are each an error; a known
// filter's value is left unread.
func plugins(text []byte) (pluginsConfig, error) {
	var c pluginsConfig
	v, err := hujson.Parse(text)
	if err != nil {
		return c, errors.New("it isn't JSON as Nushi reads it")
	}
	top, err := members(v, "the file", topKeys)
	if err == nil {
		c.Entries, err = list(top, "entries")
	}
	if err == nil {
		c.Inherits, err = list(top, "inherits")
	}
	return c, err
}

// list is the array under key in obj, each element an object with a
// string "path" (a missing one empty); null or missing is none.
func list(obj map[string]hujson.Value, key string) ([]pluginsEntry, error) {
	v, ok := obj[key]
	if !ok || isNull(v) {
		return nil, nil
	}
	arr, ok := v.Value.(*hujson.Array)
	if !ok {
		return nil, fmt.Errorf("its %q isn't a list", key)
	}
	var out []pluginsEntry
	for _, e := range arr.Elements {
		m, err := members(e, fmt.Sprintf("an item of its %q", key), entryKeys)
		if err != nil {
			return nil, err
		}
		var p pluginsEntry
		if pv, ok := m["path"]; ok {
			lit, ok := pv.Value.(hujson.Literal)
			if !ok || lit.Kind() != '"' {
				return nil, fmt.Errorf("a %q in its %q isn't text", "path", key)
			}
			p.Path = lit.String()
		}
		out = append(out, p)
	}
	return out, nil
}

// members is the object v's members by key, known the keys it may have.
func members(v hujson.Value, what string, known []string) (map[string]hujson.Value, error) {
	obj, ok := v.Value.(*hujson.Object)
	if !ok {
		return nil, fmt.Errorf("%s isn't an object", what)
	}
	out := map[string]hujson.Value{}
	for _, m := range obj.Members {
		name, ok := m.Name.Value.(hujson.Literal)
		if !ok {
			return nil, errors.New("it isn't JSON as Nushi reads it") // hujson's names are strings
		}
		k := name.String()
		if !slices.Contains(known, k) {
			if i := slices.IndexFunc(known, func(n string) bool { return strings.EqualFold(n, k) }); i >= 0 {
				return nil, fmt.Errorf("its key %q differs from %q only in case", k, known[i])
			}
			return nil, fmt.Errorf("it has a key Nushi doesn't know, %q", k)
		}
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("it gives %q twice in one object", k)
		}
		out[k] = m.Value
	}
	return out, nil
}

// isNull is whether v is JSON's null.
func isNull(v hujson.Value) bool {
	lit, ok := v.Value.(hujson.Literal)
	return ok && lit.Kind() == 'n'
}

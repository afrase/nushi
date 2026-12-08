package ompskills

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/omp"
)

// omp's settings are YAML: your <agent dir>/config.yml, and the
// project's nearest .omp/config.yml over it. Nushi changes only your
// disabledExtensions list, and only in a file the yaml package writes back exactly
// as it read it (comments and layout included): anything else is refused
// with "change it in config.yml".

func userConfig() string { return filepath.Join(omp.AgentDir(), "config.yml") }

// settings is a config.yml as the yaml package decodes it into plain
// values. The file is omp's, of any keys and shapes: a switch of another
// type reads as unset rather than failing the read, and an edit is
// checked by comparing all of it before and after (only), so it stays an
// open map. Its switches and lists are read through skills, boolKey and
// listKey, by key, a value of another type read as unset; only sets the
// one list it changes by its key before comparing.
type settings = map[string]any

// config is your settings and the project's.
type config struct {
	project, user         settings
	projectPath, userPath string
}

// readConfig reads your config.yml and the project's: the nearest .omp
// folder's, from the folder up to the repository's root.
func readConfig(folder string) (config, error) {
	c := config{userPath: userConfig()}
	var errs []error
	c.user, errs = readYAML(c.userPath, errs)
	for _, d := range walk(folder) {
		if fi, err := os.Stat(filepath.Join(d, ".omp")); err == nil && fi.IsDir() {
			c.projectPath = filepath.Join(d, ".omp", "config.yml")
			c.project, errs = readYAML(c.projectPath, errs)
			break
		}
	}
	return c, errors.Join(errs...)
}

func readYAML(file string, errs []error) (settings, []error) {
	m := settings{}
	b, err := jsonsettings.ReadFile(file)
	if err == nil {
		err = yaml.Unmarshal(b, &m)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, fmt.Errorf("%s doesn't read: %w", file, err))
	}
	return m, errs
}

// skills is a file's skills settings.
func skills(m settings) settings {
	s, _ := m["skills"].(settings)
	return s
}

// boolKey is m's bool under key, if it has one.
func boolKey(m settings, key string) (v, ok bool) {
	v, ok = m[key].(bool)
	return v, ok
}

// listKey is m's list under key, nil when it has none.
func listKey(m settings, key string) []any {
	l, _ := m[key].([]any)
	return l
}

// on is a skills.<key> switch, the project's over yours; every one omp
// 19 has is on unless set.
func (c config) on(key string) bool {
	for _, m := range []settings{c.project, c.user} {
		if v, ok := boolKey(skills(m), key); ok {
			return v
		}
	}
	return true
}

// off says omp leaves the skill named name out, and the file that does
// when it isn't your disabledExtensions.
func (c config) off(name string) (bool, string) {
	for _, f := range []struct {
		m    settings
		path string
	}{{c.project, c.projectPath}, {c.user, c.userPath}} {
		if v, ok := boolKey(skills(f.m), "enabled"); ok && !v {
			return true, f.path
		}
		if slices.Contains(listKey(f.m, "disabledExtensions"), any("skill:"+name)) {
			if f.path == c.userPath {
				return true, ""
			}
			return true, f.path
		}
		for _, g := range listKey(skills(f.m), "ignoredSkills") {
			if s, ok := g.(string); ok {
				if m, _ := path.Match(s, name); m {
					return true, f.path
				}
			}
		}
	}
	return false, ""
}

// encode writes doc as the yaml package does, two spaces a level.
func encode(doc *yaml.Node) ([]byte, error) {
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(doc); err != nil {
		return nil, err
	}
	return b.Bytes(), e.Close()
}

func errUnsafe(why string) error {
	return fmt.Errorf("Nushi can't change omp's settings safely (%s): change it in config.yml", why)
}

// setDisabled adds item to (or takes it out of) disabledExtensions in the
// config.yml at file (jsonsettings.EditText: a link followed, a file you
// locked or a link to nothing refused, nothing written when the list is
// already as asked).
func setDisabled(file, item string, add bool) error {
	_, err := jsonsettings.EditText(file, func(b []byte) ([]byte, error) { return disabled(b, item, add) })
	return err
}

// disabled is the config.yml text b with item added to (or taken out of)
// disabledExtensions, b itself when the list has it as asked already.
func disabled(b []byte, item string, add bool) ([]byte, error) {
	var doc yaml.Node
	if len(bytes.TrimSpace(b)) > 0 {
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, errUnsafe(err.Error())
		}
		if again, err := encode(&doc); err != nil || !bytes.Equal(again, b) {
			return nil, errUnsafe("it wouldn't be written back as it is")
		}
	} else {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, errUnsafe("it isn't a map")
	}
	i := slices.IndexFunc(top.Content, func(n *yaml.Node) bool { return n.Value == "disabledExtensions" })
	if i%2 == 1 {
		return nil, errUnsafe("disabledExtensions isn't a key")
	}
	if i < 0 {
		top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "disabledExtensions"},
			&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"})
		i = len(top.Content) - 2
	}
	seq := top.Content[i+1]
	if seq.Kind != yaml.SequenceNode {
		return nil, errUnsafe("disabledExtensions isn't a list")
	}
	isItem := func(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Value == item }
	if slices.ContainsFunc(seq.Content, isItem) == add {
		return b, nil
	}
	seq.Content = slices.DeleteFunc(seq.Content, isItem)
	if add {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: item})
		seq.Style = 0 // a block list for a new item, as omp writes
	}
	if len(seq.Content) == 0 {
		top.Content = slices.Delete(top.Content, i, i+2)
	}
	out, err := encode(&doc)
	if err != nil {
		return nil, err
	}
	if !only(b, out, item, add) {
		return nil, errUnsafe("more than disabledExtensions would change")
	}
	return out, nil
}

// only says after decodes to before with item added to or taken out of
// disabledExtensions, and nothing else changed.
func only(before, after []byte, item string, add bool) bool {
	b, a := settings{}, settings{}
	if yaml.Unmarshal(before, &b) != nil || yaml.Unmarshal(after, &a) != nil {
		return false
	}
	list := slices.DeleteFunc(slices.Clone(listKey(b, "disabledExtensions")), func(v any) bool { return v == item })
	if add {
		list = append(list, item)
	}
	want := maps.Clone(b)
	delete(want, "disabledExtensions")
	if len(list) > 0 {
		want["disabledExtensions"] = list
	}
	return reflect.DeepEqual(a, want)
}

package configure

import (
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/wmentor/go-magnetar/internal/config/sum"
)

// isNew reports whether the config file has no settings of the user yet: it is
// empty, or still the one go-magnetar has created, with its checksum in sum.db.
func isNew(path string, data []byte) bool {
	var settings map[string]any
	if err := yaml.Unmarshal(data, &settings); err == nil && len(settings) == 0 {
		return true
	}

	db, err := sum.Load(filepath.Dir(path))
	if err != nil {
		return false
	}
	created, _ := db.GetChecksum(filepath.Base(path))
	current, err := sum.ComputeFileChecksumFromBytes(data)

	return err == nil && current == created
}

// setting is a setting in config.yml, with its value before and after the wizard.
type setting struct {
	path          string
	before, after any
}

// updateConfig returns the config file in data with the given LLM settings in
// the default profile, which becomes the active one. All other settings stay.
func updateConfig(data []byte, llm LLMConfig) (string, error) {
	var doc, bare yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", err
	}

	var want any
	var old struct {
		Version  any                `yaml:"version"`
		Profile  string             `yaml:"profile"`
		Profiles map[string]Profile `yaml:"profiles"`
	}
	if err := errors.Join(doc.Decode(&old), doc.Decode(&want)); err != nil {
		return "", err
	}

	oldLLM := old.Profiles["default"].LLM
	settings := []setting{
		{"version", old.Version, "1.0"},     // go-magnetar doesn't start with any other
		{"profile", old.Profile, "default"}, // the profile the wizard has set up and tested
		{"profiles.default.llm.base_url", oldLLM.BaseURL, llm.BaseURL},
		{"profiles.default.llm.api_key", oldLLM.APIKey, llm.APIKey},
		{"profiles.default.llm.model", oldLLM.Model, llm.Model},
		{"profiles.default.llm.context", oldLLM.Context, llm.Context},
	}
	if oldLLM == (LLMConfig{}) { // the wizard doesn't ask for these, so only a new profile gets them
		settings = append(settings,
			setting{"profiles.default.llm.temperature", oldLLM.Temperature, llm.Temperature},
			setting{"profiles.default.llm.top_p", oldLLM.TopP, llm.TopP},
		)
	}

	lines := strings.SplitAfter(string(data), "\n")
	if _, err := update(doc.Content[0], settings, lines); err != nil {
		return "", err
	}
	// The same in a copy without comments, aliases and merges. If one of the
	// settings was in another place, too, only the copy tells what has to stay.
	if err := bare.Encode(readable(want)); err != nil {
		return "", err
	}
	others, err := update(&bare, settings, nil)
	if err != nil {
		return "", err
	}
	source := &doc
	if others {
		source = &bare
	}
	if err := source.Decode(&want); err != nil {
		return "", err
	}

	// If new text in these lines is enough, nothing else in the file changes. If
	// not, yaml writes all of it: the comments stay, blank lines don't. If that
	// has other settings, the file is written without its comments.
	all, _ := encode(&doc)
	plain, _ := encode(want)
	for _, content := range []string{strings.Join(lines, ""), all, plain} {
		if hasSettings(content, want) {
			return content, nil
		}
	}

	return "", errors.New("yaml can't write the settings")
}

// update puts the settings into their usual places in the config top, and into
// lines. It reports whether one of them was in another place, too.
func update(top *yaml.Node, settings []setting, lines []string) (bool, error) {
	others := false
	for _, s := range settings {
		keys := strings.Split(s.path, ".")
		mapping, key := top, keys[len(keys)-1]
		for _, k := range keys[:len(keys)-1] {
			var err error
			if mapping, err = ownMapping(mapping, k); err != nil {
				return false, err
			}
		}

		if s.before != s.after {
			oldText := valueText(findValue(mapping, key))
			node, err := setValue(mapping, key, s.after)
			if err != nil {
				return false, err
			}
			replaceText(lines, node, oldText)
		}
		if !reflect.ValueOf(s.after).IsZero() && removeOthers(top, "", s.path, findValue(mapping, key), lines) {
			others = true
		}
	}

	return others, nil
}

// removeOthers removes everything under m that go-magnetar reads as path, except
// for keep, or it could still use the old value: a key can have dots, such as
// profiles.default.llm.api_key, and api: {key: ...} is the same as api_key.
func removeOthers(m *yaml.Node, prefix, path string, keep *yaml.Node, lines []string) bool {
	removed := false
	var content []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, value := m.Content[i], m.Content[i+1]
		name := prefix + key.Value
		other := value != keep && (name == path || name == strings.ReplaceAll(path, "_", "."))
		if value.Kind == yaml.MappingNode && removeOthers(value, name+".", path, keep, lines) {
			removed = true
			other = len(value.Content) == 0
		}
		if !other {
			content = append(content, key, value)
			continue
		}

		removed = true
		if key.Line > 0 && key.Line <= len(lines) {
			lines[key.Line-1] = ""
		}
	}
	m.Content = content

	return removed
}

// hasSettings reports whether a config file has exactly the settings in want.
func hasSettings(content string, want any) bool {
	var got any
	if err := yaml.Unmarshal([]byte(content), &got); err != nil {
		return false
	}
	// not reflect.DeepEqual, because 1.0 is the same as 1
	gotText, gotErr := encode(got)
	wantText, wantErr := encode(want)

	return gotErr == nil && wantErr == nil && gotText == wantText
}

// encode returns v as YAML, indented like the template.
func encode(v any) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	err := errors.Join(enc.Encode(readable(v)), enc.Close())

	return buf.String(), err
}

// quoted is a text that yaml writes in double quotes.
type quoted string

func (q quoted) MarshalYAML() (any, error) {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: string(q), Style: yaml.DoubleQuotedStyle}, nil
}

// readable returns v with quotes for the texts that start with white space and
// contain a newline. yaml can't always read them again without quotes.
func readable(v any) any {
	switch r := reflect.ValueOf(v); r.Kind() {
	case reflect.String:
		text := r.String()
		if strings.Contains(text, "\n") && strings.TrimLeftFunc(text, unicode.IsSpace) != text {
			return quoted(text)
		}
	case reflect.Slice:
		items := make([]any, r.Len())
		for i := range items {
			items[i] = readable(r.Index(i).Interface())
		}
		return items
	case reflect.Map:
		items := make(map[any]any, r.Len())
		for i := r.MapRange(); i.Next(); {
			items[readable(i.Key().Interface())] = readable(i.Value().Interface())
		}
		return items
	}

	return v
}

// ownMapping returns the mapping under key in m. If m has none there, or takes
// it from another profile with an alias or a merge, it gets a copy of its own
// first, so that the other profile doesn't change.
func ownMapping(m *yaml.Node, key string) (*yaml.Node, error) {
	if v := findValue(m, key); v != nil && v.Kind == yaml.MappingNode {
		return v, nil
	}

	var values map[string]any
	if err := m.Decode(&values); err != nil {
		return nil, err
	}
	value := values[key]
	if value == nil {
		value = map[string]any{}
	}

	return setValue(m, key, value)
}

// setValue sets key in the mapping m and returns the node of the value.
func setValue(m *yaml.Node, key string, value any) (*yaml.Node, error) {
	var v yaml.Node
	if err := v.Encode(readable(value)); err != nil {
		return nil, err
	}

	node := findValue(m, key)
	if node == nil {
		node = &yaml.Node{}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, node)
	}
	node.Kind, node.Tag, node.Value, node.Content = v.Kind, v.Tag, v.Value, v.Content

	return node, nil
}

// findValue returns the value of key in the mapping m, or nil.
func findValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}

// valueText returns a value the way it is written in a config file.
func valueText(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	text, err := yaml.Marshal(&yaml.Node{Kind: node.Kind, Tag: node.Tag, Value: node.Value, Style: node.Style})
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(text))
}

// replaceText writes the value of node in the place of oldText and leaves the
// rest of the line alone. It does nothing if oldText isn't there.
func replaceText(lines []string, node *yaml.Node, oldText string) {
	if node.Line == 0 || node.Line > len(lines) {
		return
	}

	line, start := lines[node.Line-1], node.Column-1
	if start <= len(line) && strings.HasPrefix(line[start:], oldText) {
		lines[node.Line-1] = line[:start] + valueText(node) + line[start+len(oldText):]
	}
}

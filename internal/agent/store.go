package agent

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/printer"
)

//go:embed agent_generic.txt
var promptGeneric string

type Store struct {
	dirs   []string
	agents map[string]*plugin.Agent
}

func NewStore(dirs ...string) *Store {
	st := &Store{
		dirs:   slices.Clone(dirs),
		agents: make(map[string]*plugin.Agent),
	}

	for _, d := range st.dirs {
		st.readDir(d)
	}

	if err := st.AddAgent(promptGeneric); err != nil {
		panic(err)
	}

	return st
}

func (st *Store) readDir(dir string) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}

		if strings.HasSuffix(d.Name(), ".md") {
			st.loadAgent(path)
		}
		return nil
	})
}

func (st *Store) loadAgent(filename string) {
	data, err := os.ReadFile(filename)
	if err != nil {
		printer.Debug("load agent %q error: %v", filename, err)
		return
	}

	err = st.AddAgent(string(data))
	if err != nil {
		printer.Error(err.Error())
	}
}

func (st *Store) AddAgent(spec string) error {
	// Normalize line endings and strip UTF-8 BOM so specs authored on
	// Windows (CRLF) or with a BOM are parsed correctly.
	spec = strings.ReplaceAll(spec, "\r\n", "\n")
	spec = strings.ReplaceAll(spec, "\r", "\n")
	spec = strings.TrimPrefix(spec, "\xef\xbb\xbf")

	texts := strings.SplitN(spec, "---\n", 3)
	if len(texts) < 3 || strings.TrimSpace(texts[0]) != "" {
		return errors.New("parse agent spec failed: invalid frontmatter")
	}

	var metadata struct {
		Name        string   `yaml:"name"`
		Description string   `yaml:"description"`
		Profile     string   `yaml:"profile"`
		Tools       []string `yaml:"tools"`
		Disable     bool     `yaml:"disable"`
		Hide        struct {
			Command bool `yaml:"command"`
			Tool    bool `yaml:"tool"`
		} `yaml:"hide"`
		Context     bool     `yaml:"context"`
		Temperature *float64 `yaml:"temperature"`
	}

	if err := yaml.Unmarshal([]byte(texts[1]), &metadata); err != nil {
		return fmt.Errorf("parse agent metadata %s error: %w", texts[1], err)
	}

	if metadata.Name != "" {
		st.agents[metadata.Name] = &plugin.Agent{
			Name:           metadata.Name,
			Description:    metadata.Description,
			Profile:        metadata.Profile,
			LoadContext:    metadata.Context,
			Prompt:         texts[2],
			AvailableTools: metadata.Tools,
			Disable:        metadata.Disable,
			HideCommand:    metadata.Hide.Command,
			HideTool:       metadata.Hide.Tool,
			Temperature:    metadata.Temperature,
		}
	}

	return nil
}

func (st *Store) Get(agentName string) (*plugin.Agent, error) {
	if agent, ok := st.agents[agentName]; ok {
		return agent.Copy(), nil
	}
	return nil, plugin.ErrAgentNotFound
}

func (st *Store) List() []*plugin.Agent {
	keys := slices.Collect(maps.Keys(st.agents))
	sort.Strings(keys)
	ret := make([]*plugin.Agent, 0, len(keys))

	for _, k := range keys {
		if agent := st.agents[k]; agent != nil {
			ret = append(ret, agent.Copy())
		}
	}

	return ret
}

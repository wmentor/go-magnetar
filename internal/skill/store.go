package skill

import (
	"context"
	"errors"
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

var (
	ErrSkillNotFound = errors.New("skill not found")

	_ plugin.SkillStore = (*Store)(nil)
)

type Store struct {
	dirs   []string
	skills map[string]*plugin.Skill
}

func NewStore(dirs ...string) *Store {
	st := &Store{
		dirs:   slices.Clone(dirs),
		skills: make(map[string]*plugin.Skill),
	}

	for _, d := range st.dirs {
		st.readDir(d)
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

		if d.Name() == "SKILL.md" {
			st.loadSkill(path)
		}
		return nil
	})
}

func (st *Store) loadSkill(filename string) {
	data, err := os.ReadFile(filename)
	if err != nil {
		printer.Debug("load skill %q error: %v", filename, err)
		return
	}

	// A skill written on Windows has CRLF line endings and may start with a
	// UTF-8 BOM. Both break the literal "---\n" split, and the skill then
	// vanished with only a debug line (#728).
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	content = strings.TrimPrefix(content, "\xef\xbb\xbf")

	texts := strings.SplitN(content, "---\n", 3)
	if len(texts) < 3 {
		printer.Debug("parse skill %q error: invalid frontmatter (expected 3 parts, got %d)", filename, len(texts))
		return
	}

	var metadata struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Disable     bool   `yaml:"disable"`
	}

	if err := yaml.Unmarshal([]byte(texts[1]), &metadata); err != nil {
		printer.Debug("parse skill %q metadata error: %v", filename, err)
		return
	}

	if metadata.Name != "" {
		loc, _ := filepath.Abs(filepath.Dir(filename))
		st.skills[metadata.Name] = &plugin.Skill{
			Name:        metadata.Name,
			Description: metadata.Description,
			Content:     texts[2],
			Enable:      !metadata.Disable,
			Location:    loc,
		}
	}
}

func (st *Store) Get(ctx context.Context, skillName string) (*plugin.Skill, error) {
	if skill, ok := st.skills[skillName]; ok {
		return skill.Clone(), nil
	}
	return nil, ErrSkillNotFound
}

func (st *Store) List(ctx context.Context) ([]*plugin.Skill, error) {
	keys := slices.Collect(maps.Keys(st.skills))
	sort.Strings(keys)
	ret := make([]*plugin.Skill, 0, len(keys))

	for _, k := range keys {
		if skill := st.skills[k]; skill != nil {
			ret = append(ret, skill.Clone())
		}
	}

	return ret, nil
}

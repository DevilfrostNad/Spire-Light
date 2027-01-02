package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"spirelight/characters"
)

const localPack = "User/Characters"

func (s session) verifyModels() error {
	path := filepath.Join(s.root, localPack)
	if err := plain(s.root, localPack); err != nil {
		return err
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	if err := realDir(path); err != nil {
		return err
	}
	files, err := inventory(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(path, "install.json")); !os.IsNotExist(err) || len(s.p.ModelFiles) == 0 || !maps.Equal(files, s.p.ModelFiles) {
		return fmt.Errorf("Состав User/Characters изменён. Сохраните эту папку в другом месте перед заменой.")
	}
	return nil
}

// Locally imported models live in User. Only replace a previous, unchanged
// package that the launcher itself assembled. The source remains untouched.
func (s *session) changeModels(inputs map[string]string, progress func(string)) error {
	return s.buildModels(inputs, characters.Options{}, progress)
}

func (s *session) buildModels(inputs map[string]string, options characters.Options, progress func(string)) error {
	if err := s.ready(); err != nil {
		return err
	}
	if err := s.verifyModels(); err != nil {
		return err
	}
	if err := plain(s.root, prefsPath); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(s.root, ".characters-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	p := s.p
	parts := []string{prefsPath}
	if len(inputs) > 0 {
		out := filepath.Join(stage, localPack)
		if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
			return err
		}
		if err := characters.BuildWithOptions(inputs, out, options, progress); err != nil {
			return err
		}
		p.ModelFiles, err = inventory(out)
		if err != nil {
			return err
		}
		// Dev.14 and later resolve pauses at launch. Keep the requested choices
		// intact so removing or disabling a pack restores them.
		if !s.stockHeadsSupport {
			if _, gear := inputs["gear"]; !gear || len(inputs) > 1 {
				p.Geometry = false
			}
			p.Detail.pauseReplacements(p.ModelFiles, "", false, false)
		}
		p.LocalModels = true
		p.Characters = true
		parts = append(parts, localPack)
	} else {
		p.LocalModels = false
		p.Characters = s.base.Models
		p.ModelFiles = nil
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := save(stage, prefsPath, data); err != nil {
		return err
	}
	if err := s.verifyModels(); err != nil {
		return err
	}
	if err := replace(s.root, stage, parts); err != nil {
		return err
	}
	s.p = p
	if len(inputs) == 0 {
		return replace(s.root, "", []string{localPack})
	}
	return nil
}

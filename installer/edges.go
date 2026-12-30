package main

import (
	"bytes"
	"encoding/json"

	"spirelight/discover"
)

const edgePatch = "82e54030ba7935d5fdbb16c996642c01ee9bd8a457855ae24d03359c3965c838"

// The experimental players have private version markers. Neither is
// accepted by normal installation or download verification.
const (
	testLens   = edgeVersion + "-photo.3ef1395849fa"
	testSpeech = edgeVersion + "-speech.a86e2888e13e"
)

// This is capability detection, not a way to accept new downloads. The
// installer still pins its archive and trusted() checks kjk.exe on launch.
func installedVariant(root string, i installation) string {
	const manifest = "Engine/SPIRE-ENGINE.json"
	if !i.Enhanced || i.Files[manifest] == "" || i.PlayerSHA == "" {
		return ""
	}
	data, err := existing(root, "App/"+manifest)
	if err != nil {
		return ""
	}
	sum, err := digest(bytes.NewReader(data))
	if err != nil || sum != i.Files[manifest] {
		return ""
	}
	var meta struct {
		Engine, Commit, SHA256, Spire string
		Edges                         string `json:"edges_sha256"`
	}
	if json.Unmarshal(data, &meta) != nil || meta.Engine != "0.26.1" ||
		meta.Commit != upstream || meta.Edges != edgePatch || meta.SHA256 != i.PlayerSHA {
		return ""
	}
	switch meta.Spire {
	case edgeVersion, testLens, testSpeech:
		return meta.Spire
	}
	return ""
}

func supportsEdges(root string, i installation) bool {
	return installedVariant(root, i) != ""
}

func (s session) motionOptions() discover.Motion {
	m := s.p.Motion
	if !s.speechSupport || !s.base.Enhanced {
		m.Speech, m.Eyelids = false, false
	}
	return m
}

func (s session) edgeFilters() discover.EdgeFilters {
	if s.edgeSupport && s.base.Enhanced {
		return s.p.Edges
	}
	return discover.EdgeFilters{}
}

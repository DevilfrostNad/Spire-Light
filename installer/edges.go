package main

import (
	"bytes"
	"encoding/json"

	"spirelight/discover"
)

const edgePatch = "82e54030ba7935d5fdbb16c996642c01ee9bd8a457855ae24d03359c3965c838"

// This is capability detection, not a way to accept new downloads. The
// installer still pins its archive and trusted() checks kjk.exe on launch.
func supportsEdges(root string, i installation) bool {
	const manifest = "Engine/SPIRE-ENGINE.json"
	if !i.Enhanced || i.Files[manifest] == "" || i.PlayerSHA == "" {
		return false
	}
	data, err := existing(root, "App/"+manifest)
	if err != nil {
		return false
	}
	sum, err := digest(bytes.NewReader(data))
	if err != nil || sum != i.Files[manifest] {
		return false
	}
	var meta struct {
		Engine, Commit, SHA256, Spire string
		Edges                         string `json:"edges_sha256"`
	}
	return json.Unmarshal(data, &meta) == nil && meta.Engine == "0.26.1" &&
		meta.Spire == edgeVersion && meta.Commit == upstream && meta.Edges == edgePatch && meta.SHA256 == i.PlayerSHA
}

func (s session) edgeFilters() discover.EdgeFilters {
	if s.edgeSupport && s.base.Enhanced {
		return s.p.Edges
	}
	return discover.EdgeFilters{}
}

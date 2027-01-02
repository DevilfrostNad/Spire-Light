package main

import (
	"bytes"
	"encoding/json"
	"maps"

	"spirelight/discover"
)

const edgePatch = "82e54030ba7935d5fdbb16c996642c01ee9bd8a457855ae24d03359c3965c838"

const (
	combinedVersion    = "1.3.0-dev.2"
	controlsVersion    = "1.3.0-dev.3"
	guardVersion       = "1.3.0-dev.4"
	progressVersion    = "1.3.0-dev.5"
	voiceCacheVersion  = "1.3.0-dev.6"
	equipmentVersion   = "1.3.0-dev.7"
	labelsVersion      = "1.3.0-dev.8"
	containerVersion   = "1.3.0-dev.9"
	swapVersion        = "1.3.0-dev.10"
	pairVersion        = "1.3.0-dev.11"
	tapVersion         = "1.3.0-dev.12"
	arrowsVersion      = "1.3.0-dev.13"
	stockHeadsVersion  = "1.3.0-dev.14"
	stockPeopleVersion = "1.3.0-dev.15"
	clipCatalogVersion = "1.3.0-dev.17"
	clipCatalogPatch   = "dc53eb348ae438cf2e74e6d09ceae65a6df3f479e75a42115de597d7170e3c28"
	stockGearVersion   = "1.3.0-dev.16"
	stockGearPatch     = "8c5c73a67264fb74c2da207e1839fa6e832b2778ade553e0fbffc3cfbb1edba6"
	stockPeoplePatch   = "f6d076b3260495fdd2ec9b82835a7ea94a3135785b7e5442991ae53b1840d41f"
	stockHeadsPatch    = "eb14dd0278fe6ed15b4d2b64ecf4d8142513a4fe066019ab2aefdd3380b9ef7d"
	arrowsPatch        = "24c6fca313865da8dd8dc57e6265d2c0733c4d1432539e74671ea2dad63ca3ed"
	tapPatch           = "8bec8e0c850ab9753746cd7c2b2a140b0fdd45c612eafea7e06b44d874766d48"
	pairPatch          = "a8f218ac665a2bf17f34fc8c17ede592f28ee85468d20cadc52bc9ec43affe7a"
	swapPatch          = "7ccd14655b2f7212c3fb35446d5dc7e592a962e690f1cc4a3e35cf7b3adc4213"
	containerPatch     = "ad1dcbb1f0c666c89afe11304348eef1a11533722bf3cccd7d89ab5e2e777f6d"
	labelsPatch        = "94937d1ba3b3a00d07d40186311bb962983d48e7fbec0ebfd9573bf1ac87859d"
	equipmentPatch     = "9652ab8f5efe2cfcd0d1decf88264209c9a2296a8172cb200994c4bbcffbd560"
	voiceCachePatch    = "842305ee56507fd8738c228a5a7621e95e63202692d2c91472e2c20f76783fe9"
	progressPatch      = "712b684ec7255b63c657aba8983b5cf0c31d5683d2fd9ba4c73b07e386257016"
	guardPatch         = "5cd9c8edeff8bea04328e98091d326dc0ddd90be2a566959a7826458a8dbe637"
	controlsPatch      = "05ef73284b7555ea4e04c5b7167845d0ccaf05538e39cfb06065812f32ec0e14"
	photoPatch         = "ef894ad0ee0dec38ee1cb4c42a12104a1845d7e5c5f7d2da13a9ebe674077d23"
	speechPatch        = "a86e2888e13ee739dcb3fd858e554242ba7b2068340b1ec1225149bb881f12e4"
)

// The experimental players have private version markers. Neither is
// accepted by normal installation or download verification.
const (
	testLens   = edgeVersion + "-photo.ef894ad0ee0d"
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
	variant := playerSchema(data, i.PlayerSHA, true)
	if variant == engineVersion {
		return ""
	}
	return variant
}

func combinedPlayer(version string) bool {
	return version == combinedVersion || version == controlsVersion || guardedPlayer(version)
}

func guardedPlayer(version string) bool {
	return version == guardVersion || version == progressVersion || version == voiceCacheVersion ||
		version == equipmentVersion || version == labelsVersion || version == containerVersion ||
		version == swapVersion || version == pairVersion || tapPlayer(version)
}

func tapPlayer(version string) bool {
	return version == tapVersion || version == arrowsVersion || supportsStockHeads(version)
}

// Check the complete patch set for each version, including during capability
// discovery. A version string alone cannot opt a player into the next schema.
func playerSchema(data []byte, sha string, allowExperiments bool) string {
	var doc map[string]string
	if sha == "" || json.Unmarshal(data, &doc) != nil {
		return ""
	}
	version := doc["spire"]
	want := map[string]string{
		"engine": "0.26.1", "spire": version, "commit": upstream, "sha256": sha,
		"patch_sha256": patch, "detail_sha256": detailPatch, "portraits_sha256": portraitPatch,
	}
	switch version {
	case engineVersion:
	case testLens, testSpeech:
		if !allowExperiments {
			return ""
		}
		want["edges_sha256"] = edgePatch
	case edgeVersion:
		want["edges_sha256"] = edgePatch
	case clipCatalogVersion:
		want["clip_catalog_sha256"] = clipCatalogPatch
		fallthrough
	case stockGearVersion:
		want["stock_gear_sha256"] = stockGearPatch
		fallthrough
	case stockPeopleVersion:
		want["stock_people_sha256"] = stockPeoplePatch
		fallthrough
	case stockHeadsVersion:
		want["stock_heads_sha256"] = stockHeadsPatch
		fallthrough
	case arrowsVersion:
		want["arrows_sha256"] = arrowsPatch
		fallthrough
	case tapVersion:
		want["tap_sha256"] = tapPatch
		fallthrough
	case pairVersion:
		want["pair_sha256"] = pairPatch
		fallthrough
	case swapVersion:
		want["swap_sha256"] = swapPatch
		fallthrough
	case containerVersion:
		want["container_sha256"] = containerPatch
		fallthrough
	case labelsVersion:
		want["labels_sha256"] = labelsPatch
		fallthrough
	case equipmentVersion:
		want["equipment_sha256"] = equipmentPatch
		fallthrough
	case voiceCacheVersion:
		want["voice_cache_sha256"] = voiceCachePatch
		fallthrough
	case progressVersion:
		want["progress_sha256"] = progressPatch
		fallthrough
	case guardVersion:
		want["guard_sha256"] = guardPatch
		fallthrough
	case controlsVersion:
		want["controls_sha256"] = controlsPatch
		fallthrough
	case combinedVersion:
		want["edges_sha256"] = edgePatch
		want["photo_sha256"] = photoPatch
		want["speech_sha256"] = speechPatch
	default:
		return ""
	}
	if !maps.Equal(doc, want) {
		return ""
	}
	return version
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

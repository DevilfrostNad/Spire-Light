package mods

import (
	"errors"
	"strings"
)

type pinnedFile struct {
	size   int64
	sha256 string
}

type textureSet struct {
	id, name, version, author, url string
	files                          map[string]pinnedFile
}

// Exact contents of flat, unpacked releases. No archive extractor,
// downloads, installer scripts or third-party assets ship with the launcher.
var textureSets = [...]textureSet{
	{
		"ds-k1-2056", "Protocol Droid HD", "1.0.0", "Dark Hope",
		"https://deadlystream.com/files/file/2056-protocol-droid-hd/",
		map[string]pinnedFile{
			"c_drdprot01.tga": {16777260, "93fe462de96090b9183445c7a54f9456259189a7d5e49aa42637559058dc09b4"},
			"c_drdprot02.tga": {16777260, "2e84bb304dd73e962edb8bc3fd17d336ab6813b5519e0c9d65d9804ae1dae132"},
			"c_drdprot03.tga": {16777260, "14d4c052a094d88762f7948d29c82fac3bef5c48761f5a56085d929203b55e96"},
			"c_drdprot04.tga": {16777260, "4375debb693d30d6fde5543e8c79ed1d15c7b3bb1d7f5919d0ff933609ef761d"},
		},
	},
	{
		"ds-k1-260", "Hi-Res Beam Effects", "2.0", "Darth InSidious",
		"https://deadlystream.com/files/file/260-k1-hi-res-beam-effects/",
		map[string]pinnedFile{
			"fx_beam01.tga":    {416853, "fef4b49167d63a796f6cccdce8c5cdf97f141ae89a177d63bc51779185302637"},
			"fx_beam02.tga":    {416853, "fef4b49167d63a796f6cccdce8c5cdf97f141ae89a177d63bc51779185302637"},
			"fx_beam03.tga":    {421625, "b81b5ef522814ba182ff5e45c9d66d4f5e58ca776bb9fa70c940a8adc327dc9e"},
			"fx_drain.tga":     {363994, "bb199d073ab6742bca459b7ecd14dfa3badd93026739fd319d8767e93d2f6dc1"},
			"fx_lightning.tga": {518627, "3645bda08723b36c9cad1516373426caa395a97ecc5e5b248ee09329f54e0fea"},
			"readme.txt":       {1748, "66b81e03764482db9d92bf5c38946b2904626fae3232dd04969f52eb5997d3db"},
		},
	},
	{
		// Base K1 head and portrait textures only, without ExtraDark_Variant.
		"ds-k1-2697", "Brunette PFHC01", "1.0.1", "Effix(ian)",
		"https://deadlystream.com/files/file/2697-k1-effixians-brunette-pfhc01-reskin/",
		map[string]pinnedFile{
			"pfhc01.tga":     {1048620, "9fc912676b663c911bbf266851b22cc8292261e9ce160dead0b0135351286ad3"},
			"pfhc01d.tga":    {1048620, "fed42cf1adc4e40f189f7719b72e92be4c383a12b03b7efd58348bfc91aa43fe"},
			"pfhc01d1.tga":   {1048620, "9fc912676b663c911bbf266851b22cc8292261e9ce160dead0b0135351286ad3"},
			"pfhc01d2.tga":   {1048620, "258bbc345b9d482fd4bd7fa1f286f2cc006b4214f8fe462953ad0419a5e50eff"},
			"pfhc01d3.tga":   {1048620, "0e03ceff503a3870ee5706c2b751eead7bea64e0ad50e671bc97e60bf72d0d3d"},
			"po_pfhc1.tga":   {49196, "01ddf10105142e088a75cbf8f937a880f7353108096bad8a294994365d5b3024"},
			"po_pfhc1d.tga":  {49196, "a213def656a9fc3e34d163768e73cdb68af8b2f9229bd1e15396a4354fc4a00a"},
			"po_pfhc1d1.tga": {49196, "04e591f4f86a64a5f4598a4f1e56a6c836400ea509b922f1fc6c7b80266e434f"},
			"po_pfhc1d2.tga": {49196, "7f6064dc5ceb99b703513d0126a22b10df80cfcfc5fe44ac7f2afffaf99b6690"},
			"po_pfhc1d3.tga": {49196, "fd87854649c108da36b3d9f3c965183510b4d989e01730833b8459b091bf9cf0"},
		},
	},
}

// Match the complete inventory before opening any payload. Transfer checks
// the bytes as they enter staging. Later launches verify the catalog digest.
func textureFolder(input []part, sets []textureSet) ([]part, error) {
nextSet:
	for _, s := range sets {
		if len(input) != len(s.files) {
			continue
		}
		parts := []part{legacyManifest(s.id, s.name, s.version, s.author, s.url)}
		seen := make(map[string]bool, len(input))
		for _, p := range input {
			key := strings.ToLower(p.name)
			pin, ok := s.files[key]
			if !ok || seen[key] || p.size != pin.size || pin.sha256 == "" {
				continue nextSet
			}
			seen[key] = true
			p.pinnedSHA256 = pin.sha256
			p.name = key
			if key != "readme.txt" {
				p.name = "Override/" + key
			}
			parts = append(parts, p)
		}
		return parts, nil
	}
	return nil, errors.New("Не найден mod.toml. Выберите мод KJK или папку с файлами одного набора без подпапок и посторонних файлов. Поддерживаются Protocol Droid HD 1.0.0, Hi-Res Beam Effects 2.0 и Brunette PFHC01 1.0.1 (10 TGA без ExtraDark_Variant).")
}

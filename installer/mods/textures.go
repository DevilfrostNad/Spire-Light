package mods

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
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
		// The optional ExtraDark_Variant replaces four of these files.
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
	{
		// Main archive. The optional normal maps remain a separate layer.
		quanonID, "Quanon's Ebon Hawk Interior", "1.0.0", "Quanon", quanonURL,
		map[string]pinnedFile{
			"leh_antibump.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_bed01.tga":        {16777260, "a0f7be2772561ed2ab9bedc504e36a66337005cc3c5c2ab5b0dbd57ffeee2de5"},
			"leh_bedtext01.tga":    {4194348, "345d6730d92d7b35b78476663464c1eb483b7ed043c1c8ba291e46d7bb2f41bb"},
			"leh_bike.tga":         {16777260, "c9c709573e8430af706124d042405c00025f89a7b8b7741d5f7d20b02428f56c"},
			"leh_bike.txi":         {23, "d2bf461ef77e02e6db43ca09c46c883d26531b672acf590d54f0c98a852a2ea6"},
			"leh_blwall01.tga":     {4194348, "8029728f3043e3762e80a9c47edb90e2f55f822f5ea858f42c73e920e02de624"},
			"leh_blwall02.tga":     {4194348, "862e993e08b43d0db212d765a336720793640cf023e33198b0af8cf44de8275b"},
			"leh_blwall03.tga":     {4194348, "7da9b3be149f2b015a2807a08fc32e2688473b2bc78d20718cd46045898463f0"},
			"leh_blwall04.tga":     {1048620, "5f048602c4a5b13a5ed58a5058ecf810ee7a614d1d38d1a825cd988c9c9b2555"},
			"leh_blwall04.txi":     {28, "f58587df0f6ef15c881fa6fed5accc5ba2899ffadc3a4d78ef00787010724956"},
			"leh_blwall04b.txi":    {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_blwall05.tga":     {4194348, "fc5465fabce2535ff1391d89d8bc28812377f86ae50119255ed858a090974698"},
			"leh_blwall05.txi":     {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_blwall05b.txi":    {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_blwall05b2.txi":   {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_brwall01.tga":     {4194348, "948f779be92e0128a0e64be4394c835fec8372cd9bb10de162552d6a6128e731"},
			"leh_brwall02.tga":     {4194348, "76e3a9af9679cfaeb4e5daf1576274aae347ab13b017a71df8f544bf81ad8553"},
			"leh_brwall03.tga":     {4194348, "56f3d7a94a0c7ad20ef391ae53bd00ea929715fee967fe51e85bdf5b42151194"},
			"leh_brwall03.txi":     {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_brwall03b.txi":    {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_brwall03b2.txi":   {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_cabstrut.tga":     {4194348, "892bb5a9f2c5ddf062e3c1bd09925fe5acf2b546efa2f25e2042eb8f5c5a3ffe"},
			"leh_cockscreens.tga":  {16777260, "d009d338e252a4a9e4c54a30ff87f3fc60549aeb8cffb15a2293fab9227e59e4"},
			"leh_console1.tga":     {16777260, "2dbef84bf4007e35a1c1f750d39598cb32fa6beb657e314945bd7b84ddd68539"},
			"leh_cyanglow.tga":     {262188, "d3bffc754b4d97af00c7c06d07b8c7bb4911925a49334b4502341d11c6d95668"},
			"leh_dfrm1.tga":        {4194348, "6efb1c61a67fa34daff8a0e0a5d650cb97036415867214ccd3fc0b6a78199a89"},
			"leh_dr01.tga":         {16777260, "a1d3737d31c8c54ca9d54a054ff924d8e9a19a4960f7611c4dc27e1fc1071324"},
			"leh_ehawk01.tga":      {67108908, "85c65b47817318b966c8ae48134c3b1bb4a70ddf9df1619aa309b579913d1a05"},
			"leh_ehawk01.txi":      {169, "95151309f4621e40a592cc3af6f89bd9203caf9702ba1efa2206c199be26d202"},
			"leh_eng01.tga":        {4194348, "2dc38534b12677290514b57803510edd99c964f6a07a9a18ca082a65cb92bf96"},
			"leh_eng01b.txi":       {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_floor01.tga":      {16777260, "1eafe1fc7d4ec4919055dbdf4d67160f003aef6e5ee5868d37e28df181ec8958"},
			"leh_floor03.tga":      {16777260, "59ed82346016c4be4ae29f82324c037eb3e09974347696e2e7a2aaccdd7289d9"},
			"leh_floor05.tga":      {4194348, "58174303f4e3c1935ee4d55dee63b186df646201a7042c5ec3223c09c9bc4162"},
			"leh_floor05.txi":      {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_floor05b.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_floor06.tga":      {4194348, "d4797cf73f2c2e55af5043cb53cba36c518a54227dc6866823654a30c121f7f9"},
			"leh_floor06.txi":      {56, "fd9ccc613fb2cd737d714e21ca9834c5f8d7d00502ef41e9bbd63b0901ec2f1a"},
			"leh_floor06b.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_floorpan.tga":     {4194348, "997a2e83252acecc99a1d2f3ce66b5212cf19328168805136ef2a0d3903b6262"},
			"leh_genericfurn1.tga": {16777260, "e184dbd94d953a186be218002b3f0a74389a908e1c48f17cec8f30e602f14072"},
			"leh_genericfurn2.tga": {16777260, "217af68e0f2453aa4956e6f9f17cfc766634ca269640c4e8995a7e63c93e31a0"},
			"leh_glass01.tga":      {1048620, "6add43c24e86526d029dd7d7a4f8c4580d4aef38f97e6ae51da33c6ca23e039b"},
			"leh_glasstest.tga":    {1048620, "b1d664506e0ac91fa41d51c69f0c8232cca58a81392ca484320317a277218992"},
			"leh_greysmall.tga":    {262188, "db56864e2f2d2c9d8eaa8c630aa1147763075ac72d5475a5bb6fee193e53e13d"},
			"leh_grwall01.tga":     {4194348, "e3a8daec580061722eaf0657069bf0b6ab4e5b97673c21ffe710a2a340fc8230"},
			"leh_grwall01.txi":     {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_grwall01b.txi":    {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_grwall02.tga":     {4194348, "b0a99b933615ade9e92185337c5f00a24a5e6dd641a696e47942a2be37d222cb"},
			"leh_grwall02.txi":     {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_grwall03.tga":     {4194348, "25258fe322ec69df8effada1ff58581171993f214b03f96b550befd43176e67c"},
			"leh_grwall03.txi":     {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_light01.tga":      {262188, "223b0c21b76a73a6d852ef9e21812eabc0f5c48bda597468032d2b144dfee05e"},
			"leh_light02.tga":      {1048620, "45ea17e6866d3e04c35cf62b33e97e8d8113df19682ca97ec51accfc0921c518"},
			"leh_light03.tga":      {1048620, "ea309ce2495070fbf8699e1469b2f868702b423b585e574d9fe0fdd41aee59e9"},
			"leh_light04.tga":      {1048620, "ca49667b65026c86f4e32acdd9652ea6832a46a1b4d503c9476b58629140c171"},
			"leh_light05.tga":      {1048620, "edc902309e611679bc046ef34816ff0918c7dce16da7c976aa3340ae94f0da1d"},
			"leh_panel02.txi":      {17, "006985a7d91815368654be788c9577d7747c3567efab1e7bb729a08b964ea781"},
			"leh_pipe01.tga":       {262188, "f463cfc3a95991b309d4b2ff9b42a7f0900862d0c87dd159791b16ecc2d4aaef"},
			"leh_pipe02.tga":       {262188, "9a5c0cd28967c79e5d014b83bc0cf1a270a359631340417420110a774205d5d9"},
			"leh_pipe03.tga":       {1048620, "30f5ebc6f46b59fa58908507d2164e86df7134d028588cb66aaefb277901e119"},
			"leh_pipewall.tga":     {1048620, "fea1289e9502a4c144dce8bde56a6643a2cefe9bb19d490cbaeedbd7d0908c10"},
			"leh_pipewall.txi":     {19, "42f942e3e752efa141b72aa67e326e5dd7591dafb51944d75e9c57ec6877cd66"},
			"leh_pipewallb.txi":    {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_scre01.tga":       {3145772, "70a9c3ceac965d53457ca2d05fb8f9e3dc1d8edccbb9a871546c136e62807313"},
			"leh_scre02.tga":       {3145772, "a51fe4620a6adc810b39157cbac56e5453c2b1775d52bd4f59cca648a8d43bdc"},
			"leh_scre03.tga":       {786476, "e51b84931660fac4985e026868bdeb4916a9beb10184226b02dace9d593e2c35"},
			"leh_scre03xxx.tga":    {1048620, "ce8eea2225e8108a4858e4812417d11191f8c8a4efe747f6471054f3c499cf56"},
			"leh_testscreen1.tga":  {4194348, "4c02a5838e96b9b78554dd38fe214c614da5689545348d1cc01c1bf2c80dd8b8"},
			"leh_wall01.txi":       {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_wall01b.txi":      {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_wall01b2.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_wall02.tga":       {4194348, "8ffbe8364cac367c8d2656f256e72fbf6331c8644e3c587f057dc95465454746"},
			"leh_wall02.txi":       {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_wall02b.txi":      {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_wall02b2.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_wall03.tga":       {4194348, "3192d8ad17b219d950376a365d15e360ec0299d42ea0f6abf1b5ac8bef73dce4"},
			"leh_wall03.txi":       {26, "4b9307b430891abb901f228ca9a9f56ead0ca77db83f58cf6c78873ed04b50ec"},
			"leh_wall03b.txi":      {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"leh_wall03b2.txi":     {80, "6486689bff3c3f75f1c3e82bd5694f43250843088755517f27adf5bb38088d82"},
			"readme.txt":           {2632, "5bdfcbb63f7c1b9bb87ce08d2acba7f07a8ba7b8e3975c76e2a5cff6ffa1810c"},
		},
	},
	quanonNormals,
}

// ExtraDark replaces both heads and both portraits for the final two
// transitions. Names and lengths are identical to the base release.
var effixDarkHashes = map[string]string{
	"pfhc01d.tga":    "a6e90888fb2f6ed41491662801f798382a515c7c7c7a2691230f00a1d8a54e0e",
	"pfhc01d3.tga":   "17c3b2d7a5985bf54cf6a7c2d9debc865ff0b7059ec17ce743783f18f562c492",
	"po_pfhc1d.tga":  "370b24b113dfce0fd52d06cd4137c81e52698f6ffc1b30b82f785457a18c31f7",
	"po_pfhc1d3.tga": "6e52413da8fce7da1cc0d2acddc1500b9ccef9883b8de31fa0a07320a1b2427c",
}

// Match the complete inventory before opening any payload.
func textureInventory(input []part, sets []textureSet) (textureSet, []part, error) {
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
		return s, parts, nil
	}
	return textureSet{}, nil, errors.New("Не найден mod.toml. Выберите мод KJK или папку с файлами одного набора без подпапок и посторонних файлов. Поддерживаются Protocol Droid HD 1.0.0, Hi-Res Beam Effects 2.0, Brunette PFHC01 1.0.1 (10 TGA обычного варианта или ExtraDark) и интерьер Quanon 1.0.0 (48 TGA, 32 TXI и Readme.txt) с отдельной папкой NormalMaps (15 TPC).")
}

// Select one complete set of pins using a small portrait. Transfer still
// verifies all ten files, including the portrait, as they enter staging.
func textureFolder(input []part, sets []textureSet) ([]part, error) {
	s, parts, err := textureInventory(input, sets)
	if err == nil && s.id == quanonNormalsID {
		return quanonParts(parts)
	}
	if err != nil || s.id != "ds-k1-2697" {
		return parts, err
	}
	const key = "po_pfhc1d.tga"
	for _, p := range parts[1:] {
		if p.name != "Override/"+key {
			continue
		}
		src, err := p.open()
		if err != nil {
			return nil, err
		}
		defer src.Close()
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(src, p.size+1))
		if err != nil {
			return nil, err
		}
		if n != p.size {
			return nil, errors.New("Изменился размер портрета PO_PFHC1d.tga.")
		}
		switch hex.EncodeToString(hash.Sum(nil)) {
		case p.pinnedSHA256:
			return parts, nil
		case effixDarkHashes[key]:
			parts[0] = legacyManifest(s.id, s.name+" ExtraDark", s.version, s.author, s.url)
			for i := range parts {
				if pin, ok := effixDarkHashes[strings.TrimPrefix(parts[i].name, "Override/")]; ok {
					parts[i].pinnedSHA256 = pin
				}
			}
			return parts, nil
		}
		break
	}
	return nil, errors.New("Не удалось подтвердить SHA-256 портрета PO_PFHC1d.tga. Выберите полный набор Effix 1.0.1.")
}

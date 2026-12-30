<p align="center">
  <img src="assets/spire-light.jpg" width="100%" alt="Spire Light cover illustration. Starlight through the viewport of a Republic ship.">
</p>

<p align="center">
  <strong>ENDAR SPIRE</strong>　·　KOTOR I　·　KJK 0.26.1　·　<strong>ALPHA 0.1.0</strong>
</p>
<p align="center">
  <a href="../README.md">Русский</a>　·　<a href="#installation">Installation</a>　·　<a href="../LORE.md">Art direction (RU)</a>　·　<a href="../source/README.md">Build guide (RU)</a>
</p>

**Spire Light** reworks the way light falls on the decks, doors and displays of the Endar Spire in *Star Wars: Knights of the Old Republic*. Light catches the seams between deck plates and breaks up across brushed metal. Cooler tones in the starting section give way to a warmer glow near the escape pods.

Both sections keep the original models, markings and colour textures. The [art direction](../LORE.md) follows the technology and events of the Old Republic era as depicted in the first game.

## Downloads

| Build | Features | ZIP size |
| :--- | :--- | ---: |
| **[↓ Full](https://github.com/DevilfrostNad/Spire-Light/raw/main/dist/0.1.0/Spire-Light-Full-0.1.0.zip)** | 57 maps up to 1024 × 1024. Deck parallax, clear coat on painted surfaces and volumetric haze. | 12.6 MiB |
| **[↓ Lite](https://github.com/DevilfrostNad/Spire-Light/raw/main/dist/0.1.0/Spire-Light-Lite-0.1.0.zip)** | 55 maps up to 512 × 512. Surface detail, highlights and panel glow without parallax, clear coat or extra haze. | 3.7 MiB |

[All files](../dist/0.1.0/) · [SHA-256 checksums](../dist/0.1.0/SHA256SUMS)

> **Alpha status.** Both packages were rebuilt from source and matched their checksums. In-game testing and performance measurements are still pending. The cover is an artistic illustration.

## Installation

1. Install your copy of **KOTOR I** and the [KJK engine](https://github.com/kjk-engine/kjk). Download one ZIP above.
2. In the KJK launcher, choose your KOTOR I profile. Select **Mods → Add** and choose the ZIP without extracting it. Enable one build at a time.
3. Set **Lighting → Enhanced** and enable **PBR**. The **Medium** preset is a good starting point.
4. Launch the game through KJK. Load a save aboard the Endar Spire or start a new game.

For haze in **Full**, set **Volumetrics** to Low or High and select TAA or FSR. Try **SSR → Half** for reflections on painted floors. To uninstall, disable the mod in your profile and restart the game.

## One deck plate, two light angles

![Deck plate lit from the upper left and lower right, followed by its normal and height maps](assets/deck.png)

*From left to right — upper-left light, lower-right light, normal map and height map. The material viewer renders the Full build’s `lhr_flr01` on a neutral surface.*

[**↓ Download the interactive material viewer**](https://github.com/DevilfrostNad/Spire-Light/raw/main/dist/0.1.0/Spire-Light-Materials.html) · HTML, 14.7 MiB · Russian interface

Save the HTML file and open it locally in a browser. Drag a finger or mouse over any of eight samples to move the light. You can also inspect roughness, metalness, emission and height separately. The viewer works offline without game files.

<details>
<summary><strong>Compatibility and troubleshooting</strong></summary>

Spire Light targets 25 materials and eight light types across `end_m01aa` and `end_m01ab`. Surfaces or lights in other areas may also change if they reuse the same `lhr_*` names.

KJK uses the last matching `looks` file in the load order. If an effect is missing, check Enhanced lighting and temporarily disable other mods for these areas. MSAA 2× and 4× disable volumetric haze.

</details>

## Help test the mod

A pair of screenshots from the same camera position with the mod off and on is especially helpful. If you see misaligned seams, blown-out displays or frame drops, [open an issue](https://github.com/DevilfrostNad/Spire-Light/issues/new) with the location, KJK version, Full or Lite build, GPU and graphics settings.

---

*An unofficial fan project. The packages contain no original game assets.*

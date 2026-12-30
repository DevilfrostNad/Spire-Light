<p align="center">
  <img src="assets/spire-light.jpg" width="100%" alt="Spire Light cover illustration. Starlight through the viewport of a Republic ship.">
</p>

<p align="center">
  <strong>SPIRE LIGHT</strong>　·　KOTOR I　·　KJK 0.26.1　·　<strong>DIALOGUE 0.3.0</strong>
</p>
<p align="center">
  <a href="../README.md">Русский</a>　·　<a href="#installation">Installation</a>　·　<a href="../LORE.md">Art direction (RU)</a>　·　<a href="../source/README.md">Build guide (RU)</a>
</p>

**Spire Light** improves the graphics of the first *Star Wars: Knights of the Old Republic* in KJK. The [Endar Spire packages](#downloads) install through the launcher. The 0.3.0 dialogue experiment requires a custom KJK build.

Spire Light keeps the original models, markings and colour textures. The [art direction](../LORE.md) follows the technology and events of the Old Republic era as depicted in the first game.

## Dialogue lighting · 0.3.0 experiment

![A neutral mannequin lit with one body sample and with a second head sample](assets/indirect-v03.png)

*Illustrative model with synthetic lighting. On the left, the entire figure uses indirect light sampled at the chest. On the right, a second reading lights the face above the edge of the shadow. In-game captures are still pending.*

[**↓ Interactive model**](../dist/0.3.0/Spire-Light-Indirect.html?raw=true) · [**↓ Source patch and tools**](../dist/0.3.0/Spire-Light-Dialogue-K1-0.3.0.zip?raw=true) · [Build guide (RU)](../experimental/lighting/README.md) · [SHA-256](../dist/0.3.0/SHA256SUMS)

The combined patch samples indirect light at the heads of up to two nearby K1 dialogue participants and blends it across the neck. Rooms without suitable hybrid probes retain the body reading. The previous camera cut fix is included.

The [Taris cantina comparison tool](../testing/taris/README.md) captures the same line and simulation tick twice, with the feature off and on. It writes a local split view. Patch application and reversal were verified against KJK 0.26.1. Rust compilation, shader validation on hardware and in-game tests are pending.

## Downloads

**Endar Spire 0.2.0** reworks the decks, doors and displays of both sections. Cooler tones in the starting section give way to a warmer glow near the escape pods.

| Build | Features | ZIP size |
| :--- | :--- | ---: |
| **[↓ Full](../dist/0.2.0/Spire-Light-Full-0.2.0.zip?raw=true)** | 57 maps up to 1024 × 1024. Deck parallax, clear coat on painted surfaces and volumetric haze. | 13.9 MiB |
| **[↓ Lite](../dist/0.2.0/Spire-Light-Lite-0.2.0.zip?raw=true)** | 55 maps up to 512 × 512. Surface detail, highlights and panel glow without parallax, clear coat or extra haze. | 3.9 MiB |

[All 0.2.0 files](../dist/0.2.0/) · [SHA-256 checksums](../dist/0.2.0/SHA256SUMS) · [0.1.0 archive](../dist/0.1.0/)

> **Alpha status.** Both packages were rebuilt from source and matched their checksums. In-game testing and performance measurements are still pending. The cover is an artistic illustration.

## Installation

1. Install your copy of **KOTOR I** and the [KJK engine](https://github.com/kjk-engine/kjk). Download one ZIP above.
2. In the KJK launcher, choose your KOTOR I profile. Disable 0.1.0 if installed. Select **Mods → Add** and choose the ZIP without extracting it. Enable one build at a time.
3. Set **Lighting → Enhanced** and enable **PBR**. The **Medium** preset is a good starting point.
4. Launch the game through KJK. Load a save aboard the Endar Spire or start a new game.

For haze in **Full**, set **Volumetrics** to Low or High and select TAA or FSR. Try **SSR → Half** for reflections on painted floors. To uninstall, disable the mod in your profile and restart the game.

## What changed in 0.2.0

![Deck, door, metalness masks and the three instrument lighting patterns](assets/materials-v02.png)

*Full samples from the viewer. The top row shows a deck plate, a door and two metalness masks. White marks exposed metal. The bottom row shows three emission maps at 4× gain for visibility, then the third panel under neutral lighting.*

- **Instruments.** The share of pixels with added emission fell from 94% to 30–36% across the three Full maps. Each pattern leaves the centre clear for the original graphics. Alignment still needs checking on the bridge.
- **Doors and decks.** Painted panels, bare metal guides and matte seals have distinct finishes. Roughness no longer extends past the ends of grooves. Both areas use less bloom.
- **Lite.** Downsampling adjusts roughness for fine changes in surface angle and averages emission in linear light.

[**↓ Download the interactive material viewer**](../dist/0.2.0/Spire-Light-Materials.html?raw=true) · HTML, 5.9 MiB · Russian interface

Save the HTML file and open it locally in a modern browser. Choose any of the 25 materials, drag to move the light, then switch between Full and Lite at the same angle. The offline preview shows the maps on a neutral surface. The actual result depends on KJK and the game textures.

<details>
<summary><strong>Compatibility and troubleshooting</strong></summary>

Spire Light targets 25 materials and eight light types across `end_m01aa` and `end_m01ab`. Surfaces or lights in other areas may also change if they reuse the same `lhr_*` names.

KJK uses the last matching `looks` file in the load order. If an effect is missing, check Enhanced lighting and temporarily disable other mods for these areas. MSAA 2× and 4× disable volumetric haze.

</details>

## Help test the mod

The [capture script](../testing/scenes/README.md) targets the hall and bridge in the first section. Check the second section manually. The [dialogue camera experiment](../experimental/dialogue/README.md) requires a custom KJK build and is separate from both ZIPs.

A pair of screenshots from the same camera position with the mod off and on is especially helpful. If you see misaligned seams, blown-out displays or frame drops, [open an issue](https://github.com/DevilfrostNad/Spire-Light/issues/new) with the location, KJK version, Full or Lite build, GPU and graphics settings.

---

*An unofficial fan project. The packages contain no original game assets.*

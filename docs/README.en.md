<p align="center">
  <img src="assets/spire-light.jpg" width="100%" alt="Spire Light cover illustration. Starlight through the viewport of a Republic ship.">
</p>

<p align="center">
  <strong>SPIRE LIGHT</strong>　·　KOTOR I　·　KJK 0.26.1　·　<strong>WINDOWS LAUNCHER 1.2.0</strong>
</p>
<p align="center">
  <a href="../README.md">Русский</a>　·　<a href="#downloads">Endar Spire</a>　·　<a href="#dialogue-lighting--030-experiment">Dialogue</a>　·　<a href="../LORE.md">Art direction (RU)</a>　·　<a href="../source/README.md">Build guide (RU)</a>
</p>

**Spire Light** improves the graphics of the first *Star Wars: Knights of the Old Republic* in KJK while preserving the original [art direction (RU)](../LORE.md).

## Windows x64 setup

**[↓ Spire-Light-Setup-1.2.0-x64.exe](https://github.com/DevilfrostNad/Spire-Light/releases/download/v1.2.0/Spire-Light-Setup-1.2.0-x64.exe)**　·　[Release and SHA-256](https://github.com/DevilfrostNad/Spire-Light/releases/tag/v1.2.0)　·　[Illustrated guide (RU)](../installer/README.md)

1. Install both **KOTOR I and KOTOR II**. Classic combat is the default on a fresh install. The optional Jedi Academy mode requires Jedi Academy.
2. Open the Russian-language EXE and check both Steam paths. Select **Установить** to install or **Обновить установку** to upgrade an existing copy.
3. Click **Открыть лаунчер → Играть**. Complete the first KJK import with **Import and play** if prompted. The **Spire Light** shortcut opens the launcher from then on.

<p align="center">
  <a href="../installer/README.md"><img src="assets/launcher-v12.png" width="900" alt="Spire Light launcher showing Balanced graphics, Classic KOTOR and the primary KOTOR I installation"></a>
</p>

**Моды → Каталог модов** downloads JCarter426's [Republic Soldier Fix](https://github.com/JCarter426/KOTOR1-Republic-Soldier/releases) from the author under [CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/) and offers two optional Spire Light add-ons. **Русификаторы → Скачать перевод** downloads the official Russian localization ZIP from the authors’ public Yandex Disk link. Run the translation installer yourself in a separate KOTOR I copy, then select that folder. Voice playback in KJK still needs verification.

**Обновления → Автообновление** enables automatic upgrades on launcher startup. Stable Spire Light installers include the compatible patched KJK and core packs. Subscribed catalog mods and previously downloaded translation archives update separately. The launcher checks GitHub and Yandex SHA-256 digests. Steam handles the games, with local Steam manifest checks and optional public branch comparison via SteamCMD.net. Manually imported mods are never silently replaced.

The EXE includes KJK 0.26.1 with five rendering changes, Endar Spire Full and Lite, Dantooine Haze and the character importer. Get community packs and translations separately from their authors. To uninstall, run the downloaded installer again and select **Удалить**. Saves remain under `%LOCALAPPDATA%\SpireLight\User\saves`. The EXE is unsigned. Windows tests cover installation and the interface with synthetic game directories. Visual quality and performance still need testing with game data.

---

The sections below cover individual components and manual setup. Skip these steps if you used the combined installer.

## Community character packs · 0.8.0

**[↓ Local pack builder](../dist/0.8.0/Spire-Light-Characters-K1-0.8.0.zip?raw=true)** · [Source mods and setup (RU)](../source/characters/README.md) · [Endar Spire checks (RU)](../testing/characters/README.md) · [SHA-256](../dist/0.8.0/SHA256SUMS)

Use your own KOTOR I downloads to build a single KJK mod. Choose Republic uniforms, Trask’s head, supported player heads and clothing or a dedicated Carth head replacement. Bastila and Dorak are optional. The uniform selection leaves the player’s outfit alone.

Extract the ZIP and open **Start-Windows.cmd** with Python 3.11+ and Tk installed. Click an author’s name to visit the source, then select a local folder or ZIP. The Russian buttons **Проверить → Собрать → Добавить в KJK** check, build and add the pack to your active K1 profile. For the CLI, run `python3 -B source/characters/integrate.py --help`. No engine rebuild is needed.

This toolkit ships without game assets or community downloads. [Tests on synthetic inputs (RU)](../source/characters/VALIDATION.md) cover the builder and KJK manager libraries. Real archives, rendered appearance and animation still need in-game testing.

## Faces, hair and clothing · 0.7.0

**[↓ Interactive 3D comparison](../dist/0.7.0/Spire-Light-Models.html?raw=true)** · [↓ KJK patches and tools](../dist/0.7.0/Spire-Light-Models-K1-0.7.0.zip?raw=true) · [Build guide (RU)](../experimental/models/README.md) · [SHA-256](../dist/0.7.0/SHA256SUMS)

The character pass rounds curved edges on compatible player and NPC faces, fixed hair and the player's standard clothing. It keeps existing vertices, facial animation bones and costume textures. Meshes driven by hair and cloth physics are excluded.

![Two views of the original test portrait after refinement, with wireframe on the right.](assets/models-v07.png)

*Both views show the refined test portrait. Download the standalone HTML and open it locally for a synchronised comparison of the original and refined meshes. [Methods and limitations (RU)](../experimental/models/VALIDATION.md).*

**Rebuild KJK 0.26.1 and set `KJK_SPIRE_MODELS=on` before launch.** The pass defaults to off. Use `face`, `hair` or `cloth` to isolate one group. Choose `--mode all` for all five engine patches on a clean checkout, or `--mode models` for geometry alone or an upgrade from the combined 0.6.0 patch.

The [capture tool (RU)](../testing/models/README.md) targets the opening aboard the Endar Spire. The pass runs across KOTOR I when enabled. In-game footage and frame rates remain unverified.

## Volumetric lighting · 0.6.0

**[↓ KJK patches and tools](../dist/0.6.0/Spire-Light-Volumetrics-K1-0.6.0.zip?raw=true)** · [Build and upgrade (RU)](../experimental/volumetrics/README.md) · [↓ Interactive model](../dist/0.6.0/Spire-Light-Volumetrics.html?raw=true) · [SHA-256](../dist/0.6.0/SHA256SUMS)

As you turn in a cantina, a bright lamp off to one side can displace the light in front of you. Spire Light now checks the reach of each lamp or blade against the camera view before assigning the 10 slots on Low or 16 on High. Priority falls smoothly at the edges. Light positions and colours stay intact.

![Five slots go to lights outside the view on the left. On the right all ten overlap the view.](assets/volumetrics-v06.png)

*Synthetic example with 59 lamps. Light A overlaps the view, while the nearer B falls outside it. We checked the model against the Rust implementation at every degree from 0° to 180°.*

<details>
<summary><strong>Local scattering in the test scene</strong></summary>

![False-colour scattering on Low and High with a shared intensity scale.](assets/scattering-v06.png)

The local scattering loop from KJK ran on the same set of lights with a shared false-colour scale across the four panels. The patch preserves the original light colours in game. [Method and limitations (RU)](../experimental/volumetrics/VALIDATION.md).

</details>

**Rebuild KJK 0.26.1 to play.** Choose `all` for volumetrics, ocean reflections, grass and dialogue on a clean source tree. Choose `volume` for lighting only or to upgrade an existing combined 0.5.0 tree. The new selection runs in KOTOR I's standard volumetric pass. Fog grid areas keep their own lighting path.

The [capture tool (RU)](../testing/volumetrics/README.md) compares 14 pairs of frames in either Taris cantina or an Anchorhead combat test. In-game captures and frame rate measurements are pending.

## Manaan and Lehon · 0.5.0

**[↓ KJK patches and tools](../dist/0.5.0/Spire-Light-Water-K1-0.5.0.zip?raw=true)** · [Build and uninstall (RU)](../experimental/water/README.md) · [↓ Interactive model](../dist/0.5.0/Spire-Light-Water.html?raw=true) · [SHA-256](../dist/0.5.0/SHA256SUMS)

Watch the reflections of the pillars on Manaan and the shoreline on Lehon. Specular highlights and screen-space reflections now follow the same large waves. Reflections keep a quarter of the fine ripple detail, while highlights retain all of it. Water colour, shoreline geometry and foam thresholds stay intact.

![Two wave models with the same reflected pillar and highlight](assets/water-v05.png)

*Illustration from the interactive model. The ring marks the point where the angle between the two surface normals is measured. Pause the waves and move the marker to sample another point.*

**0.5.0 requires rebuilding KJK 0.26.1.** In the ZIP, choose `water` for ocean reflections or `all` to include Dantooine grass, dialogue lighting and camera cuts. Enable Enhanced, Modern Water and SSR Half or Full. See the [technical checks (RU)](../experimental/water/VALIDATION.md) and [capture tool (RU)](../testing/water/README.md). In-game testing and frame rate measurements are pending.

## Dantooine · 0.4.0

**[↓ Dantooine Haze for the Mods menu](../dist/0.4.0/Spire-Light-Dantooine-Haze-0.4.0.zip?raw=true)** · [Instructions (RU)](../source/dantooine/README.md) · [SHA-256](../dist/0.4.0/SHA256SUMS)

Soft haze begins at 32 m of view depth and picks up light from the distant scene. Choose your KOTOR I profile and select the ZIP via **Mods → Add**. Enable it and restart KJK with **Enhanced** lighting, **Low** or **High** volumetrics at positive strength, and **TAA** or **FSR** with MSAA off. This look applies only to `danm14aa`. A second mod supplying the same look can override it.

### Grass and fog · engine experiment

![Diagram of the KJK, Lite and Full fade profiles using the same sample field](assets/grass-v04.png)

*Illustrative model with fog disabled. At the gold 30 m mark, the labels give the mean fade multiplier. Each strip lists the distances assigned to four equally sized groups. In-game captures are pending.*

[**↓ Interactive model**](../dist/0.4.0/Spire-Light-Grass.html?raw=true) · [**↓ Source patch and tools**](../dist/0.4.0/Spire-Light-Grass-K1-0.4.0.zip?raw=true) · [Build guide (RU)](../experimental/grass/README.md) · [Capture guide (RU)](../testing/dantooine/README.md)

The separate patch needs a custom KJK build. It aligns static fog blending on grass and terrain. In **Lite**, roughly a quarter of the tufts fade out by 45 m. **Full** assigns a further quarter to the 60 m range. All remaining tufts fade out by 30 m. Wind still ends at 15 m. Use `KJK_SPIRE_GRASS=off`, `lite` (default) or `full` before launch. The Haze mod works independently.

**Alpha status.** Patch application and reversal were tested alone and alongside the 0.3.0 dialogue patch. The tools compare Haze on a stock client and grass profiles on a patched one. Tests used a simulated KJK process. [Combined patch checks (RU)](../experimental/water/VALIDATION.md).

## Dialogue lighting · 0.3.0 experiment

![A neutral mannequin lit with one body sample and with a second head sample](assets/indirect-v03.png)

*Illustrative model with synthetic lighting. On the left, the entire figure uses indirect light sampled at the chest. On the right, a second reading lights the face above the edge of the shadow. In-game captures are still pending.*

[**↓ Interactive model**](../dist/0.3.0/Spire-Light-Indirect.html?raw=true) · [**↓ Source patch and tools**](../dist/0.3.0/Spire-Light-Dialogue-K1-0.3.0.zip?raw=true) · [Build guide (RU)](../experimental/lighting/README.md) · [SHA-256](../dist/0.3.0/SHA256SUMS)

The combined patch samples indirect light at the heads of up to two nearby K1 dialogue participants and blends it across the neck. Rooms without suitable hybrid probes retain the body reading. The previous camera cut fix is included.

The [Taris cantina comparison tool](../testing/taris/README.md) captures the same line and simulation tick twice, with the feature off and on. It writes a local split view. Patch application and reversal were verified against KJK 0.26.1. [Combined patch checks (RU)](../experimental/water/VALIDATION.md).

## Downloads

**Endar Spire 0.2.0** reworks the decks, doors and displays of both sections. Cooler tones in the starting section give way to a warmer glow near the escape pods.

| Build | Features | ZIP size |
| :--- | :--- | ---: |
| **[↓ Full](../dist/0.2.0/Spire-Light-Full-0.2.0.zip?raw=true)** | 57 maps up to 1024 × 1024. Deck parallax, clear coat on painted surfaces and volumetric haze. | 13.7 MiB |
| **[↓ Lite](../dist/0.2.0/Spire-Light-Lite-0.2.0.zip?raw=true)** | 55 maps up to 512 × 512. Surface detail, highlights and panel glow without parallax, clear coat or extra haze. | 3.9 MiB |

[All 0.2.0 files](../dist/0.2.0/) · [SHA-256 checksums](../dist/0.2.0/SHA256SUMS) · [0.1.0 archive](../dist/0.1.0/)

> **Alpha status.** Both packages were rebuilt from source and matched their checksums. In-game testing and performance measurements are still pending. The cover is an artistic illustration.

## Endar Spire installation

1. Install your copy of **KOTOR I** and the [KJK engine](https://github.com/kjk-engine/kjk). Download either Full or Lite 0.2.0.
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

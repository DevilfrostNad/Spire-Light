<p align="center">
  <img src="assets/spire-light.jpg" width="520" alt="Spire Light">
</p>

<p align="center">
  A graphics mod and launcher for <strong>Knights of the Old Republic I</strong> on KJK.
</p>

<h3 align="center"><a href="https://github.com/DevilfrostNad/Spire-Light/releases/download/v1.3.0/Spire-Light-Setup-1.3.0-x64.exe">↓ Download Spire Light 1.3.0 for Windows x64</a></h3>

<p align="center">
  <a href="../installer/README.md">Illustrated guide (RU)</a> · <a href="https://github.com/DevilfrostNad/Spire-Light/releases/tag/v1.3.0">Release and SHA-256</a> · <a href="../README.md">Русский</a>
</p>

[**Try 1.5 Preview 1**](preview-1.5.md) · Optional detail for characters, clothing, armour, weapons and droids. Manual installation. Guide in Russian.

[Quick start](#quick-start) · [Source builds](#source-builds) · [In-game testing](#in-game-testing) · [Roadmap (RU)](../ROADMAP.md)

## Quick start

1. Install **KOTOR I and KOTOR II**. KJK uses the second game for its menus.
2. Open the Russian-language EXE and check both paths. Select **Установить** to install or **Обновить установку** to upgrade.
3. Select **Открыть лаунчер → Играть**. Choose **Import and play** for the first import and use the **Spire Light** desktop shortcut for future sessions.

Classic combat with tactical pause is the default. Real-time combat requires Jedi Academy.

| Task | Where to go |
| --- | --- |
| Install mods | [Catalog](../installer/README.md#моды) · [Nexus Mods](../installer/README.md#nexus-mods) |
| Restored quests and dialogue | [KotOR 1 Restoration](../installer/README.md#kotor-1-restoration) · experimental, separate saves |
| Download Russian text and voices | [Русификаторы → Скачать перевод](../installer/README.md#русификаторы) |
| Enable automatic upgrades | [Обновления → Автообновление](../installer/README.md#как-обновить-сменить-графику-или-удалить) |

<details>
<summary>Preview the launcher</summary>

<p>
  <a href="assets/launcher-v13.png"><img src="assets/launcher-v13.png" width="32%" alt="Home"></a>
  <a href="assets/nexus-v13.png"><img src="assets/nexus-v13.png" width="32%" alt="Nexus Mods"></a>
  <a href="assets/restoration-v13.png"><img src="assets/restoration-v13.png" width="32%" alt="KotOR 1 Restoration"></a>
</p>

</details>

## Source builds

**[1.5 Preview 2 for Windows x64 (RU)](preview-1.5-2.md#проверка-сборки)** · [Test installer and SHA256SUMS on GitHub Actions](https://github.com/DevilfrostNad/Spire-Light/actions/runs/53353958353) · Manual installation only. Includes [ocean whitecaps](../testing/water/README.md#пена-на-волнах), [gamepad settings](../installer/README.md#геймпад), [faster Classic pose evaluation](../experimental/motion/README.md#результаты-dev17), [optional flash control](../experimental/flashes/README.md), room midtones, [AgX shadow detail](field-tests.md#детали-теней-с-agx), [duplicate detection for Protocol Droid HD](../installer/README.md#моды), [30–120 FPS targets](../installer/benchmark/README.md#выбор-цели-fps), and [seven photo locations](../installer/README.md#фоторежим).

Open **Моды → Материалы K1…** to [add up to twelve materials](preview-1.5-2.md#материалы-k1) for the original characters, equipment, droids and instruments. The launcher checks your graphics settings and installed replacements first. You can disable each pack separately. Preview the highlights on [PFHA01’s bangs and skin](preview-1.5-2.md#материал-pfha01) before adding her material. [Trask’s hair mask](../installer/README.md#волосы-траска) adds a highlight at the crown.

The launcher offers separate speech and eyelid options for imported heads. Two optional lighting packs cover the Great Walkway and Upper Shadowlands on Kashyyyk. The [Sith armour material](../installer/README.md#броня-ситхов) in `main` targets the original third texture variant. The optional [war droid finish](preview-1.5-2.md#боевые-дроиды-дантуина) changes reflections on Dantooine’s guards while preserving their original paint and wear.

The [Republic uniform material pack](../installer/README.md#отделка-исходной-формы) adds separate finishes for the shoulder trim, belt and cuffs on the original male uniform. Carth’s original head has an [optional hair mask and normal map](../installer/README.md#маска-волос-карта). Upgrade the original mask separately via **Моды → До и после → Обновить волосы Карта**. Use **Моды → Окружение** to add distant haze to the Valley of the Dark Lords or the Dune Sea independently. **До и после** compares Carth’s original head with a [locally installed community model](community-checks.md#голова-карта) and highlights differences between the two frames.

Use **Моды → Из ZIP…** to import one [High Quality Cockpit Skyboxes archive by Sithspecter](community-checks.md#вид-из-кабины). We checked all four sizes at Kashyyyk and seven more destinations with the medium pack. The installer contains no third-party mod files.

The [dev.16 build](../installer/engine/README.md#проверка-архива-dev16) refines original heads, outfits, armour, weapons and droids independently. If a mod replaces either half of a model pair, the engine leaves that mesh alone. The reversible [K1 lighting preset](../installer/README.md#свет-и-вода) adjusts character lighting and room contrast.

The launcher can scan a local [Upscale+ TPC 2×](community-checks.md#один-источник-для-трёх-групп) folder or ZIP in one pass. Third-party assets are not bundled. Both builders support [four more companions from redrob41’s pack](community-checks.md#спутники-и-форма-redrob41), [K1 Jedi robes](community-checks.md#мантии-джедаев) and a separate [planet residents](community-checks.md#жители-планет) option for Bith, Selkath, Yuthura and Dustil. The conflict report now counts active and paused packs separately.

The previous [dev.13 candidate](field-tests.md#кандидат-preview-2-с-dev13) passed dialogue and smoke checks in Classic and Jedi Academy with TAA and FSR Quality. At 120% text scale, the two combat menu labels now fit between their arrows. In Classic, equip a weapon in a hand slot. In Jedi Academy, use [Switch Weapons](../testing/taris/weapons.md#смена-оружия-в-dev10) to swap sets. To change modes, press [F7](field-tests.md#короткое-нажатие-в-dev12) during play or open **Esc → Gameplay → Combat Mode**. The help text follows your key binding. In Equipment, [click an item on the left](../testing/taris/weapons.md#результат-в-dev7) to see its description. Choose OK to confirm or Esc to cancel. The first import shows progress for file checks and voice processing. If the cache cannot be written, [you can retry the import](field-tests.md#восстановление-импорта-в-dev6). We [loaded a dev.6 save](field-tests.md#экипировка-в-окне-dev7), spoke to Trask and changed weapons. The stable and Preview 1 downloads above are unchanged.

**Launcher in `main`** now handles a missed Windows notification during background version checks. In a [12-operation test](field-tests.md#проверка-версий-во-время-теста-fps) the launcher finished ten benchmarks, handled two cancellations and preserved the settings and profiles.

**Green flashes behind the first door.** Keep **Графика → Эффекты → Прозрачные слои → Раздельно** (separate layers), the default in the candidate. In a [Radeon 890M test](field-tests.md#первый-замер-дыма-в-dev13), merging layers produced large green patches in 17 of 32 Classic frames with TAA and 10 of 32 JA frames with FSR Quality. With separate layers the detector found zero green pixels outside the minimap across all 64 frames.

**Isolated dots on the bridge.** In a [camera sweep across the windows](field-tests.md#цвет-планеты-за-окнами-мостика), the original planet texture contributed to the green pixel count. With the layer guard enabled, neither large patches nor clusters of green and magenta reached the detection thresholds. The game retains the original background colors.

To enlarge subtitles and menus, go to **Графика → Эффекты → Масштаб и кадры → Текст меню и диалогов**. Use **−** and **+** for 80–150 % or click the percentage to reset to 100 %. At 720p, try [120 %](field-tests.md#масштаб-текста-в-диалоге-и-экипировке) first. Since [dev.8](field-tests.md#подписи-комплектов-оружия-в-dev8), short equipment labels automatically fit the available space. We tested the English labels up to 150 %. To brighten faces in shadow, enable **Кожа, глаза и волосы**, set **Свет в тёмных зонах** to 35 % and turn on **[Свет на лицах](field-tests.md#свет-на-лицах-в-первой-беседе)** on the Graphics page.

The source launcher includes [three external mod profiles](../installer/README.md#моды). Each slot saves the enabled packages in load order. Applying an empty slot disables external packages and keeps their files. The launcher checks package versions and contents before restoring a set. Built-in graphics, community models, translations and K1R are separate. **Моды → Проверить конфликты** reports shared Override names and simple 2DA cell edits in records. It also flags a whole-table replacement in one pack and individual edits in another. Unsupported record files produce a partial report. Matching keys can be intentional.

Source builds can now import the unpacked folders of **Protocol Droid HD 1.0.0** and **Hi-Res Beam Effects 2.0**. Use **Моды → Из папки…** for each folder. The launcher checks every file against the tested release. In [19 Taris runs](community-checks.md#сравнение-на-тарисе) we saw the new textures on two droids in both modes and a thinner Drain Life beam in Jedi Academy. The beam change remains unconfirmed in Classic. The original mods are available separately from their authors.

The source launcher offers an experimental [Undercity lift light](../testing/taris/passage.md#сравнение-у-решётки). Use **Моды → Каталог модов → Добавить свет** to add a dim lightmap for one wall behind the gate. It is off by default. We checked the Lower City transition and compared both combat modes across ten runs.

The optional [Container sounds pack](../testing/scenes/container-sounds.md) restores two missing references using effects already in K1. Choose **Моды → Каталог модов → Добавить звуки K1** in the source launcher. The pack works offline. Older builds can import the same files as a locally generated ZIP under **Моды → Из ZIP…**. We checked a locked plastic crate on the Star Forge and a large locker on Manaan in Classic and JA. On [dev.9](../testing/scenes/container-sounds.md#проверка-на-dev9), the opening sound plays while the loot screen is visible, even without the pack.

To bring out details on armor and droids in shadow, try **Графика → Эффекты → Свет в тёмных зонах → 35 %** and enable **Подсветка металла**. This optional [lighting adjustment](field-tests.md#подсветка-металла-на-тарисе) requires Enhanced lighting and the 1.3 development engine. It uses environment maps as a material hint, so it may affect other reflective surfaces.

The optional [deep water filter](field-tests.md#просвечивание-пены-на-манаане) in the source launcher reduces the bright arc caused by foam showing through a second water surface at Ahto City. The FPS test now includes a Manaan camera. When used with MSAA, the filter requests a full depth prepass throughout the game, which may affect performance.

Under **Трассировка лучей**, select **Сравнить отражения RT** for [four Manaan timing runs](field-tests.md#сравнение-времени-кадра-с-отражениями-rt). The test keeps ray-traced shadows on and switches RT reflections off, on, on and off in temporary profiles. A separate [image comparison](field-tests.md#отражения-за-границей-экрана) measured the contribution of off-screen geometry on Manaan and Lehon.

Source builds from `main` now include [FPS tests on Dantooine, the Endar Spire, Manaan and Taris](../installer/README.md#тест-fps), [optional lightmap seam protection](field-tests.md#стыки-на-песке), tone mapping, exposure and [ray tracing controls](field-tests.md#трассировка-лучей). On [Taris](field-tests.md#патруль-в-верхнем-городе), the report shows the time spent updating character poses per frame. The FPS report also checks for active tracing on both measurement boundaries. The experimental SSR and contact filters require a new engine build. The downloads above are the existing releases.

## In-game testing

Preview 2 adds optional [Star Forge console lighting](preview-1.5-2.md#консоль-звёздной-кузницы) and local import of [Effix(ian)’s ExtraDark variant](community-checks.md#вариант-extradark). Download the textures separately from the author.

Preview 2 adds an independent [hair and skin material for PMHB05](preview-1.5-2.md#материал-pmhb05). Use **Моды → До и после → Сравнить PMHB05** for a local preview. The launcher pauses this material if another pack replaces the head or one of its five alignment textures.

You can also [compare the original PFHC01 head](preview-1.5-2.md#материал-pfhc01) with a hair mask, subtle skin detail and light-dependent eye highlights on the Endar Spire. Choose **Моды → До и после → Сравнить PFHC01**. The optional material covers all five alignment textures and pauses when another pack replaces the head or any of those textures. [PFHA01 and PMHB05](preview-1.5-2.md#блики-на-глазах-pfha01-и-pmhb05) now use their own iris maps. In **Моды → До и после**, choose **Обновить** to update an unmodified 0.1.0 material. This preserves its position, enabled state and matching saved mod profiles.

In a separate Jedi Academy [backstep test on Dantooine](../testing/dantooine/gait.md#поправка-при-шаге-назад), the number of cases where a boot sank more than 10 mm into the ground fell from 145 to zero across 352 measurements on two models. The correction is experimental and stays out of the installer. We also [checked the support hand and rifle angle](../testing/taris/weapons.md#высота-прицеливания-в-jedi-academy) while aiming up and down on Taris.

[Windows field results (RU)](field-tests.md) cover the opening dialogue, equipment, droids and rifle fire. On a Radeon 890M the new launcher kept particles at full resolution with no green blocks in 24 Endar Spire corridor frames. It disables transparent layer merging by default. If you enabled merging and the smoke check flags a frame, the launcher in `main` can [rerun the same scene with separate layers](field-tests.md#сравнение-слоёв-из-отчёта). Saving the change requires a second confirmation. With engine dev.4 or newer and either TAA or FSR Quality, try **Графика → Эффекты → Прозрачные слои → С защитой**. In [four paired tests](field-tests.md#взмах-клинков-в-dev4) with two lightsabers, green dots appeared in one of 124 frames with the guard enabled and 22 of 124 without it. The launcher in `main` adds a [stricter alpha check](field-tests.md#строгая-проверка-прозрачности) for two intermediate buffers. In a build from source, choose **Графика → Эффекты → Проверить дым** to [test 32 frames at 1080p](../installer/benchmark/README.md#проверка-дыма-из-лаунчера). The launcher checks temporary frames locally and deletes them after the run. Individual dots are still visible against the planet on the bridge. This option is experimental and can reduce frame rate. In Preview 1 try **Effects Quality → Low**. In a separate bridge combat test the screen-space detector [flagged 48 of 108 frames with merging and none of 108 without it](field-tests.md#прозрачность-в-повторе-боя) after adding a check for adjacent green and magenta pixels.

<details>
<summary><strong>Campaign and save compatibility</strong></summary>

The [K1 campaign simulation](field-tests.md#две-концовки-в-симуляции-k1) reached both endings and all 1,694 objectives across 29 scripted routes. The tests used a boosted character. A second run [alternating combat modes](field-tests.md#переключения-во-время-боя) completed all 29 routes with 491 combat starts. Both runs hit the AI instruction limit six times in the same loop. There were 13 unresolved script calls in the first run and 11 in the second. The installed player separately loaded [19 test saves](field-tests.md#загрузка-контрольных-точек) in both Classic and Jedi Academy mode with Spire Light enabled. A regular campaign, translations and K1R still need separate testing.

</details>

<details>
<summary><strong>Lighting, photo mode and motion</strong></summary>

In the source launcher, **Graphics → Effects** includes an optional setting to protect deep shadows when brightening dark areas. In [one Undercity conversation](field-tests.md#подсветка-в-подгороде), the doorway stayed dark while the character's face remained brighter. The subtitle area matched the reference at both 720p and 1080p.

The source launcher adds [photo controls and seven K1 landscape shots](../installer/README.md#фоторежим). It can capture a local 720p landscape from your K1 installation without loading your campaign. The dev.2–dev.12 players add an Enter shutter and manual focus with native TAA. With dev.3, [two virtual mouse clicks](field-tests.md#клавиши-и-камера-в-130-dev3) captured the scene in Classic and Jedi Academy mode without rotating the camera. Physical mouse input and controllers still need testing.

The source launcher now lets you adjust foot placement and disable cloth simulation or mesh sway separately. The [Dantooine movement test](../testing/dantooine/gait.md) compares male and female K1 models across both combat modes. It checks movement and simulation state outside combat. In [26 rifle duels on Taris](field-tests.md#исход-боя-на-тарисе) the outcome was consistent within each mode. Classic simulation hashes varied even in identical control runs.

</details>

[Graphics and history](graphics.en.md) · [Roadmap (RU)](../ROADMAP.md) · [Art direction (RU)](../LORE.md) · [Build guide (RU)](../source/README.md) · [Report a bug](https://github.com/DevilfrostNad/Spire-Light/issues)

<sub>Unofficial fan project. The installer is unsigned. Games, third-party models and translations are separate.</sub>

<p align="center">
  <img src="docs/assets/spire-light.jpg" width="520" alt="Spire Light">
</p>

<p align="center">
  Графический мод и лаунчер для <strong>Knights of the Old Republic I</strong> на движке KJK.
</p>

<h3 align="center"><a href="https://github.com/DevilfrostNad/Spire-Light/releases/download/v1.3.0/Spire-Light-Setup-1.3.0-x64.exe">↓ Скачать Spire Light 1.3.0 для Windows x64</a></h3>

<p align="center">
  <a href="installer/README.md">Инструкция</a> · <a href="https://github.com/DevilfrostNad/Spire-Light/releases/tag/v1.3.0">Выпуск и SHA-256</a> · <a href="docs/README.en.md">English</a>
</p>

[**Попробовать 1.5 Preview 1**](docs/preview-1.5.md) · Детализация персонажей, одежды, брони, оружия и дроидов.

## Что проверено в игре

На «Эндар Спайр» проверены разговор с Траском, мимика, экипировка и переход во второй отсек. В классическом режиме и Jedi Academy проверили [эвакуацию и разговор с Картом на Тарисе](docs/field-tests.md#переход-на-тарис) до появления вариантов ответа при 720p и 1080p. На Тарисе отдельно проверены шаг и разворот протокольного дроида, движение T3, а также [выстрел из винтовки и смена оружия](testing/taris/weapons.md) в классическом бою и Jedi Academy. [Результаты и ограничения](docs/field-tests.md) · [План до 2.0](ROADMAP.md)

На Тарисе и Татуине сравнили [отбор источников объёмного света](docs/field-tests.md#свет-в-кантинах-и-клинки-на-арене), на Манаане и Лехоне — [отражения на воде](docs/field-tests.md#вода-на-манаане-и-лехоне). Все сравнения проводились на одном ПК. Устойчивость эффектов в движении ещё проверяем.

**Зелёные блоки в дыму или на стёклах?** В сборке из `main` по умолчанию выбран режим **Графика → Эффекты → Прозрачные слои → Раздельно**. На Radeon 890M при высоком качестве эффектов блоки исчезли в контрольных кадрах коридора и [на стёклах мостика](docs/field-tests.md#стёкла-на-мостике-в-сюжетной-игре). С прежней настройкой фильтр отметил 17 из 108 кадров у окон, с раздельной отрисовкой — 0 из 108. В Preview 1 помогает низкое качество эффектов. [Как переключить и что проверено](docs/field-tests.md#зелёные-блоки-в-коридоре)

**В сборке из исходников** доступны [FSR, генерация кадров и профиль 60 FPS](installer/README.md#масштаб-и-кадры), [подсветка тёмных зон](docs/field-tests.md#свет-в-тёмных-зонах), отдельные настройки эффектов и второй тест FPS в коридоре «Эндар Спайр». В опубликованных установщиках этих кнопок пока нет. [Замеры на Radeon 890M](docs/field-tests.md#масштабирование-и-генерация-кадров)

## Быстрый старт

1. Установи **KOTOR I и KOTOR II**. Вторая игра нужна для меню KJK.
2. Запусти скачанный EXE и проверь папки игр. Нажми **Установить** или **Обновить установку**.
3. Выбери **Открыть лаунчер → Играть**. Дождись первого импорта. Дальше используй ярлык **Spire Light**.

По умолчанию выбран классический бой с паузой. Для боя в реальном времени понадобится [Jedi Academy](installer/README.md#боевая-система).

| Что хочешь сделать | Где найти |
| --- | --- |
| Установить моды | [Каталог](installer/README.md#моды) · [Nexus Mods](installer/README.md#nexus-mods) |
| Вернуть вырезанные сцены и задания | [Моды → Сюжет · K1R](installer/README.md#kotor-1-restoration) |
| Добавить русскую озвучку и текст | [Русификаторы → Скачать перевод](installer/README.md#русификаторы) |
| Включить автообновление | [Обновления → Автообновление](installer/README.md#как-обновить-сменить-графику-или-удалить) |

<details>
<summary>Посмотреть лаунчер</summary>

<p>
  <a href="docs/assets/launcher-v13.png"><img src="docs/assets/launcher-v13.png" width="32%" alt="Главная"></a>
  <a href="docs/assets/nexus-v13.png"><img src="docs/assets/nexus-v13.png" width="32%" alt="Nexus Mods"></a>
  <a href="docs/assets/restoration-v13.png"><img src="docs/assets/restoration-v13.png" width="32%" alt="KotOR 1 Restoration"></a>
</p>

</details>

[Сравнение графики](installer/README.md#сравнение-с-оригиналом-и-kjk) · [История версий](docs/graphics.md) · [План до 2.0](ROADMAP.md) · [Лор](LORE.md) · [Сборка](source/README.md) · [Сообщить об ошибке](https://github.com/DevilfrostNad/Spire-Light/issues)

<sub>Неофициальный проект. EXE без цифровой подписи. Игры, сторонние модели и перевод в комплект не входят.</sub>

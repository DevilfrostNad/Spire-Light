# Проверка оружия на Тарисе

Верхний город, модуль `tar_m02ac`. Проверка KJK 0.26.1 в Spire Light 1.5 Preview 1 с локальными данными K1, K2 и Jedi Academy. Сцена загружается напрямую. Тестовый персонаж и комплекты существуют только в этой сессии.

## Jedi Academy

Используй отдельные папки KJK для настроек, сохранений, кэша и журнала. Профиль K1 с Full и Dantooine Haze остаётся на месте. Режим боя и правила клинка — `ja`. Детализация `KJK_SPIRE_DETAIL=weapons`, старое сглаживание выключено, эффекты низкие. Разрешение 1280 × 720. Для воспроизведения укажи эти аргументы команды `play` после выбора своего профиля.

```text
--stage tar_m02ac --made soldier:po_pmhb5:SpireTest --equip g_a_clothes01 --equip g_w_vbroshort01 --item g_w_blstrrfl001 --moves "3s yaw 270; 6s yaw 270 alt attack; 15s yaw 270" --headless --size 1280x720
```

Команды KJK передаются одной строкой в `--cmds`. На экране экипировки для второго комплекта должен предлагаться один предмет. При другом порядке предметов индекс строки не подходит.

```text
wait world; wait 1s; camera 186.15 79.85 1.55 0 -5 43; dump hand; screenshot hand; ui open equip; wait 15f; ui press BTN_INV_WEAP_R2; wait 20f; screenshot select; dump select; ui double LB_ITEMS 0; wait 20f; screenshot dressed; dump dressed; ui close; wait 1s; screenshot before; dump before; ui swap; wait 1200ms; screenshot swapped; dump swapped; wait 700ms; screenshot fire; dump fire; wait 500ms; screenshot added; dump added; wait 1s; ui swap; wait 1400ms; screenshot returned; dump returned; quit
```

### Что проверяет скрипт

Из корня проекта выполни `node testing/taris/check-weapons.cjs "папка одного запуска KJK"`. Достаточно пяти JSON-файлов. Передавать снимки или журналы в репозиторий не нужно. Автономные тесты запускаются командой `node --test testing/taris/test-weapons.cjs`.

Скрипт проверяет модуль, персонажа 0, режим движения JA, порядок тактов и кадров, отсутствие ошибок графических конвейеров, предмет в руке и видимую модель. Между `swapped` и `added` должны расти счётчики вспышек и болтов. Хотя бы один снимок состояния должен застать болт в полёте. Если все болты пролетели между замерами, повтори запись. Файлы должны относиться к одному запуску. Общие счётчики сцены сами по себе не устанавливают, кто стрелял.

На Radeon 890M в одном прогоне на тактах 510, 608 и 680 показана винтовка, на 680 зарегистрирован летящий болт, на 985 показан виброклинок. В профиль видно, как левая рука поддерживает оружие. Проверь вручную хват, направление ствола, свет выстрела и отсутствие второго предмета в той же руке. Моменты зависят от скорости захвата.

## Классический бой

Отдельный прогон без сохранения. Игрок — солдат. В магазине временно задана одна враждебная цель без оружия. Это позволяет отличить выстрел игрока от огня патруля. Изменение враждебности действует только в тестовой сессии. Включи автопаузу при обнаружении противника, высокие эффекты, группу «Оружие» и `KJK_LEGACY_BLEND_MERGE=0`. Используй изолированные папки, как в первом тесте. В K1 Classic для замены оружия используется экран экипировки. Быстрая смена комплектов на паузе [ограничена в KJK](https://github.com/kjk-engine/kjk/blob/5a13aa7ed31306242c46bd0d2c51ba545148d944/crates/sim/src/world/modes.rs#L886-L897).

```text
--stage tar_m02ac --class soldier@77 --equip g_w_blstrrfl001 --item g_w_vbroshort01 --at 63.1,67.4,0,180 --hostile tar02_shopdroid --headless --size 1280x720
```

Команды `--cmds` удобно собрать в PowerShell. В списке правой руки строка с индексом 2 должна соответствовать виброклинку.

```powershell
$cmds='wait world; wait 1200ms; camera 64.9 67.4 2.15 180 -7 55; wait 10f; ui cursor on tar02_shopdroid@0 1.1; wait 8f; dump aim; screenshot aim; ui mouse tap left; wait 6f; dump queued; screenshot queued; ui mouse tap left; wait 8f; dump fired; ui keys tap Space; camera 62.4 65.2 1.49 90 -7 46; wait 3f; dump start; screenshot start; '
foreach($i in 1..15){$cmds+="wait 1f; screenshot b$i; dump b$i; "}
$cmds+='ui open equip; wait 8f; ui press BTN_INV_WEAP_R; wait 12f; screenshot options; ui double LB_ITEMS 2; wait 20f; screenshot kit2; ui close; wait 500ms; dump blade; screenshot blade; wait 500ms; dump next; screenshot next; quit'
```

Проверка из корня проекта — `node testing/taris/check-weapons.cjs --classic "папка одного запуска KJK"`. Нужны состояния `aim`, `queued`, `start`, `b1`–`b15`, `blade`. Скрипт проверяет режим, цель, очередь атаки, анимацию игрока, рост счётчиков, наличие болта, предмет и единственную видимую модель. Он выводит имена кадров для визуальной проверки. Состояние записывается сразу после снимка, поэтому между ними может пройти несколько тактов.

В контрольной сессии на Radeon 890M на снимке `b7` видны вспышка у дула винтовки героя, красный свет на лице и летящий болт. В ближайшей записи на такте 97 активны `i_attack`, анимация `b7a1` и один болт. После смены оружия на такте 270 у того же героя в руках один виброклинок, цель прежняя. Движок добавил 5 вершин винтовке и 26 клинку. Урон и баланс по этой сцене не оценивались.

## Исход боя с винтовкой

Это отдельный тест в магазине, без замены оружия. Сессии запускаются с теми же данными K1, Full и Dantooine Haze. Создавай новую папку настроек, хранилища и сохранений для каждого запуска. Не сохраняй тестовое изменение враждебности в своей кампании.

Выбери Classic с автопаузой при обнаружении противника или JA с правилами клинка JA. Задай низкие эффекты и тени, отключи SSR, контактные тени, затенение в углах, объёмный свет, сглаживание и VSync. Включи детализацию `people,weapons`, раздельные прозрачные слои и траву Full. Сравни три лимита FPS. Для 30 и 60 в измеренной серии использовано 960 × 540, для 144 — 640 × 360. В каждом случае сравни два режима движения. Для первого задай `KJK_FOOT_PLANT=off`, `KJK_LOOSE=off` и `KJK_DANGLY=off`. Для второго сними эти три переменные.

Аргументы `play` для мужской модели, для женской замени `pmbbl` и `pmhb05` на `pfbbl` и `pfhb01`. Лимит кадров устанавливается в `display.frame_limit`. Для JA добавь `--moves "1s yaw 202 pitch 9; 6s yaw 202 pitch 9 alt attack; 5s"`.

```text
--stage tar_m02ac --class soldier@77 --body pmbbl --head pmhb05 --equip g_w_blstrrfl001 --at 63.1,67.4,0,202 --hostile tar02_shopdroid --headless --size 960x540
```

Команды `--cmds` для Classic

```text
wait world; wait 1200ms; camera 64.9 67.4 2.15 180 -7 55; wait 10f; ui cursor on tar02_shopdroid@0 1.1; wait 8f; dump aim; ui mouse tap left; wait 6f; dump queued; ui mouse tap left; wait 8f; dump fired; ui keys tap Space; camera 62.4 65.2 1.49 90 -7 46; tick 125; wait 2s; wait 3s; dump start; screenshot start; tick 182; wait 6f; dump action; screenshot action; tick 300; wait 6f; dump next; tick 625; wait 6f; dump late; screenshot late; tick 1250; wait 6f; dump final; screenshot end; quit
```

Команды `--cmds` для JA

```text
wait world; camera 62.4 65.2 1.49 90 -7 46; tick 125; wait 2s; wait 3s; dump start; screenshot start; tick 182; wait 6f; dump action; screenshot action; tick 300; wait 6f; dump next; tick 625; wait 6f; dump late; screenshot late; tick 1250; wait 6f; dump final; screenshot end; quit
```

Передай [проверке](check-duel.cjs) режим (`classic` или `ja`), модель тела, папку без физики, затем папку с физикой и при необходимости ещё один повтор с физикой. Для каждой комбинации режима, модели и ограничения FPS выполняй проверку отдельно.

```sh
node testing/taris/check-duel.cjs classic pmbbl ./off ./on ./repeat
node --test testing/taris/test-duel.cjs
```

На тактах 125, 182, 300, 625 и 1250 скрипт проверяет состояние боя, здоровье игрока и цели, видимую модель винтовки, наличие выстрелов в сцене, режим физики и ошибки отрисовки. Поле `differingHashes` перечисляет такты с расхождением полного состояния, даже если исход совпал. Проверка не оценивает попадание кисти на цевьё, не устанавливает источник каждого болта и не измеряет задержку ввода. [Результаты 26 запусков](../../docs/field-tests.md#исход-боя-на-тарисе).

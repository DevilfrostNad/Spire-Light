# Ручной фокус в KOTOR I

Тестовая версия `1.3.0-dev.1-photo.ef894ad0ee0d` позволяет размыть задний план только в фоторежиме. В обычной игре эффект выключен. Для работы нужен рендер в исходном разрешении. С FSR можно снимать без размытия, в том числе в режиме FSR Native. Для фокусировки выбери «TAA · Исходное» в разделе «Масштаб и кадры».

| Клавиша по умолчанию | Действие |
| --- | --- |
| F2 | Открыть свободную камеру или вернуться в игру |
| F | Включить фокус на 2 м или убрать размытие |
| `[` и `]` | Приблизить или отдалить плоскость резкости. Четыре нажатия меняют расстояние вдвое. Пределы 0,5 и 32 м |
| H | Скрыть или вернуть своего персонажа |
| Enter или левая кнопка мыши | Сохранить чистый PNG в папку снимков KJK |
| Esc | Выйти из фоторежима и сбросить фокус |

Для пары кадров из одной точки нажимай Enter. Движение мыши поворачивает камеру. Даже при остановленной симуляции трава, летящие существа и другие эффекты могут двигаться. При переназначении кнопок движения выбери свободные клавиши, иначе движение получит приоритет.

## Локальная проверка

[Сборка](build_photo.py) требует Windows x64 и [зависимостей KJK](../../installer/engine/README.md). Запусти `python -B experimental/photo/build_photo.py` из корня проекта. Распакуй результат в отдельную папку, задай изолированные пути сохранений и настроек. Сборка не входит в обычный установщик.

Для контрольной серии используй свою копию K1, сцену `play --stage danm14aa --headless --size 1280x720` и следующую строку для `--cmds`. Проведи отдельные запуски с TAA в Classic и JA, затем с FSR Quality в Classic.

```text
wait world; wait 6s; wait 90f; dump before; ui keys tap F2; wait 4s; dump entered; screenshot normal; wait 20f; screenshot reference; ui keys tap KeyF; wait 5s; dump focus; screenshot focused; ui keys tap BracketRight; wait 10f; dump farther; ui keys tap BracketLeft; wait 10f; dump reset; ui keys tap Enter; wait 4s; dump capture; ui keys tap KeyF; wait 4s; dump unfocused; screenshot restored; ui keys tap F2; wait 1500ms; dump resumed; quit
```

Запусти `python -B testing/scenes/photo_check.py "D:\QA\run" --mode classic --profile native`, указав каталог с JSON из одного запуска. Для JA выбери `--mode ja`, для FSR укажи `--profile fsr`. Анализатор сверяет режим боя, остановку симуляции, хеш состояния, ракурс, дистанцию и готовность шейдеров. При FSR он дополнительно требует работающий контекст без перехода на запасной режим.

Для проверки границ `--profile limits` сохрани начало до `dump before`. Включи F2 и F, дай загрузиться шейдерам и запиши `dump focus`. Одиннадцать раз выполни `ui keys tap BracketLeft; wait 3f`, затем `dump near`. После 27 повторений с BracketRight запиши `dump far`. Трижды нажми F2 и каждый раз подожди две секунды. По порядку запиши `dump exit`, `dump again`, `dump resumed`. Заверши через `quit`.

Для проверки конфликта управления задай в копии настроек `key.photo_mode=F6`, `key.forward=KeyF`, `key.wheel=KeyW` и выбери `--profile remap` у анализатора. При прежней F2 время должно идти, а после F6 остановиться. Камера должна перемещаться по F без включения фокуса. Проверенная последовательность в 1920 × 1080 с TAA и ограничением 60 кадров/с приведена ниже.

```text
wait world; wait 6s; wait 90f; dump before; ui keys tap F2; wait 1s; dump old; ui keys tap F6; wait 2s; dump entered; screenshot normal; ui keys hold KeyF; wait 10f; ui keys up KeyF; wait 2s; dump moved; screenshot near; ui keys tap KeyF; wait 1s; dump focus; ui keys tap F6; wait 1s; dump resumed; quit
```

В оконном запуске ввод проверяй клавиатурой и мышью. Команды `ui keys` предназначены для запуска без окна. Команда `screenshot` оставляет диагностический кадр в каталоге прогона. Для проверки затвора считай только новые PNG в папке снимков. Проверь отсутствие курсора, панели подсказок и HUD. Снимки, исходные данные и журналы оставляй локально.

[Результаты на Radeon 890M](../../docs/field-tests.md#ручной-фокус-и-затвор).

## Съёмка диалога

Включи TAA в исходном разрешении, 1280 × 720, лимит 60 кадров/с. Используй изолированные папки и сцены из [проверки мимики](../../testing/characters/README.md). Вместо сценария для мимики подставь в `--cmds` вывод первой команды, затем проверь папку полученных файлов второй командой. Обе запускаются из корня проекта.

```powershell
python -B testing/characters/dialogue_photo.py trask near
python -B testing/characters/dialogue_photo.py trask near --mode classic --folder "D:\QA\trask" --strip
```

Доступны `trask`, `carth` и `bastila`. Профиль `exit` проверяет выход с фокусом на 1 м. Профили `near` и `far` снимают от 2 м до 0,5 и 16 м соответственно и отключают фокус перед выходом. Для Jedi Academy укажи `--mode ja`. Для сборки с включённой плавной артикуляцией добавь `--speech` к проверке. Для сравнения нижних 152 строк в режиме `--strip` нужен Pillow. Остальные проверки используют стандартную библиотеку Python.

[Результаты и ориентир для крупного плана Траска](../../docs/field-tests.md#фокус-в-диалогах).

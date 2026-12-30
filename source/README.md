# Сборка Spire Light

## Лаунчер и единый установщик 1.5 Preview 1

[Детализация в игре](../docs/preview-1.5.md) · [Патч и проверка геометрии](../experimental/detail/README.md) · [Материалы персонажей в движке](../experimental/portraits/README.md) · [Запуск из Steam](../docs/preview-1.4-3.md) · [Материалы в игре](../docs/preview-1.4-2.md) · [Локальный редактор](../installer/mask-editor.html)

[Сборка EXE и проверка интерфейса](../installer/README.md#сборка-для-разработчиков) · [Сборка KJK для Windows x64](../installer/engine/README.md) · [Сценарий выпуска](../.github/workflows/installer-release.yml)

Для игры используй [готовый установщик](../installer/README.md). Отдельные выпуски ниже нужны для ручной сборки и сравнения версий.

## Сборщик моделей 0.8.3

[Установка и выбор источников](characters/README.md) · [Проверка с кодом KJK](characters/VALIDATION.md)

Из корня репозитория запусти с Python 3.11+. Для двух тестов окна нужен tkinter.

```sh
python3 -B -m unittest discover -s source/characters -v
python3 -B -m unittest discover -s testing/characters -v
python3 -B source/characters/package.py --verify
```

Без `--verify` последняя команда создаёт ZIP сборщика и контрольную сумму в `dist/0.8.3`. Внутренний формат пакета моделей остаётся 0.8.0. Параметр `--gear` добавляет локальные модели и текстуры брони, оружия и дроидов. Сборщик проверяет пользовательские маски `*_slp.tga`. Для их отображения нужны Spire Light Engine версии от 1.1.0, `KJK_SPIRE_PORTRAITS=on`, Enhanced и PBR. Упаковываются только файлы из явного списка. Папки с пользовательскими модами и игровые материалы в список не входят. Сжатие может зависеть от версии zlib.

## Модели персонажей 0.7.0

Начни со [сборки и включения](../experimental/models/README.md). Проверка готового комплекта из корня проекта требует Python 3.11+ и Node.js 18+.

```sh
python3 -B experimental/models/package.py --verify
node experimental/models/test-models.cjs
python3 -B -m unittest discover -s testing/models -v
```

Команда `python3 -B experimental/models/package.py` создаёт ZIP, автономную страницу и контрольные суммы в `dist/0.7.0`. Байты сжатых архивов могут зависеть от версии zlib. [Повторная генерация сетки на Rust](../experimental/models/VALIDATION.md) требует исходников KJK с патчем и кэша зависимостей Cargo. [Проверка внутри игры](../testing/models/README.md) выполняется отдельно.

## Объёмный свет 0.6.0

Для [сборки клиента](../experimental/volumetrics/README.md) есть режимы `volume` и `all`. Для проверки архива без игры запусти из корня Spire Light с Python 3.11+ и Node.js 18+

```sh
python3 -B experimental/volumetrics/package.py --verify
python3 -B -m unittest discover -s testing/volumetrics -v
node experimental/volumetrics/test-volumetrics.cjs
node testing/volumetrics/test-compare.cjs
```

Для пересборки ZIP, страницы и контрольных сумм в `dist/0.6.0` выполни `python3 -B experimental/volumetrics/package.py`. Версия zlib может влиять на байты ZIP. [Тесты на исходниках KJK](../experimental/volumetrics/VALIDATION.md) сравнивают выбор ламп с интерактивной схемой и проверяют рассеяние света.

## Манаан и Лехон 0.5.0

Для [пересборки KJK с патчем](../experimental/water/README.md) выбери один из режимов `water` и `all`. Для проверки самого архива нужны только Python 3.11+ и Node.js 18+. Запусти из корня Spire Light

```sh
python3 -B experimental/water/package.py --verify
python3 -B -m unittest discover -s testing/water -v
node experimental/water/test-water.cjs
node testing/water/test-compare.cjs
```

Для пересборки ZIP, страницы и контрольных сумм в `dist/0.5.0` выполни `python3 -B experimental/water/package.py`. Версия zlib может влиять на байты ZIP. В архив входят оба патча, проверка и откат, иллюстрация и инструменты для сравнения кадров. [Проверка кода и шейдеров на исходниках KJK](../experimental/water/VALIDATION.md).

## Дантуин 0.4.0

В корне репозитория запусти команды с Python 3.11+ и Node.js 18+. Первая команда пересобирает оба ZIP, интерактивную схему и контрольные суммы в `dist/0.4.0`. Для проверки опубликованных файлов без перезаписи начни со второй команды.

```sh
python3 -B experimental/grass/package.py
python3 -B experimental/grass/package.py --verify
python3 -B -m unittest discover -s testing/dantooine -v
node experimental/grass/test-grass.cjs
node testing/dantooine/test-compare.cjs
```

[Мод для лаунчера](dantooine/README.md) собирается из трёх файлов в папке `source/dantooine`. Структура и параметры проверяются перед упаковкой. Сравнение ZIP по байтам зависит от версии zlib. Сборка [патча травы](../experimental/grass/README.md) в клиент KJK выполняется отдельно. [Инструкция для диалогов 0.3.0](../experimental/lighting/README.md) находится в своём каталоге.

## Эндар Спайр 0.2.0

В Linux нужны Bash, GNU coreutils, g++ с C++17 и OpenMP, Python 3.11 или новее с NumPy и zlib, а также Node.js 18 или новее. Для сборки файлы игры не требуются.

Из корня репозитория запусти

```bash
cd source
bash build.sh --verify
```

Сценарий создаст два ZIP-архива и автономный HTML-просмотрщик в каталоге `source`. Режим `--verify` сравнит их с контрольными суммами версии 0.2.0 до замены локальных результатов сборки. Другие версии zlib могут упаковать те же данные иначе. После изменений в исходном коде для пробной сборки используй `bash build.sh`. Выпущенные архивы в `dist` при этом остаются прежними.

## Состав проекта

| Файл | Назначение |
| --- | --- |
| `tools/plates.cpp` | Процедурные карты поверхностей и уменьшенные карты Lite |
| `tools/config.py` | Манифесты, параметры материалов TXI, профили двух секций и настройки света |
| `tools/readme.py` | Инструкция внутри каждой сборки |
| `check_mod.py` | Статическая проверка структуры модов |
| `tools/pack.py` | Проверка каналов карт, упаковка и проверка целостности ZIP |
| `lab-template.html` и `tools/lab.cjs` | Подготовка автономного просмотра материалов |
| `tools/test_maps.py` | Шесть проверок свечения, металла, канавок, высот и фильтрации Lite |
| `tools/test-lab.cjs` | Проверка 25 образцов в двух сборках, доступных режимов и управления просмотрщиком |
| `tools/version.py` | Версия в манифестах, инструкциях и именах ZIP |

## Как проверить изменения

Сборка запускает проверки карт и просмотрщика. Последний тест использует упрощённые DOM и Canvas в Node.js. Для нового выпуска проверь также номер версии в `lab-template.html` и обнови обе копии `SHA256SUMS`.

Из корня проекта можно отдельно проверить [сценарий съёмки](../testing/scenes/README.md) с имитацией KJK.

```bash
python3 -B -m unittest discover -s testing/scenes -bv
```

После сборки сравни обе секции корабля в игре по [правилам соответствия лору](../LORE.md). [Патч для диалогов](../experimental/dialogue/README.md) собирается отдельно в исходниках KJK.

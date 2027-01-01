package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"spirelight/community"
	"spirelight/feed"
	"spirelight/mods"
	"spirelight/steamcheck"
	"spirelight/translation"
	"strings"
)

func (h *hub) updatesPage() {
	h.head(updates, "Обновления", "Установленные версии и доступные выпуски на GitHub, в Steam и у авторов.")
	for n, label := range []string{"Spire Light", "Движок KJK", "KOTOR I", "KOTOR II", "Русификатор", "Каталог модов"} {
		y := 150 + n*36
		h.txt(updates, "", label, 264, y, 160, 29, 16, snow, true)
		h.txt(updates, fmt.Sprintf("component%d", n), "", 430, y, 410, 29, 15, soft, false)
	}
	for j, id := range []int{steamcheck.K1, steamcheck.K2} {
		h.btn(updates, "", "Steam   ↗", 843, 217+j*36, 107, 30, "small", func() { browse(h.hwnd, steamcheck.PropertiesURL(id)) })
	}
	h.txt(updates, "included", "", 264, 366, 690, 27, 15, ice, false)
	h.btn(updates, "", "Проверить сейчас", 264, 404, 209, 42, "accent", func() { h.lookup(false) })
	h.btn(updates, "", "Обновить", 483, 404, 144, 42, "", func() { h.applyUpdates(false) })
	h.btn(updates, "", "Загрузки Steam", 637, 404, 180, 42, "", func() { browse(h.hwnd, steamcheck.DownloadsURL) })
	h.btn(updates, "", "Релиз  ↗", 827, 404, 123, 42, "", func() { browse(h.hwnd, releases+"/latest") })
	h.pair(updates, "auto", "Автопроверка при запуске", 264, 461, 342, func() {
		h.change(func(s *session) {
			s.p.AutoCheck = !s.p.AutoCheck
			if !s.p.AutoCheck {
				s.p.AutoInstall = false
			}
		})
	})
	h.pair(updates, "automatic", "Автообновление", 627, 461, 323, func() {
		if !h.s.p.AutoInstall && !alert(h.hwnd, autoExplanation, 0x124) {
			return
		}
		h.change(func(s *session) {
			s.p.AutoInstall = !s.p.AutoInstall
			if s.p.AutoInstall {
				s.p.AutoCheck = true
			}
		})
		if h.s.p.AutoInstall {
			h.lookup(true)
		}
	})
	h.txt(updates, "", "Игры обновляет Steam. В свойствах обеих игр выберите «Всегда обновлять».", 264, 512, 690, 28, 15, soft, false)
}

const autoExplanation = "При запуске обновлять Spire Light, встроенный движок и установленные моды каталога? Лаунчер проверит SHA-256 и запустит новый EXE Spire Light с GitHub без дополнительного запроса. Установщик не подписан. Лаунчер перезапустится.\n\nЕсли вы уже скачивали перевод здесь, новые архивы тоже будут скачиваться автоматически. Устанавливать перевод нужно вручную. Игры обновляет Steam."

func (h *hub) catalogPage() {
	h.head(catalog, "Каталог модов", "Загрузки от авторов и два встроенных пакета K1. Порядок задаётся в разделе «Моды».")
	for n, it := range offerings {
		y := 148 + n*87
		h.txt(catalog, "", it.title, 264, y, 491, 26, 18, snow, true)
		h.txt(catalog, "", it.detail, 264, y+28, 514, 26, 15, soft, false)
		h.txt(catalog, "edition"+it.key, "", 264, y+54, 488, 23, 14, ice, false)
		h.btn(catalog, "get"+it.key, "Скачать", 785, y+2, 165, 41, "accent", func() { h.getMod(it) })
		h.btn(catalog, "", "Источник  ↗", 785, y+47, 165, 30, "ghost", func() { browse(h.hwnd, it.author) })
	}
	h.txt(catalog, "", "Подсветка панелей требует материалов Full.", 264, 400, 475, 22, 14, soft, false)
	h.txt(catalog, "", "Звуки замка ящика и закрытия шкафа. Без загрузки.", 264, 426, 488, 32, 15, soft, false)
	h.btn(catalog, "containerPack", "Добавить звуки K1", 757, 420, 193, 39, "", h.containerPack)
	h.txt(catalog, "", "Свет за решёткой лифта в Подгороде. Эксперимент.", 264, 469, 488, 32, 15, soft, false)
	h.btn(catalog, "passagePack", "Добавить свет", 757, 464, 193, 39, "", h.passagePack)
	h.btn(catalog, "", "К модам", 264, 511, 121, 42, "", func() { h.show(addons) })
	h.btn(catalog, "", "Сравнить форму", 395, 511, 180, 42, "", func() { h.show(uniforms) })
	h.btn(catalog, "", "Проверить версии", 585, 511, 198, 42, "", func() { h.lookup(false) })
	h.btn(catalog, "", "Nexus Mods", 793, 511, 157, 42, "accent", func() { h.show(nexus) })
}
func (h *hub) downloadsPage() {
	h.head(downloads, "Русский текст и озвучка", "KotOR Russian Project   /   Mechanics VoiceOver    ·    Яндекс Диск авторов")
	h.txt(downloads, "ruOnline", "", 264, 157, 691, 28, 18, snow, true)
	h.line(downloads, "ruLocal", "", 194)
	h.line(downloads, "ruApplied", "", 227)
	h.btn(downloads, "fetchRU", "Скачать ZIP", 264, 271, 211, 45, "accent", h.getRU)
	h.btn(downloads, "", "Открыть папку", 485, 271, 207, 45, "", func() { h.openTranslations() })
	h.btn(downloads, "", "Сайт авторов  ↗", 702, 271, 248, 45, "", func() { browse(h.hwnd, russianProject) })
	h.line(downloads, "", "1. Распакуйте ZIP и установите перевод в отдельную копию KOTOR I.", 338)
	h.line(downloads, "", "2. Откройте «Русификаторы» и выберите папку переведённой игры.", 369)
	h.line(downloads, "", "3. Вернитесь сюда и подтвердите установку этого архива.", 400)
	h.txt(downloads, "", "Автообновление загружает новый ZIP. Установщик перевода запускаете вы.", 264, 444, 689, 31, 15, soft, false)
	h.btn(downloads, "", "К русификаторам", 264, 490, 214, 44, "", func() { h.show(localize) })
	h.btn(downloads, "", "Проверить версию", 490, 490, 217, 44, "", func() { h.lookup(false) })
	h.btn(downloads, "", "Я установил перевод", 719, 490, 231, 44, "accent", h.markRU)
}

func (h *hub) refreshUpdates() {
	r, p := h.versions, h.s.p
	if !h.demo && !h.busy && (h.page == catalog || h.page == updates || h.page == uniforms) {
		r.local, _ = mods.Catalog(h.root)
		h.versions.local = r.local
	}
	h.put("automatic", choose(p.AutoInstall, "Вкл.", "Выкл."))
	h.active[h.fields["automatic"]] = p.AutoInstall
	missing := choose(r.scanned, "источник недоступен", "ещё не проверено")
	info := func(old, newv string) string {
		if newv == "" {
			return old + "    ·    " + missing
		}
		if feed.Newer(newv, old) {
			return old + "   →   " + newv
		}
		return old + "    ·    актуально"
	}
	h.put("component0", info(version, r.app.Version))
	label := info(kjkVersion, r.engine.Version)
	if r.engine.Newer {
		label = kjkVersion + "   ·   оригинальный KJK " + r.engine.Version
	}
	if next := r.app.Components["kjk"]; feed.Newer(next, kjkVersion) {
		label = kjkVersion + "   →   " + next + " в Spire Light"
	}
	h.put("component1", label)
	h.put("component2", r.games[0].Text())
	h.put("component3", r.games[1].Text())
	h.put("included", r.integrated())
	label = "У авторов   ·   " + missing
	archive := "ZIP ещё не скачан через лаунчер"
	if len(p.ArchiveSHA) == 64 {
		archive = "Скачан ZIP    ·    " + p.Archive + "    ·    SHA-256  " + p.ArchiveSHA[:12]
		if _, err := os.Stat(ruFile(h.root, p.ArchiveSHA)); err != nil {
			archive = "Предыдущий ZIP " + p.Archive + " отсутствует в загрузках"
		}
	}
	applied := "Установленная версия не подтверждена"
	if len(p.Confirmed) == 64 {
		applied = "Установка со слов игрока    ·    ZIP  " + p.Confirmed[:12]
		if r.scanned && !r.verified {
			applied = "Текст изменился или недоступен. Проверьте папку перевода."
		}
	}
	short := missing
	if r.ruErr != nil {
		label = r.ruErr.Error()
	}
	btn := "Скачать ZIP"
	if r.ru.Version != "" {
		label = "Карточка автора " + r.ru.Version
		short = "У авторов " + r.ru.Version
		if r.ru.Changelog != "" && r.ru.Changelog != r.ru.Version {
			label += "    ·    История изменений " + r.ru.Changelog
			short += "   ·   история " + r.ru.Changelog
		}
		label += fmt.Sprintf("    ·    ZIP %.2f ГБ", float64(r.ru.Size)/1e9)
		if p.ArchiveSHA == r.ru.SHA256 && availableArchive(h.root, p.ArchiveSHA, r.ru.Size) {
			btn = "Проверить ZIP"
			short += "   ·   ZIP скачан"
		} else if nextArchive(p, r.ru) {
			btn = "Обновить ZIP"
			short += "   ·   новый ZIP"
		}
	}
	h.put("ruOnline", label)
	h.put("ruLocal", archive)
	h.put("ruApplied", applied)
	h.put("component4", short)
	h.put("fetchRU", btn)
	newer := 0
	for _, a := range offerings {
		old, ok := r.local[a.id]
		latest := r.packages[a.key].Version
		action := "Скачать"
		line := missing
		if latest != "" {
			line = "У автора " + latest
		}
		if ok {
			line = info(old.Version, latest)
			action = "К модам"
			if feed.Newer(latest, old.Version) {
				action = "Обновить"
				newer++
			}
			if !old.Enabled {
				line += "    ·    отключён"
			}
			if a.key == "panels" && (!p.Ship || p.Preset == "lite") {
				line += "    ·    нужен Full"
			}
		}
		h.put("edition"+a.key, line)
		h.put("get"+a.key, action)
	}
	var canCompare uintptr
	if _, ok := r.local[uniformID]; ok {
		canCompare = 1
	}
	enableWin.Call(h.fields["compareMale"], canCompare)
	enableWin.Call(h.fields["compareFemale"], canCompare)
	h.put("uniformStatus", choose(canCompare == 1, "Форма установлена. Выберите модель для сравнения.", "Сначала скачайте «Форму Республики» в каталоге модов."))
	h.put("component5", fmt.Sprintf("Установлено %d   ·   проверено %d из %d   ·   новых %d", len(r.local), len(r.packages), len(offerings), newer))
	if !h.checking {
		h.put("updateLine", r.summary(p))
	}
}
func (h *hub) setChecking(active bool) {
	h.checking = active
	h.syncWorkTimer()
}

func (h *hub) lookup(automatic bool) {
	if h.checking || h.demo || h.busy {
		return
	}
	h.setChecking(true)
	h.put("updateLine", "Проверяем версии…")
	ctx, stop := context.WithCancel(context.Background())
	h.stop = stop
	s := h.s
	go func() {
		defer stop()
		r := checkAll(ctx, s)
		h.async(func() {
			h.setChecking(false)
			if h.busy {
				h.put("updateLine", "Повторите проверку после текущей операции")
				return
			}
			if s.p.RussianK1 != h.s.p.RussianK1 || s.p.ConfirmedTLK != h.s.p.ConfirmedTLK {
				r.verified = false
			}
			r.local, _ = mods.Catalog(h.root)
			h.versions = r
			h.refresh()
			if automatic && h.s.p.AutoInstall && r.count(h.s.p) > 0 {
				h.applyUpdates(true)
			}
		})
	}()
}

func (h *hub) getMod(item catalogItem) {
	old, update := h.versions.local[item.id]
	if update && !feed.Newer(h.versions.packages[item.key].Version, old.Version) {
		if h.versions.packages[item.key].Version == "" {
			h.lookup(false)
		} else {
			h.show(addons)
		}
		return
	}
	if item.key == "jc" && !update && !alert(h.hwnd, "Скачать JC's Republic Soldier Fix от JCarter426 с GitHub? Лицензия CC BY-NC 4.0. Лаунчер подключит только форму из архива, без сторонних программ.", 0x124) {
		return
	}
	h.work("Загрузка дополнения…", true, func(ctx context.Context, s session, prog func(int, string)) (func(), error) {
		rel, err := community.Check(ctx, item.key)
		if err != nil {
			return nil, err
		}
		if err = installRemote(ctx, s, item, rel, update, prog); err != nil {
			return nil, err
		}
		return func() {
			if h.versions.packages == nil {
				h.versions.packages = map[string]community.Release{}
			}
			h.versions.packages[item.key] = rel
			h.refresh()
			h.message("Установлено   ·   " + item.title)
		}, nil
	})
}
func (h *hub) openTranslations() {
	dir := filepath.Join(h.root, archiveDir)
	if plain(h.root, archiveDir) != nil || realDir(dir) != nil {
		h.message("Папка появится после первой загрузки")
		return
	}
	browse(h.hwnd, dir)
}
func (h *hub) getRU() {
	if !alert(h.hwnd, "Скачать и проверить архив перевода (~3 ГБ) с Яндекс Диска авторов? Файл сохранится в User/Downloads. Распаковка и запуск установщика остаются за вами.", 0x124) {
		return
	}
	h.work("Проверяем выпуск перевода…", true, func(ctx context.Context, s session, prog func(int, string)) (func(), error) {
		r, err := translation.Check(ctx)
		if err != nil {
			return nil, err
		}
		if err = receiveRU(ctx, &s, r, prog); err != nil {
			return nil, err
		}
		return func() {
			h.s = s
			h.versions.ru = r
			h.versions.ruErr = nil
			h.refresh()
			h.message("ZIP проверен. Распакуйте его и установите перевод.")
			h.openTranslations()
		}, nil
	})
}
func (h *hub) markRU() {
	if h.s.p.RussianK1 == "" || h.s.p.ArchiveSHA == "" {
		h.message("Нужны загруженный ZIP и папка с переводом")
		return
	}
	if !alert(h.hwnd, "Вы установили последний скачанный ZIP именно в эту папку?\n\n"+h.s.p.RussianK1+"\n\nЛаунчер запомнит ваше подтверждение и проверит dialog.tlk. По звуку версию определить нельзя.", 0x124) {
		return
	}
	h.work("Проверяем файлы…", false, func(ctx context.Context, s session, prog func(int, string)) (func(), error) {
		err := confirmLanguage(&s)
		return func() {
			h.s = s
			h.versions.verified = true
			h.refresh()
			h.message("Подтверждение сохранено")
		}, err
	})
}

func (h *hub) applyUpdates(automatic bool) {
	if h.checking {
		h.message("Дождитесь окончания проверки")
		return
	}
	if !automatic && !alert(h.hwnd, "Проверить и установить обновления Spire Light и модов каталога? Для Spire Light запустится проверенный по SHA-256, но неподписанный EXE с GitHub. Если перевод уже скачан, будет загружен новый ZIP. Установка перевода вручную.", 0x124) {
		return
	}
	r := h.versions
	h.work("Проверяем обновления…", true, func(ctx context.Context, s session, prog func(int, string)) (func(), error) {
		if !automatic {
			r = checkAll(ctx, s)
		}
		var notices []string
		for _, pkg := range offerings {
			old, ok := r.local[pkg.id]
			latest := r.packages[pkg.key]
			if !ok || !feed.Newer(latest.Version, old.Version) {
				continue
			}
			if err := installRemote(ctx, s, pkg, latest, true, prog); err != nil {
				notices = append(notices, pkg.title+" — "+err.Error())
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		if nextArchive(s.p, r.ru) {
			if err := receiveRU(ctx, &s, r.ru, prog); err != nil {
				notices = append(notices, err.Error())
			} else {
				notices = append(notices, "Скачан новый ZIP перевода. Распакуйте его из «Русификаторы → Скачать перевод → Открыть папку».")
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		path := ""
		if r.app.Newer {
			var err error
			path, err = feed.Download(ctx, r.app, prog)
			if err != nil {
				notices = append(notices, err.Error())
			}
		}
		r.local, _ = mods.Catalog(s.root)
		var launchErr error
		if path != "" {
			launchErr = h.beginUpgrade(ctx, path, r.app, notices, prog)
			notices = nil
		}
		cancelled := ctx.Err() != nil
		return func() {
			h.s = s
			h.versions = r
			if launchErr == nil && path != "" {
				postMsg.Call(h.hwnd, 0x10, 0, 0)
				return
			}
			h.refresh()
			if cancelled {
				h.message("Операция отменена")
				return
			}
			if launchErr != nil {
				h.fail(launchErr)
				return
			}
			if len(notices) > 0 {
				alert(h.hwnd, strings.Join(notices, "\n\n"), 0x40)
			}
			h.message("Проверка завершена")
		}, nil
	})
}

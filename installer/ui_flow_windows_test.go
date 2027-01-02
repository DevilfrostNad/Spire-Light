package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Exercise the actual distribution binary, including its Windows resources,
// startup, controls, worker, installed copy and KJK CLI. Scope all messages to
// this test's own process. Never create a link on the runner's desktop.
func TestSetupEXE(t *testing.T) {
	exe := os.Getenv("SPIRE_SETUP_EXE")
	if exe == "" {
		t.Skip("requires the built setup program")
	}
	if !filepath.IsAbs(exe) {
		t.Fatal("SPIRE_SETUP_EXE must be an absolute path")
	}
	s, o := testInstaller(t)
	local := filepath.Join(filepath.Dir(s.root), "Локальные данные")
	s.root = filepath.Join(local, "SpireLight")
	testOK(t, os.MkdirAll(local, 0755))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+local, "KJK_KOTOR1="+o.K1, "KJK_KOTOR2="+o.K2)
	cmd.Dir = local
	cmd.Stderr = os.Stderr
	testOK(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	var host uintptr
	var checkAlert func(string)
	waitFor := func(step string, timeout time.Duration, find func() uintptr) uintptr {
		t.Helper()
		until := time.Now().Add(timeout)
		for time.Now().Before(until) && ctx.Err() == nil {
			if h := find(); h != 0 {
				return h
			}
			if checkAlert != nil {
				checkAlert(step)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("timed out at %s", step)
		return 0
	}
	owner := func(h uintptr) bool {
		var id uint32
		user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&id)))
		return id == uint32(cmd.Process.Pid)
	}
	findWindow := func() uintptr {
		return waitFor("setup window", 20*time.Second, func() uintptr {
			h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(windowClass)), 0)
			if h != 0 && owner(h) {
				return h
			}
			return 0
		})
	}
	host = findWindow()
	// Enumerate controls in our window. Control IDs grow with each new page,
	// including controls that are currently hidden.
	nextControl := user32.NewProc("FindWindowExW")
	// An error dialog stops the flow before the next button becomes visible.
	// Report the actual message from our fixture instead of timing out. Bound
	// WM_GETTEXT as well so a stalled UI cannot hang the test indefinitely.
	captionOf := func(h uintptr) string {
		var b [1024]uint16
		var n uintptr
		ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(h, 0x0d, uintptr(len(b)),
			uintptr(unsafe.Pointer(&b[0])), 2, 1000, uintptr(unsafe.Pointer(&n)))
		if ok == 0 || n >= uintptr(len(b)) {
			return ""
		}
		return syscall.UTF16ToString(b[:n])
	}
	checkAlert = func(step string) {
		if host == 0 || !owner(host) {
			return
		}
		popup, _, _ := user32.NewProc("GetWindow").Call(host, 6) // GW_ENABLEDPOPUP
		if popup == 0 || popup == host || !owner(popup) {
			return
		}
		class := utf("STATIC")
		var h uintptr
		for {
			h, _, _ = nextControl.Call(popup, h, uintptr(unsafe.Pointer(class)), 0)
			runtime.KeepAlive(class)
			if h == 0 {
				return
			}
			if owner(h) {
				if msg := captionOf(h); msg != "" {
					t.Fatalf("setup dialog while waiting for %s: %s", step, msg)
				}
			}
		}
	}
	findControl := func(kind, caption string, enabled bool) uintptr {
		class := utf(kind)
		return waitFor(kind+" "+caption, 65*time.Second, func() uintptr {
			var h uintptr
			for {
				h, _, _ = nextControl.Call(host, h, uintptr(unsafe.Pointer(class)), 0)
				runtime.KeepAlive(class)
				if h == 0 {
					break
				}
				if !owner(h) {
					continue
				}
				if on, _, _ := user32.NewProc("IsWindowVisible").Call(h); on == 0 {
					continue
				}
				if on, _, _ := user32.NewProc("IsWindowEnabled").Call(h); (on != 0) != enabled {
					continue
				}
				if captionOf(h) == caption {
					return h
				}
			}
			return 0
		})
	}
	control := func(kind, caption string) uintptr { return findControl(kind, caption, true) }
	button := func(caption string) uintptr { return control("BUTTON", caption) }
	click := func(caption string) {
		t.Helper()
		h := button(caption)
		if ok, _, err := postMsg.Call(h, 0xf5, 0, 0); ok == 0 {
			t.Fatal(err)
		}
	}
	link := button("Ярлык на рабочем столе")
	toggle(link, false)
	if checked(link) {
		t.Fatal("shortcut still enabled")
	}
	click("Добавить модели…")
	control("STATIC", "Броня, оружие, дроиды")
	button("Upscale+ · Папка…")
	button("Upscale+ · ZIP…")
	click("Готово")
	click("Высокая")
	control("STATIC", "Эндар Спайр Full   ·   отражения в полном разрешении   ·   высокие тени и объёмный свет")
	click("Установить")
	button("Открыть лаунчер")
	i, err := readRecord(s.root)
	testOK(t, err)
	if i.Shortcut || i.Preset != "high" || i.K1 != o.K1 || i.K2 != o.K2 || i.Geometry != i.Enhanced {
		t.Fatalf("incorrect options %+v", i.options)
	}
	built, err := fileDigest(exe)
	testOK(t, err)
	if i.Files["Spire Light.exe"] != built {
		t.Fatal("incorrect installed copy")
	}
	testOK(t, checkProfile(s.root, i))
	state, err := loadSession(s.root, i)
	testOK(t, err)
	if state.p.Detail != (modelDetail{}) {
		t.Fatal("model detail must be opt-in")
	}
	state.p.AutoCheck = false
	testOK(t, state.store(""))
	click("Открыть лаунчер")
	waitFor("transition to launcher", 15*time.Second, func() uintptr {
		h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(windowClass)), 0)
		if h != 0 && h != host && owner(h) {
			return h
		}
		return 0
	})
	host = findWindow()
	button("Играть")
	click("Время в Steam")
	button("Скопировать команду")
	button("Свойства KOTOR I")
	click("Назад")
	button("Время в Steam")
	click("Графика")
	findControl("BUTTON", "Включить свет K1", state.supportsK1Light())
	click("Лёгкая")
	control("STATIC", "Сглаживание моделей")
	control("STATIC", "Кожа, глаза и волосы")
	if state.edgeSupport {
		click("Свет на лицах  ·  Выкл.")
		button("Свет на лицах  ·  На паузе")
		click("Свет на волосах  ·  Выкл.")
		button("Свет на лицах  ·  На паузе")
		click("Свет на волосах  ·  На паузе")
		button("Свет на волосах  ·  Выкл.")
	} else {
		findControl("BUTTON", "Свет на волосах  ·  Недоступно", false)
		findControl("BUTTON", "Свет на лицах  ·  Недоступно", false)
	}
	click("Фоторежим")
	control("STATIC", photoHint(""))
	button("Папка снимков")
	button("Последний снимок")
	button("Снять Дантуин")
	click("‹ Назад")
	button("Снять Тарис")
	for _, location := range []string{"Дантуин", "Манаан", "Татуин", "Коррибан", "Кашиик", "Лехон", "Тарис", "Дантуин"} {
		click("Дальше ›")
		button("Снять " + location)
	}
	click("К графике")
	click("Движение")
	click("Без коррекции")
	control("STATIC", "Игра оставляет положение ног из исходной анимации.")
	click("Плащи и мантии   ·   Авто")
	button("Плащи и мантии   ·   Выкл.")
	click("Колебания   ·   Вкл.")
	button("Колебания   ·   Выкл.")
	click("Сбросить движение")
	button("Колебания   ·   Вкл.")
	button("Плащи и мантии   ·   Авто")
	click("По сетке пола")
	control("STATIC", "Стопы следуют сетке проходимости. Мелкие неровности пола игнорируются.")
	click("К графике")
	click("Детализация моделей")
	findControl("BUTTON", "Отчёт за последний запуск", i.Enhanced)
	groups := []string{"Персонажи и одежда", "Броня", "Оружие", "Дроиды"}
	for _, name := range groups {
		findControl("BUTTON", name+"   ·   Выкл.", i.Enhanced)
	}
	var wantDetail modelDetail
	if i.Enhanced {
		click("Включить все")
		for _, name := range groups {
			button(name + "   ·   Вкл.")
		}
		click("Выключить все")
		for _, name := range groups {
			click(name + "   ·   Выкл.")
			button(name + "   ·   Вкл.")
		}
		click("Броня   ·   Вкл.")
		button("Броня   ·   Выкл.")
		click("Дроиды   ·   Вкл.")
		button("Дроиды   ·   Выкл.")
		wantDetail = modelDetail{People: true, Weapons: true}
	} else {
		findControl("BUTTON", "Включить все", false)
		findControl("BUTTON", "Выключить все", false)
		control("STATIC", "Для детализации нужна сборка движка Spire Light.")
	}
	click("К графике")
	if i.Enhanced {
		click("Замещено")
		control("STATIC", "Сначала отключите детализацию персонажей")
	}
	click("Эффекты")
	button("Проверить дым · 1080p · TAA")
	click("Раздельно")
	if state.guardSupport {
		button("С защитой")
		click("Мягкие вспышки   ·   Выкл.")
		button("Мягкие вспышки   ·   Вкл.")
		click("Масштаб и кадры")
		button("Сравнить генерацию")
		click("FSR · Баланс")
		click("К эффектам")
		button("На паузе")
		control("STATIC", "Защита на паузе. Нужны улучшенное освещение и TAA или FSR «Качество».")
		click("Масштаб и кадры")
		click("FSR · Качество")
		click("К эффектам")
		button("Проверить дым · 1080p · FSR «Качество»")
		button("Мягкие вспышки   ·   На паузе")
		button("С защитой")
		control("STATIC", "Защита от цветных вспышек включена. Слои раздельны. Возможна потеря FPS.")
		click("С защитой")
	}
	button("Вместе")
	if state.edgeSupport {
		click("Подсветка металла   ·   Выкл.")
		button("Подсветка металла   ·   На паузе")
	} else {
		findControl("BUTTON", "Подсветка металла   ·   Недоступно", false)
	}
	click("0 %")
	if state.edgeSupport {
		button("Подсветка металла   ·   Вкл.")
	}
	button("35 %")
	click("Нет")
	button("Да")
	if state.edgeSupport {
		click("Да")
		click("Контраст")
		click("Полутона")
		click("Нет")
		button("Да")
	}
	click("Свет и вода")
	control("STATIC", "Сила затенения")
	control("STATIC", "Блики материалов")
	if state.shadowSupport {
		click("Детали теней   ·   Выкл.")
		button("Детали теней   ·   Вкл.")
		click("AgX")
		button("Детали теней   ·   На паузе")
	} else {
		findControl("BUTTON", "Детали теней   ·   Недоступно", false)
	}
	control("STATIC", "Экспозиция")
	if state.edgeSupport {
		click("Пена волн   ·   Выкл.")
		button("Пена волн   ·   Вкл.")
		click("Глубокая вода   ·   Выкл.")
		button("Глубокая вода   ·   Вкл.")
		click("Улучш.")
		button("Глубокая вода   ·   На паузе")
		button("Пена волн   ·   На паузе")
		click("Классика")
		click("Пена волн   ·   Вкл.")
		button("Пена волн   ·   Выкл.")
		button("Глубокая вода   ·   Вкл.")
	} else {
		findControl("BUTTON", "Пена волн   ·   Недоступно", false)
		findControl("BUTTON", "Глубокая вода   ·   Недоступно", false)
	}
	click("Защита стыков   ·   Выкл.")
	button("Защита стыков   ·   Вкл.")
	click("0 EV")
	button("+0,3 EV")
	click("Сбросить цвет")
	button("0 EV")
	if state.shadowSupport {
		button("Детали теней   ·   Вкл.")
	}
	click("Трассировка лучей")
	button("Сравнить отражения RT")
	control("STATIC", reflectionHint("half"))
	click("Тени · Ультра")
	control("STATIC", "Выбрано «Ультра». Проверьте статус трассировки в отчёте теста FPS.")
	click("Тени · Высокие")
	click("К свету и воде")
	click("К эффектам")
	click("Масштаб и кадры")
	button("FSR · Качество")
	control("STATIC", "Текст меню и диалогов")
	button("100 %")
	click("−")
	control("STATIC", "Нажмите на число для сброса.")
	click("90 %")
	button("100 %")
	click("+")
	button("110 %")
	control("STATIC", "Текст обрезан? Нажмите на число.")
	click("+")
	button("120 %")
	click("MSAA 2×")
	control("STATIC", "Выбрано MSAA 2×. Чтобы вернуть объёмный свет и отражения, выберите TAA.")
	click("MSAA 4×")
	control("STATIC", "Выбрано MSAA 4×. Чтобы вернуть объёмный свет и отражения, выберите TAA.")
	if state.edgeSupport {
		click("К эффектам")
		click("Свет и вода")
		button("Глубокая вода   ·   Вкл.")
		control("STATIC", "При MSAA фильтр включает расчёт глубины во всех сценах. Возможна потеря FPS.")
		click("Глубокая вода   ·   Вкл.")
		click("Глубокая вода   ·   Выкл.")
		click("К эффектам")
		click("Масштаб и кадры")
	}
	click("TAA · Исходное")
	control("STATIC", "Выбран режим «TAA · Исходное». Генерация может увеличить задержку.")
	click("Профиль 60 FPS")
	button("120 %")
	button("60")
	control("STATIC", "Выбран режим «FSR · Качество». Генерация может увеличить задержку.")
	click("К эффектам")
	button("К графике")
	click("К графике")
	click("К сравнению")
	click("К графике")
	click("Боевая система")
	button("Проверить")
	click("Геймпад")
	control("STATIC", "13 %")
	findControl("BUTTON", "Автовыбор устройства включён", false)
	click("Кривая   ·   Нелинейная")
	button("Кривая   ·   Линейная")
	click("Инверсия по вертикали   ·   Выкл.")
	button("Инверсия по вертикали   ·   Вкл.")
	click("Вибрация   ·   Вкл.")
	button("Вибрация   ·   Выкл.")
	click("К боевой системе")
	click("Classic KOTOR")
	control("STATIC", "Для смены боя открой Esc → Gameplay → Combat Mode и нажми стрелку.")
	control("STATIC", "В Classic выбери ячейку руки в экипировке, затем оружие и нажми OK.")
	control("STATIC", "В Jedi Academy и Advanced кнопка Switch Weapons меняет комплекты.")
	click("Моды")
	button("Проверить конфликты")
	button("Материалы K1…")
	click("Профили модов")
	control("STATIC", "Профиль 1   ·   свободно")
	click("Запомнить")
	control("STATIC", "Профиль 1   ·   модов 0")
	button("Заменить")
	click("Назад к модам")
	click("Каталог модов")
	click("Добавить звуки K1")
	button("Отключить")
	click("Отключить")
	button("Включить")
	click("Каталог модов")
	click("К пакету звуков")
	button("Включить")
	click("Каталог модов")
	click("Добавить свет")
	button("Отключить")
	click("Отключить")
	button("Включить")
	click("Каталог модов")
	click("К свету у лифта")
	button("Включить")
	click("Окружение")
	click("Добавить Коррибан")
	click("Отключить")
	click("Окружение")
	click("Добавить Татуин")
	button("Отключить")
	click("Окружение")
	click("К пакету Коррибана")
	button("Включить")
	click("Окружение")
	click("К пакету Татуина")
	click("Отключить")
	button("Включить")
	click("Окружение")
	click("Добавить помост")
	click("Отключить")
	click("Окружение")
	click("Добавить приборы")
	click("Отключить")
	click("Окружение")
	click("К приборам")
	button("Включить")
	click("Окружение")
	click("Добавить Кузницу")
	click("Отключить")
	click("Окружение")
	click("К консоли Кузницы")
	button("Включить")
	click("Окружение")
	click("Добавить лес")
	button("Отключить")
	click("Окружение")
	click("К свету на помосте")
	button("Включить")
	click("Окружение")
	click("К свету в лесу")
	click("Отключить")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	control("STATIC", "Сначала скачайте «Форму Республики» в каталоге модов.")
	findControl("BUTTON", "Мужская форма", false)
	findControl("BUTTON", "Женская форма", false)
	click("Добавить насечки")
	click("Отключить")
	click("Каталог модов")
	click("Форма и броня")
	click("К отделке винтовки")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	click("Добавить рельеф")
	click("Отключить")
	click("Каталог модов")
	click("Форма и броня")
	click("К костюму Бастилы")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	click("Добавить покрытие")
	click("Отключить")
	click("Каталог модов")
	click("Форма и броня")
	click("К покрытию дроида")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	click("Добавить броню")
	click("Отключить")
	click("Каталог модов")
	click("Форма и броня")
	click("К броне ситхов")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	click("Добавить отделку")
	click("Отключить")
	click("Каталог модов")
	click("Форма и броня")
	click("К отделке формы")
	button("Включить")
	click("Каталог модов")
	click("Форма и броня")
	click("К каталогу")
	button("Проверить версии")
	click("Nexus Mods")
	button("ZIP")
	click("К каталогу")
	click("К модам")
	click("Сюжет  ·  K1R")
	button("Включить K1R")
	click("Назад к модам")
	click("До и после")
	button("Папка сравнений")
	findControl("BUTTON", "Сравнить волосы", i.Enhanced)
	findControl("BUTTON", "Сравнить Карта", false)
	for _, name := range []string{"PFHC01", "PMHB05", "PFHA01"} {
		findControl("BUTTON", "Сравнить "+name, i.Enhanced)
		click("Добавить " + name)
		click("Отключить")
		click("До и после")
		click("К материалу " + name)
		button("Включить")
		click("До и после")
	}
	for _, pack := range []struct{ add, open string }{
		{"Добавить волосы Карта", "К волосам Карта"},
		{"Добавить маску Траска", "К маске Траска"},
	} {
		click(pack.add)
		click("Отключить")
		click("До и после")
		click(pack.open)
		button("Включить")
		click("До и после")
	}
	// The comparison generates its own maps even after disabling the pack.
	findControl("BUTTON", "Сравнить волосы", i.Enhanced)
	// Disabling Carth's material must keep both maps for the next launch.
	for _, name := range []string{"p_carthh01_slp.tga", "p_carthh01_n.tga"} {
		file, err := os.Stat(filepath.Join(s.root, "User", "Addons", "sl-carth-hair", "Override", name))
		testOK(t, err)
		if !file.Mode().IsRegular() || file.Size() <= 18 {
			t.Fatalf("missing material pixels in %s", name)
		}
	}
	click("Свет по маскам  ·  Выкл.")
	click("Свет по маскам  ·  На паузе")
	button("Свет по маскам  ·  Выкл.")
	click("К выбору моделей")
	control("STATIC", "Броня, оружие, дроиды")
	button("Upscale+ · Папка…")
	button("Upscale+ · ZIP…")
	button("Редактор масок")
	click("Речь  ·  Выкл.")
	button("Речь  ·  Вкл.")
	click("Веки  ·  Выкл.")
	click("Речь  ·  Вкл.")
	button("Речь  ·  Выкл.")
	click("Веки  ·  Вкл.")
	button("Веки  ·  Выкл.")
	click("Назад")
	click("Выбрать модели…")
	click("Назад")
	click("Русификаторы")
	button("Папка с переводом…")
	click("Скачать перевод")
	button("Скачать ZIP")
	click("К русификаторам")
	click("Освещение")
	button("Скачать 1,36 ГБ")
	click("Тест FPS")
	button("Подбор для 60 FPS")
	button("60 FPS · три сцены")
	click("40")
	button("Подбор для 40 FPS")
	button("40 FPS · три сцены")
	click("120")
	button("Подбор для 120 FPS")
	button("120 FPS · три сцены")
	click("60")
	button("Подбор для 60 FPS")
	click("Эндар Спайр")
	control("STATIC", "Коридор с Траском и дымом. Сюжетные события отключены.")
	click("Манаан")
	control("STATIC", "Набережная Ахто. Камера направлена на воду у стены.")
	click("Тарис")
	control("STATIC", "Верхний город. Патруль и прохожие. Сюжетные события отключены.")
	// Seed only this launcher's result label, without starting a GPU benchmark.
	const emptyFrame = "Здесь появятся длительность кадра и результат замера."
	frame := control("STATIC", emptyFrame)
	const previous = "Предыдущий замер"
	label := utf(previous)
	ok, _, err := user32.NewProc("SendMessageTimeoutW").Call(frame, 0x0c, 0, uintptr(unsafe.Pointer(label)), 2, 1000, 0)
	runtime.KeepAlive(label)
	if ok == 0 || captionOf(frame) != previous {
		t.Fatal("could not set the fixture's previous measurement", err)
	}
	click("Кантина")
	control("STATIC", "Кантина Верхнего города Тариса.")
	if captionOf(frame) != emptyFrame {
		t.Fatal("cantina retained the previous scene's result")
	}
	click("Тарис")
	control("STATIC", "Верхний город. Патруль и прохожие. Сюжетные события отключены.")
	click("Дантуин")
	control("STATIC", "Открытая равнина. Сравнивайте только замеры одной сцены.")
	button("Запустить тест")
	click("Обновления")
	button("Проверить сейчас")
	postMsg.Call(host, 0x10, 0, 0)
	testOK(t, cmd.Wait())
	state, err = loadSession(s.root, i)
	testOK(t, err)
	if state.settings["pad.curve"] != "linear" || state.settings["pad.invert"] != "true" || state.settings["pad.rumble"] != "false" {
		t.Fatal("controller settings did not persist")
	}
	if state.p.Preset != "lite" || state.settings["game.combat_mode"] != classic {
		t.Fatal("launcher did not persist changes")
	}
	if state.settings[textScaleKey] != "120" || state.settings["display.msaa"] != "fsr_quality" || state.settings["display.frame_gen"] != "off" || state.settings["display.frame_limit"] != "60" || state.settings["display.effects"] != "low" {
		t.Fatal("portable settings did not persist")
	}
	if state.p.Motion.Feet != "collision" || state.p.Motion.FreezeCloth || state.p.Motion.FreezeSway {
		t.Fatal("motion choices did not persist")
	}
	if state.p.WaterGuard != state.edgeSupport || !state.p.LightmapGuard || state.settings["display.shadows"] != "high" || state.settings["display.exposure_bias"] != "0.0" {
		t.Fatal("RT and colour choices did not persist")
	}
	if state.p.MetalFill != state.edgeSupport || state.p.FaceFill != state.edgeSupport || !state.p.RoomGuard || state.settings["display.dark_room_light"] != "0.35" {
		t.Fatal("room light did not persist")
	}
	if state.p.ShadowDetail != state.shadowSupport {
		t.Fatal("shadow detail choice did not persist")
	}
	if state.p.SoftFlashes != state.guardSupport || state.softFlashes() {
		t.Fatal("flash choice must be remembered but paused")
	}
	if !state.p.MergeTransparency || state.p.GuardTransparency {
		t.Fatal("transparency choice did not persist")
	}
	if state.p.Detail != wantDetail || state.p.Geometry != i.Geometry {
		t.Fatalf("unexpected model detail %+v or saved geometry %v", state.p.Detail, state.p.Geometry)
	}
	// Existing 1.0 desktop shortcuts pass --play to the installed copy.
	cmd = exec.CommandContext(ctx, filepath.Join(s.root, launcherPath), "--play")
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+local)
	cmd.Stderr = os.Stderr
	testOK(t, cmd.Start())
	host = findWindow()
	button("Играть")
	control("STATIC", "Лёгкая")
	postMsg.Call(host, 0x10, 0, 0)
	testOK(t, cmd.Wait())
	if i.Enhanced {
		smokeHandoff(t, ctx, exe, local, s.root, i)
	}
	testOK(t, s.uninstall())
	missingTest(t, filepath.Join(s.root, "App"))
}

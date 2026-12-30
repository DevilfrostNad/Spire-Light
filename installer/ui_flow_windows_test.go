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
	waitFor := func(step string, timeout time.Duration, find func() uintptr) uintptr {
		t.Helper()
		until := time.Now().Add(timeout)
		for time.Now().Before(until) && ctx.Err() == nil {
			if h := find(); h != 0 {
				return h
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
			h, _, _ := user32.NewProc("FindWindowW").Call(ptr(windowClass), 0)
			if h != 0 && owner(h) {
				return h
			}
			return 0
		})
	}
	host = findWindow()
	// Enumerate buttons in our window. Control IDs grow with each new page,
	// including controls that are currently hidden.
	buttonClass := utf("BUTTON")
	nextButton := user32.NewProc("FindWindowExW")
	button := func(caption string) uintptr {
		return waitFor(caption, 65*time.Second, func() uintptr {
			var b [160]uint16
			var h uintptr
			for {
				h, _, _ = nextButton.Call(host, h, ptr(buttonClass), 0)
				runtime.KeepAlive(buttonClass)
				if h == 0 {
					break
				}
				if !owner(h) {
					continue
				}
				if on, _, _ := user32.NewProc("IsWindowVisible").Call(h); on == 0 {
					continue
				}
				if on, _, _ := user32.NewProc("IsWindowEnabled").Call(h); on == 0 {
					continue
				}
				n, _, _ := sendMsg.Call(h, 0x0d, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])))
				if n > 0 && n < uintptr(len(b)) && syscall.UTF16ToString(b[:n]) == caption {
					if caption == "Свойства KOTOR I" {
						id, _, _ := user32.NewProc("GetDlgCtrlID").Call(h)
						t.Logf("Steam properties button ID %d", id)
					}
					return h
				}
			}
			runtime.KeepAlive(b)
			return 0
		})
	}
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
	click("Готово")
	click("Высокая")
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
	state.p.AutoCheck = false
	testOK(t, state.store(""))
	click("Открыть лаунчер")
	waitFor("transition to launcher", 15*time.Second, func() uintptr {
		h, _, _ := user32.NewProc("FindWindowW").Call(ptr(windowClass), 0)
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
	click("Лёгкая")
	click("К сравнению")
	click("К графике")
	click("Боевая система")
	button("Проверить")
	click("Classic KOTOR")
	click("Моды")
	click("Каталог модов")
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
	click("К выбору моделей")
	button("Редактор масок")
	click("Мимика при сборке")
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
	button("Запустить тест")
	click("Обновления")
	button("Проверить сейчас")
	postMsg.Call(host, 0x10, 0, 0)
	testOK(t, cmd.Wait())
	state, err = loadSession(s.root, i)
	testOK(t, err)
	if state.p.Preset != "lite" || state.settings["game.combat_mode"] != classic {
		t.Fatal("launcher did not persist changes")
	}
	// Existing 1.0 desktop shortcuts pass --play to the installed copy.
	cmd = exec.CommandContext(ctx, filepath.Join(s.root, launcherPath), "--play")
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+local)
	cmd.Stderr = os.Stderr
	testOK(t, cmd.Start())
	host = findWindow()
	button("Играть")
	button("Лёгкая")
	postMsg.Call(host, 0x10, 0, 0)
	testOK(t, cmd.Wait())
	if i.Enhanced {
		smokeHandoff(t, ctx, exe, local, s.root, i)
	}
	testOK(t, s.uninstall())
	missingTest(t, filepath.Join(s.root, "App"))
}

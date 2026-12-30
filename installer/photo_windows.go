package main

import (
	"context"
	"os"
	"path/filepath"

	"spirelight/compare"
)

func (h *hub) photoPage() {
	h.head(photos, "Фоторежим", "")
	h.line(photos, "photoKey", "", 111)
	h.sub(photos, "Свободная камера", 157)
	h.line(photos, "", "Перемещайтесь клавишами движения, поворачивайте камеру мышью.", 195)
	h.line(photos, "", "Колесо меняет угол обзора. Shift ускоряет камеру, Ctrl замедляет.", 225)
	h.line(photos, "", "Q и E наклоняют кадр. R сбрасывает ракурс. H скрывает героя.", 255)
	h.sub(photos, "Снимок без интерфейса", 306)
	h.line(photos, "", "В одиночной игре время останавливается. T переключает скорость.", 343)
	h.line(photos, "photoShutter", "", 373)
	if h.s.lensSupport {
		h.line(photos, "", "Без масштабирования F включает фокус. Клавиши [ и ] меняют расстояние.", 403)
	} else {
		h.line(photos, "", "Игра сохраняет PNG на этом компьютере в User\\screenshots.", 403)
	}
	h.line(photos, "", "«Снять Дантуин» создаёт пробный кадр 720p в отдельной сессии базовой K1.", 433)
	h.btn(photos, "", "К графике", 264, 497, 127, 43, "", func() { h.show(video) })
	h.btn(photos, "", "Папка снимков", 401, 497, 158, 43, "", func() { h.openPhoto(false) })
	h.btn(photos, "", "Последний снимок", 569, 497, 194, 43, "", func() { h.openPhoto(true) })
	h.btn(photos, "", "Снять Дантуин", 773, 497, 177, 43, "accent", h.takeLandscape)
}

func (s session) landscape(ctx context.Context) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	if err := trusted(s.root, s.base); err != nil {
		return "", err
	}
	defer s.afterPlayer()
	return compare.Landscape(ctx, compare.Config{
		Root: s.root, Exe: filepath.Join(s.root, playerPath), K1: s.base.K1, K2: s.base.K2, Settings: s.settings,
		MergeTransparency: s.p.MergeTransparency, Edges: s.edgeFilters(), Motion: s.motionOptions(), LightmapGuard: s.p.LightmapGuard, RoomGuard: s.p.RoomGuard,
	})
}

func (h *hub) takeLandscape() {
	h.work("Дантуин · готовим снимок…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		path, err := s.landscape(ctx)
		return func() {
			h.message("Снимок Дантуина сохранён в User\\screenshots")
			browse(h.hwnd, path)
		}, err
	})
}

func (h *hub) openPhoto(latest bool) {
	h.work("Ищем снимки игры…", false, func(_ context.Context, s session, _ func(int, string)) (func(), error) {
		target, err := photoTarget(s.root, latest)
		if os.IsNotExist(err) {
			return func() { h.message("Сначала сделайте снимок в игре") }, nil
		}
		if err != nil {
			return nil, err
		}
		return func() { h.message("Готово к запуску"); browse(h.hwnd, target) }, nil
	})
}

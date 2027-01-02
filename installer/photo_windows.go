package main

import (
	"context"
	"os"
	"path/filepath"

	"spirelight/compare"
)

var photoScenes = [...]struct{ module, name string }{
	{"danm14aa", "Дантуин"},
	{"manm26aa", "Манаан"},
	{"tat_m18aa", "Татуин"},
	{"korr_m36aa", "Коррибан"},
	{"kas_m22aa", "Кашиик"},
	{"unk_m41aa", "Лехон"},
	{"tar_m02ac", "Тарис"},
}

func (h *hub) changePhotoScene(step int) {
	h.photoScene = (h.photoScene + step + len(photoScenes)) % len(photoScenes)
	h.put("takePhoto", "Снять "+photoScenes[h.photoScene].name)
}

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
	h.line(photos, "photoFocus", "", 403)
	h.txt(photos, "", "Выберите место для снимка 720p в базовой K1", 264, 447, 447, 26, 16, soft, false)
	h.btn(photos, "", "‹ Назад", 714, 438, 108, 40, "", func() { h.changePhotoScene(-1) })
	h.btn(photos, "", "Дальше ›", 832, 438, 118, 40, "", func() { h.changePhotoScene(1) })
	h.btn(photos, "", "К графике", 264, 497, 127, 43, "", func() { h.show(video) })
	h.btn(photos, "", "Папка снимков", 401, 497, 158, 43, "", func() { h.openPhoto(false) })
	h.btn(photos, "", "Последний снимок", 569, 497, 194, 43, "", func() { h.openPhoto(true) })
	h.btn(photos, "takePhoto", "Снять "+photoScenes[h.photoScene].name, 773, 497, 177, 43, "accent", h.takeLandscape)
}

func (s session) landscape(ctx context.Context, scene string) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	if err := trusted(s.root, s.base); err != nil {
		return "", err
	}
	defer s.afterPlayer()
	return compare.LandscapeAt(ctx, compare.Config{
		Root: s.root, Exe: filepath.Join(s.root, playerPath), K1: s.base.K1, K2: s.base.K2, Settings: s.settings,
		MergeTransparency: s.p.MergeTransparency, GuardTransparency: s.layerGuard(), Edges: s.edgeFilters(), Motion: s.motionOptions(), Shaders: s.shaders(),
	}, scene)
}

func (h *hub) takeLandscape() {
	scene := photoScenes[h.photoScene]
	h.work(scene.name+" · готовим снимок…", true, func(ctx context.Context, s session, _ func(int, string)) (func(), error) {
		path, err := s.landscape(ctx, scene.module)
		return func() {
			h.message(scene.name + " · снимок сохранён в User\\screenshots")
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

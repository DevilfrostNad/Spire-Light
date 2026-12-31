package main

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"spirelight/benchmark"
)

// Time one display option in both orders. The display settings are
// private to each call. Every run still checks the installation and profile.
type reflectionSeries [4]benchmark.Result

func (s session) compareReflections(ctx context.Context, progress func(int, string)) (reflectionSeries, error) {
	return timeReflections(ctx, s, progress, session.measureScene)
}

type sceneTimer func(session, context.Context, benchmark.Scene, func(int, string)) (benchmark.Result, error)

func timeReflections(ctx context.Context, original session, progress func(int, string), run sceneTimer) (reflectionSeries, error) {
	var results reflectionSeries
	sceneLabel := benchmark.Manaan.Name() + " · "
	for i, enabled := range []bool{false, true, true, false} {
		if err := ctx.Err(); err != nil {
			return reflectionSeries{}, err
		}
		s := original
		s.settings = maps.Clone(original.settings)
		for k, v := range map[string]string{
			"preset": "custom", "lighting": "enhanced", "pbr": "true", "effects": "high",
			"water": "enhanced", "msaa": "taa", "frame_gen": "off", "shadows": "ultra",
			"ssr": "full", "ssr_strength": "1.00", "rt_direct": "off", "rt_gi": "false",
			"rt_reflections": choose(enabled, "true", "false"),
		} {
			s.settings["display."+k] = v
		}
		label := fmt.Sprintf("Манаан %d/4 · отражения RT %s", i+1, choose(enabled, "вкл.", "выкл."))
		notify := func(n int, detail string) {
			if progress != nil {
				detail = strings.TrimPrefix(detail, sceneLabel)
				progress((i*100+max(0, min(100, n)))/4, label+" · "+detail)
			}
		}
		notify(0, "Проверка профиля")
		r, err := run(s, ctx, benchmark.Manaan, notify)
		if err != nil {
			return reflectionSeries{}, err
		}
		if err = ctx.Err(); err != nil {
			return reflectionSeries{}, err
		}
		if !r.RaysRequested || !r.RaysActive {
			return reflectionSeries{}, fmt.Errorf("%s. KJK не подтвердил трассировку лучей. Сравнение остановлено.", label)
		}
		if r.Scene != benchmark.Manaan || !r.WaterActive || !r.WaterSSR || !r.ReflectionSample ||
			r.Size == "" || (i > 0 && r.Size != results[0].Size) || r.ReflectionsRequested != enabled ||
			r.GuardTransparency && !r.GuardObserved {
			return reflectionSeries{}, fmt.Errorf("%s. Движок не подтвердил одинаковые условия замера. Проверьте обычный тест Манаана.", label)
		}
		results[i] = r
	}
	return results, nil
}

func (r reflectionSeries) String() string {
	n := func(v float64) string { return strings.ReplaceAll(fmt.Sprintf("%.2f", v), ".", ",") }
	lines := []string{"Манаан · " + strings.ReplaceAll(r[0].Size, "x", "×") + " · TAA · SSR 100 %", "Тени с трассировкой включены во всех четырёх запусках."}
	for i, run := range r {
		line := fmt.Sprintf("%d. Отражения RT %s · %s FPS · p95 %s мс", i+1, choose(i == 1 || i == 2, "вкл.", "выкл."), n(run.FPS), n(run.P95MS))
		if run.TrackedBytes > 0 {
			line += " · " + n(float64(run.TrackedBytes)/(1<<20)) + " МиБ"
		}
		lines = append(lines, line)
	}
	lines = append(lines,
		"Изменение среднего времени кадра с отражениями RT",
		"В первой паре "+n(r[1].MeanMS-r[0].MeanMS)+" мс, во второй "+n(r[2].MeanMS-r[3].MeanMS)+" мс.",
		"Положительное значение означает более долгий кадр.",
		"KJK учитывает только часть видеопамяти. Замер не проверяет видимость отражений.")
	return strings.Join(lines, "\n")
}

func (h *hub) measureReflections() {
	h.work("Манаан · готовим четыре замера…", true, func(ctx context.Context, s session, progress func(int, string)) (func(), error) {
		result, err := s.compareReflections(ctx, progress)
		if err != nil {
			return nil, err
		}
		return func() {
			h.message("Сравнение отражений завершено")
			alert(h.hwnd, result.String(), 0x40)
		}, nil
	})
}
